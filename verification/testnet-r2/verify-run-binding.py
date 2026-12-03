import copy
import csv
from datetime import datetime, timedelta, timezone
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
from tempfile import TemporaryDirectory

base = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("join_r2", base / "join-r2-evidence.py")
joiner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(joiner)
start = datetime(2026, 12, 3, tzinfo=timezone.utc)

def stamp(second):
    return (start + timedelta(seconds=second)).isoformat()

def digests(folder):
    return {name: hashlib.sha256((folder / name).read_bytes()).hexdigest()
            for name in ("summary.json", "raw.jsonl", "samples.csv")}

def collect_fake(root, label, phase, scope, second):
    metric, raw_field = joiner.SCOPES[scope]
    scope_short = ("fsync" if metric == "fsync_ms" else "wal" if metric == "wal_wait_ms" else "psi")
    folder = root / f"{label}-{phase}-{scope_short}"
    folder.mkdir()
    summary = dict(scope=scope, status="COLLECTED", validator=label, phase=phase)
    record = dict(validator=label, phase=phase, utc=stamp(second))
    record[raw_field] = 1.25
    if scope_short == "fsync":
        summary.update(samples_completed=1, samples_requested=1, error=None)
        summary.update(host=f"test-{label}", target="/test-data", device={"major": 259, "minor": 1})
        record.update(sample=1)
    elif scope_short == "wal":
        summary.update(samples=1, errors=0)
        record.update(return_code=0, call_started_epoch_seconds=start.timestamp() + second,
                      syscall="fsync", trace="synthetic.trace", line=1, path="synthetic.wal")
    else:
        summary.update(samples_per_validator={label: 1}, errors=0)
    (folder / "summary.json").write_text(json.dumps(summary))
    (folder / "raw.jsonl").write_text(json.dumps(record) + "\n")
    with (folder / "samples.csv").open("w", newline="") as stream:
        writer = csv.writer(stream)
        writer.writerow(("validator", "phase", "metric", "value"))
        writer.writerow((label, phase, metric, 1.25))
    return folder

def rejects(action, reason):
    try:
        action()
    except ValueError as exc:
        assert reason in str(exc), str(exc)
    else:
        raise AssertionError(reason)

