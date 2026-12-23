"""Exercise the production fsync collector on an isolated local directory."""
from datetime import datetime, timedelta, timezone
import importlib.util
import os
from pathlib import Path
import socket
import subprocess
import sys
from tempfile import TemporaryDirectory

base = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("join_r2", base / "join-r2-evidence.py")
joiner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(joiner)

with TemporaryDirectory(prefix="lqc-r2-fsync-target-") as directory:
    target = Path(directory).resolve()
    output = target / "evidence"
    device = target.stat().st_dev
    expected = {"host": socket.gethostname(), "target": str(target),
                "device": {"major": os.major(device), "minor": os.minor(device)}}
    start = datetime.now(timezone.utc)
    subprocess.run([sys.executable, str(base / "collect-r2-fsync.py"),
                    "--target", str(target), "--output", str(output),
                    "--validator", "V1", "--phase", "before", "--count", "16"], check=True)
    end = datetime.now(timezone.utc) + timedelta(seconds=1)
    windows = {"before": (start, end)}
    _, entry = joiner.inspect(output, windows, devices={"V1": {"fsync_target": expected}})
    assert entry["samples"] == 16 and entry["matched_fsync_target"] == expected
    print("PASS 16 real local fsync samples matched the declared host, path and device")
    wrong_device = {"major": os.major(device), "minor": os.minor(device) + 1}
    try:
        joiner.inspect(output, windows, devices={"V1": {"fsync_target": dict(expected, device=wrong_device)}})
    except ValueError as error:
        assert "does not match criteria" in str(error)
        print("PASS real local evidence rejected against a different device declaration")
    else:
        raise AssertionError("mismatched device was accepted")
