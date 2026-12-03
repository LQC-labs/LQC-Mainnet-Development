#!/usr/bin/env python3
"""Cross-check collector CSV against its raw records before summarizing R2 coverage."""
import argparse
from collections import Counter, defaultdict
import csv
from datetime import datetime, timedelta, timezone
import hashlib
from io import StringIO
import json
import math
import re
from pathlib import Path
import sys

from lqc_r2_measurement_review import build_report, collect
from r2_candidate_latency import FSYNC, fsync_target_identity, load_criteria, review_latency, record_sync

SCOPES = {
    "temporary_file_fsync_only": ("fsync_ms", "fsync_ms"),
    "wal_file_fsync_or_fdatasync_syscall_only": ("wal_wait_ms", "wal_sync_syscall_ms"),
    "cgroup_io_psi_only": ("io_psi_some_avg10_pct", "avg10_pct"),
}


def reject(condition, message):
    if condition:
        raise ValueError(message)


def counters(samples):
    return Counter((*key, value) for key, values in samples.items() for value in values)


def inspect(folder, windows=None, sync_samples=None, devices=None):
    inputs = {name: (folder / name).read_bytes() for name in ("summary.json", "raw.jsonl", "samples.csv")}
    sha256 = {name: hashlib.sha256(raw).hexdigest() for name, raw in inputs.items()}
    summary = json.loads(inputs["summary.json"])
    scope = summary["scope"]
    reject(scope not in SCOPES, "unrecognized collector scope")
    metric, raw_field = SCOPES[scope]
    reject(summary["status"] not in ("INCOMPLETE", "COLLECTED"), "unrecognized collector state")
    target_check = None
    if scope == FSYNC and devices is not None:
        validator = summary["validator"]
        expected = devices[validator].get("fsync_target")
        if expected is not None:
            observed = fsync_target_identity(summary)
            reject(observed != fsync_target_identity(expected),
                   f"{validator}: fsync collector host, directory or device does not match criteria")
            target_check = {key: summary[key] for key in ("host", "target", "device")}
    samples = collect(StringIO(inputs["samples.csv"].decode("utf-8-sig")))
    rows = [json.loads(line) for line in inputs["raw.jsonl"].decode("utf-8").splitlines()]
    raw = Counter()
    bounds = {}
    errors = 0
    for row in rows:
        if "error" in row:
            errors += 1
            continue
        validator = row.get("validator", summary.get("validator"))
        phase = row.get("phase", summary.get("phase"))
        reject(summary.get("validator", validator) != validator or summary.get("phase", phase) != phase,
               "raw record disagrees with collector identity")
        reject(scope == "wal_file_fsync_or_fdatasync_syscall_only" and row["return_code"] != 0,
               "failed WAL call classified as a sample")
        raw[validator, phase, metric, float(row[raw_field])] += 1
        if windows is not None:
            stamp = sample_time(row, scope)
            reject(phase not in windows, f"undeclared phase: {phase}")
            start, end = windows[phase]
            reject(not start <= stamp < end, f"{validator}.{phase}: sample outside run window")
            if sync_samples is not None:
                record_sync(sync_samples, scope, validator, phase, row, stamp, float(row[raw_field]))
            first, last = bounds.get(phase, (stamp, stamp))
            bounds[phase] = min(first, stamp), max(last, stamp)
    reject(raw != counters(samples), "raw records and CSV samples differ")

    count = raw.total()
    if scope == "temporary_file_fsync_only":
        reject(summary["samples_completed"] != count or count > summary["samples_requested"],
               "fsync sample count disagrees")
        complete = count == summary["samples_requested"] and summary["error"] is None
    elif scope == "wal_file_fsync_or_fdatasync_syscall_only":
        reject(summary["samples"] != count or summary["errors"] != errors, "WAL sample counts disagree")
        complete = count > 0 and errors == 0
    else:
        seen = Counter()
        for (label, _, _, _), times in raw.items():
            seen[label] += times
        for label in summary["samples_per_validator"]:
            seen.setdefault(label, 0)
        reject(dict(seen) != summary["samples_per_validator"] or summary["errors"] != errors,
               "PSI sample counts disagree")
        complete = count > 0 and errors == 0
    reject((summary["status"] == "COLLECTED") != complete, "collector summary conflicts with observations")
    entry = {"directory": str(folder), "scope": scope, "capture_status": summary["status"],
             "samples": count, "input_sha256": sha256}
    if target_check is not None:
        entry["matched_fsync_target"] = target_check
    if windows is not None:
        entry["sample_windows"] = {
            phase: {"first_utc": first.isoformat(), "last_utc": last.isoformat()}
            for phase, (first, last) in bounds.items()
        }
    return samples, entry


def utc(value):
    stamp = datetime.fromisoformat(value)
    reject(stamp.utcoffset() != timedelta(0), "UTC timestamp with an explicit zero offset required")
    return stamp


def sample_time(row, scope):
    if scope == "wal_file_fsync_or_fdatasync_syscall_only":
        return datetime.fromtimestamp(float(row["call_started_epoch_seconds"]), timezone.utc)
    return utc(row["utc"])


