#!/usr/bin/env python3
"""Exercise the CLI using a small synthetic binary fixture and disposable text fixtures."""

import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

SCRIPT = Path(__file__).with_name("check-launch-artifacts.py")
BINARY = b"synthetic TEST executable fixture\n"
CONFIG = b'network = "test-fixture"\n'
GENESIS = b'{"chain_id":"synthetic-test-only"}\n'


def check(label, paths, expected, code, status, role=None):
    command = [sys.executable, str(SCRIPT)]
    for name, path in paths.items():
        command.extend((f"--{name}", str(path), f"--{name}-sha256", expected[name]))
    process = subprocess.run(command, capture_output=True, text=True, check=False)
    report = json.loads(process.stdout)
    assert process.returncode == code and report["status"] == status, process
    if role:
        assert report["files"][role]["status"] == status, report
    print(f"PASS {label}: exit={code}, status={status}")
    return report


def main():
    with tempfile.TemporaryDirectory(prefix="lqc-launch-check-") as name:
        root = Path(name)
        paths = {"binary": root / "binary", "config": root / "config.toml",
                 "genesis": root / "genesis.json"}
        paths["binary"].write_bytes(BINARY)
        paths["config"].write_bytes(CONFIG)
        paths["genesis"].write_bytes(GENESIS)
        expected = {
            "binary": hashlib.sha256(BINARY).hexdigest(),
            "config": hashlib.sha256(CONFIG).hexdigest(),
            "genesis": hashlib.sha256(GENESIS).hexdigest(),
        }
        positive = check("three matching fixture files",
                         paths, expected, 0, "HASHES_MATCH")
        print(json.dumps(positive, indent=2))
        changed = root / "changed"
        changed.write_bytes(b"one wrong artifact\n")
        for role in paths:
            check(f"changed {role}", paths | {role: changed}, expected,
                  1, "MISMATCH", role)
        check("missing genesis", paths | {"genesis": root / "absent"},
              expected, 2, "UNREADABLE", "genesis")
        check("invalid expected SHA-256", paths, expected | {"config": "unknown"},
              2, "INVALID_EXPECTED_DIGEST")


if __name__ == "__main__":
    main()
