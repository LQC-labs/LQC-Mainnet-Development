// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync,writeFileSync,mkdtempSync,rmSync,existsSync,readdirSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {runRecoveryReportBundleCLI as run} from "./recovery-report-bundle-cli.mjs";
const read=name=>JSON.parse(readFileSync(new URL(name,import.meta.url),"utf8"));
const rows=read("./testdata/continuity-reports/sdk-generated-file-receipts.json");
const client=read("../../app/pqc05wallet/testdata/pqc06-client-comparison-bundles.json");
const go=read("./testdata/continuity-reports/sdk-generated-comparison-bundles.json");
const reports=new Map([...client.map(x=>["client/"+x.leftCase+"_"+x.rightCase,x.bundle]),...go.map(x=>["go/"+x.test.split("/").at(-1),x.bundle])]);
const temp=async fn=>{const root=mkdtempSync(join(tmpdir(),"pqc06-batch-record-"));try{return await fn(root);}finally{rmSync(root,{recursive:true,force:true});}};
function setup(root,selected){
 const paths=[],originals=new Map();
 selected.forEach((x,i)=>{
  const raw=reports.get(x.test.split("/").slice(1).join("/"));assert(raw);
  for(const [name,value] of [[`${i}-bundle.json`,raw],[`${i}-receipt.json`,JSON.stringify(x.receipt)]]){
   const p=join(root,name);writeFileSync(p,value,{flag:"wx"});paths.push(p);originals.set(p,value);
  }
 });
 return {paths,unchanged:()=>{for(const [p,v] of originals)assert.equal(readFileSync(p,"utf8"),v);}};
}
for(const n of [1,64])test(`canonical batch record roundtrip, ${n} pairs`,async()=>temp(async root=>{
 const {paths,unchanged}=setup(root,rows.slice(0,n)),out=join(root,"record.json");
 const expected=await run(["check-batch",...paths]);const saved=await run(["save-batch",out,...paths]);
 assert.equal(saved,expected);assert.equal(readFileSync(out,"utf8"),expected);
 assert.equal(await run(["check-batch-record",out,...paths]),expected);
 writeFileSync(out,expected+"\n");assert.equal(await run(["check-batch-record",out,...paths]),expected);unchanged();
}));
test("existing outputs and source files remain unchanged",async()=>temp(async root=>{
 const {paths,unchanged}=setup(root,rows.slice(0,2)),out=join(root,"record.json");
 writeFileSync(out,"keep");
 for(const target of [out,...paths])await assert.rejects(run(["save-batch",target,...paths]));
 assert.equal(readFileSync(out,"utf8"),"keep");unchanged();assert.equal(readdirSync(root).length,5);
}));
test("failed batch does not publish record",async()=>temp(async root=>{
 const {paths,unchanged}=setup(root,rows.slice(0,2)),out=join(root,"record.json");
 for(const invalid of [[],paths.slice(0,3),[...paths.slice(0,3),join(root,"missing.json")]]){
  await assert.rejects(run(["save-batch",out,...invalid]));assert.equal(existsSync(out),false);
 }
 unchanged();assert.equal(readdirSync(root).length,4);
}));
test("saved batch must match current supplied input order and count",async()=>temp(async root=>{
 const {paths,unchanged}=setup(root,[rows[0],rows[20]]),out=join(root,"record.json");
 const expected=await run(["save-batch",out,...paths]);
 for(const other of [paths.slice(0,2),[...paths.slice(2),...paths.slice(0,2)],[...paths.slice(0,2),...paths.slice(0,2)]])await assert.rejects(run(["check-batch-record",out,...other]));
 assert.equal(readFileSync(out,"utf8"),expected);unchanged();
}));
test("invalid or modified saved summary is rejected without writes",async()=>temp(async root=>{
 const {paths,unchanged}=setup(root,rows.slice(0,2)),out=join(root,"record.json");
 const expected=await run(["check-batch",...paths]);
 for(const record of [expected+" ","\ufeff"+expected,JSON.stringify({...JSON.parse(expected),pairs:3}),"{}",Buffer.alloc(64*16384+4097,65)]){
  writeFileSync(out,record);const before=readFileSync(out);await assert.rejects(run(["check-batch-record",out,...paths]));assert.deepEqual(readFileSync(out),before);
 }
 unchanged();
}));
test("simultaneous saves have exactly one winner",async()=>temp(async root=>{
 const {paths,unchanged}=setup(root,[rows[0],rows[20]]),out=join(root,"record.json");
 const groups=[paths.slice(0,2),paths.slice(2)];const results=await Promise.allSettled(groups.map(p=>run(["save-batch",out,...p])));
 const winner=results.findIndex(r=>r.status==="fulfilled");assert.equal(results.filter(r=>r.status==="fulfilled").length,1);
 assert.equal(await run(["check-batch-record",out,...groups[winner]]),results[winner].value);unchanged();assert.equal(readdirSync(root).length,5);
}));
