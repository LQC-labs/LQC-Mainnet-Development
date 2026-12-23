// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {compareRecoveryConsistency} from "./recovery-consistency.mjs";
const fixture=JSON.parse(readFileSync(new URL("./testdata/recovery-diagnostics/sdk-diagnostics.json",import.meta.url),"utf8"));
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
const slots=["restore","reopen","sdk"],fields=["versionCheck","hashCheck","status-value","revision","version","hash"];
const statuses=["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"],labels=["초안","접수됨 (TEST)","검토 중 (TEST)","조치 없이 종료","취소","만료"];
function docForComparison(){
 const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(ids.length,new Set(ids).size);
 const elements=Object.fromEntries(ids.map(id=>{const handlers=new Map();return [id,{textContent:"",value:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({document:{getElementById:id=>elements[id]}}),{timeout:1000});
 return {get:id=>elements["recoverycompare-"+id],elements};
}
function triple(i=0){return [fixture.complete[2*i],fixture.complete[2*i+1],fixture.views[i]].map(x=>JSON.stringify(x));}
function compare(doc,raws){for(let i=0;i<3;i++)doc.get(slots[i]+"-json").value=raws[i];return doc.get("form").dispatch("submit");}
function blank(doc,ids=fields){for(const id of ids)assert.equal(doc.get(id).textContent,"—",id);}
function shown(doc,kind){assert.equal(doc.get("status").dataset.state,kind);}
for(const [i,status] of statuses.entries())test(`actual archived Go ${status} RESTORE REOPEN SDK triple matches`,()=>{
 const raws=triple(i),doc=docForComparison(),view=fixture.views[i];assert.equal(view.core.request.status,status);
 const result=compareRecoveryConsistency(...raws);assert.equal(result.kind,"matched");assert.equal(result.data.versionCheck,"일치");assert.equal(result.data.hashCheck,"일치");
 compare(doc,raws);shown(doc,"matched");assert.equal(doc.get("status-value").textContent,labels[i]);assert.equal(doc.get("revision").textContent,String(view.core.request.revision));
 assert.equal(doc.get("version").textContent,String(view.core.storageVersion));assert.equal(doc.get("hash").textContent,view.core.commitHash);
 assert.match(doc.get("status").textContent,/검증은 아닙니다/);
});
for(const [i,r] of fixture.failed.entries())test(`actual restore rejection ${i+1} cannot produce matched triple`,()=>{
 const doc=docForComparison(),raws=triple();compare(doc,raws);raws[0]=JSON.stringify(r);compare(doc,raws);shown(doc,"failed");blank(doc);
});
test("valid reopen failure clears prior match",()=>{
 const doc=docForComparison(),raws=triple();compare(doc,raws);raws[1]=JSON.stringify({...fixture.failed[0],operation:"REOPEN",stage:"REOPEN"});compare(doc,raws);shown(doc,"failed");blank(doc);
});
test("both recovery operations fail",()=>{
 const raws=triple();raws[0]=JSON.stringify(fixture.failed[0]);raws[1]=JSON.stringify({...fixture.failed[0],operation:"REOPEN",stage:"REOPEN"});const r=compareRecoveryConsistency(...raws);assert.equal(r.kind,"failed");assert.match(r.message,/복원·재개방/);assert.equal(r.data,null);
});
const mismatchCases=[
 ["restore version differs",r=>{r[0].storageVersion=2;},"불일치","일치"],
 ["reopen hash differs",r=>{r[1].commitHash="f".repeat(64);},"일치","불일치"],
 ["SDK hash differs",r=>{r[2].core.commitHash="f".repeat(64);},"일치","불일치"],
 ["SDK checkpoint differs",r=>{r[2]=fixture.views[1];},"불일치","불일치"],
 ["restore and reopen disagree on both",r=>{r[0]=fixture.complete[2];},"불일치","불일치"],
 ["diagnostics agree but SDK differs",r=>{r[0]=fixture.complete[2];r[1]=fixture.complete[3];},"불일치","불일치"]
];
for(const [name,mutate,v,h] of mismatchCases)test(`${name}: never a common checkpoint`,()=>{
 const doc=docForComparison();compare(doc,triple());const r=triple().map(JSON.parse);mutate(r);compare(doc,r.map(JSON.stringify));shown(doc,"different");
 assert.equal(doc.get("versionCheck").textContent,v);assert.equal(doc.get("hashCheck").textContent,h);blank(doc,fields.slice(2));
});
for(let i=0;i<6;i++)for(let j=i+1;j<6;j++)if(fixture.views[i].core.storageVersion===fixture.views[j].core.storageVersion&&fixture.views[i].core.commitHash!==fixture.views[j].core.commitHash)test(`actual equal-version ${statuses[i]} and ${statuses[j]} hash distinction`,()=>{
 const doc=docForComparison(),raws=triple(i);raws[2]=triple(j)[2];compare(doc,raws);shown(doc,"different");assert.equal(doc.get("versionCheck").textContent,"일치");assert.equal(doc.get("hashCheck").textContent,"불일치");blank(doc,fields.slice(2));
});
const invalidCases=[
 ["missing restore",r=>{r[0]="";},"incomplete"], ["missing reopen",r=>{r[1]="";},"incomplete"], ["missing SDK",r=>{r[2]="";},"incomplete"],
 ["swapped operation slots",r=>{[r[0],r[1]]=[r[1],r[0]];}], ["duplicate restore in reopen slot",r=>{r[1]=r[0];}],
 ["invalid restore JSON",r=>{r[0]="{";}], ["invalid SDK JSON",r=>{r[2]="{";}], ["standalone request state",r=>{r[2]=JSON.stringify(fixture.views[0].core.request);}],
 ["wrong SDK wallet version",r=>{r[2]=JSON.stringify({...fixture.views[0],walletStorageVersion:2});}], ["SDK wallet registered",r=>{r[2]=JSON.stringify({...fixture.views[0],walletRegistered:true});}],
 ["invalid nested state",r=>{const v=JSON.parse(r[2]);v.core.request.status="IN_REVIEW";r[2]=JSON.stringify(v);}],
 ["extra SDK field",r=>{r[2]=JSON.stringify({...fixture.views[0],extra:"invalid"});}], ["duplicate nested SDK key",r=>{r[2]=r[2].replace('"revision":0','"revision":0,"revision":0');}],
 ["incorrect SDK authority",r=>{const v=JSON.parse(r[2]);v.core.authority="OTHER";r[2]=JSON.stringify(v);}],
 ["incorrect SDK rollout",r=>{const v=JSON.parse(r[2]);v.core.rolloutStatus="OTHER";r[2]=JSON.stringify(v);}],
 ["duplicate diagnostic property",r=>{r[0]=r[0].replace('{','{"operation":"RESTORE",');}],
 ["too long",r=>{r[2]+=" ".repeat(4096);}], ["non-string",r=>{r[0]=null;}]
];
for(const [name,mutate,kind="unavailable"] of invalidCases)test(`${name}: discard prior matched display`,()=>{
 const doc=docForComparison(),raws=triple();compare(doc,raws);mutate(raws);const result=compareRecoveryConsistency(...raws);assert.equal(result.kind,kind);assert.equal(result.data,null);compare(doc,raws);shown(doc,kind);blank(doc);
});
test("editing or clearing any local input discards prior match",()=>{
 const doc=docForComparison();for(const slot of slots){compare(doc,triple());doc.get(slot+"-json").dispatch("input");shown(doc,"empty");blank(doc);}compare(doc,triple());doc.get("clear").dispatch("click");shown(doc,"empty");blank(doc);for(const slot of slots)assert.equal(doc.get(slot+"-json").value,"");
});
function file(raw){return {size:Buffer.byteLength(raw),text:async()=>raw};}
async function select(doc,slot,f){const el=doc.get(slot+"-file");el.files=[f];return el.dispatch("change");}
test("three local JSON files require explicit compare and render actual records",async()=>{
 const doc=docForComparison(),raws=triple(3);for(let i=0;i<3;i++)await select(doc,slots[i],file(raws[i]));blank(doc);shown(doc,"empty");doc.get("form").dispatch("submit");shown(doc,"matched");assert.equal(doc.get("status-value").textContent,labels[3]);
});
test("concurrent file loads are independent and comparison waits for all",async()=>{
 const doc=docForComparison(),raws=triple();compare(doc,raws);const resolvers=[];const loads=slots.map((slot,i)=>select(doc,slot,{size:raws[i].length,text:()=>new Promise(r=>resolvers[i]=r)}));shown(doc,"loading");blank(doc);
 resolvers[2](raws[2]);await loads[2];doc.get("form").dispatch("submit");shown(doc,"loading");blank(doc);
 resolvers[0](raws[0]);resolvers[1](raws[1]);await Promise.all(loads);doc.get("form").dispatch("submit");shown(doc,"matched");
});
test("late file result cannot overwrite edited input or revive cleared display",async()=>{
 const doc=docForComparison(),raws=triple();compare(doc,raws);let resolve;
 const pending=select(doc,"restore",{size:raws[0].length,text:()=>new Promise(r=>resolve=r)});doc.get("restore-json").value="{";doc.get("restore-json").dispatch("input");resolve(raws[0]);await pending;assert.equal(doc.get("restore-json").value,"{");doc.get("form").dispatch("submit");shown(doc,"unavailable");blank(doc);
 let late;const p=select(doc,"sdk",{size:raws[2].length,text:()=>new Promise(r=>late=r)});doc.get("clear").dispatch("click");late(raws[2]);await p;assert.equal(doc.get("sdk-json").value,"");shown(doc,"empty");blank(doc);
});
test("file read rejection and oversize deny until corrected",async()=>{
 const doc=docForComparison(),raws=triple();compare(doc,raws);
 await select(doc,"restore",{size:raws[0].length,text:async()=>{throw Error("read failed");}});shown(doc,"unavailable");blank(doc);doc.get("form").dispatch("submit");shown(doc,"unavailable");
 await select(doc,"restore",{size:4097,text:async()=>raws[0]});shown(doc,"unavailable");
 await select(doc,"restore",file(raws[0]));doc.get("form").dispatch("submit");shown(doc,"matched");
});
