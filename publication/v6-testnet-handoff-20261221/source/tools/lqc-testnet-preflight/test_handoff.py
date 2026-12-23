import hashlib
import tempfile
import unittest
from pathlib import Path

from handoff import verify_source_manifest


class HandoffTests(unittest.TestCase):
    def test_source_manifest_checks_content_and_count(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            target = root / "source" / "test.txt"
            target.parent.mkdir()
            target.write_bytes(b"candidate source")
            sums = root / "SOURCE-SHA256SUMS"
            sums.write_text(f"{hashlib.sha256(target.read_bytes()).hexdigest()}  source/test.txt\n")
            result = verify_source_manifest(root, sums)
            self.assertEqual(result["status"], "PASS")
            self.assertEqual(result["checked_files"], 1)

            target.write_bytes(b"changed source")
            result = verify_source_manifest(root, sums)
            self.assertEqual(result["status"], "REJECTED")
            self.assertIn("SHA-256 mismatch", result["errors"][0])

    def test_manifest_rejects_parent_and_duplicate_paths(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            sums = root / "SOURCE-SHA256SUMS"
            digest = "a" * 64
            sums.write_text(f"{digest}  ../outside\n{digest}  source/x\n{digest}  source/x\n")
            result = verify_source_manifest(root, sums)
            self.assertEqual(result["status"], "REJECTED")
            self.assertTrue(any("unsafe or duplicate" in error for error in result["errors"]))


if __name__ == "__main__":
    unittest.main()
