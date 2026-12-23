import importlib.util,json,unittest,subprocess,sys,tempfile
from pathlib import Path
ROOT=Path(__file__).resolve().parent
spec=importlib.util.spec_from_file_location('verify_handoff',ROOT/'verify-recovery-handoff.py')
v=importlib.util.module_from_spec(spec);spec.loader.exec_module(v)
REF=ROOT/'testdata/persistent-continuity/observations.json'
ARC=ROOT/'testdata/archived-replay/replay-observations.json'
REPORT=ROOT/'testdata/recovery-handoff/actual-recovery-handoff.json'
r,a,p=REF.read_bytes(),ARC.read_bytes(),REPORT.read_bytes()
def enc(obj):return (json.dumps(obj,indent=2,ensure_ascii=False)+'\n').encode()
class HandoffVerification(unittest.TestCase):
    def test_original(self):self.assertTrue(v.verify_report(r,a,p))
    def test_report_digest_tamper(self):
        o=json.loads(p);o['source']['continuity']['sha256']='a'*64
        self.assertFalse(v.verify_report(r,a,enc(o)))
    def test_report_row_tamper(self):
        o=json.loads(p);o['rows'][1]['reopenHash']='a'*64
        self.assertFalse(v.verify_report(r,a,enc(o)))
    def test_no_authority_expansion(self):
        for k,x in [('authority','APPROVED'),('rolloutStatus','GO'),('recordStatus','VERIFIED_CHAIN')]:
            o=json.loads(p);o[k]=x;self.assertFalse(v.verify_report(r,a,enc(o)))
    def test_exact_source_bytes(self):
        self.assertFalse(v.verify_report(r+b' ',a,p))
        self.assertFalse(v.verify_report(r,a+b' ',p))
        self.assertTrue(v.verify_report(r+b' ',a,enc(v.expected_report(r+b' ',a))))
    def test_source_mismatch(self):
        o=json.loads(a);o['create']['commitHash']='a'*64
        self.assertFalse(v.verify_report(r,enc(o),p))
    def test_duplicate_and_extra_source(self):
        self.assertFalse(v.verify_report(r,a.replace(b'"create":',b'"create":{},"create":',1),p))
        o=json.loads(a);o['create']['extra']=1
        self.assertFalse(v.verify_report(r,enc(o),p))
    def test_numeric_bool_is_not_zero(self):
        o=json.loads(a);o['create']['version']=False
        self.assertFalse(v.verify_report(r,enc(o),p))
    def test_invalid_inputs(self):
        for b in (b'',b'\xff',b'{}',b' '*12001):
            self.assertFalse(v.verify_report(b,a,p))
            self.assertFalse(v.verify_report(r,b,p))
            self.assertFalse(v.verify_report(r,a,b))
    def test_report_canonical_only(self):
        self.assertFalse(v.verify_report(r,a,p+b' '))
        self.assertFalse(v.verify_report(r,a,enc(dict(reversed(list(json.loads(p).items()))))))
    def test_cli_no_mutation(self):
        with tempfile.TemporaryDirectory() as d:
            out=Path(d)/'bad.json';out.write_bytes(p+b' ')
            cmd=[sys.executable,'-B',str(ROOT/'verify-recovery-handoff.py'),str(REF),str(ARC)]
            good=subprocess.run(cmd+[str(REPORT)],capture_output=True)
            bad=subprocess.run(cmd+[str(out)],capture_output=True)
            self.assertEqual(good.returncode,0);self.assertEqual(bad.returncode,1)
            self.assertEqual(json.loads(good.stdout)['authority'],'NO_AUTHORIZATION')
            self.assertEqual(out.read_bytes(),p+b' ')
            self.assertEqual([REF.read_bytes(),ARC.read_bytes(),REPORT.read_bytes()],[r,a,p])
if __name__=='__main__':unittest.main(verbosity=2)
