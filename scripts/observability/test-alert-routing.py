#!/usr/bin/env python3
"""Verify alert outcomes using the real evaluator and synthetic RPC records."""

from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import subprocess
import sys
import tempfile

ROUTER = Path(sys.argv[1]).resolve()
NOW = datetime.now(timezone.utc)
URLS = {
    "comet_status": "http://127.0.0.1:26657/status",
    "comet_net_info": "http://127.0.0.1:26657/net_info",
    "evm_chain_id": "http://127.0.0.1:8545/",
    "evm_block_number": "http://127.0.0.1:8545/",
}


def sample(age, height, evm_down=False):
    checks = {name: {"request_url": url, "status": "ok"} for name, url in URLS.items()}
    if evm_down:
        for name in ("evm_chain_id", "evm_block_number"):
            checks[name]["status"] = "unreachable"
    return {
        "captured_at_utc": (NOW - timedelta(seconds=age)).isoformat(),
        "checks": checks,
        "comet_status": {"result": {"node_info": {"id": "node-a", "network": "local"},
                                    "sync_info": {"latest_block_height": str(height),
                                                  "catching_up": False}}},
        "evm_chain_id": {"result": "0x2"},
        "evm_block_number": {"result": hex(height)},
    }


def check(folder, label, rows, options, expected_code, expected_output):
    paths = []
    for index, row in enumerate(rows):
        path = folder / f"{index}.json"
        path.write_text(json.dumps(row))
        paths.append(str(path))
    process = subprocess.run(
        [sys.executable, str(ROUTER), "--", "--chain-id", "local",
         "--evm-chain-id", "2", "--stall-seconds", "6", *options, *paths],
        capture_output=True, text=True, check=False,
    )
    assert process.returncode == expected_code, process
    assert json.loads(process.stdout) == expected_output, process
    print(f"PASS {label}: {expected_output}, exit={expected_code}")


strict = ["--expected-comet-port", "26657", "--expected-evm-port", "8545",
          "--max-sample-age-seconds", "60"]
with tempfile.TemporaryDirectory() as directory:
    folder = Path(directory)
    timeline = [sample(8, 10), sample(6, 10, True), sample(4, 11), sample(2, 12)]
    check(folder, "baseline", timeline[:1], strict, 0, {"status": "OBSERVING"})
    check(folder, "RPC failure", timeline[:2], strict, 1,
          {"status": "INCIDENT_ACTIVE", "incident": "RPC_ERROR", "observation": "RPC_ERROR"})
    check(folder, "first recovery advance", timeline[:3], strict, 1,
          {"status": "INCIDENT_ACTIVE", "incident": "RPC_ERROR", "observation": "RECOVERING"})
    check(folder, "confirmed recovery", timeline, strict, 0, {"status": "HEALTHY", "recovered": True})
    check(folder, "stale data after confirmed recovery", [sample(180, 12)], strict, 2,
          {"status": "INVALID_OBSERVATION"})
    check(folder, "archive replay without required checks", timeline, [], 2,
          {"status": "UNVERIFIED_OBSERVATION"})