with TemporaryDirectory(prefix="lqc-r2-verify-") as temp:
    root = Path(temp)
    folders = []
    phase_starts = {"before": 0, "during": 10, "after": 20}
    phases = {phase: {"start_utc": stamp(second), "end_utc": stamp(second + 10)}
              for phase, second in phase_starts.items()}
    for phase, second in phase_starts.items():
        for label in ("V1", "V2", "V3", "V4"):
            for scope in joiner.SCOPES:
                folders.append(collect_fake(root, label, phase, scope, second + 3))
    blocks = root / "blocks.jsonl"
    blocks.write_text("".join(json.dumps(dict(utc=stamp(i), height=i)) + "\n" for i in range(31)))
    manifest = root / "manifest.json"
    data = {
        "schema": "r2-run-v1", "run_id": "synthetic-r2",
        "candidate_sha256": "a" * 64, "phases": phases,
        "collectors": {folder.name: digests(folder) for folder in folders},
        "block_observations": {"file": blocks.name, "sha256": hashlib.sha256(blocks.read_bytes()).hexdigest()},
    }

    def save(content):
        manifest.write_text(json.dumps(content))

    save(data)
    result = joiner.join(folders, manifest)
    assert result["status"] == "ready_for_manual_review"
    assert result["run"]["block_observations"] == dict(
        count=31, first_height=0, last_height=30, largest_sample_gap_seconds=1.0,
        max_sample_gap_seconds=None, continuity="limit_not_declared")
    print("01 PASS matched capture windows, collector hashes and block timeline")
    criteria = root / "latency.json"
    criteria.write_text(json.dumps({
        "schema": "r2-latency-v1",
        "devices": {f"V{i}": {"physical_id": f"synthetic-{i}", "evidence": "synthetic"}
                    for i in range(1, 5)},
        "required_checks": [
            {"scope": "temporary_file_fsync_only", "syscall": "fsync"},
            {"scope": "wal_file_fsync_or_fdatasync_syscall_only", "syscall": "fsync"},
        ],
    }))
    result = joiner.join(folders, manifest, criteria)
    assert result["status"] == "review_needed"
    assert "block_observations.max_sample_gap_seconds" in result["missing"]
    assert all(f"V{i}.fsync_target" in result["missing"] for i in range(1, 5))
    assert len(result["candidate_latency"]["groups"]) == 24
    assert all(x["status"] == "insufficient_samples" for x in result["candidate_latency"]["groups"])
    print("10 PASS end-to-end run binding evaluates 24 independent undersampled groups")
    original = (folders[0] / "summary.json").read_text()
    (folders[0] / "summary.json").write_text(original + "\n")
    rejects(lambda: joiner.join(folders, manifest), "collector SHA-256 mismatch")
    (folders[0] / "summary.json").write_text(original)
    print("02 PASS a replaced collector file is rejected even with unchanged sample values")
    rejects(lambda: joiner.join(folders[1:], manifest), "collector folders must match")
    print("03 PASS a registered collector cannot be omitted")
    altered = copy.deepcopy(data)
    altered["phases"]["before"]["end_utc"] = stamp(3)
    save(altered)
    rejects(lambda: joiner.join(folders, manifest), "sample outside run window")
    print("04 PASS sample at the exclusive end of its window is rejected")
    altered = copy.deepcopy(data)
    altered["phases"]["during"]["start_utc"] = stamp(9)
    save(altered)
    rejects(lambda: joiner.join(folders, manifest), "phase order or overlap")
    print("05 PASS overlapping windows are rejected")
    save(data)
    good_blocks = blocks.read_text()
    blocks.write_text(good_blocks + "\n")
    rejects(lambda: joiner.join(folders, manifest), "block observations SHA-256 mismatch")
    print("06 PASS changed block log is rejected")
    blocks.write_text("\n".join(good_blocks.splitlines()[:-1]) + "\n")
    altered = copy.deepcopy(data)
    altered["block_observations"]["sha256"] = hashlib.sha256(blocks.read_bytes()).hexdigest()
    save(altered)
    rejects(lambda: joiner.join(folders, manifest), "do not cover")
    print("07 PASS rehashed but truncated block log is rejected")
    blocks.write_text(good_blocks)
    altered = copy.deepcopy(data)
    retained = [folder for folder in folders if "-during-" not in folder.name]
    altered["collectors"] = {folder.name: digests(folder) for folder in retained}
    save(altered)
    missing = joiner.join(retained, manifest)
    assert missing["status"] == "review_needed" and "V1.during" in missing["missing"]
    print("08 PASS missing during-phase measurements require review")
    assert joiner.join(retained)["status"] == "ready_for_manual_review"
    print("09 PASS compatibility with prior coverage-only use")

    def set_blocks(rows, limit):
        blocks.write_text("".join(json.dumps(row) + "\n" for row in rows))
        declared = copy.deepcopy(data)
        declared["block_observations"].update(
            sha256=hashlib.sha256(blocks.read_bytes()).hexdigest(), max_sample_gap_seconds=limit)
        save(declared)

    observations = [json.loads(line) for line in good_blocks.splitlines()]
    set_blocks([observations[0], observations[-1]], 1)
    rejects(lambda: joiner.join(folders, manifest), "block observation sample gap 30s exceeds 1s")
    set_blocks(observations[:12] + observations[14:], 1)
    rejects(lambda: joiner.join(folders, manifest), "block observation sample gap 3s exceeds 1s")
    print("11 PASS missing interior observations are rejected with matching hashes and endpoints")

    for value in (True, None, "1", 0, float("inf")):
        set_blocks(observations, value)
        rejects(lambda: joiner.join(folders, manifest), "positive finite number")
    print("12 PASS invalid sample-gap limits are rejected")

    stationary = [dict(row, height=0) for row in observations]
    set_blocks(stationary, 1)
    result = joiner.join(folders, manifest, criteria)
    coverage = result["run"]["block_observations"]
    assert coverage["first_height"] == coverage["last_height"] == 0
    assert coverage["continuity"] == "within_declared_limit"
    assert "block_observations.max_sample_gap_seconds" not in result["missing"]
    print("13 PASS observations exactly at the limit remain continuous even at unchanged height")

    outside = [dict(utc=stamp(-10), height=0)] + observations + [dict(utc=stamp(40), height=30)]
    set_blocks(outside, 1)
    assert joiner.join(folders, manifest)["run"]["block_observations"]["largest_sample_gap_seconds"] == 1
    print("14 PASS observation gaps wholly outside the run do not affect continuity")

    with_targets = json.loads(criteria.read_text())
    for label, device in with_targets["devices"].items():
        device["fsync_target"] = dict(host=f"test-{label}", target="/test-data",
                                     device={"major": 259, "minor": 1})
    criteria.write_text(json.dumps(with_targets))
    result = joiner.join(folders, manifest, criteria)
    assert len([item for item in result["evidence"] if "matched_fsync_target" in item]) == 12
    assert not any(item.endswith(".fsync_target") for item in result["missing"])
    print("15 PASS twelve fsync collectors matched predeclared host, directory and device")

    for replacement in ({"host": "test-other"}, {"target": "/elsewhere"}, {"device": {"major": 259, "minor": 2}}):
        changed = copy.deepcopy(with_targets)
        changed["devices"]["V1"]["fsync_target"].update(replacement)
        criteria.write_text(json.dumps(changed))
        rejects(lambda: joiner.join(folders, manifest, criteria), "does not match criteria")
    print("16 PASS wrong host, directory and device each stop candidate review")

    changed = copy.deepcopy(with_targets)
    changed["devices"]["V2"]["fsync_target"] = dict(changed["devices"]["V1"]["fsync_target"], target="/other")
    criteria.write_text(json.dumps(changed))
    rejects(lambda: joiner.join(folders, manifest, criteria), "shared host and device pair")
    print("17 PASS different directories cannot hide a shared host and device pair")

    changed = copy.deepcopy(with_targets)
    changed["devices"]["V1"]["fsync_target"]["device"]["major"] = True
    criteria.write_text(json.dumps(changed))
    rejects(lambda: joiner.join(folders, manifest, criteria), "nonnegative device major and minor")
    print("18 PASS boolean device identifiers are rejected")
