"""Fixed-version, read-only LQC local TEST recovery evidence catalog.
Checks archive consistency, not authenticity or operational readiness.
"""
import argparse
import hashlib
import io
import json
from pathlib import Path
import re
import shutil
import sys
import zipfile

ARCHIVES = (
    ("LQC-Core-PQC-Cumulative-Integrated-Validation-20261218.zip","c650045c40100536606c3b1c2823de4625d7e68ee6393a8968ebfd28e0ca1963",331,217),
    ("LQC-Core-PQC-Offline-Checkpoint-Comparison-20261218.zip","8e9f885c7d7aa031fb0079aac353754b47c7504917618ed87d1fd9845b6be30b",45,218),
    ("LQC-Core-PQC-State-Continuity-Recovery-20261218.zip","8b642d7f70a9564706989002dd131c62b6a8fe2debf987dd1a7c09be2a9ee1c2",96,222),
    ("LQC-Core-PQC-Continuity-Client-Integration-20261218.zip","5495dd61345f58e18287b8ab93d5541e4d36e0a15dc6d18a136769ea9e219195",43,225),
)
HTML = "LQC-PQC-TEST-Continuity-Preview-20261218.html"
HTML_HASH = "22923c3fa500c43752f37012b82f7181ff8635c0acc19bde000963035113c862"
SAMPLE_HASH = "3c99cb2c86805a826e518bb64e82e7e637d464afdd6beed77edfb7324ac64dc7"
SAMPLE = "clients/pqc06-preview/testdata/persistent-continuity/observations.json"
VIEW = "clients/pqc06-preview/preview.html"
SCOPE = "PQC06-INERT-PERSISTENT-CONTINUITY-TEST-NOT-A-CHAIN"
PHASES = ("create","advance-two","advance-three","reopen-final")
PHASE_VERSIONS = ((1,),(1,2),(2,3),(3,))
FIXTURE_COUNTS = (6,8,9,9)
FLOOR = 10_000_000_000
RECORD_KEYS = {"scope","rolloutStatus","storageVersion","commitHash","marker","registered","version","registrationSequence"}

def need(condition, message):
    if not condition:
        raise ValueError(message)

def digest(data):
    return hashlib.sha256(data).hexdigest()

def parse_manifest(raw):
    out={}
    for line in raw.decode("utf-8").splitlines():
        sha,sep,name=line.partition("  ")
        name=name.removeprefix("./")
        need(bool(sep and re.fullmatch(r"[a-f0-9]{64}",sha) and name and name not in out),"manifest entry invalid")
        out[name]=sha
    return out

def hashes(files):
    return {name:digest(raw) for name,raw in files.items()}

def fixed_input(root,name,sha):
    p=root/name
    need(p.is_file() and not p.is_symlink(),"missing input: "+name)
    need(p.stat().st_size<=16_000_000,"input size: "+name)
    raw=p.read_bytes()
    need(digest(raw)==sha,"input digest mismatch: "+name)
    return raw

def archive(raw,count):
    with zipfile.ZipFile(io.BytesIO(raw)) as z:
        infos=z.infolist();names=[i.filename for i in infos]
        need(len(names)==count+1 and len(set(names))==len(names),"archive member inventory")
        need(sum(i.file_size for i in infos)<=64_000_000 and all(not i.is_dir() for i in infos),"archive size/type")
        files={i.filename:z.read(i) for i in infos}
    archived=files.pop("SHA256SUMS")
    need(parse_manifest(archived)==hashes(files),"archive manifest mismatch")
    return files

def subset(files,prefix):
    return {n.removeprefix(prefix):v for n,v in files.items() if n.startswith(prefix)}

def reconstruct(bundles):
    need(len(bundles)==len(ARCHIVES),"archive stage count")
    sources=subset(bundles[0],"candidate-source/")
    need(len(sources)==ARCHIVES[0][3] and hashes(sources)==parse_manifest(bundles[0]["MERGED-SHA256SUMS"]),"base source manifest")
    for bundle,info in zip(bundles[1:],ARCHIVES[1:]):
        overlay=subset(bundle,"overlay/")
        changes=json.loads(bundle["overlay-preimages.json"])
        need(set(changes)==set(overlay),"overlay inventory")
        for n,b in overlay.items():
            before=digest(sources[n]) if n in sources else None
            need(changes[n]=={"before":before,"after":digest(b)},"overlay record differs: "+n)
        sources.update(overlay)
        need(len(sources)==info[3] and hashes(sources)==parse_manifest(bundle["MERGED-SHA256SUMS"]),"merged source manifest")
    return sources

