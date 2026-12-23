#!/usr/bin/env python3
"""Emit one local alert decision from the current RPC evaluator run."""

import argparse
import json
from pathlib import Path
import subprocess
import sys


def emit(status, code, **details):
    print(json.dumps({"status": status, **details}))
    return code


def main():
    parser = argparse.ArgumentParser(
        description=__doc__,
        usage="%(prog)s -- <evaluate-observation.py arguments>",
    )
    parser.add_argument("evaluator_args", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    if not args.evaluator_args or args.evaluator_args[0] != "--":
        parser.error("pass evaluator arguments after --")
    evaluator = Path(__file__).with_name("evaluate-observation.py")
    try:
        result = subprocess.run(
            [sys.executable, str(evaluator), *args.evaluator_args[1:]],
            capture_output=True, text=True, check=False,
        )
    except OSError:
        return emit("EVALUATOR_ERROR", 2)

    if result.returncode == 2:
        return emit("INVALID_OBSERVATION", 2)
    if result.returncode not in (0, 1):
        return emit("EVALUATOR_ERROR", 2)

    try:
        report = json.loads(result.stdout)
        if (report["rpc_request_urls_verified"] is not True
                or report["latest_capture_age_checked"] is not True):
            return emit("UNVERIFIED_OBSERVATION", 2)
        latest = report["observations"][-1]
        incident = report["active_incident"]
        if result.returncode == 1 and isinstance(incident, str) and incident:
            return emit("INCIDENT_ACTIVE", 1, incident=incident, observation=latest["status"])
        if result.returncode == 0 and incident is None:
            if latest["status"] == "OBSERVING":
                return emit("OBSERVING", 0)
            if latest["status"] == "HEALTHY":
                return emit("HEALTHY", 0, recovered=latest.get("event") == "RECOVERED")
    except (KeyError, IndexError, TypeError, ValueError):
        pass
    return emit("EVALUATOR_ERROR", 2)


if __name__ == "__main__":
    raise SystemExit(main())
