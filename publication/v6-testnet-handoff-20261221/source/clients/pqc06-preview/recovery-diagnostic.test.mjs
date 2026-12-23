// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {parseRecoveryDiagnostic,recoveryDiagnostic} from "./recovery-diagnostic.mjs";
import {parseRecoveryRequestState} from "./recovery-request-state.mjs";
const fixture=JSON.parse(readFileSync(new URL("./testdata/recovery-diagnostics/sdk-diagnostics.json",import.meta.url),"utf8"));
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
function diagnosticDocument(){
 const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
 assert.equal(new Set(ids).size,ids.length);
 const elements=Object.fromEntries(ids.map(id=>{const handlers=new Map();return [id,{textContent:"",value:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 const doc={getElementById:id=>elements[id]};
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({document:doc}),{timeout:1000});
 return {get:id=>elements["recoverydiag-"+id],elements};
}
const fields=["operation","result","stage","version","hash","authority","rollout"];
function submit(doc,raw){doc.get("json").value=raw;doc.get("form").dispatch("submit");}
function blank(doc){for(const id of fields)assert.equal(doc.get(id).textContent,"—");}
function display(doc,r){
 submit(doc,JSON.stringify(r));const complete=r.result==="COMPLETE";
 assert.equal(doc.get("status").dataset.state,complete?"ready":"failed");
 assert.equal(doc.get("operation").textContent,r.operation==="RESTORE"?"백업 복원":"DB 재개방");
 assert.equal(doc.get("result").textContent,complete?"완료 기록":"실패 기록");
 assert.equal(doc.get("version").textContent,complete?String(r.storageVersion):"—");
 assert.equal(doc.get("hash").textContent,complete?r.commitHash:"—");
 assert.equal(doc.get("authority").textContent,"권한 없음");assert.equal(doc.get("rollout").textContent,"MAINNET NO-GO");
 assert.equal(doc.get("stage").textContent,recoveryDiagnostic(JSON.stringify(r)).data.stage);
}
const actualStatuses=["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"];
assert.equal(fixture.complete.length,12);assert.equal(fixture.failed.length,4);assert.equal(fixture.views.length,6);
for (let i=0;i<6;i++)test(`actual SDK ${actualStatuses[i]} RESTORE and REOPEN correspond to the same checkpoint`,()=>{
 const v=fixture.views[i], doc=diagnosticDocument();
 assert.equal(parseRecoveryRequestState(JSON.stringify(v)).status,actualStatuses[i]);
 for(let j=0;j<2;j++){
  const r=fixture.complete[i*2+j];assert.equal(r.operation,j===0?"RESTORE":"REOPEN");
  assert.deepEqual(parseRecoveryDiagnostic(JSON.stringify(r)),r);
  assert.equal(r.storageVersion,v.core.storageVersion);assert.equal(r.commitHash,v.core.commitHash);
  display(doc,r);
 }
});
for (const [i,r] of fixture.failed.entries())test(`actual Go rejection ${i+1} ${r.stage} clears successful checkpoint`,()=>{
 const doc=diagnosticDocument();display(doc,fixture.complete[0]);display(doc,r);
 assert.deepEqual(parseRecoveryDiagnostic(JSON.stringify(r)),r);
 assert.match(doc.get("status").textContent,/체크포인트가 없습니다/);
 assert.equal(doc.get("stage").textContent, ["매니페스트 검증","무결성 검증","무결성 검증","영수증 검증"][i]);
});
const valid=fixture.complete[0], failed=fixture.failed[0];
const invalidRecords=[
 ["malformed","{"],["array",JSON.stringify([valid])],["missing property",JSON.stringify(Object.fromEntries(Object.entries(valid).filter(([k])=>k!=="authority")))],
 ["extra property",JSON.stringify({...valid,unrecognized:"not a diagnostic field"})],
 ["duplicate property",JSON.stringify(valid).replace('{','{"schema":"PQC06-TEST-RECOVERY-DIAGNOSTIC-V1",')],
 ["escaped duplicate property",JSON.stringify(valid).replace('{','{"\\u0073chema":"PQC06-TEST-RECOVERY-DIAGNOSTIC-V1",')],
 ["unknown schema",JSON.stringify({...valid,schema:"OTHER"})], ["unknown scope",JSON.stringify({...valid,scope:"OTHER"})],
 ["unknown operation",JSON.stringify({...valid,operation:"OTHER"})], ["unknown result",JSON.stringify({...valid,result:"OTHER"})],
 ["unknown stage",JSON.stringify({...failed,stage:"OTHER"})], ["complete with failure stage",JSON.stringify({...valid,stage:"REOPEN"})],
 ["failed with complete stage",JSON.stringify({...failed,stage:"COMPLETE"})], ["reopen with restore-only stage",JSON.stringify({...failed,operation:"REOPEN"})],
 ["version zero",JSON.stringify({...valid,storageVersion:0})], ["version too high",JSON.stringify({...valid,storageVersion:5})],
 ["noninteger version",JSON.stringify({...valid,storageVersion:1.5})], ["string version",JSON.stringify({...valid,storageVersion:"1"})],
 ["hash wrong length",JSON.stringify({...valid,commitHash:"a".repeat(63)})], ["hash uppercase",JSON.stringify({...valid,commitHash:"A".repeat(64)})],
 ["failed with version",JSON.stringify({...failed,storageVersion:1})], ["failed with hash",JSON.stringify({...failed,commitHash:valid.commitHash})],
 ["unsupported authority",JSON.stringify({...valid,authority:"OTHER"})], ["unsupported rollout",JSON.stringify({...valid,rolloutStatus:"OTHER"})],
 ["overlong input",JSON.stringify(valid)+" ".repeat(4096)]
];
for(const [name,raw] of invalidRecords)test(`diagnostic rejects ${name} and clears stale fields`,()=>{
 assert.throws(()=>parseRecoveryDiagnostic(raw));const doc=diagnosticDocument();display(doc,valid);submit(doc,raw);
 assert.equal(doc.get("status").dataset.state,"unavailable");blank(doc);
});
test("editing and clearing diagnostic never retains prior status or checkpoint",()=>{
 const doc=diagnosticDocument();display(doc,valid);doc.get("json").value="{";doc.get("json").dispatch("input");blank(doc);
 assert.equal(doc.get("status").dataset.state,"empty");display(doc,failed);doc.get("clear").dispatch("click");blank(doc);assert.equal(doc.get("json").value,"");
});
test("local diagnostic file loads and a superseded read cannot overwrite current diagnostic",async()=>{
 const doc=diagnosticDocument();const file=doc.get("file"),raw=JSON.stringify(valid);file.files=[{size:Buffer.byteLength(raw),text:async()=>raw}];
 await file.dispatch("change");assert.equal(doc.get("hash").textContent,valid.commitHash);
 let resolve;file.files=[{size:Buffer.byteLength(raw),text:()=>new Promise(r=>resolve=r)}];const pending=file.dispatch("change");blank(doc);
 display(doc,failed);resolve(raw);await pending;assert.equal(doc.get("status").dataset.state,"failed");assert.equal(doc.get("hash").textContent,"—");
});
test("valid diagnostic input is only a record, and the display does not mutate unrelated request state",()=>{
 const doc=diagnosticDocument();doc.elements["sample-requeststate"].dispatch("click");const before=doc.elements["requeststate-status-value"].textContent;
 display(doc,valid);display(doc,failed);assert.equal(doc.elements["requeststate-status-value"].textContent,before);
 assert.match(recoveryDiagnostic(JSON.stringify(valid)).message,/증거가 아닙니다/);
});
