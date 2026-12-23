import copy
import json
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace

from preflight import mounted_filesystems, run_preflight, validate_manifest, inspect_target, read_manifest


ROOT = Path(__file__).parent


def manifest():
    return json.loads((ROOT / "sample-manifest.json").read_text())


class PreflightTests(unittest.TestCase):
    def test_sample_topology_is_valid_but_storage_unverified(self):
        report = run_preflight(manifest(), "")
        self.assertEqual(report["status"], "STATIC_TOPOLOGY_VALID")
        self.assertEqual(report["node_count"], 4)
        self.assertFalse(report["can_start_nodes"])
        self.assertFalse(report["can_write_storage"])
        self.assertEqual(report["storage_probe"], "BLOCKED_OR_UNVERIFIED")
        self.assertTrue(all(x["status"] == "MOUNT_NOT_PRESENT" for x in report["storage_targets"]))

    def test_mainnet_id_rejected(self):
        doc = manifest()
        doc["chain_id"] = "lqc-mainnet-1"
        self.assertTrue(any("chain_id" in x for x in validate_manifest(doc)[1]))

    def test_unscoped_chain_id_rejected(self):
        doc = manifest()
        doc["chain_id"] = "lqc-1"
        doc["network"]["cosmos_chain_id"] = "lqc-1"
        self.assertTrue(any("explicit non-mainnet TEST" in x for x in validate_manifest(doc)[1]))

    def test_known_mainnet_evm_and_denom_rejected(self):
        for field, value in (("evm_chain_id", 768167), ("base_denom", "alqc"), ("bech32_prefix", "lqc")):
            with self.subTest(field=field):
                doc = manifest()
                doc["network"][field] = value
                self.assertTrue(any("Mainnet value" in x or "non-mainnet TEST" in x for x in validate_manifest(doc)[1]))

    def test_non_loopback_endpoint_rejected(self):
        doc = manifest()
        doc["nodes"][0]["rpc_listen"] = "tcp://0.0.0.0:27657"
        self.assertTrue(any("127.0.0.1" in x for x in validate_manifest(doc)[1]))

    def test_malformed_endpoint_is_reported_as_config_error(self):
        for endpoint in ("tcp://[::1", "tcp://127.0.0.1:99999", "tcp://127.0.0.1:notaport"):
            with self.subTest(endpoint=endpoint):
                doc = manifest()
                doc["nodes"][0]["rpc_listen"] = endpoint
                report = run_preflight(doc, "")
                self.assertEqual(report["status"], "INVALID_CONFIG")
                self.assertFalse(report["can_start_nodes"])

    def test_duplicate_json_members_are_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "duplicate.json"
            path.write_text('{"schema":"first","schema":"second"}', encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "duplicate JSON member: schema"):
                read_manifest(str(path))

    def test_incomplete_peer_mesh_rejected(self):
        doc = manifest()
        doc["nodes"][0]["persistent_peers"].pop()
        self.assertTrue(any("complete unique loopback mesh" in x for x in validate_manifest(doc)[1]))

    def test_duplicate_identity_port_and_unsafe_path_rejected(self):
        doc = manifest()
        doc["nodes"][1]["node_id"] = doc["nodes"][0]["node_id"]
        doc["nodes"][1]["rpc_listen"] = doc["nodes"][0]["rpc_listen"]
        doc["nodes"][2]["data_relpath"] = "../outside"
        errors = validate_manifest(doc)[1]
        self.assertTrue(any("node_id" in x for x in errors))
        self.assertTrue(any("duplicate local port" in x for x in errors))
        self.assertTrue(any("parent paths are forbidden" in x for x in errors))

    def test_mountinfo_escape(self):
        entries = mounted_filesystems("42 1 8:1 / /mnt/a\\040b rw,relatime - ext4 /dev/r2\\040vol rw")
        self.assertEqual(entries[0]["mount_point"], "/mnt/a b")
        self.assertEqual(entries[0]["source"], "/dev/r2 vol")

    def test_storage_source_ro_and_capacity_gates(self):
        target = {"role": "primary", "mount_point": "/", "expected_source": "/dev/test", "min_free_bytes": 100, "data_root": "data"}
        def info(options="rw", source="/dev/test"):
            return f"42 1 8:1 / / {options} - ext4 {source} {options}"
        enough = lambda _: SimpleNamespace(f_bavail=200, f_frsize=1)
        low = lambda _: SimpleNamespace(f_bavail=99, f_frsize=1)
        self.assertEqual(inspect_target(target, info(), enough)["status"], "READ_ONLY_PROBE_PASS")
        self.assertEqual(inspect_target(target, info("ro"), enough)["status"], "READ_ONLY_MOUNT")
        self.assertEqual(inspect_target(target, info(source="/dev/other"), enough)["status"], "SOURCE_MISMATCH")
        self.assertEqual(inspect_target(target, info(), low)["status"], "INSUFFICIENT_FREE")


if __name__ == "__main__":
    unittest.main()
