#!/usr/bin/env python3
"""Measure fsync calls on a new temporary file in an explicitly chosen directory."""
import argparse
import csv
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import socket
import sys
import tempfile
import time


def write_all(fd, data):
    remaining = memoryview(data)
    while remaining:
        count = os.write(fd, remaining)
        if count == 0:
            raise OSError("write made no progress")
        remaining = remaining[count:]


def run(args):
    target = args.target.resolve(strict=True)
    if not target.is_dir():
        raise ValueError("target must be an existing directory")
    args.output.mkdir(mode=0o700)
    device = target.stat().st_dev
    completed = 0
    error_text = None
    started = datetime.now(timezone.utc)
    with (args.output / "samples.csv").open("w", newline="", encoding="utf-8") as table, \
         (args.output / "raw.jsonl").open("w", encoding="utf-8") as raw:
        writer = csv.writer(table)
        writer.writerow(("validator", "phase", "metric", "value"))
        try:
            with tempfile.TemporaryFile(mode="w+b", dir=target, prefix=".lqc-r2-fsync-") as benchmark:
                fd = benchmark.fileno()
                if os.fstat(fd).st_dev != device:
                    raise OSError("temporary file is on a different device than requested")
                for sample in range(1, args.count + 1):
                    payload = os.urandom(args.bytes)
                    write_started = time.perf_counter_ns()
                    write_all(fd, payload)
                    sync_started = time.perf_counter_ns()
                    os.fsync(fd)
                    sync_finished = time.perf_counter_ns()
                    fsync_ms = (sync_finished - sync_started) / 1_000_000
                    record = {"sample": sample, "utc": datetime.now(timezone.utc).isoformat(),
                              "file_offset_end": sample * args.bytes,
                              "write_ms": (sync_started - write_started) / 1_000_000, "fsync_ms": fsync_ms}
                    raw.write(json.dumps(record, allow_nan=False) + "\n")
                    writer.writerow((args.validator, args.phase, "fsync_ms", fsync_ms))
                    completed += 1
        except OSError as exc:
            error_text = str(exc)
    summary = {
        "status": "COLLECTED" if error_text is None else "INCOMPLETE",
        "scope": "temporary_file_fsync_only",
        "validator": args.validator,
        "phase": args.phase,
        "host": socket.gethostname(),
        "started_utc": started.isoformat(),
        "target": str(target),
        "device": {"major": os.major(device), "minor": os.minor(device)},
        "samples_requested": args.count,
        "samples_completed": completed,
        "bytes_per_append": args.bytes,
        "error": error_text,
    }
    (args.output / "summary.json").write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")
    print(summary["status"])
    return int(error_text is not None)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--validator", choices=("V1", "V2", "V3", "V4"), required=True)
    parser.add_argument("--phase", choices=("before", "during", "after"), required=True)
    parser.add_argument("--count", type=int, default=30)
    parser.add_argument("--bytes", type=int, default=4096)
    args = parser.parse_args()
    if args.count < 1 or args.bytes < 1:
        parser.error("count and bytes must be positive")
    try:
        return run(args)
    except (ValueError, OSError) as exc:
        print(str(exc), file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
