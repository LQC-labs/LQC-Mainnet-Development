// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync,writeFileSync,mkdtempSync,rmSync,copyFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {fileURLToPath} from "node:url";
import {createHash} from "node:crypto";
import {runRecoveryReportBundleCLI as run} from "./recovery-report-bundle-cli.mjs";
const f=name=>fileURLToPath(new URL("./testdata/continuity-reports/"+name,import.meta.url));
const expected=JSON.parse(readFileSync(f("sdk-comparison-pairs.json"),"utf8"));
const go=JSON.parse(readFileSync(f("sdk-generated-comparison-bundles.json"),"utf8"));
const temp=async fn=>{
 const root=mkdtempSync(join(tmpdir(),"pqc06-receipt-test-"));
 try{return await fn(root);}finally{rmSync(root,{recursive:true,force:true});}
};
const digest=b=>createHash("sha256").update(b).digest("hex");
for(const x of expected)test("receipt checks restored copy: "+x.leftCase+" / "+x.rightCase,async()=>temp(async root=>{
 const orig=join(root,"original.json"),copy=join(root,"restored.json"),ref=join(root,"receipt.json");
 const r=await run(["save",f(x.leftCase+".json"),f(x.rightCase+".json"),orig]);
 const before=readFileSync(orig);
 writeFileSync(ref,r+"\n");copyFileSync(orig,copy);
 const actual=JSON.parse(await run(["check-receipt",copy,ref]));
 assert.deepEqual(actual,JSON.parse(r));
 assert.equal(actual.sha256,digest(before));assert.deepEqual(actual.comparison,x.result);
 assert.deepEqual(readFileSync(orig),before);assert.deepEqual(readFileSync(copy),before);
 assert.equal(readFileSync(ref,"utf8"),r+"\n");
 // Semantically equivalent bytes do not satisfy the original fingerprint.
 writeFileSync(copy,Buffer.concat([before,Buffer.from("\n")]));
 assert.deepEqual(JSON.parse(await run(["verify",copy])),x.result);
 await assert.rejects(run(["check-receipt",copy,ref]));
 assert.deepEqual(readFileSync(orig),before);assert.equal(readFileSync(ref,"utf8"),r+"\n");
}));
for(const row of go)test("receipt checks prior actual Go bundle: "+row.test.split("/").at(-1),async()=>temp(async root=>{
 const p=join(root,"go.json"),r=join(root,"receipt.json");
 writeFileSync(p,row.bundle);
 const result=await run(["inspect",p]);writeFileSync(r,result);
 assert.equal(await run(["check-receipt",p,r]),result);
 assert.equal(JSON.parse(result).sha256,digest(Buffer.from(row.bundle)));
}));
test("receipt field order and exact byte bound supported",async()=>temp(async root=>{
 const p=join(root,"go.json"),r=join(root,"receipt.json");writeFileSync(p,go[0].bundle);
 const result=JSON.parse(await run(["inspect",p]));
 const formatted=JSON.stringify(Object.fromEntries(Object.entries(result).reverse()),null,2);
 writeFileSync(r,formatted+" ".repeat(16384-Buffer.byteLength(formatted)));
 assert.deepEqual(JSON.parse(await run(["check-receipt",p,r])),result);
 writeFileSync(r,formatted+" ".repeat(16385-Buffer.byteLength(formatted)));
 await assert.rejects(run(["check-receipt",p,r]));
}));
test("receipt inconsistency or invalid format fails without altering files",async()=>temp(async root=>{
 const p=join(root,"source.json"),r=join(root,"receipt.json");writeFileSync(p,go[0].bundle);
 const canonical=await run(["inspect",p]),obj=JSON.parse(canonical);
 const invalid=[
  JSON.stringify({...obj,sha256:"0".repeat(64)}),
  JSON.stringify({...obj,bytes:obj.bytes+1}),
  JSON.stringify({...obj,authority:"OTHER"}),
  JSON.stringify({...obj,rolloutStatus:"OTHER"}),
  JSON.stringify({...obj,schema:"OTHER"}),
  JSON.stringify({...obj,scope:"OTHER"}),
  JSON.stringify({...obj,comparison:{...obj.comparison,kind:"OTHER"}}),
  JSON.stringify({...obj,extra:true}),
  canonical.replace('"schema":','"schema":"OTHER","schema":'),
  canonical.replace('"revision":0','"revision":0.0'),
  "{", "", "\ufeff"+canonical, Buffer.from([0xff]),
 ];
 for(const raw of invalid){
  const expected=Buffer.isBuffer(raw)?raw:Buffer.from(raw);writeFileSync(r,expected);
  await assert.rejects(run(["check-receipt",p,r]));
  assert.deepEqual(readFileSync(r),expected);assert.equal(readFileSync(p,"utf8"),go[0].bundle);
 }
 await assert.rejects(run(["check-receipt",p,root]));
}));
test("receipt from different valid bundle is not accepted",async()=>temp(async root=>{
 const a=join(root,"a.json"),b=join(root,"b.json"),r=join(root,"receipt.json");
 writeFileSync(a,go[0].bundle);writeFileSync(b,go[1].bundle);
 writeFileSync(r,await run(["inspect",a]));
 await assert.rejects(run(["check-receipt",b,r]));
}));
