import {test} from "node:test";
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {readFileSync,writeFileSync,mkdtempSync,existsSync,rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {fileURLToPath} from "node:url";
import {writeRecoveryHandoff} from "./write-recovery-handoff.mjs";
import {createRecoveryHandoff,HANDOFF_INPUT_LIMIT} from "./recovery-handoff.mjs";
const path=p=>fileURLToPath(new URL(p,import.meta.url));
const refpath=path("./testdata/persistent-continuity/observations.json");
const arcpath=path("./testdata/archived-replay/replay-observations.json");
const ref=readFileSync(refpath),arc=readFileSync(arcpath);
const expected=readFileSync(path("./testdata/recovery-handoff/actual-recovery-handoff.json"));
const build=()=>createRecoveryHandoff(ref,arc);
const hash=b=>createHash("sha256").update(b).digest("hex");
const json=v=>Buffer.from(JSON.stringify(v));
test("handoff matches independently verified canonical actual record",()=>{
 assert.deepEqual(build(),expected);assert.deepEqual(build(),build());
});
test("handoff records exact original bytes and digest for both inputs",()=>{
 const r=JSON.parse(build());
 assert.deepEqual(r.source.continuity,{sha256:hash(ref),bytes:ref.length,records:6});
 assert.deepEqual(r.source.archivedReplay,{sha256:hash(arc),bytes:arc.length,records:4});
});
test("handoff lists every recorded version and matching hash",()=>{
 const r=JSON.parse(build()),a=JSON.parse(arc),b=JSON.parse(ref);
 assert.deepEqual(r.rows.map(x=>x.storageVersion),[1,2,3,3]);
 r.rows.forEach((x,i)=>{assert.equal(x.reopenHash,a[x.step].commitHash);assert.equal(x.continuityHash,b[[0,2,4,5][i]].commitHash);assert.equal(x.reopenHash,x.continuityHash);});
 assert.equal(r.authority,"NO_AUTHORIZATION");assert.equal(r.rolloutStatus,"MAINNET_NO_GO");
 assert.deepEqual(r.recordedWalletState,{registered:false,keyVersion:"0",registrationSequence:"0"});
});
test("byte limit, input type and empty values enforced",()=>{
 for(const v of ["{}",null,Buffer.alloc(0),Buffer.alloc(HANDOFF_INPUT_LIMIT+1)])
  {assert.throws(()=>createRecoveryHandoff(v,arc));assert.throws(()=>createRecoveryHandoff(ref,v));}
});
test("invalid UTF8 and BOM rejected",()=>{
 for(const v of [Buffer.from([0xff]),Buffer.concat([Buffer.from([0xef,0xbb,0xbf]),arc])])
  assert.throws(()=>createRecoveryHandoff(ref,v));
});
test("each differing recorded hash prevents handoff",()=>{
 for(const step of Object.keys(JSON.parse(arc))){let a=JSON.parse(arc);a[step].commitHash="a".repeat(64);assert.throws(()=>createRecoveryHandoff(ref,json(a)));}
});
test("wrong scope or wallet metadata prevents handoff",()=>{
 for(const [k,v] of [["scope","other"],["registered",true],["rolloutStatus","GO"],["version",2]]){let a=JSON.parse(arc);a.create[k]=v;assert.throws(()=>createRecoveryHandoff(ref,json(a)));}
});
test("duplicate archive property and incomplete records rejected",()=>{
 let a=JSON.parse(arc);delete a.create;assert.throws(()=>createRecoveryHandoff(ref,json(a)));
 assert.throws(()=>createRecoveryHandoff(ref,Buffer.from(arc.toString().replace('"create":','"create":{},"create":'))));
});
test("whitespace changes only byte fingerprint, not observations",()=>{
 const changed=Buffer.concat([ref,Buffer.from(" \n")]);const r=JSON.parse(createRecoveryHandoff(changed,arc)),b=JSON.parse(build());
 assert.deepEqual(r.rows,b.rows);assert.notEqual(r.source.continuity.sha256,b.source.continuity.sha256);assert.equal(r.source.continuity.bytes,ref.length+2);
});
test("CLI writes immutable new output and refuses existing path",()=>{
 const d=mkdtempSync(join(tmpdir(),"lqc-handoff-"));
 try{let out=join(d,"report.json"),args=[refpath,arcpath,out];
  assert.equal(writeRecoveryHandoff(args).status,"LOCAL_RECORD_HANDOFF_WRITTEN");assert.deepEqual(readFileSync(out),expected);
  writeFileSync(out,"sentinel");assert.throws(()=>writeRecoveryHandoff(args));assert.equal(readFileSync(out,"utf8"),"sentinel");
 }finally{rmSync(d,{recursive:true,force:true});}
});
test("CLI never creates report for invalid evidence",()=>{
 const d=mkdtempSync(join(tmpdir(),"lqc-handoff-invalid-"));
 try {const bad=join(d,"bad.json"),out=join(d,"report.json");writeFileSync(bad,"{}");
  assert.throws(()=>writeRecoveryHandoff([refpath,bad,out]));assert(!existsSync(out));
 }finally{rmSync(d,{recursive:true,force:true});}
});
