// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync,writeFileSync,mkdtempSync,rmSync,existsSync,readdirSync,linkSync,symlinkSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {fileURLToPath} from "node:url";
import {createHash} from "node:crypto";
import {runRecoveryReportBundleCLI as run} from "./recovery-report-bundle-cli.mjs";
const file=name=>fileURLToPath(new URL(name,import.meta.url));
const dir="./testdata/continuity-reports/";
const expected=JSON.parse(readFileSync(file(dir+"sdk-comparison-pairs.json"),"utf8"));
const previous=JSON.parse(readFileSync(file(dir+"sdk-generated-comparison-bundles.json"),"utf8"));
const path=k=>file(dir+k+".json");
const hash=bytes=>createHash("sha256").update(bytes).digest("hex");
const temp=async fn=>{
 const root=mkdtempSync(join(tmpdir(),"pqc06-save-test-"));
 try{return await fn(root);}finally{rmSync(root,{recursive:true,force:true});}
};
function check(r,bytes,comparison){
 assert.equal(r.schema,"PQC06-TEST-BUNDLE-FILE-RECEIPT-V1");
 assert.equal(r.scope,"PQC06-LOCAL-TEST-FILE-RECHECK-NOT-A-CHAIN");
 assert.equal(r.sha256,hash(bytes));assert.equal(r.bytes,bytes.length);
 assert.deepEqual(r.comparison,comparison);
 assert.equal(r.authority,"NO_AUTHORIZATION");assert.equal(r.rolloutStatus,"MAINNET_NO_GO");
}
for(const x of expected)test("save and inspect new local file: "+x.leftCase+" / "+x.rightCase,async()=>temp(async root=>{
 const l=path(x.leftCase),r=path(x.rightCase),out=join(root,"comparison.json");
 const left=readFileSync(l),right=readFileSync(r);
 const saved=JSON.parse(await run(["save",l,r,out])),bytes=readFileSync(out);
 const stored=JSON.parse(bytes);
 assert.equal(stored.leftReportJSON,left.toString("utf8"));
 assert.equal(stored.rightReportJSON,right.toString("utf8"));
 check(saved,bytes,x.result);
 assert.deepEqual(JSON.parse(await run(["inspect",out])),saved);
 assert.deepEqual(JSON.parse(await run(["verify",out])),x.result);
 assert.deepEqual(readFileSync(l),left);assert.deepEqual(readFileSync(r),right);
 await assert.rejects(run(["save",l,r,out]));
 assert.deepEqual(readFileSync(out),bytes);assert.deepEqual(readdirSync(root),["comparison.json"]);
}));
test("inspect byte receipt changes with harmless formatting but comparison does not",async()=>temp(async root=>{
 const b=previous[0].bundle,p=join(root,"go.json");
 const comparison=JSON.parse(JSON.parse(b).comparisonJSON);
 writeFileSync(p,b);
 const a=JSON.parse(await run(["inspect",p]));check(a,Buffer.from(b),comparison);
 writeFileSync(p,b+"\n ");
 const c=JSON.parse(await run(["inspect",p]));check(c,Buffer.from(b+"\n "),comparison);
 assert.notEqual(a.sha256,c.sha256);assert.deepEqual(a.comparison,c.comparison);
}));
test("existing source, alias, symlink and unrelated destination are preserved",async()=>temp(async root=>{
 const l=join(root,"left.json"),r=join(root,"right.json"),h=join(root,"hard.json"),s=join(root,"symbolic.json"),o=join(root,"existing.json");
 const a=readFileSync(path("draft")),b=readFileSync(path("submitted"));
 writeFileSync(l,a);writeFileSync(r,b);linkSync(l,h);symlinkSync(o,s);writeFileSync(o,"keep");
 for(const dest of [l,r,h,s,o])await assert.rejects(run(["save",l,r,dest]));
 assert.deepEqual(readFileSync(l),a);assert.deepEqual(readFileSync(r),b);
 assert.deepEqual(readFileSync(h),a);assert.equal(readFileSync(o,"utf8"),"keep");
 assert.deepEqual(readdirSync(root).sort(),["existing.json","hard.json","left.json","right.json","symbolic.json"]);
}));
test("invalid reports do not create destination, missing parent does not alter inputs",async()=>temp(async root=>{
 const l=join(root,"bad.json"),out=join(root,"new.json");writeFileSync(l,"{}");
 await assert.rejects(run(["save",l,path("draft"),out]));
 assert.equal(existsSync(out),false);assert.equal(readFileSync(l,"utf8"),"{}");
 await assert.rejects(run(["save",path("draft"),path("submitted"),join(root,"missing","new.json")]));
 assert.deepEqual(readdirSync(root),["bad.json"]);
}));
test("invalid bundle does not yield any receipt",async()=>temp(async root=>{
 const p=join(root,"invalid.json"),b=JSON.parse(previous[0].bundle);
 b.comparisonJSON=JSON.stringify({...JSON.parse(b.comparisonJSON),authority:"OTHER"});
 writeFileSync(p,JSON.stringify(b));
 await assert.rejects(run(["inspect",p]));
}));
test("two simultaneous saves never overwrite winner",async()=>temp(async root=>{
 const out=join(root,"comparison.json");
 const results=await Promise.allSettled([run(["save",path("draft"),path("submitted"),out]),run(["save",path("cancelled"),path("expired"),out])]);
 assert.equal(results.filter(x=>x.status==="fulfilled").length,1);
 const winner=JSON.parse(results.find(x=>x.status==="fulfilled").value);
 assert.deepEqual(JSON.parse(await run(["inspect",out])),winner);
 assert.deepEqual(readdirSync(root),["comparison.json"]);
}));
