// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Offline TEST fixture benchmark. No browser, live DB, nodes or network.
import assert from "node:assert/strict";
import {readFileSync,writeFileSync,mkdtempSync,rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {webcrypto,createHash} from "node:crypto";
import {performance} from "node:perf_hooks";
import {verifyRecoveryReportBatchFiles} from "./recovery-report-batch-view.mjs";
import {runRecoveryReportBundleCLI} from "./recovery-report-bundle-cli.mjs";
const read=name=>JSON.parse(readFileSync(new URL(name,import.meta.url),"utf8"));
const rows=read("./testdata/continuity-reports/sdk-generated-file-receipts.json"),records=read("./testdata/continuity-reports/sdk-generated-batch-records.json");
const client=read("../../app/pqc05wallet/testdata/pqc06-client-comparison-bundles.json"),sdk=read("./testdata/continuity-reports/sdk-generated-comparison-bundles.json");
const reports=new Map([...client.map(x=>["client/"+x.leftCase+"_"+x.rightCase,x.bundle]),...sdk.map(x=>["go/"+x.test.split("/").at(-1),x.bundle])]);
assert.equal(rows.length,72);assert.equal(reports.size,72);
const sha=x=>createHash("sha256").update(x).digest("hex");
const root=mkdtempSync(join(tmpdir(),"pqc06-batch-measure-"));
const groups={one:[rows[0]],client:rows.filter(r=>r.test.split("/")[1]==="client"),go:rows.filter(r=>r.test.split("/")[1]==="go"),max:rows.slice(0,64)};
const rounds=12,warmups=2,results=[],preserved=new Map();
function put(name,raw){const p=join(root,name);writeFileSync(p,raw,{flag:"wx"});preserved.set(p,sha(raw));return p;}
function stats(samples){const s=samples.slice().sort((a,b)=>a-b);return {min_ms:s[0],median_ms:(s[5]+s[6])/2,p95_ms:s[Math.ceil(0.95*s.length)-1],max_ms:s.at(-1),samples_ms:samples};}
try {
 for(const [group,selected] of Object.entries(groups)){
  const pairs=[],bundles=[],references=[];
  for(const [i,row] of selected.entries()){
   const raw=reports.get(row.test.split("/").slice(1).join("/")),ref=JSON.stringify(row.receipt);assert(raw);
   pairs.push(put(`${group}-${i}-bundle.json`,raw),put(`${group}-${i}-receipt.json`,ref));
   bundles.push(new File([raw],`${i}-bundle.json`));references.push(new File([ref],`${i}-receipt.json`));
  }
  const record=records[group],path=put(`${group}-record.json`,record),recordFile=new File([record],"record.json");
  const cli=()=>runRecoveryReportBundleCLI(["check-batch-record",path,...pairs]);
  const viewer=async()=>JSON.stringify(await verifyRecoveryReportBatchFiles(bundles,references,recordFile,webcrypto.subtle));
  for(let i=0;i<warmups;i++){assert.equal(await cli(),record);assert.equal(await viewer(),record);}
  const times={cli:[],viewer:[]};
  // Alternate execution order to reduce systematic warm-cache bias.
  for(let i=0;i<rounds;i++)for(const [name,fn] of (i%2===0?[["cli",cli],["viewer",viewer]]:[["viewer",viewer],["cli",cli]])){
   const start=performance.now(),out=await fn();times[name].push(performance.now()-start);assert.equal(out,record);
  }
  results.push({group,pairs:selected.length,bundle_bytes:JSON.parse(record).totalBytes,record_bytes:Buffer.byteLength(record),record_sha256:sha(record),cli_in_process:stats(times.cli),node_file_webcrypto:stats(times.viewer),verified_measured_runs:rounds*2,verified_warmups:warmups*2});
 }
 for(const [path,hash] of preserved)assert.equal(sha(readFileSync(path)),hash);
 console.log(JSON.stringify({scope:"isolated Node TEST fixture measurements; CLI function in-process; no browser/RPC/Go benchmark",node:process.version,platform:process.platform,arch:process.arch,rounds,warmups,results,input_files_preserved:preserved.size,authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO",status:"PASS"},null,2));
}finally{rmSync(root,{recursive:true,force:true});}
