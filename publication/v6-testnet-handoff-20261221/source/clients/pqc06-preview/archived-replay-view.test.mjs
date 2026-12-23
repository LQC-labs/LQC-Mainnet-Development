import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {archivedReplayState,bindArchivedReplayForm} from "./archived-replay-view.mjs";
const read=p=>readFileSync(new URL(p,import.meta.url),"utf8");
const reference=read("./testdata/persistent-continuity/observations.json");
const archive=read("./testdata/archived-replay/replay-observations.json");
const ref=JSON.parse(reference),arch=JSON.parse(archive);
const fix=a=>JSON.stringify(a);
const sources=["create","advance-two","advance-three","reopen-final"];
const invalid=(r,a)=>{const state=archivedReplayState(r,a);assert.equal(state.kind,"unavailable");assert.equal(state.data,null);};
test("actual independent reopen four observations match six continuity records",()=>{
 const state=archivedReplayState(reference,archive);
 assert.equal(state.kind,"matched");assert.equal(state.data.matchedCount,"4 / 4");
 assert.equal(state.data.observationState,"미등록 (빈 TEST 기록)");
 assert.equal(state.data.rolloutStatus,"MAINNET NO-GO");
 for(let i=0;i<4;i++){
  assert.equal(state.data.rows[i].referenceHash,ref[[0,2,4,5][i]].commitHash);
  assert.equal(state.data.rows[i].archiveHash,arch[sources[i]].commitHash);
  assert.equal(state.data.rows[i].matched,true);
 }
 assert(Object.isFrozen(state)&&Object.isFrozen(state.data)&&Object.isFrozen(state.data.rows));
 assert(state.data.rows.every(Object.isFrozen));
});
test("different record hash clearly separates matching and different rows",()=>{
 for(const name of sources){
  const changed=structuredClone(arch);changed[name].commitHash="a".repeat(64);
  const state=archivedReplayState(reference,fix(changed));
  assert.equal(state.kind,"different");assert.equal(state.data.matchedCount,"3 / 4");
  assert.equal(state.data.rows[sources.indexOf(name)].comparison,"기록 불일치");
  assert.equal(state.data.rolloutStatus,"MAINNET NO-GO");
 }
});
test("each archive step is required; unknown keys are not accepted",()=>{
 for(const name of sources){
  const a=structuredClone(arch);delete a[name];invalid(reference,fix(a));
  const b=structuredClone(arch);b[name].extra=true;invalid(reference,fix(b));
 }
 const a=structuredClone(arch);a.extra=arch.create;invalid(reference,fix(a));
});
test("each archive field remains required and typed",()=>{
 for(const name of sources)for(const key of Object.keys(arch[name])){
  const a=structuredClone(arch);delete a[name][key];invalid(reference,fix(a));
  const b=structuredClone(arch);b[name][key]=null;invalid(reference,fix(b));
 }
});
test("scope, storage version, marker, and immutable empty wallet state are enforced",()=>{
 for(const [key,value] of [["scope","PQC06-SYNTHETIC-POLICY-NOT-A-CHAIN"],["rolloutStatus","GO"],["storageVersion",2],["marker","checkpoint-2"],["registered",true],["version",1],["registrationSequence",1]]){
  const a=structuredClone(arch);a.create[key]=value;invalid(reference,fix(a));
 }
 invalid(reference,read("./testdata/wallet-observation/observation-unregistered.json"));
 invalid(read("./testdata/persistent-observation/created.json"),archive);
});
test("zero or noncanonical hash cannot produce a comparison",()=>{
 for(const hash of ["0".repeat(64),"a".repeat(63),"a".repeat(64)+"\n","A".repeat(64)]){
  const a=structuredClone(arch);a.create.commitHash=hash;invalid(reference,fix(a));
 }
});
test("duplicate record fields and duplicate step labels are rejected",()=>{
 const a=archive.replace('"registered": false','"registered": true, "registered": false');
 assert.notEqual(a,archive);invalid(reference,a);
 invalid(reference,archive.replace('"create": {','"create": null, "create": {'));
 const r=reference.replace('"registered": false','"registered": true, "registered": false');
 assert.notEqual(r,reference);invalid(r,archive);
});
test("reference records must be complete and internally paired",()=>{
 const short=ref.slice(0,5);invalid(fix(short),archive);
 const a=structuredClone(ref);a[1].commitHash="b".repeat(64);invalid(fix(a),archive);
});
test("malformed, unsupported and oversized files are unavailable",()=>{
 for(const x of ["",null,123,"{","[]"," ".repeat(12001)]){invalid(x,archive);invalid(reference,x);}
});
function docDouble(ids){
 const elements=Object.fromEntries(ids.map(id=>{
  const h=new Map();return [id,{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){h.set(n,f);},dispatch(n){return h.get(n)({preventDefault(){}});}}];
 }));
 return {elements,getElementById:id=>elements[id]};
}
const ids=["replay-reference-file","replay-archive-file","replay-status","replay-count","replay-observation","replay-rollout","replay-clear",...Array.from({length:4},(_,i)=>["reference","archive","match"].map(k=>"replay-"+k+"-"+i)).flat()];
function assertCleared(doc){
 assert.equal(doc.elements["replay-count"].textContent,"—");
 for(let i=0;i<4;i++)for(const k of ["reference","archive","match"])assert.equal(doc.elements["replay-"+k+"-"+i].textContent,"—");
}
test("two local JSON files display matching rows in either selection order",async()=>{
 for(const order of [["archive","reference"],["reference","archive"]]){
  const d=docDouble(ids),c=bindArchivedReplayForm(d);
  const files={archive:new File([archive],"arch.json"),reference:new File([reference],"ref.json")};
  assert.equal((await c.loadFile(order[0],files[order[0]])).kind,"incomplete");assertCleared(d);
  assert.equal((await c.loadFile(order[1],files[order[1]])).kind,"matched");
  assert.equal(d.elements["replay-count"].textContent,"4 / 4");
  assert.equal(d.elements["replay-match-3"].textContent,"기록 일치");
 }
});
test("replacing a valid file with invalid data removes previous result",async()=>{
 const d=docDouble(ids),c=bindArchivedReplayForm(d);
 c.loadPair(reference,archive);
 assert.equal((await c.loadFile("archive",new File(["{"],"bad.json"))).kind,"unavailable");assertCleared(d);
 assert.equal((await c.loadFile("archive",null)).kind,"incomplete");assertCleared(d);
 assert.equal((await c.loadFile("archive",{size:12001,text(){assert.fail("must not read oversized file");}})).kind,"unavailable");assertCleared(d);
});
test("file read failure and clearing never retain results",async()=>{
 const d=docDouble(ids),c=bindArchivedReplayForm(d);
 c.loadPair(reference,archive);
 assert.equal((await c.loadFile("archive",{size:42,text(){return Promise.reject(new Error("fail"));}})).kind,"unavailable");assertCleared(d);
 c.loadPair(reference,archive);
 assert.equal(c.clear().kind,"empty");assertCleared(d);
});
test("stale file read cannot override cleared or newly selected pair",async()=>{
 const d=docDouble(ids),c=bindArchivedReplayForm(d);
 c.loadPair(reference,archive);
 let finish;const p=c.loadFile("archive",{size:archive.length,text:()=>new Promise(r=>finish=r)});
 assertCleared(d);c.clear();finish(archive);assert.equal((await p).kind,"superseded");assertCleared(d);
 let finish2;const q=c.loadFile("reference",{size:reference.length,text:()=>new Promise(r=>finish2=r)});
 c.loadPair(reference,archive);finish2("{");assert.equal((await q).kind,"superseded");
 assert.equal(d.elements["replay-count"].textContent,"4 / 4");
});
test("exact generated program binds actual sample without changing other panels",()=>{
 const html=read("./preview.html"),allIds=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
 assert.equal(allIds.length,new Set(allIds).size);
 const d=docDouble(allIds),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
 new Script(script).runInContext(createContext({document:d}),{timeout:1000});
 const e=d.elements;
 e["sample-continuity"].dispatch("click");assert.equal(e["continuity-status"].dataset.state,"ready");
 e["sample-replay"].dispatch("click");
 assert.equal(e["replay-count"].textContent,"4 / 4");
 assert.equal(e["replay-status"].dataset.state,"matched");
 assert.equal(e["replay-reference-3"].textContent,ref[5].commitHash);
 e["replay-clear"].dispatch("click");assertCleared(d);
 assert.equal(e["continuity-status"].dataset.state,"ready");
 assert(html.includes("connect-src 'none'"));
});
