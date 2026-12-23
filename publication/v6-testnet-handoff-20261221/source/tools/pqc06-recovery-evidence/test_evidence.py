"""Regression against pinned local records and in-memory synthetic deltas."""
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch
import json
import tempfile
import unittest
import evidence as e

ROOT=Path(__file__).resolve().parents[4]

class Tests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.bundles=[e.archive(e.fixed_input(ROOT,n,h),count) for n,h,count,_ in e.ARCHIVES]
        cls.sources=e.reconstruct(cls.bundles)
        cls.recovery=cls.bundles[2];cls.client=cls.bundles[3]
        cls.raw=cls.recovery["continuity-observations.json"]
        cls.html=e.fixed_input(ROOT,e.HTML,e.HTML_HASH)
    def test_actual_catalog(self):
        r=e.evaluate(ROOT)
        self.assertEqual(r["status"],"MATCHED_ARCHIVED_RECORDS_ONLY")
        self.assertEqual(r["mainnet"],"MAINNET_NO_GO")
        self.assertEqual(r["record_authenticity"],"NOT_VERIFIED")
        self.assertFalse(r["database_reopened_by_this_tool"])
        self.assertEqual(r["checks"]["source_files"],225)
        self.assertEqual(r["checks"]["closed_fixture_files"],32)
        self.assertEqual([x["storage_version"] for x in r["checks"]["recorded_checkpoints"]],[1,2,3])
    def test_missing_local_input(self):
        with tempfile.TemporaryDirectory(dir="/tmp") as d:
            with patch.object(e.shutil,"disk_usage",return_value=SimpleNamespace(free=e.FLOOR)):
                r=e.evaluate(Path(d))
        self.assertEqual(r["status"],"INCOMPLETE")
        self.assertIn("missing input",r["reason"])
        self.assertEqual(r["mainnet"],"MAINNET_NO_GO")
    def test_capacity_below_floor(self):
        with patch.object(e.shutil,"disk_usage",return_value=SimpleNamespace(free=e.FLOOR-1)):
            r=e.evaluate(ROOT)
        self.assertEqual(r["status"],"INCOMPLETE");self.assertIn("below 10GB",r["reason"])
    def test_capacity_after_read(self):
        with patch.object(e.shutil,"disk_usage",side_effect=[SimpleNamespace(free=e.FLOOR),SimpleNamespace(free=e.FLOOR-1)]):
            r=e.evaluate(ROOT)
        self.assertEqual(r["status"],"INCOMPLETE");self.assertIn("after check",r["reason"])
    def test_capacity_exact_threshold(self):
        with patch.object(e.shutil,"disk_usage",return_value=SimpleNamespace(free=e.FLOOR)):
            r=e.evaluate(ROOT)
        self.assertEqual(r["status"],"MATCHED_ARCHIVED_RECORDS_ONLY");self.assertEqual(r["public_testnet"],"NOT_RUN_NOT_READY")
    def test_missing_archive_stage(self):
        with self.assertRaisesRegex(ValueError,"archive stage count"):e.reconstruct(self.bundles[:-1])
    def test_missing_overlay_file(self):
        b=[dict(x) for x in self.bundles]
        del b[3]["overlay/"+e.SAMPLE]
        with self.assertRaisesRegex(ValueError,"overlay inventory"):e.reconstruct(b)
    def test_overlay_metadata_differs(self):
        b=[dict(x) for x in self.bundles]
        change=json.loads(b[3]["overlay-preimages.json"])
        change[e.VIEW]["before"]="0"*64
        b[3]["overlay-preimages.json"]=json.dumps(change).encode()
        with self.assertRaisesRegex(ValueError,"overlay record differs"):e.reconstruct(b)
    def test_missing_closed_fixture_file(self):
        r=dict(self.recovery)
        del r["closed-fixture-files/create/fixture-only.marker"]
        with self.assertRaisesRegex(ValueError,"closed fixture manifest differs"):e.recovery_records(r)
    def test_closed_fixture_bytes_differ(self):
        r=dict(self.recovery)
        n="closed-fixture-files/advance-two/data/pqc06-continuity-test-fixture.db/LOG"
        r[n]+=b"\n"
        with self.assertRaisesRegex(ValueError,"closed fixture manifest differs"):e.recovery_records(r)
    def test_missing_phase_pass_log(self):
        r=dict(self.recovery)
        r["reopen-final.stdout"]=r["reopen-final.stdout"].replace(b"--- PASS: TestPQC06StateContinuity",b"test result unavailable")
        with self.assertRaisesRegex(ValueError,"phase PASS absent"):e.recovery_records(r)
    def test_phase_observation_count_different(self):
        r=dict(self.recovery)
        text=r["advance-two.stdout"].decode().splitlines()
        lines=[l for l in text if "PQC06_CONTINUITY_OBSERVATION " not in l]
        r["advance-two.stdout"]="\n".join(lines).encode()
        with self.assertRaisesRegex(ValueError,"phase observations differ"):e.recovery_records(r)
    def test_archived_counts_different(self):
        c=dict(self.client);c["client-regression.stdout"]=c["client-regression.stdout"].replace("ℹ pass 91".encode(),"ℹ pass 90".encode())
        with self.assertRaisesRegex(ValueError,"archived test counts differ"):e.review_summaries(self.recovery,c)
    def test_cleanup_limitation_must_remain(self):
        r=dict(self.recovery);summary=json.loads(r["execution-result.json"])
        summary["initial_runner_exit_code"]=0;r["execution-result.json"]=json.dumps(summary).encode()
        with self.assertRaisesRegex(ValueError,"limitation record missing"):e.review_summaries(r,self.client)
    def test_client_data_different(self):
        sources=dict(self.sources);sources[e.SAMPLE]=self.raw+b"\n"
        with self.assertRaisesRegex(ValueError,"client sample differs"):e.client_link(sources,self.raw,self.html)
    def test_viewer_file_different(self):
        with self.assertRaisesRegex(ValueError,"client HTML differs"):e.client_link(self.sources,self.raw,self.html+b"\n")
    def test_duplicate_manifest_not_counted(self):
        x=(e.digest(b"data")+"  record\n").encode()
        with self.assertRaisesRegex(ValueError,"manifest entry invalid"):e.parse_manifest(x+x)
    def test_original_inputs_read_only(self):
        before={(n,h):e.digest((ROOT/n).read_bytes()) for n,h,*_ in e.ARCHIVES}
        self.assertEqual(e.evaluate(ROOT)["status"],"MATCHED_ARCHIVED_RECORDS_ONLY")
        after={(n,h):e.digest((ROOT/n).read_bytes()) for n,h,*_ in e.ARCHIVES}
        self.assertEqual(before,after)
        self.assertTrue(all(h==v for (_,h),v in after.items()))
if __name__=="__main__":unittest.main(verbosity=2)
