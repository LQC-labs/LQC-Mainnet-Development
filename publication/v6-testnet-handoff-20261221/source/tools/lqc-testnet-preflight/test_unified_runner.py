import hashlib
import json
import tempfile
import unittest
from pathlib import Path

from unified_runner import run_integrated

ROOT = Path(__file__).parent


def manifest():
    return json.loads((ROOT / "sample-manifest.json").read_text())


def genesis_bytes():
    return (ROOT / "testdata/synthetic-four-validator-test-genesis.json").read_bytes()


def evidence(root: Path, chain="lqc-preflight-test-1"):
    obs = root / "obs.txt"
    obs.write_text("synthetic test fixture\n")
    digest = hashlib.sha256(obs.read_bytes()).hexdigest()
    snap = {"height": 2, "app_hash": "a" * 64, "commit_hash": "b" * 64}
    nodes = [{"node_id": f"{index:x}" * 40, "restart_tested": True, "sync_tested": True, "restore_tested": True,
              "checkpoint_before_restart": snap.copy(), "checkpoint_after_restart": snap.copy(),
              "checkpoint_after_restore": snap.copy()} for index in range(1, 5)]
    return {"schema": "LQC-INFRA-TEST-EVIDENCE-V1", "scope": "TEST_ONLY_NO_AUTHORITY_NO_MAINNET",
            "chain_id": chain, "network_binding": {"cosmos_chain_id": chain, "evm_chain_id": 917001, "bech32_prefix": "lqctest", "base_denom": "atest"},
            "run_id": "synthetic-run", "observer": "synthetic-fixture", "test_run_complete": True,
            "pqc_compatibility": {"core_profile": "profile-test", "sdk_profile": "profile-test", "client_profile": "profile-test", "config_check_passed": True, "mainnet_authority": False},
            "storage_trial": {"primary_device_id": "device-a", "recovery_device_id": "device-b", "written_sha256": "c" * 64,
                              "readback_sha256": "c" * 64, "restored_sha256": "c" * 64, "backup_completed": True, "restore_completed": True},
            "nodes": nodes, "evidence_files": [{"path": "obs.txt", "sha256": digest}]}