def load_run_manifest(path):
    document = json.loads(path.read_bytes())
    reject(document.get("schema") != "r2-run-v1", "unrecognized run manifest schema")
    reject(not isinstance(document.get("run_id"), str) or not document["run_id"].strip(), "run ID required")
    reject(re.fullmatch(r"[0-9a-f]{64}", document["candidate_sha256"]) is None, "candidate SHA-256 required")
    phases = document["phases"]
    reject(not isinstance(phases, dict) or set(phases) != {"before", "during", "after"},
           "run manifest requires before, during and after")
    windows = {phase: (utc(phases[phase]["start_utc"]), utc(phases[phase]["end_utc"]))
               for phase in ("before", "during", "after")}
    previous = None
    for start, end in windows.values():
        reject(start >= end or previous is not None and previous > start, "invalid phase order or overlap")
        previous = end

    blocks = document["block_observations"]
    limit = blocks.get("max_sample_gap_seconds")
    if "max_sample_gap_seconds" in blocks:
        reject(type(limit) not in (int, float) or not math.isfinite(limit) or limit <= 0,
               "maximum block observation sample gap must be a positive finite number")
    name = blocks["file"]
    reject(Path(name).name != name or name in ("", ".", ".."), "block observations require a local file name")
    data = (path.parent / name).read_bytes()
    reject(hashlib.sha256(data).hexdigest() != blocks["sha256"], "block observations SHA-256 mismatch")
    first = last = None
    count = 0
    largest_gap = 0.0
    run_start = windows["before"][0]
    run_end = windows["after"][1]
    for line in data.splitlines():
        row = json.loads(line)
        stamp, height = utc(row["utc"]), row["height"]
        reject(type(height) is not int or height < 0, "invalid observed height")
        current = (stamp, height)
        reject(last is not None and (stamp <= last[0] or height < last[1]), "block observations are out of order")
        if last is not None and last[0] < run_end and stamp > run_start:
            largest_gap = max(largest_gap, (stamp - last[0]).total_seconds())
        if first is None:
            first = current
        last = current
        count += 1
    reject(first is None or first[0] > run_start or last[0] < run_end,
           "block observations do not cover the declared run")
    coverage = {
        "count": count,
        "first_height": first[1],
        "last_height": last[1],
        "largest_sample_gap_seconds": largest_gap,
        "max_sample_gap_seconds": limit,
    }
    if limit is None:
        coverage["continuity"] = "limit_not_declared"
    else:
        reject(largest_gap > limit, f"block observation sample gap {largest_gap:g}s exceeds {limit:g}s")
        coverage["continuity"] = "within_declared_limit"
    return document, windows, coverage


def join(folders, manifest=None, criteria_path=None):
    reject(criteria_path is not None and manifest is None, "candidate criteria require a run manifest")
    criteria = load_criteria(criteria_path) if criteria_path is not None else None
    devices = criteria[0] if criteria is not None else None
    sync_samples = defaultdict(dict) if criteria is not None else None
    binding = load_run_manifest(manifest) if manifest is not None else None
    if binding is not None:
        document, windows, blocks = binding
        registered = document["collectors"]
        reject(not isinstance(registered, dict) or len({folder.name for folder in folders}) != len(folders)
               or {folder.name for folder in folders} != set(registered),
               "collector folders must match the run manifest exactly")
    combined = defaultdict(list)
    evidence = []
    seen = set()
    for folder in folders:
        try:
            samples, entry = inspect(folder, windows if binding is not None else None, sync_samples, devices)
            if binding is not None:
                reject(entry["input_sha256"] != registered[folder.name], "collector SHA-256 mismatch")
            fingerprint = tuple(entry["input_sha256"].values())
            reject(fingerprint in seen, "duplicate collector evidence")
        except (OSError, ValueError, KeyError, TypeError, csv.Error) as error:
            raise ValueError(f"{folder}: {error}") from error
        seen.add(fingerprint)
        for key, values in samples.items():
            combined[key].extend(values)
        evidence.append(entry)
    report = build_report(combined)
    report["evidence"] = evidence
    if any(entry["capture_status"] != "COLLECTED" for entry in evidence):
        report["status"] = "review_needed"
    report["scope"] = "record_consistency_and_sample_coverage"
    if binding is not None:
        report["run"] = {"run_id": document["run_id"], "declared_candidate_sha256": document["candidate_sha256"],
                         "block_observations": blocks}
        for validator, phases in report["validators"].items():
            if "during" not in phases:
                report["missing"].append(f"{validator}.during")
        if report["missing"]:
            report["status"] = "review_needed"
    if criteria is not None:
        if blocks["continuity"] == "limit_not_declared":
            report["missing"].append("block_observations.max_sample_gap_seconds")
        report["missing"].extend(
            f"{validator}.fsync_target" for validator, device in devices.items() if "fsync_target" not in device
        )
        report["candidate_latency"] = review_latency(sync_samples, criteria)
        if report["missing"] or report["candidate_latency"]["status"] != "within_candidate_limits":
            report["status"] = "review_needed"
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path, nargs="+")
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--run-manifest", type=Path)
    parser.add_argument("--candidate-criteria", type=Path)
    args = parser.parse_args()
    try:
        report = join(args.directory, args.run_manifest, args.candidate_criteria)
        with args.output.open("x", encoding="utf-8") as stream:
            json.dump(report, stream, indent=2, allow_nan=False)
            stream.write("\n")
    except (OSError, ValueError, KeyError, TypeError, AttributeError, OverflowError) as error:
        parser.exit(2, f"R2 evidence error: {error}\n")
    print(report["status"])
    return int(report["status"] == "review_needed")


if __name__ == "__main__":
    sys.exit(main())
