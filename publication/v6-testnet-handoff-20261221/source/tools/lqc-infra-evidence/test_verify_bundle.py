import hashlib
import tempfile
import unittest
from pathlib import Path

from verify_bundle import SCOPE, SCHEMA, verify_bundle


def valid_bundle(root: Path) -> dict:
    observation = root / "observation.txt"
    observation.write_text("test observation fixture\n")
    digest = hashlib.sha256(observation.read_bytes()).hexdigest()
    snapshot = {"height": 44, "app_hash": "a" * 64, "commit_hash": "b" * 64}
    nodes = []
    for node_id in ("node-a", "node-b"):
        nodes.append({
            "node_id": node_id,
            "restart_tested": True,
            "sync_tested": True,
            "restore_tested": True,
            "checkpoint_before_restart": snapshot.copy(),
            "checkpoint_after_restart": snapshot.copy(),
            "checkpoint_after_restore": snapshot.copy(),
        })
    return {
        "schema": SCHEMA,
        "scope": SCOPE,
        "chain_id": "lqc-evidence-test-1",
        "network_binding": {"cosmos_chain_id": "lqc-evidence-test-1", "evm_chain_id": 917001, "bech32_prefix": "lqctest", "base_denom": "atest"},
        "run_id": "fixture-run-0001",
        "observer": "synthetic-test-fixture",
        "test_run_complete": True,
        "pqc_compatibility": {"core_profile": "pqc-test-v1", "sdk_profile": "pqc-test-v1", "client_profile": "pqc-test-v1", "config_check_passed": True, "mainnet_authority": False},
        "storage_trial": {"primary_device_id": "test-device-a", "recovery_device_id": "test-device-b", "written_sha256": "c" * 64, "readback_sha256": "c" * 64, "restored_sha256": "c" * 64, "backup_completed": True, "restore_completed": True},
        "nodes": nodes,
        "evidence_files": [{"path": "observation.txt", "sha256": digest}],
    }


class VerifyBundleTests(unittest.TestCase):
    def test_complete_consistent_synthetic_evidence_passes(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            report = verify_bundle(valid_bundle(root), root)
            self.assertEqual(report["status"], "PASS")
            self.assertTrue(report["can_claim_infrastructure_pass"])

    def test_missing_storage_or_nodes_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            bundle = valid_bundle(root)
            bundle["storage_trial"]["restored_sha256"] = "d" * 64
            bundle["nodes"][1]["checkpoint_after_restart"]["app_hash"] = "e" * 64
            report = verify_bundle(bundle, root)
            self.assertEqual(report["status"], "REJECTED")
            self.assertFalse(report["can_claim_infrastructure_pass"])
            self.assertTrue(any("write/readback/restore hash mismatch" in item for item in report["errors"]))
            self.assertTrue(any("checkpoint changed across restart" in item for item in report["errors"]))

    def test_pqc_profile_mismatch_and_duplicate_devices_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            bundle = valid_bundle(root)
            bundle["pqc_compatibility"]["client_profile"] = "different"
            bundle["storage_trial"]["recovery_device_id"] = bundle["storage_trial"]["primary_device_id"]
            report = verify_bundle(bundle, root)
            self.assertTrue(any("profiles differ" in item for item in report["errors"]))
            self.assertTrue(any("must be distinct devices" in item for item in report["errors"]))

    def test_evidence_hash_mismatch_and_path_traversal_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            bundle = valid_bundle(root)
            bundle["evidence_files"][0]["sha256"] = "f" * 64
            bundle["evidence_files"].append({"path": "../outside", "sha256": "0" * 64})
            report = verify_bundle(bundle, root)
            self.assertTrue(any("SHA-256 mismatch" in item for item in report["errors"]))
            self.assertTrue(any("unsafe relative path" in item for item in report["errors"]))

    def test_symlink_directory_evidence_rejected(self):
        with tempfile.TemporaryDirectory() as temporary, tempfile.TemporaryDirectory() as outside:
            root = Path(temporary)
            bundle = valid_bundle(root)
            hidden = Path(outside) / "hidden.txt"
            hidden.write_text("outside bundle\n")
            link = root / "linked-dir"
            link.symlink_to(outside, target_is_directory=True)
            bundle["evidence_files"].append({"path": "linked-dir/hidden.txt", "sha256": hashlib.sha256(hidden.read_bytes()).hexdigest()})
            report = verify_bundle(bundle, root)
            self.assertEqual(report["status"], "REJECTED")
            self.assertTrue(any("file missing, inaccessible, or symlink" in item for item in report["errors"]))

    def test_mainnet_scope_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            bundle = valid_bundle(root)
            bundle["chain_id"] = "lqc-mainnet-1"
            bundle["pqc_compatibility"]["mainnet_authority"] = True
            report = verify_bundle(bundle, root)
            self.assertEqual(report["status"], "REJECTED")
            self.assertFalse(report["mainnet_authority"])

    def test_network_binding_must_match_cosmos_chain(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            bundle = valid_bundle(root)
            bundle["network_binding"]["cosmos_chain_id"] = "lqc-other-test-1"
            report = verify_bundle(bundle, root)
            self.assertTrue(any("network_binding.cosmos_chain_id" in item for item in report["errors"]))

    def test_mainnet_evm_and_denom_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            bundle = valid_bundle(root)
            bundle["network_binding"]["evm_chain_id"] = 768167
            bundle["network_binding"]["base_denom"] = "alqc"
            report = verify_bundle(bundle, root)
            self.assertTrue(any("non-mainnet TEST EVM" in item for item in report["errors"]))
            self.assertTrue(any("Mainnet value" in item for item in report["errors"]))


if __name__ == "__main__":
    unittest.main()
