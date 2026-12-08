#!/usr/bin/env python3
"""Check stale, fresh, future-dated and archived RPC observations."""

from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import subprocess
import sys
import tempfile

evaluator = Path(sys.argv[1])
clock = datetime.now(timezone.utc)
checks = dict.fromkeys(("comet_status", "comet_net_info", "evm_chain_id", "evm_block_number"),
                       {"status": "ok"})


def run(directory, relative_seconds, options):
    paths = []
    for n, seconds in enumerate(relative_seconds, start=10):
        sample = {
            "captured_at_utc": (clock + timedelta(seconds=seconds)).isoformat(),
            "checks": checks,
            "comet_status": {"result": {"node_info": {"id": "test-node", "network": "lqc-test"},
                                        "sync_info": {"latest_block_height": str(n),
                                                      "catching_up": False}}},
            "evm_chain_id": {"result": "0x2"},
            "evm_block_number": {"result": hex(n)},
        }
        path = directory / f"{n}.json"
        path.write_text(json.dumps(sample))
        paths.append(str(path))
    return subprocess.run([sys.executable, str(evaluator), "--chain-id", "lqc-test",
                           "--evm-chain-id", "2", "--stall-seconds", "6",
                           *options, *paths], capture_output=True, text=True)


freshness = ["--max-sample-age-seconds", "60"]
cases = [
    ("stale healthy observations rejected", [-610, -600], freshness, 2, "latest observation is stale"),
    ("future dated latest observation rejected", [-5, 600], freshness, 2, "latest observation is in the future"),
    ("fresh latest observation accepted with older history", [-600, -5], freshness, 0, True),
    ("archived observations replayable", [-610, -600], [], 0, False),
    ("non-positive limit rejected", [-5], ["--max-sample-age-seconds", "0"], 2, "must be positive"),
]

failures = 0
with tempfile.TemporaryDirectory() as tmp:
    for label, seconds, options, code, expected in cases:
        response = run(Path(tmp), seconds, options)
        if isinstance(expected, bool):
            report = json.loads(response.stdout) if response.stdout else {}
            outcome = (report.get("latest_capture_age_checked") is expected
                       and report["observations"][-1]["status"] == "HEALTHY")
        else:
            outcome = expected in response.stderr and not response.stdout
        accepted = response.returncode == code and outcome
        failures += not accepted
        print(f"{'PASS' if accepted else 'FAIL'} {label}: exit={response.returncode}, expected={code}")
sys.exit(bool(failures))