def archived_counts(raw,expected):
    lines=raw.decode("utf-8").splitlines()
    result={}
    for key in ("tests","pass","fail","skipped"):
        matches=[l for l in lines if l.startswith("ℹ "+key+" ")]
        need(len(matches)==1,"test log count unavailable: "+key)
        result[key]=int(matches[0].rsplit(" ",1)[1])
    need(result=={"tests":expected,"pass":expected,"fail":0,"skipped":0},"archived test counts differ")
    return result

def recovery_records(bundle):
    raw=bundle["continuity-observations.json"]
    need(digest(raw)==SAMPLE_HASH,"archived observation digest")
    records=json.loads(raw)
    need(isinstance(records,list) and len(records)==6,"observation inventory")
    log_records=[]
    closed=[]
    for phase,versions,quantity in zip(PHASES,PHASE_VERSIONS,FIXTURE_COUNTS):
        log=bundle[phase+".stdout"].decode()
        need(log.count("--- PASS: TestPQC06StateContinuity")==1,"phase PASS absent: "+phase)
        phase_records=[json.loads(l.split("PQC06_CONTINUITY_OBSERVATION ",1)[1]) for l in log.splitlines() if "PQC06_CONTINUITY_OBSERVATION " in l]
        need(tuple(x["storageVersion"] for x in phase_records)==versions,"phase observations differ: "+phase)
        log_records.extend(phase_records)
        files=subset(bundle,"closed-fixture-files/"+phase+"/")
        need(len(files)==quantity and hashes(files)==json.loads(bundle[phase+".closed-manifest.json"]),"closed fixture manifest differs: "+phase)
        need(files["fixture-only.marker"]==b"LQC-PQC06-INERT-CONTINUITY-TEST\n","fixture scope marker")
        need(all(n=="fixture-only.marker" or n.startswith("data/pqc06-continuity-test-fixture.db/") for n in files),"closed fixture inventory")
        closed.append({"phase":phase,"files":quantity,"manifest_sha256":digest(bundle[phase+".closed-manifest.json"])})
    need(log_records==records,"archived Go observations differ")
    for i,(r,v) in enumerate(zip(records,(1,1,2,2,3,3))):
        need(isinstance(r,dict) and set(r)==RECORD_KEYS and r["scope"]==SCOPE and r["rolloutStatus"]=="MAINNET_NO_GO","observation scope")
        need(type(r["storageVersion"]) is int and r["storageVersion"]==v and r["marker"]=="checkpoint-"+str(v),"observation version/marker")
        need(isinstance(r["commitHash"],str) and bool(re.fullmatch(r"[a-f0-9]{64}",r["commitHash"])) and r["commitHash"]!="0"*64,"observation hash")
        need(r["registered"] is False and type(r["version"]) is int and type(r["registrationSequence"]) is int and r["version"]==r["registrationSequence"]==0,"not empty TEST wallet observation")
    need(all(records[i]==records[i+1] for i in (0,2,4)),"recovered observations differ")
    need(len({records[i]["commitHash"] for i in (0,2,4)})==3,"storage checkpoints not distinct")
    return raw,closed,[{"storage_version":records[i]["storageVersion"],"recorded_commit_hash":records[i]["commitHash"],"restored_record_matches":True} for i in (0,2,4)]

