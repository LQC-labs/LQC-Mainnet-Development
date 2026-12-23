// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync,writeFileSync,mkdtempSync,rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {runRecoveryReportBundleCLI as run} from "./recovery-report-bundle-cli.mjs";
const read=name=>JSON.parse(readFileSync(new URL(name,import.meta.url),"utf8"));
const go=read("./testdata/continuity-reports/sdk-generated-file-receipts.json");
const a=read("../../app/pqc05wallet/testdata/pqc06-client-comparison-bundles.json");
const b=read("./testdata/continuity-reports/sdk-generated-comparison-bundles.json");
const reports=new Map([...a.map(x=>["client/"+x.leftCase+"_"+x.rightCase,x.bundle]),...b.map(x=>["go/"+x.test.split("/").at(-1),x.bundle])]);
assert.equal(go.length,72);assert.equal(reports.size,72);
const temp=async fn=>{
 const root=mkdtempSync(join(tmpdir(),"pqc06-batch-test-"));
 try{return await fn(root);}finally{rmSync(root,{recursive:true,force:true});}
};
function build(root,rows){
 const paths=[],originals=new Map();
 rows.forEach((row,i)=>{
  const key=row.test.split("/").slice(1).join("/"),raw=reports.get(key);
  assert(raw);
  const p=join(root,i+"-bundle.json"),r=join(root,i+"-receipt.json");
  for(const [path,contents] of [[p,raw],[r,JSON.stringify(row.receipt)]]){
   writeFileSync(path,contents,{flag:"wx"});originals.set(path,contents);
  }
  paths.push(p,r);
 });
 return {paths,originals};
}
function checkSummary(x,rows){
 assert.equal(x.schema,"PQC06-TEST-BUNDLE-BATCH-V1");
 assert.equal(x.scope,"PQC06-SUPPLIED-LOCAL-TEST-FILE-PAIRS-NOT-A-CHAIN");
 assert.equal(x.authority,"NO_AUTHORIZATION");
 assert.equal(x.rolloutStatus,"MAINNET_NO_GO");
 assert.equal(x.pairs,rows.length);
 const counts={matched:0,"same-version-different":0,"different-version":0};
 rows.forEach(r=>counts[r.receipt.comparison.kind]++);
 assert.deepEqual(x.counts,counts);
 assert.equal(x.totalBytes,rows.reduce((n,row)=>n+row.receipt.bytes,0));
 assert.deepEqual(x.rows,rows.map((row,i)=>({index:i+1,receipt:row.receipt})));
}
for(const kind of ["client","go"])test("complete actual SDK receipt batch: "+kind,async()=>temp(async root=>{
 const rows=go.filter(x=>x.test.split("/")[1]===kind);
 assert.equal(rows.length,36);
 const {paths,originals}=build(root,rows);
 const result=await run(["check-batch",...paths]);
 checkSummary(JSON.parse(result),rows);
 assert.equal(await run(["check-batch",...paths]),result);
 for(const [p,v] of originals)assert.equal(readFileSync(p,"utf8"),v);
}));
test("one pair and exact 64 pair limit including repeated entries",async()=>temp(async root=>{
 const rows=go.slice(0,64),{paths}=build(root,rows);
 checkSummary(JSON.parse(await run(["check-batch",...paths])),rows);
 checkSummary(JSON.parse(await run(["check-batch",...paths.slice(0,2)])),rows.slice(0,1));
 checkSummary(JSON.parse(await run(["check-batch",...paths.slice(0,2),...paths.slice(0,2)])),[rows[0],rows[0]]);
 await assert.rejects(run(["check-batch",...paths,...paths.slice(0,2)]));
}));
test("odd, zero or excessive pair count rejected before file access",async()=>{
 for(const paths of [[],["missing"],Array(130).fill("missing")])await assert.rejects(run(["check-batch",...paths]),/1 to 64/);
});
test("bad last pair rejects whole batch; all source files remain unchanged",async()=>temp(async root=>{
 const {paths,originals}=build(root,go.slice(0,3));
 await assert.rejects(run(["check-batch",...paths.slice(0,5),paths[1]]));
 await assert.rejects(run(["check-batch",...paths.slice(0,5),join(root,"missing.json")]));
 for(const [p,v] of originals)assert.equal(readFileSync(p,"utf8"),v);
}));
test("ordered rows follow explicit input order",async()=>temp(async root=>{
 const rows=[go[20],go[0],go[10]],{paths}=build(root,rows);
 checkSummary(JSON.parse(await run(["check-batch",...paths])),rows);
}));
