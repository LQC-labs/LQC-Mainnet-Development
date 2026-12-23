// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// TEST-only replay of real prior Go restore observations. No node or DB access.
import assert from "node:assert/strict";
import {mkdtempSync,readFileSync,writeFileSync,rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {fileURLToPath} from "node:url";
import {createHash,webcrypto} from "node:crypto";
import {Script,createContext} from "node:vm";
import {recoveryContinuityReport} from "./recovery-continuity-report.mjs";
import {exportRecoveryReportBundle,recoveryReportBundleState} from "./recovery-report-comparison.mjs";
import {runRecoveryReportBundleCLI as cli} from "./recovery-report-bundle-cli.mjs";
import {checkRecoveryReportReceiptFiles} from "./recovery-report-receipt-view.mjs";
import {exportRecoveryReportBatchFiles,verifyRecoveryReportBatchFiles} from "./recovery-report-batch-view.mjs";
const fixture=new URL("./testdata/continuity-reports/full-run-20261220-reports.json",import.meta.url);
const cases=["draft","submitted","review","closed","cancelled","expired"];
const statuses=["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"];
const hash=raw=>createHash("sha256").update(raw).digest("hex");
const file=(raw,name)=>new File([raw],name,{type:"application/json"});
function batchView(){
  const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
  const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
  assert.equal(ids.length,new Set(ids).size);
  const el=Object.fromEntries(ids.map(id=>{
    const events=new Map();
    return [id,{textContent:"",value:"",files:[],dataset:{},addEventListener(n,fn){events.set(n,fn);},dispatch(n){return events.get(n)({preventDefault(){}});}}];
  }));
  new Script(html.match(/<script>([\s\S]*?)<\/script>/)[1]).runInContext(createContext({document:{getElementById:id=>el[id]},TextEncoder,TextDecoder,crypto:webcrypto}),{timeout:1000});
  const get=id=>el["reportbatch-"+id];
  function select(id,files){get(id).files=files;return get(id).dispatch("change");}
  return {get,select,generate:()=>get("generate").dispatch("click"),submit:()=>get("form").dispatch("submit"),clear:()=>get("clear").dispatch("click")};
}
export function verifyFreshFullRunReports(){
  const inputs=JSON.parse(readFileSync(fixture,"utf8"));
  assert.deepEqual(inputs.map(x=>x.case),cases);
  return inputs.map((x,i)=>{
    const r=JSON.parse(x.reportJSON),core=r.restored.core;
    assert.equal(core.request.status,statuses[i]);
    for(const key of ["sourceBefore","reopened","sourceAfter"])assert.deepEqual(r[key],r.restored);
    assert.equal(recoveryContinuityReport(x.reportJSON).kind,"ready");
    return {...x,status:statuses[i],version:core.storageVersion,commitHash:core.commitHash,reportSHA256:hash(x.reportJSON)};
  });
}
export async function replayFreshFullRunBatch(){
  const original=readFileSync(fixture),reports=verifyFreshFullRunReports();
  const tmp=mkdtempSync(join(tmpdir(),"pqc06-fresh-restore-"));
  try{
    const args=[],bundles=[],references=[],pairs=[];
    const paths=reports.map(x=>{const p=join(tmp,x.case+".json");writeFileSync(p,x.reportJSON,{flag:"wx"});return p;});
    for(const [i,left] of reports.entries())for(const [j,right] of reports.entries()){
      const name=left.case+"-"+right.case,p=join(tmp,name+"-bundle.json"),q=join(tmp,name+"-receipt.json");
      const raw=exportRecoveryReportBundle(left.reportJSON,right.reportJSON);
      assert.equal(recoveryReportBundleState(raw).kind,"ready");
      const receipt=await cli(["save",paths[i],paths[j],p]);
      assert.equal(readFileSync(p,"utf8"),raw);
      const r=JSON.parse(receipt);
      assert.equal(r.sha256,hash(raw));assert.equal(r.bytes,Buffer.byteLength(raw));
      const expected=i===j?"matched":left.version===right.version?"same-version-different":"different-version";
      assert.equal(r.comparison.kind,expected);
      assert.equal(r.comparison.left.hash,left.commitHash);
      assert.equal(r.comparison.right.hash,right.commitHash);
      writeFileSync(q,receipt,{flag:"wx"});
      assert.equal(await cli(["inspect",p]),receipt);
      assert.equal(await cli(["check-receipt",p,q]),receipt);
      const b=file(raw,name+"-bundle.json"),ref=file(receipt,name+"-receipt.json");
      assert.deepEqual(await checkRecoveryReportReceiptFiles(b,ref,webcrypto.subtle),r);
      bundles.push(b);references.push(ref);args.push(p,q);
      pairs.push({left:left.case,right:right.case,kind:expected,sha256:r.sha256});
    }
    const canonical=await cli(["check-batch",...args]),recordPath=join(tmp,"batch.json");
    assert.equal(await cli(["save-batch",recordPath,...args]),canonical);
    assert.equal(await cli(["check-batch-record",recordPath,...args]),canonical);
    assert.equal(readFileSync(recordPath,"utf8"),canonical);
    const record=JSON.parse(canonical);
    assert.equal(record.pairs,36);
    assert.deepEqual(record.counts,{matched:6,"same-version-different":6,"different-version":24});
    assert.equal(record.authority,"NO_AUTHORIZATION");assert.equal(record.rolloutStatus,"MAINNET_NO_GO");
    assert.equal(await exportRecoveryReportBatchFiles(bundles,references,webcrypto.subtle),canonical);
    assert.deepEqual(await verifyRecoveryReportBatchFiles(bundles,references,file(canonical,"batch.json"),webcrypto.subtle),record);
    const view=batchView();view.select("bundles",bundles);view.select("references",references);
    await view.generate();assert.equal(view.get("status").dataset.state,"generated");
    assert.equal(decodeURIComponent(view.get("download").href.split(",")[1]),canonical);
    view.select("record",[file(canonical,"batch.json")]);await view.submit();
    assert.equal(view.get("status").dataset.state,"ready");
    assert.equal(view.get("pairs").textContent,"36");
    for(const [k,n] of Object.entries(record.counts))assert.equal(view.get(k).textContent,String(n));
    assert.equal(view.get("rollout").textContent,"MAINNET NO-GO");
    const wrong=[...references.slice(0,-1),references[0]];
    await assert.rejects(exportRecoveryReportBatchFiles(bundles,wrong,webcrypto.subtle),e=>e.code==="pair"&&e.pair===36);
    view.select("references",wrong);await view.submit();
    assert.equal(view.get("status").dataset.state,"unavailable");assert.equal(view.get("pairs").textContent,"—");
    view.clear();assert.equal(view.get("status").dataset.state,"empty");
    assert.deepEqual(readFileSync(fixture),original);
    for(const [i,r] of reports.entries())assert.equal(readFileSync(paths[i],"utf8"),r.reportJSON);
    return {scope:"prior passing Go TEST reports to CLI and local client VM, not a live browser or new Go run",fixtureSHA256:hash(original),observations:reports.map(({reportJSON,...r})=>r),pairs,record,recordSHA256:hash(canonical),cliExact:true,clientExact:true,generatedHTMLVMExact:true,finalPairRejectedWithoutPartialResult:true,sourceReportsUnchanged:true};
  }finally{rmSync(tmp,{recursive:true,force:true});}
}
if(process.argv[1]===fileURLToPath(import.meta.url))console.log(JSON.stringify(await replayFreshFullRunBatch(),null,2));
