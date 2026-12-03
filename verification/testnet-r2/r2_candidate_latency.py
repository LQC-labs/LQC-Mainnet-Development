"""Evaluate predeclared syscall groups against the LQC R2 candidate limits."""
import json
from pathlib import PurePosixPath

from lqc_r2_measurement_review import PHASES, VALIDATORS, summarize


FSYNC = "temporary_file_fsync_only"
WAL = "wal_file_fsync_or_fdatasync_syscall_only"
CHECKS = {(FSYNC, "fsync"), (WAL, "fsync"), (WAL, "fdatasync")}
MIN_SAMPLES = 1000
P95_LIMIT_MS = 20
P99_LIMIT_MS = 50


def fsync_target_identity(record):
    host, target, device = record["host"], record["target"], record["device"]
    if not isinstance(host, str) or not host or any(char.isspace() for char in host):
        raise ValueError("fsync target requires a hostname without whitespace")
    if (not isinstance(target, str) or not target.startswith("/") or target.startswith("//")
            or ".." in PurePosixPath(target).parts or str(PurePosixPath(target)) != target):
        raise ValueError("fsync target requires a normalized absolute Linux path")
    numbers = (device["major"], device["minor"])
    if any(type(number) is not int or number < 0 for number in numbers):
        raise ValueError("fsync target requires nonnegative device major and minor integers")
    return host, target, *numbers


def load_criteria(path):
    data = json.loads(path.read_bytes())
    if data.get("schema") != "r2-latency-v1":
        raise ValueError("unrecognized latency criteria schema")
    devices = data["devices"]
    if not isinstance(devices, dict) or set(devices) != set(VALIDATORS):
        raise ValueError("device declarations must cover V1 through V4")
    ids = []
    targets = set()
    for device in devices.values():
        for key in ("physical_id", "evidence"):
            if not isinstance(device.get(key), str) or not device[key].strip():
                raise ValueError(f"nonempty device {key} required")
        ids.append(device["physical_id"].strip().casefold())
        if "fsync_target" in device:
            host, _, major, minor = fsync_target_identity(device["fsync_target"])
            identity = (host, major, minor)
            if identity in targets:
                raise ValueError("fsync targets contain a shared host and device pair")
            targets.add(identity)
    if len(set(ids)) != len(VALIDATORS):
        raise ValueError("device declarations contain a shared physical ID")

    rows = data["required_checks"]
    if not isinstance(rows, list):
        raise ValueError("required_checks must be a list")
    checks = [(row["scope"], row["syscall"]) for row in rows]
    if (FSYNC, "fsync") not in checks or not set(checks) <= CHECKS or len(set(checks)) != len(checks):
        raise ValueError("invalid or duplicate required syscall check")
    if not any(scope == WAL for scope, _ in checks):
        raise ValueError("at least one WAL syscall check is required")
    return devices, checks


def record_sync(all_samples, scope, validator, phase, row, stamp, value):
    if scope == FSYNC:
        syscall = "fsync"
        sample_identity = (stamp, row["sample"])
    elif scope == WAL:
        syscall = row["syscall"]
        sample_identity = (stamp, row["trace"], row["line"], row["path"])
    else:
        return
    if (scope, syscall) not in CHECKS:
        raise ValueError("unexpected sync syscall")
    group = all_samples[validator, phase, scope, syscall]
    if sample_identity in group:
        raise ValueError(f"duplicate sync sample for {validator}.{phase}.{syscall}")
    group[sample_identity] = value


def review_latency(all_samples, criteria):
    devices, checks = criteria
    groups = []
    for validator in VALIDATORS:
        for phase in PHASES:
            for scope, syscall in checks:
                values = all_samples.get((validator, phase, scope, syscall), {}).values()
                stats = summarize("fsync_ms", values)
                if stats["count"] < MIN_SAMPLES:
                    status = "insufficient_samples"
                elif stats["p95"] > P95_LIMIT_MS or stats["p99"] > P99_LIMIT_MS:
                    status = "outside_candidate_limits"
                else:
                    status = "within_candidate_limits"
                groups.append({
                    "validator": validator, "phase": phase, "scope": scope, "syscall": syscall,
                    "declared_physical_id": devices[validator]["physical_id"], "status": status, **stats,
                })
    unexpected = [
        {"validator": validator, "phase": phase, "scope": scope, "syscall": syscall}
        for validator, phase, scope, syscall in sorted(all_samples)
        if (scope, syscall) not in checks
    ]
    statuses = {group["status"] for group in groups}
    if "outside_candidate_limits" in statuses:
        status = "outside_candidate_limits"
    elif "insufficient_samples" in statuses:
        status = "insufficient_samples"
    elif unexpected:
        status = "unplanned_syscalls"
    else:
        status = "within_candidate_limits"
    return {"status": status, "limits": {"min_samples": MIN_SAMPLES, "p95_ms": P95_LIMIT_MS, "p99_ms": P99_LIMIT_MS},
            "groups": groups, "unplanned_groups": unexpected}
