#!/usr/bin/env python3
import importlib.util
from datetime import datetime, timedelta, timezone
from pathlib import Path
import sys
import unittest

sys.dont_write_bytecode = True
module_path = Path(__file__).with_name("evaluate-observation.py")
spec = importlib.util.spec_from_file_location("evaluator", module_path)
evaluator = importlib.util.module_from_spec(spec)
spec.loader.exec_module(evaluator)


def sample(seconds, comet=10, evm=None, chain="local", catching=False, failed=None):
    when = datetime(2026, 1, 1, tzinfo=timezone.utc) + timedelta(seconds=seconds)
    checks = {key: {"status": "ok"} for key in evaluator.CHECKS}
    if failed:
        checks.update({key: {"status": value} for key, value in failed.items()})
    return str(seconds), {
        "captured_at_utc": when.isoformat(), "checks": checks,
        "comet_status": {"result": {"node_info": {"network": chain, "id": "test-node"},
                                    "sync_info": {"latest_block_height": str(comet), "catching_up": catching}}},
        "evm_chain_id": {"result": "0x2"},
        "evm_block_number": {"result": hex(comet if evm is None else evm)},
    }


class Observations(unittest.TestCase):
    def run_samples(self, *rows):
        outcome = evaluator.evaluate(rows, "local", 2, 6)
        return ([record["status"] for record in outcome["observations"]], outcome["active_incident"])

    def test_stall_and_two_sample_recovery(self):
        self.assertEqual(self.run_samples(sample(0), sample(5), sample(6), sample(7, 11), sample(8, 12)),
                         (["OBSERVING", "OBSERVING", "NO_PROGRESS", "RECOVERING", "HEALTHY"], None))

    def test_offline_and_interrupted_recovery(self):
        down = {"evm_chain_id": "unreachable"}
        self.assertEqual(self.run_samples(sample(0), sample(1, failed=down), sample(2, 11),
                                          sample(3, 11), sample(4, 12), sample(5, 13)),
                         (["OBSERVING", "RPC_ERROR", "RECOVERING", "RECOVERING", "RECOVERING", "HEALTHY"], None))

    def test_rpc_error_does_not_become_zero_height(self):
        self.assertEqual(self.run_samples(sample(0), sample(8, failed={"comet_status": "http_error"})),
                         (["OBSERVING", "RPC_ERROR"], "RPC_ERROR"))

    def test_wrong_chain_does_not_poison_recovery_baseline(self):
        self.assertEqual(self.run_samples(sample(0), sample(1, 100, chain="other"),
                                          sample(2, 11), sample(3, 12)),
                         (["OBSERVING", "CHAIN_MISMATCH", "RECOVERING", "HEALTHY"], None))

    def test_regression_sync_and_divergence(self):
        self.assertEqual(self.run_samples(sample(0), sample(1, 9), sample(2, 11, catching=True),
                                          sample(3, 11, 20)),
                         (["OBSERVING", "HEIGHT_REGRESSION", "CATCHING_UP", "HEIGHT_DIVERGENCE"], "HEIGHT_DIVERGENCE"))

    def test_timestamp_and_schema_rejection(self):
        with self.assertRaises(ValueError):
            self.run_samples(sample(1), sample(1))
        name, data = sample(0)
        del data["checks"]["comet_status"]
        with self.assertRaises(ValueError):
            self.run_samples((name, data))

    def test_regression_between_staggered_reads(self):
        self.assertEqual(self.run_samples(sample(0), sample(1, 12, 10), sample(2, 11, 11)),
                         (["OBSERVING", "OBSERVING", "HEIGHT_REGRESSION"], "HEIGHT_REGRESSION"))

    def test_mixed_node_ids_rejected(self):
        first = sample(0)
        second = sample(1, 11)
        second[1]["comet_status"]["result"]["node_info"]["id"] = "different-node"
        with self.assertRaisesRegex(ValueError, "node identity changed"):
            self.run_samples(first, second)

    def test_mixed_node_id_during_partial_failure_rejected(self):
        first = sample(0)
        second = sample(1, failed={"evm_chain_id": "unreachable"})
        second[1]["comet_status"]["result"]["node_info"]["id"] = "different-node"
        with self.assertRaisesRegex(ValueError, "node identity changed"):
            self.run_samples(first, second)

    def test_missing_node_id_rejected(self):
        row = sample(0)
        del row[1]["comet_status"]["result"]["node_info"]["id"]
        with self.assertRaisesRegex(ValueError, "missing Comet node ID"):
            self.run_samples(row)

    def test_staggered_progress(self):
        self.assertEqual(self.run_samples(sample(0), sample(4, 11, 10), sample(6, 11, 11)),
                         (["OBSERVING", "OBSERVING", "HEALTHY"], None))


if __name__ == "__main__":
    unittest.main(verbosity=2)
