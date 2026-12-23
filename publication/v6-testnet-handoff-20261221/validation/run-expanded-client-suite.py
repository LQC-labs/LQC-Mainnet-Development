#!/usr/bin/env python3
"""Run every client test with the existing per-process network deny fence."""
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

stage = Path(__file__).resolve().parent.parent
source = stage / "source"
input_root = Path("/home/user/lqc-work/pqc06-request-service-test-20261219/validation-inputs")
fence = Path("/home/user/lqc-work/pqc06-request-service-test-20261219/network-fence-reference.py")
node = "/opt/node-v22.16.0/bin/node"


def manifest(directory):
    return {
        path.relative_to(directory).as_posix(): hashlib.file_digest(path.open("rb"), "sha256").hexdigest()
        for path in directory.rglob("*")
        if path.is_file()
    }


before = manifest(source)
with tempfile.TemporaryDirectory(prefix="lqc-v6-expanded-client-", dir="/tmp") as tmp_name:
    tmp = Path(tmp_name)
    test_source = tmp / "source"
    shutil.copytree(source, test_source)
    client = test_source / "clients/pqc06-preview"
    fixture = tmp / "fixture"
    restored = tmp / "restored"
    shutil.copytree(input_root / "generated-exports", fixture)
    shutil.copytree(fixture, restored)
    env = {
        "PATH": "/opt/node-v22.16.0/bin:/usr/local/bin:/usr/bin:/bin",
        "LANG": "C.UTF-8",
        "HOME": str(tmp),
        "TMPDIR": str(tmp),
        "LQC_CONTINUITY_RECORDS": str(client / "testdata/persistent-continuity/observations.json"),
        "LQC_ARCHIVED_REPLAY_RECORDS": str(input_root / "replay-observations.json"),
        "LQC_PQC06_SNAPSHOT_FIXTURE_DIR": str(fixture),
        "LQC_PQC06_SNAPSHOT_RESTORED_DIR": str(restored),
        "LQC_PQC06_SNAPSHOT_ORIGINAL_RESULT": str(tmp / "original.out"),
        "LQC_PQC06_SNAPSHOT_RESTORED_RESULT": str(tmp / "restored.out"),
        "LQC_CORE_SDK_CLI_CLIENT_E2E_DIR": str(stage / "source/verification-20261220-terminal-state-e2e"),
    }

    def run(args):
        result = subprocess.run(
            [sys.executable, str(fence), node, *args],
            cwd=client,
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=240,
        )
        sys.stderr.buffer.write(result.stderr)
        if result.returncode:
            raise RuntimeError(f"command failed rc={result.returncode}: {args}\n{result.stdout.decode(errors='replace')}")
        return result.stdout

    run(["build-viewer.mjs"])
    first = (client / "preview.html").read_bytes()
    run(["build-viewer.mjs"])
    assert (client / "preview.html").read_bytes() == first, "viewer build is not deterministic"
    for label, data_dir in (("original", fixture), ("restored", restored)):
        result = run(["sdk-snapshot-replay.test.mjs", "--synthetic-replay-child", str(data_dir)])
        (tmp / f"{label}.out").write_bytes(result)
    assert (tmp / "original.out").read_bytes() == (tmp / "restored.out").read_bytes()

    tests = sorted(str(path) for path in client.glob("*.test.mjs"))
    output = run(["--test", "--experimental-test-isolation=none", *tests]).decode()
    print(output, end="")
    counts = {
        key: int(next(line.rsplit(" ", 1)[1] for line in output.splitlines() if line.startswith("# " + label + " ")))
        for key, label in (("tests", "tests"), ("pass", "pass"), ("fail", "fail"), ("skipped", "skipped"))
    }
    assert counts["fail"] == 0, counts
    assert manifest(source) == before, "candidate source changed during client regression"
    assert manifest(fixture) == manifest(restored), "runner fixture changed during replay"
    print("CLIENT_EXPANDED_FULL_RESULT " + json.dumps(counts, sort_keys=True))
