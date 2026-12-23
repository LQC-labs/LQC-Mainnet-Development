#!/usr/bin/env python3
"""Create actual local Core TEST DB SDK observations, pass them through CLI and client."""
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

stage = Path(__file__).resolve().parent.parent
source = stage / "source"
client = source / "clients/pqc06-preview"
evidence = source / "verification-20261220-terminal-state-e2e"
node = "/opt/node-v22.16.0/bin/node"
fence = Path("/home/user/lqc-work/pqc06-request-service-test-20261219/network-fence-reference.py")
go = "/usr/local/go/bin/go"
resume = "--resume" in sys.argv
if resume:
    if not evidence.is_dir():
        raise SystemExit(f"cannot resume; evidence directory is missing: {evidence}")
elif evidence.exists():
    raise SystemExit(f"refusing to overwrite existing evidence directory: {evidence}")
else:
    evidence.mkdir(mode=0o700)

def write_new(path, data):
    with path.open("xb") as f:
        f.write(data)


def run(label, argv, cwd, env):
    result = subprocess.run(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=300)
    write_new(evidence / f"{label}.stdout", result.stdout)
    write_new(evidence / f"{label}.stderr", result.stderr)
    write_new(evidence / f"{label}.exit", f"{result.returncode}\n".encode())
    if result.returncode:
        raise RuntimeError(f"{label} failed ({result.returncode})")
    return result.stdout


env = os.environ.copy()
env.update({"GOCACHE": "/tmp/lqc-go125-cache", "GOPROXY": "off", "GOSUMDB": "off", "GOTOOLCHAIN": "local"})
env["LQC_CORE_WALLET_CLIENT_E2E_DIR"] = str(evidence)
env["LQC_PQC_REQUEST_CLI_RESULT_DIR"] = str(evidence)
if not resume:
    run("core-four-db-sdk", [go, "test", "-tags=pqc05cross pqc06cross", "./app", "-run", "^TestPQC05FourIndependentTransactionDBsAndRestoredReplay$", "-count=1"], source, env)
    run("request-sdk-cli", [go, "test", "-tags=pqc05cross pqc06cross", "./cmd/lqcd", "-run", "^TestPQCRequestObservationCLIReadsReceiptPinnedCoreTESTBackup$", "-count=1"], source, env)
required = ("core-registration.json", "core-rotation.json", "request-in_review-cli.json", "request-closed_no_action-cli.json", "request-cancelled-cli.json", "request-expired-cli.json")
if not all((evidence / n).is_file() for n in required):
    raise RuntimeError("Core TEST SDK and request CLI outputs were not all created")

with tempfile.TemporaryDirectory(prefix="lqc-core-sdk-cli-client-") as td:
    binary = str(Path(td) / "lqcd")
    run("cli-build", [go, "build", "-buildvcs=false", "-tags=pqc05cross pqc06cross", "-o", binary, "./cmd/lqcd"], source, env)
    for label, input_name in (("registration", "core-registration.json"), ("rotation", "core-rotation.json")):
        output = run(f"cli-{label}", [binary, "pqc-test-wallet-observation", str(evidence / input_name)], source, env)
        write_new(evidence / f"wallet-{label}-cli.json", output)

node_env = env.copy()
node_env["LQC_CORE_SDK_CLI_CLIENT_E2E_DIR"] = str(evidence)
run("client-e2e", [sys.executable, str(fence), node, "--test", "--experimental-test-isolation=none", "core-sdk-cli-client-e2e.test.mjs"], client, node_env)
records = {}
for name in ("wallet-registration-cli.json", "wallet-rotation-cli.json", "request-in_review-cli.json", "request-closed_no_action-cli.json", "request-cancelled-cli.json", "request-expired-cli.json"):
    data = (evidence / name).read_bytes()
    records[name] = {"bytes": len(data), "sha256": hashlib.sha256(data).hexdigest()}
write_new(evidence / "flow-summary.json", json.dumps({"scope": "OFFLINE_CORE_TEST_DB_TO_SDK_CLI_CLIENT", "records": records, "network": "DENIED_BY_INHERITED_SECCOMP", "rollout": "MAINNET_NO_GO"}, sort_keys=True, indent=2).encode() + b"\n")
print("CORE_SDK_CLI_CLIENT_E2E PASS: Core TEST DB registration/rotation -> PQC SDK observation -> lqcd CLI validation -> client parse/display; separate receipt-pinned recovery request -> CLI -> client; wallet/request relationship remains unlinked")