class UnifiedRunnerTests(unittest.TestCase):
    def test_profile_matches_preserved_devnet_and_client_cli_export(self):
        source = Path(__file__).resolve().parents[2]
        profile = json.loads((source / "config/flow/lqc-devnet.json").read_text())
        client_output = json.loads((source / "clients/pqc06-preview/testdata/native-asset/normal-test-mixed.json").read_text())
        network = manifest()["network"]
        self.assertEqual(network["cosmos_chain_id"], profile["cosmosChainId"])
        self.assertEqual(network["evm_chain_id"], profile["chainId"])
        self.assertEqual(network["bech32_prefix"], profile["bech32Prefix"])
        self.assertEqual(network["base_denom"], profile["baseDenom"])
        self.assertIsNone(profile["mainnetChainId"])
        self.assertEqual(profile["rpcUrls"], ["http://127.0.0.1:8545"])
        self.assertTrue(all(origin in {"http://localhost:3000"} for origin in profile["allowedOrigins"]))
        self.assertEqual(client_output["cosmosChainId"], network["cosmos_chain_id"])
        self.assertEqual(client_output["evmChainId"], network["evm_chain_id"])
        self.assertEqual(client_output["display"]["baseDenom"], network["base_denom"])
        self.assertEqual(client_output["scope"], "OFFLINE_DISPLAY_ONLY")
        self.assertEqual(client_output["rolloutStatus"], "MAINNET_NO_GO")

    def test_preflight_only_stays_explicitly_non_operational(self):
        report = run_integrated(manifest(), mountinfo="", genesis_bytes=genesis_bytes())
        self.assertEqual(report["status"], "TESTNET_GENESIS_BOUND_STATIC")
        self.assertEqual(report["genesis_binding"]["status"], "PASS")
        self.assertEqual(report["genesis_binding"]["validator_count"], 4)
        self.assertEqual(report["genesis_binding"]["initial_state"], "BONDED_VALIDATORS_AND_LAST_POWER_MATCH")
        self.assertFalse(report["can_start_nodes"])
        self.assertFalse(report["can_write_storage"])
        self.assertFalse(report["can_claim_public_testnet_pass"])
        self.assertEqual(report["pqc_compatibility"], "TEST_PROFILE_STATICALLY_BOUND")

    def test_four_node_genesis_binding_rejects_hash_identity_power_and_chain_mismatch(self):
        data = genesis_bytes()
        altered = manifest()
        altered["genesis_binding"]["sha256"] = "0" * 64
        self.assertEqual(run_integrated(altered, mountinfo="", genesis_bytes=data)["status"], "GENESIS_HASH_MISMATCH")

        altered = manifest()
        altered["nodes"][3]["validator_operator_address"] = altered["nodes"][0]["validator_operator_address"]
        self.assertEqual(run_integrated(altered, mountinfo="", genesis_bytes=data)["status"], "TOPOLOGY_VALIDATOR_DUPLICATE")

        altered = manifest()
        altered["nodes"][2]["voting_power"] = 2
        self.assertEqual(run_integrated(altered, mountinfo="", genesis_bytes=data)["status"], "TOPOLOGY_VALIDATOR_MISMATCH")

        altered = manifest()
        altered["nodes"][0]["validator_id"] = "wrong-validator"
        self.assertEqual(run_integrated(altered, mountinfo="", genesis_bytes=data)["status"], "TOPOLOGY_VALIDATOR_MISMATCH")

        altered = manifest()
        altered["network"]["evm_chain_id"] = 917002
        self.assertEqual(run_integrated(altered, mountinfo="", genesis_bytes=data)["status"], "GENESIS_NETWORK_MISMATCH")

    def test_missing_genesis_and_missing_node_binding_are_rejected(self):
        self.assertEqual(run_integrated(manifest(), mountinfo="")["status"], "GENESIS_REQUIRED")
        no_binding = manifest()
        no_binding.pop("genesis_binding")
        self.assertEqual(run_integrated(no_binding, mountinfo="", genesis_bytes=genesis_bytes())["status"], "GENESIS_BINDING_REQUIRED")

    def test_malformed_genesis_shapes_return_stable_rejection_statuses(self):
        cases = (
            (lambda doc: doc.__setitem__("lqc_profile", []), "GENESIS_NETWORK_MISMATCH"),
            (lambda doc: doc["app_state"]["staking"]["validators"][0].__setitem__("consensus_pubkey", []), "GENESIS_CONSENSUS_KEY_INVALID"),
            (lambda doc: doc["app_state"]["staking"]["validators"][0].__setitem__("description", []), "GENESIS_VALIDATOR_ID_INVALID"),
            (lambda doc: doc["app_state"]["staking"]["last_validator_powers"][0].__setitem__("address", []), "GENESIS_LAST_POWER_INVALID"),
        )
        for mutate, expected in cases:
            with self.subTest(expected=expected):
                doc = json.loads(genesis_bytes())
                mutate(doc)
                raw = json.dumps(doc, separators=(",", ":")).encode()
                document = manifest()
                document["genesis_binding"]["sha256"] = hashlib.sha256(raw).hexdigest()
                report = run_integrated(document, mountinfo="", genesis_bytes=raw)
                self.assertEqual(report["status"], expected)

    def test_duplicate_genesis_members_are_rejected(self):
        raw = genesis_bytes().replace(b'"chain_id": "lqc-devnet-test-1",', b'"chain_id": "lqc-devnet-test-1",\n  "chain_id": "lqc-devnet-test-1",', 1)
        document = manifest()
        document["genesis_binding"]["sha256"] = hashlib.sha256(raw).hexdigest()
        report = run_integrated(document, mountinfo="", genesis_bytes=raw)
        self.assertEqual(report["status"], "GENESIS_INVALID_JSON")

    def test_matching_bundle_joins_by_chain_id(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            document = manifest()
            # bind the synthetic run fixture to the included Devnet TEST profile
            run_evidence = evidence(root, document["chain_id"])
            report = run_integrated(document, run_evidence, root, "", genesis_bytes())
            self.assertEqual(report["status"], "TEST_EVIDENCE_CONSISTENT")
            self.assertFalse(report["can_claim_public_testnet_pass"])

    def test_mismatched_chain_binding_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            document = manifest()
            run_evidence = evidence(root, "lqc-other-test-1")
            report = run_integrated(document, run_evidence, root, "", genesis_bytes())
            self.assertEqual(report["status"], "CHAIN_ID_MISMATCH")
            self.assertEqual(report["pqc_compatibility"], "REJECTED_CHAIN_BINDING")

    def test_evidence_must_cover_exactly_the_four_planned_node_ids(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            document = manifest()
            run_evidence = evidence(root, document["chain_id"])
            run_evidence["nodes"].pop()
            report = run_integrated(document, run_evidence, root, "", genesis_bytes())
            self.assertEqual(report["status"], "EVIDENCE_NODE_SET_MISMATCH")
            self.assertEqual(report["pqc_compatibility"], "REJECTED_NODE_BINDING")

    def test_evm_denom_or_prefix_mismatch_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            document = manifest()
            run_evidence = evidence(root, document["chain_id"])
            run_evidence["network_binding"]["evm_chain_id"] = 917002
            report = run_integrated(document, run_evidence, root, "", genesis_bytes())
            self.assertEqual(report["status"], "NETWORK_CONFIG_MISMATCH")
            self.assertEqual(report["pqc_compatibility"], "REJECTED_NETWORK_BINDING")


if __name__ == "__main__":
    unittest.main()
