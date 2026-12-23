// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync,writeFileSync,mkdtempSync,rmSync,symlinkSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {fileURLToPath} from "node:url";
import {runRecoveryReportBundleCLI} from "./recovery-report-bundle-cli.mjs";

const file=name=>fileURLToPath(new URL(name,import.meta.url));
const cases=["draft","submitted","review","closed","cancelled","expired"];
const files=Object.fromEntries(cases.map(k=>[k,file("./testdata/continuity-reports/"+k+".json")]));
const actual=JSON.parse(readFileSync(file("./testdata/continuity-reports/sdk-generated-comparison-bundles.json"),"utf8"));
const expected=JSON.parse(readFileSync(file("./testdata/continuity-reports/sdk-comparison-pairs.json"),"utf8"));
assert.equal(actual.length,36);assert.equal(expected.length,36);
const snapshots=Object.fromEntries(cases.map(k=>[k,readFileSync(files[k])]));
const temp=async fn=>{
  const dir=mkdtempSync(join(tmpdir(),"pqc06-bundle-file-test-"));
  try{return await fn(dir);}finally{rmSync(dir,{recursive:true,force:true});}
};
for(const x of expected)test("CLI local export and verify: "+x.leftCase+" / "+x.rightCase,async()=>{
  const raw=await runRecoveryReportBundleCLI(["export",files[x.leftCase],files[x.rightCase]]);
  const b=JSON.parse(raw);
  assert.equal(b.leftReportJSON,snapshots[x.leftCase].toString("utf8"));
  assert.equal(b.rightReportJSON,snapshots[x.rightCase].toString("utf8"));
  assert.deepEqual(JSON.parse(b.comparisonJSON),x.result);
  const second=await runRecoveryReportBundleCLI(["export",files[x.leftCase],files[x.rightCase]]);
  assert.equal(raw,second);
  await temp(async dir=>{
    const path=join(dir,"bundle.json");writeFileSync(path,raw,{flag:"wx"});
    assert.deepEqual(JSON.parse(await runRecoveryReportBundleCLI(["verify",path])),x.result);
    assert.equal(readFileSync(path,"utf8"),raw);
  });
  for(const k of [x.leftCase,x.rightCase])assert.deepEqual(readFileSync(files[k]),snapshots[k]);
});
for(const row of actual)test("CLI verify actual Go exported bundle: "+row.test.split("/").at(-1),async()=>{
  const key=row.test.split("/").at(-1);
  const pair=expected.find(x=>x.leftCase+"_"+x.rightCase===key);
  assert(pair);
  await temp(async dir=>{
    const path=join(dir,"go-bundle.json");writeFileSync(path,row.bundle,{flag:"wx"});
    const result=await runRecoveryReportBundleCLI(["verify",path]);
    assert.deepEqual(JSON.parse(result),pair.result);
    assert.equal(readFileSync(path,"utf8"),row.bundle);
  });
});
test("max source lengths and exact outer bound are accepted",async()=>temp(async dir=>{
  const left=join(dir,"left.json"),right=join(dir,"right.json"),bundle=join(dir,"bundle.json");
  const pad=(raw,ch,max)=>raw.toString("utf8")+ch.repeat(max-raw.length);
  writeFileSync(left,pad(snapshots.draft,"\n",16384));
  writeFileSync(right,pad(snapshots.submitted,"\t",16384));
  const result=await runRecoveryReportBundleCLI(["export",left,right]);
  assert(Buffer.byteLength(result)<=73728);
  writeFileSync(bundle,result+" ".repeat(73728-Buffer.byteLength(result)));
  assert.deepEqual(JSON.parse(await runRecoveryReportBundleCLI(["verify",bundle])),
    expected.find(x=>x.leftCase==="draft"&&x.rightCase==="submitted").result);
}));
test("empty, invalid UTF8, BOM, malformed, oversize and non-file input rejected",async()=>temp(async dir=>{
  const inputs=[Buffer.alloc(0),Buffer.from([0xff]),Buffer.concat([Buffer.from([0xef,0xbb,0xbf]),snapshots.draft]),
    Buffer.from("{"),Buffer.concat([snapshots.draft,Buffer.alloc(16384,32)])];
  for(let i=0;i<inputs.length;i++){
    const p=join(dir,"bad"+i+".json");writeFileSync(p,inputs[i]);
    await assert.rejects(runRecoveryReportBundleCLI(["export",p,files.submitted]));
    assert.deepEqual(readFileSync(p),inputs[i]);
  }
  await assert.rejects(runRecoveryReportBundleCLI(["export",dir,files.submitted]));
  await assert.rejects(runRecoveryReportBundleCLI(["verify",join(dir,"missing.json")]));
}));
test("symlinked local source input is rejected without reading its target",async()=>temp(async dir=>{
  const target=join(dir,"target.json"),link=join(dir,"linked.json");
  writeFileSync(target,snapshots.draft);symlinkSync(target,link);
  await assert.rejects(runRecoveryReportBundleCLI(["export",link,files.submitted]));
  assert.deepEqual(readFileSync(target),snapshots.draft);
}));
test("bundle inconsistency and byte boundaries rejected",async()=>temp(async dir=>{
  const row=actual[0],b=JSON.parse(row.bundle);
  b.comparisonJSON=JSON.stringify({...JSON.parse(b.comparisonJSON),authority:"OTHER"});
  for(const raw of [JSON.stringify(b),row.bundle+" ".repeat(73728), "{", "\ufeff"+row.bundle]){
    const path=join(dir,"bad.json");writeFileSync(path,raw);
    await assert.rejects(runRecoveryReportBundleCLI(["verify",path]));
    assert.equal(readFileSync(path,"utf8"),raw);
  }
}));
test("invalid command arity fails",async()=>{
  for(const args of [[],["other"],["verify"],["export",files.draft],["verify",files.draft,"extra"]]){
    await assert.rejects(runRecoveryReportBundleCLI(args));
  }
});
