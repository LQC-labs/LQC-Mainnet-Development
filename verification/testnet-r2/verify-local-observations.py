"""Replay the archived single-validator TEST RPC timeline."""
from datetime import datetime, timedelta
import hashlib
import importlib.util
import json
from pathlib import Path
from tempfile import TemporaryDirectory

base = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("join_r2", base / "join-r2-evidence.py")
joiner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(joiner)
records = (base / "local-test-blocks.jsonl").read_bytes().splitlines()
start = datetime.fromisoformat(json.loads(records[0])["utc"])
edges = [start + timedelta(seconds=second) for second in (1, 3, 5, 7)]

with TemporaryDirectory(prefix="lqc-r2-local-coverage-") as directory:
    root = Path(directory)
    blocks = root / "blocks.jsonl"
    manifest = root / "run.json"
    document = {
        "schema": "r2-run-v1",
        "run_id": "archived-single-validator-smoke",
        "candidate_sha256": "0" * 64,
        "phases": {
            phase: {"start_utc": edges[i].isoformat(), "end_utc": edges[i + 1].isoformat()}
            for i, phase in enumerate(("before", "during", "after"))
        },
        "collectors": {},
    }

    def load(rows):
        blocks.write_bytes(b"\n".join(rows) + b"\n")
        document["block_observations"] = {
            "file": blocks.name,
            "sha256": hashlib.sha256(blocks.read_bytes()).hexdigest(),
            "max_sample_gap_seconds": 0.5,
        }
        manifest.write_text(json.dumps(document))
        return joiner.load_run_manifest(manifest)[2]

    summary = load(records)
    assert (summary["count"], summary["first_height"], summary["last_height"]) == (33, 2, 10)
    assert summary["continuity"] == "within_declared_limit"
    print("PASS archived local TEST RPC timeline", json.dumps(summary, sort_keys=True))
    try:
        load(records[:13] + records[19:])
    except ValueError as error:
        assert "sample gap" in str(error)
        print("PASS removed samples detected after updating the declared SHA-256", error)
    else:
        raise AssertionError("missing samples were accepted")
