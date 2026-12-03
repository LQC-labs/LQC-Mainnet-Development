from collections import defaultdict
from pathlib import Path
from tempfile import TemporaryDirectory
import importlib.util
import json

from r2_candidate_latency import FSYNC, WAL, load_criteria, record_sync, review_latency

DEVICES = {f"V{i}": {"physical_id": f"fixture-device-{i}", "evidence": "synthetic"} for i in range(1, 5)}
CHECKS = [(FSYNC, "fsync"), (WAL, "fsync"), (WAL, "fdatasync")]
TARGET = ("V2", "during", WAL, "fdatasync")
spec = importlib.util.spec_from_file_location("joiner", Path(__file__).with_name("join-r2-evidence.py"))
joiner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(joiner)


def measured(value, count):
    return dict.fromkeys(range(count), value)


def filled():
    return {(v, p, s, c): measured(20, 1000)
            for v in DEVICES for p in ("before", "during", "after") for s, c in CHECKS}


def group(report, key):
    return next(r for r in report["groups"] if tuple(r[k] for k in ("validator", "phase", "scope", "syscall")) == key)


def reject(action, expected):
    try:
        action()
    except ValueError as exc:
        assert expected in str(exc)
    else:
        raise AssertionError(expected)


report = review_latency(filled(), (DEVICES, CHECKS))
assert report["status"] == "within_candidate_limits" and len(report["groups"]) == 36
print("01 PASS all 36 groups meet limits")

samples = filled()
samples[TARGET] = measured(1, 999)
report = review_latency(samples, (DEVICES, CHECKS))
assert group(report, TARGET)["count"] == 999 and report["status"] == "insufficient_samples"
print("02 PASS another syscall or validator cannot cover 999 samples")

samples = filled()
samples[TARGET].update({i: 51 for i in range(989, 1000)})
report = review_latency(samples, (DEVICES, CHECKS))
assert group(report, TARGET)["p95"] == 20 and group(report, TARGET)["p99"] == 51
assert report["status"] == "outside_candidate_limits"
print("03 PASS p99 tail exceeds limit while p95 remains at limit")

samples[TARGET].update({i: 21 for i in range(949, 1000)})
report = review_latency(samples, (DEVICES, CHECKS))
assert group(report, TARGET)["p95"] == 21 and report["status"] == "outside_candidate_limits"
print("04 PASS p95 above its inclusive limit")

samples = filled()
samples[TARGET].update({i: 50 for i in range(989, 1000)})
assert review_latency(samples, (DEVICES, CHECKS))["status"] == "within_candidate_limits"
assert review_latency(samples, (DEVICES, CHECKS[:-1]))["status"] == "unplanned_syscalls"
print("05 PASS exact p99 limit allowed and observed unplanned syscall flagged")

data = defaultdict(dict)
row = {"sample": 1}
record_sync(data, FSYNC, "V1", "before", row, "t", 10)
reject(lambda: record_sync(data, FSYNC, "V1", "before", row, "t", 10), "duplicate sync sample")
print("06 PASS duplicate observations cannot inflate sample count")

with TemporaryDirectory() as root:
    path = Path(root) / "criteria.json"
    criteria = {"schema": "r2-latency-v1", "devices": DEVICES,
                "required_checks": [{"scope": scope, "syscall": call} for scope, call in CHECKS]}
    path.write_text(json.dumps(criteria))
    assert load_criteria(path) == (DEVICES, CHECKS)
    reject(lambda: joiner.join([], criteria_path=path), "require a run manifest")
    criteria["devices"]["V2"] = criteria["devices"]["V1"]
    path.write_text(json.dumps(criteria))
    reject(lambda: load_criteria(path), "shared physical ID")
print("07 PASS criteria require run binding and reject a shared physical ID")