def review_summaries(recovery,client):
    r=json.loads(recovery["execution-result.json"])
    c=json.loads(client["execution-result.json"])
    need(r["scoped_result"]=="PASS" and r["mainnet"]=="NO-GO" and r["public_testnet"]=="NOT_RUN","recovery scope")
    need(r["actual_observations"]==6 and r["closed_recovery_copies"]==3 and r["isolated_processes"]==4 and r["actual_sdk_queries"]==12,"recovery summary")
    need(all(r["steps"][phase]["returncode"]==0 and r["steps"][phase]["guard"] is None for phase in (*PHASES,"app-compile","client-continuity-regression")),"recovery step summary")
    # Preserve limitations rather than silently treating the reconciled summary as a clean runner.
    need(r["initial_runner_exit_code"]==1 and r["temporary_cleanup_followup"]=="PASS" and r["test_binary_sha256"] is None and r["summary_reconciled_from_raw_logs"] is True,"recovery limitation record missing")
    need(c["scoped_result"]=="PASS" and c["mainnet"]=="NO-GO" and c["public_testnet"]=="NOT_RUN" and c["actual_browser"]=="NOT_RUN_LOCAL_ENGINE_MISSING" and c["core_build_rerun"] is False,"client scope/limitation")
    count=archived_counts(client["client-regression.stdout"],91)
    new=archived_counts(client["continuity-view-regression.stdout"],12)
    for k,want in (("client-regression",count),("continuity-view-regression",new)):
        need(c[k]=={"returncode":0,**want},"client summary differs: "+k)
    need(c["archived_actual_observations_verified"]==6 and c["merged_source_files"]==225 and c["sample_sha256"]==SAMPLE_HASH and c["html_sha256"]==HTML_HASH,"client evidence links")
    return {"archived_sdk_queries":12,"archived_client_tests":91,"archived_client_view_tests_subset":12,
            "archived_recovery_processes":4,"prior_runner_cleanup_error":True,
            "prior_runner_cleanup_followup":"PASS","prior_test_binary_sha256":"NOT_RECORDED",
            "actual_browser":"NOT_RUN","public_testnet":"NOT_RUN"}

def client_link(sources,raw,html):
    need(sources[SAMPLE]==raw and digest(raw)==SAMPLE_HASH,"client sample differs")
    need(html==sources[VIEW] and digest(html)==HTML_HASH,"client HTML differs")
    # The generated document embeds the exact JSON string as an ASCII JS literal.
    text=html.decode("utf-8")
    found=re.findall(r"const continuityRecords = ([^\n]+);\n",text)
    need(len(found)==1 and json.loads(found[0]).encode("utf-8")==raw,"embedded observation differs")
    return {"sample_sha256":digest(raw),"viewer_sha256":digest(html),"embedded_byte_match":True}

def evaluate(root):
    report={"schema":1,"scope":"LOCAL_TEST_ARCHIVED_RECOVERY_EVIDENCE_ONLY","status":"INCOMPLETE",
            "mainnet":"MAINNET_NO_GO","public_testnet":"NOT_RUN_NOT_READY",
            "record_authenticity":"NOT_VERIFIED","database_reopened_by_this_tool":False,
            "checks":{}}
    try:
        c=report["checks"];c["free_bytes_before"]=shutil.disk_usage(root).free
        need(c["free_bytes_before"]>=FLOOR,"workspace capacity below 10GB")
        bundles=[archive(fixed_input(root,n,h),count) for n,h,count,_ in ARCHIVES]
        html=fixed_input(root,HTML,HTML_HASH)
        c["archives"]=[{"name":n,"sha256":h,"manifest_entries":count} for n,h,count,_ in ARCHIVES]
        sources=reconstruct(bundles)
        c["source_files"]=len(sources)
        raw,closed,checkpoints=recovery_records(bundles[2])
        c["closed_fixture_catalog"]=closed
        c["closed_fixture_files"]=sum(f["files"] for f in closed)
        c["recorded_checkpoints"]=checkpoints
        c["historical_test_evidence"]=review_summaries(bundles[2],bundles[3])
        c["client_link"]=client_link(sources,raw,html)
        c["free_bytes_after"]=shutil.disk_usage(root).free
        need(c["free_bytes_after"]>=FLOOR,"workspace capacity below 10GB after check")
        report["status"]="MATCHED_ARCHIVED_RECORDS_ONLY"
    except (OSError,ValueError,KeyError,TypeError,RuntimeError,zipfile.BadZipFile) as exc:
        report["reason"]=str(exc)
    return report

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--workspace",required=True,type=Path)
    r=evaluate(parser.parse_args().workspace)
    print(json.dumps(r,indent=2,ensure_ascii=False))
    return 0 if r["status"]=="MATCHED_ARCHIVED_RECORDS_ONLY" else 1

if __name__=="__main__":
    sys.exit(main())
