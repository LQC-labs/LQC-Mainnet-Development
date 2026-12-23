#!/usr/bin/env python3
"""Summarize recorded LQC R2 measurements from local CSV data.

CSV columns: validator,phase,metric,value
Validators: V1, V2, V3, V4
Phases: before, during (optional), after
Metrics: fsync_ms, wal_wait_ms, io_psi_some_avg10_pct

Each row contains one observation. Metrics may be sampled independently.
Latency percentiles use the nearest-rank method. This program does not collect
measurements or decide whether R2 passes.
"""

import argparse
import csv
import json
import math
import sys
from collections import defaultdict
from contextlib import nullcontext
from pathlib import Path


COLUMNS = ("validator", "phase", "metric", "value")
VALIDATORS = ("V1", "V2", "V3", "V4")
PHASES = ("before", "during", "after")
METRICS = ("fsync_ms", "wal_wait_ms", "io_psi_some_avg10_pct")
PSI_METRIC = "io_psi_some_avg10_pct"


def collect(stream):
    reader = csv.DictReader(stream, strict=True)
    if reader.fieldnames != list(COLUMNS):
        raise ValueError(f"Expected header: {','.join(COLUMNS)}")

    samples = defaultdict(list)
    for row in reader:
        line = reader.line_num
        if None in row or any(row[field] is None for field in COLUMNS):
            raise ValueError(f"Line {line}: expected exactly four fields.")

        validator, phase, metric = (row[field].strip() for field in COLUMNS[:3])
        if validator not in VALIDATORS or phase not in PHASES or metric not in METRICS:
            raise ValueError(f"Line {line}: unknown validator, phase or metric.")
        try:
            value = float(row["value"])
        except ValueError as error:
            raise ValueError(f"Line {line}: value must be numeric.") from error

        if not math.isfinite(value) or value < 0:
            raise ValueError(f"Line {line}: value must be finite and non-negative.")
        if metric == PSI_METRIC and value > 100:
            raise ValueError(f"Line {line}: PSI percentage must be between 0 and 100.")
        samples[validator, phase, metric].append(value)
    return samples


def summarize(metric, values):
    if not values:
        return {"count": 0}
    if metric == PSI_METRIC:
        return {"count": len(values), "max": max(values)}

    ordered = sorted(values)
    count = len(ordered)
    return {
        "count": count,
        "p95": ordered[(95 * count + 99) // 100 - 1],
        "p99": ordered[(99 * count + 99) // 100 - 1],
    }


def build_report(samples):
    missing = []
    validators = {}
    for validator in VALIDATORS:
        phases = {}
        for phase in PHASES:
            metrics = {
                metric: summarize(metric, samples.get((validator, phase, metric)))
                for metric in METRICS
            }
            if phase == "during" and not any(item["count"] for item in metrics.values()):
                continue
            phases[phase] = metrics
            missing.extend(
                f"{validator}.{phase}.{metric}"
                for metric, result in metrics.items()
                if not result["count"]
            )
        validators[validator] = phases

    return {
        "status": "review_needed" if missing else "ready_for_manual_review",
        "missing": missing,
        "validators": validators,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("input", nargs="?", help="Recorded CSV path, or - for stdin.")
    source.add_argument("--template", action="store_true", help="Print the expected CSV header.")
    args = parser.parse_args()
    if args.template:
        print(",".join(COLUMNS))
        return 0

    try:
        with (nullcontext(sys.stdin) if args.input == "-" else
              Path(args.input).open(encoding="utf-8-sig", newline="")) as stream:
            report = build_report(collect(stream))
    except (OSError, ValueError, csv.Error) as error:
        print(f"Invalid input: {error}", file=sys.stderr)
        return 2

    print(json.dumps(report, indent=2, allow_nan=False))
    return int(report["status"] == "review_needed")


if __name__ == "__main__":
    raise SystemExit(main())
