// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync,writeFileSync,mkdtempSync,rmSync,existsSync,readdirSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {createHash} from "node:crypto";
import {runRecoveryReportBundleCLI as run} from "./recovery-report-bundle-cli.mjs";
const fixture=JSON.parse(readFileSync(new URL("./testdata/continuity-reports/full-run-20261220-reports.json",import.meta.url),"utf8"));
const reference=readFileSync(new URL("./testdata/continuity-reports/full-run-20261220-batch.json",import.meta.url),"utf8");
const sha=raw=>createHash("sha256").update(raw).digest("hex");
async function setup(fn){
 const dir=mkdtempSync(join(tmpdir(),"pqc06-restore-set-test-"));
 try{
  const inputs=fixture.map(x=>{const p=join(dir,x.case+".json");writeFileSync(p,x.reportJSON,{flag:"wx"});return p;});
  const ref=join(dir,"reference.json"),out=join(dir,"restore-set.json");
  writeFileSync(ref,reference,{flag:"wx"});
  const before=[...inputs,ref].map(p=>[p,readFileSync(p)]);
  await fn({dir,inputs,ref,out});
  for(const [p,bytes] of before)assert.deepEqual(readFileSync(p),bytes);
 }finally{rmSync(dir,{recursive:true,force:true});}
}
const save=(out,ref,inputs)=>run(["save-restore-set",out,ref,...inputs]);
const check=(out,ref)=>run(["check-restore-set",out,ref]);
test("six real restored states produce one deterministic TEST handoff",()=>setup(async({dir,inputs,ref,out})=>{
 const summary=JSON.parse(await save(out,ref,inputs));
 const bytes=readFileSync(out),pkg=JSON.parse(bytes);
 assert.equal(summary.reports,6);assert.equal(summary.pairs,36);
 assert.equal(summary.sha256,sha(bytes));assert.equal(summary.batchSHA256,sha(reference));
 assert.equal(summary.bytes,bytes.length);
 assert.deepEqual(summary.counts,{matched:6,"same-version-different":6,"different-version":24});
 assert.equal(summary.authority,"NO_AUTHORIZATION");assert.equal(summary.rolloutStatus,"MAINNET_NO_GO");
 assert.equal(pkg.batchRecordJSON,reference);
 assert.deepEqual(pkg.reports.map(x=>x.reportJSON),fixture.map(x=>x.reportJSON));
 assert.deepEqual(JSON.parse(await check(out,ref)),summary);
 const other=join(dir,"reordered.json");
 assert.deepEqual(JSON.parse(await save(other,ref,inputs.slice().reverse())),summary);
 assert.deepEqual(readFileSync(other),bytes);
}));
test("one missing or duplicate restore state never creates a file",()=>setup(async({inputs,ref,out})=>{
 for(const list of [inputs.slice(0,5),[...inputs,inputs[0]],[...inputs.slice(0,5),inputs[0]]]){
  await assert.rejects(save(out,ref,list));assert(!existsSync(out));
 }
}));
test("independent reference required before saving or checking",()=>setup(async({dir,inputs,ref,out})=>{
 await save(out,ref,inputs);const original=readFileSync(out),bad=join(dir,"bad.json");
 const newOutput=join(dir,"new.json");
 for(const raw of ["{}",reference+" ",JSON.stringify({...JSON.parse(reference),pairs:35})]){
  writeFileSync(bad,raw);
  await assert.rejects(save(newOutput,bad,inputs));assert(!existsSync(newOutput));
  await assert.rejects(check(out,bad));assert.deepEqual(readFileSync(out),original);
 }
 await assert.rejects(check(out,join(dir,"missing.json")));
}));
test("noncanonical or incomplete stored handoff is rejected without writes",()=>setup(async({dir,inputs,ref,out})=>{
 await save(out,ref,inputs);const raw=readFileSync(out,"utf8"),pkg=JSON.parse(raw),bad=join(dir,"bad-set.json");
 const cases=[raw+"\n",JSON.stringify({...pkg,note:"unknown"}),JSON.stringify({...pkg,reports:pkg.reports.slice().reverse()}),
 JSON.stringify({...pkg,reports:pkg.reports.slice(0,5)}),JSON.stringify({...pkg,reports:pkg.reports.map((x,i)=>i===0?{...x,status:"EXPIRED"}:x)}),
 JSON.stringify({...pkg,batchRecordJSON:"{}"}),JSON.stringify({...pkg,reports:pkg.reports.map((x,i)=>i===5?{...x,reportJSON:x.reportJSON+" "}:x)}),
 raw.replace('"schema":','"schema":"unknown","schema":')];
 for(const altered of cases){
  writeFileSync(bad,altered);await assert.rejects(check(bad,ref));assert.equal(readFileSync(bad,"utf8"),altered);
 }
 assert.equal(readFileSync(out,"utf8"),raw);
}));
test("existing source and destination cannot be replaced",()=>setup(async({inputs,ref,out})=>{
 await save(out,ref,inputs);const bytes=readFileSync(out);
 for(const target of [out,ref,...inputs])await assert.rejects(save(target,ref,inputs));
 assert.deepEqual(readFileSync(out),bytes);
}));
test("simultaneous saves publish exactly one complete handoff",()=>setup(async({dir,inputs,ref,out})=>{
 const a=await Promise.allSettled([save(out,ref,inputs),save(out,ref,inputs.slice().reverse())]);
 assert.equal(a.filter(x=>x.status==="fulfilled").length,1);
 assert.equal(await check(out,ref),a.find(x=>x.status==="fulfilled").value);
 assert.equal(readdirSync(dir).length,8);
}));
test("one LF on independent reference accepted without changing canonical output",()=>setup(async({dir,inputs,ref,out})=>{
 const other=join(dir,"reference-lf.json");writeFileSync(other,reference+"\n");
 const summary=await save(out,other,inputs);
 assert.equal(await check(out,ref),summary);
 assert.equal(await check(out,other),summary);
}));
test("bounded input rejects invalid encoding and oversize reports",()=>setup(async({dir,inputs,ref,out})=>{
 const invalid=join(dir,"invalid.json");
 for(const raw of [Buffer.from([0xff]),Buffer.alloc(16385,65),Buffer.from("\ufeff"+fixture[5].reportJSON)]){
  writeFileSync(invalid,raw);await assert.rejects(save(out,ref,[...inputs.slice(0,5),invalid]));assert(!existsSync(out));
 }
}));
test("CLI requires fresh set and batch recheck before matching stored summary",()=>setup(async({dir,inputs,ref,out})=>{
 const expected=await save(out,ref,inputs),stored=join(dir,"summary.json");
 for(const raw of [expected,expected+"\n"]){
  writeFileSync(stored,raw);
  assert.equal(await run(["check-restore-set-summary",out,ref,stored]),expected);
  assert.equal(readFileSync(stored,"utf8"),raw);
 }
 for(const args of [["check-restore-set-summary",out,ref],["check-restore-set-summary",out,ref,stored,"extra"],["check-restore-set-summary",out,join(dir,"missing-ref.json"),stored],["check-restore-set-summary",join(dir,"missing-set.json"),ref,stored],["check-restore-set-summary",out,ref,join(dir,"missing-summary.json")]])
  await assert.rejects(run(args));
}));
test("CLI stored summary mismatches or malformed inputs produce no verified result",()=>setup(async({dir,inputs,ref,out})=>{
 const expected=await save(out,ref,inputs),stored=join(dir,"summary.json");
 const original=readFileSync(out),parsed=JSON.parse(expected);
 for(const raw of [expected+" ",expected+"\n\n","\ufeff"+expected,Buffer.from([0xff]),Buffer.alloc(4097),JSON.stringify({...parsed,rolloutStatus:"OTHER"}),JSON.stringify({...parsed,bytes:0}),expected.replace('"schema":','"schema":"other","schema":')]){
  writeFileSync(stored,raw);await assert.rejects(run(["check-restore-set-summary",out,ref,stored]));
  assert.deepEqual(readFileSync(stored),Buffer.from(raw));assert.deepEqual(readFileSync(out),original);
 }
}));
