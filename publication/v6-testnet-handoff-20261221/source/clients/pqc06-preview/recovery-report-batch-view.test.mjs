// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {webcrypto} from "node:crypto";
import {Script,createContext} from "node:vm";
import {verifyRecoveryReportBatchFiles as verify,exportRecoveryReportBatchFiles as generate} from "./recovery-report-batch-view.mjs";
const read=name=>JSON.parse(readFileSync(new URL(name,import.meta.url),"utf8"));
const rows=read("./testdata/continuity-reports/sdk-generated-file-receipts.json"),records=read("./testdata/continuity-reports/sdk-generated-batch-records.json");
const a=read("../../app/pqc05wallet/testdata/pqc06-client-comparison-bundles.json"),b=read("./testdata/continuity-reports/sdk-generated-comparison-bundles.json");
const reports=new Map([...a.map(x=>["client/"+x.leftCase+"_"+x.rightCase,x.bundle]),...b.map(x=>["go/"+x.test.split("/").at(-1),x.bundle])]);
const file=(raw,name="test.json")=>new File([raw],name,{type:"application/json"});
const groups={client:rows.filter(r=>r.test.split("/")[1]==="client"),go:rows.filter(r=>r.test.split("/")[1]==="go"),one:rows.slice(0,1),max:rows.slice(0,64)};
assert.equal(rows.length,72);assert.equal(reports.size,72);
function inputs(selected){return {bundles:selected.map((r,i)=>file(reports.get(r.test.split("/").slice(1).join("/")),`${i}-bundle.json`)),references:selected.map((r,i)=>file(JSON.stringify(r.receipt),`${i}-receipt.json`))};}
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
function view(crypto=webcrypto){
 const elements=Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(m=>{
  const events=new Map();return [m[1],{textContent:"",value:"",files:[],dataset:{},addEventListener(n,fn){events.set(n,fn);},dispatch(n){return events.get(n)({preventDefault(){}});}}];
 }));
 new Script(script).runInContext(createContext({document:{getElementById:id=>elements[id]},TextEncoder,TextDecoder,crypto}),{timeout:1000});
 const get=id=>elements["reportbatch-"+id];
 return {get,select(a,b,c){for(const [key,files] of [["bundles",a],["references",b],["record",c?[c]:[]]]){get(key).files=files;get(key).dispatch("change");}},submit:()=>get("form").dispatch("submit"),generate:()=>get("generate").dispatch("click"),clear:()=>get("clear").dispatch("click")};
}
function empty(v,state){assert.equal(v.get("status").dataset.state,state);for(const field of ["pairs","bytes","matched","same-version-different","different-version","authority","rollout"])assert.equal(v.get(field).textContent,"—");}
for(const [label,selected] of Object.entries(groups))test("archived CLI record matches actual generated HTML: "+label,async()=>{
 const {bundles,references}=inputs(selected),expected=JSON.parse(records[label]),v=view();
 assert.deepEqual(await verify(bundles,references,file(records[label]),webcrypto.subtle),expected);
 assert.deepEqual(await verify(bundles,references,file(records[label]+"\n"),webcrypto.subtle),expected);
 v.select(bundles,references,file(records[label]));assert(v.get("order").textContent.includes("1. 0-bundle.json ↔ 0-receipt.json"));await v.submit();
 assert.equal(v.get("status").dataset.state,"ready");assert.equal(v.get("pairs").textContent,String(expected.pairs));assert.equal(v.get("bytes").textContent,String(expected.totalBytes));
 for(const [k,n] of Object.entries(expected.counts))assert.equal(v.get(k).textContent,String(n));
 assert.equal(v.get("authority").textContent,"권한 없음");assert.equal(v.get("rollout").textContent,"MAINNET NO-GO");v.clear();empty(v,"empty");assert.equal(v.get("order").textContent,"—");
});
test("wrong count, order and final pair discard all results",async()=>{
 const {bundles,references}=inputs(groups.max),v=view(),record=file(records.max);v.select(bundles,references,record);await v.submit();assert.equal(v.get("status").dataset.state,"ready");
 for(const [left,right] of [[bundles.slice(0,1),references],[bundles.slice().reverse(),references],[bundles,[...references.slice(0,-1),file("{}")]]]){
  v.select(left,right,record);empty(v,"empty");await v.submit();empty(v,"unavailable");
 }
});
test("invalid record bytes, missing files, and excessive pair count refused",async()=>{
 const {bundles,references}=inputs(groups.one),v=view();
 for(const raw of [records.one+" ","\ufeff"+records.one,"{}",new Uint8Array(64*16384+4097)]){v.select(bundles,references,file(raw));await v.submit();empty(v,"unavailable");}
 for(const [a,b,c] of [[[],[],file(records.one)],[bundles,references,null],[Array(65).fill(bundles[0]),Array(65).fill(references[0]),file(records.one)]]){v.select(a,b,c);await v.submit();empty(v,"unavailable");}
});
test("no Web Crypto means no result",async()=>{const {bundles,references}=inputs(groups.one),v=view({});v.select(bundles,references,file(records.one));await v.submit();empty(v,"unavailable");});
test("late result cannot populate cleared view",async()=>{
 const {bundles,references}=inputs(groups.one);let finish;const v=view({subtle:{digest:()=>new Promise(r=>{finish=r;})}});v.select(bundles,references,file(records.one));const pending=v.submit();while(!finish)await new Promise(r=>setImmediate(r));assert.equal(v.get("status").dataset.state,"loading");v.clear();finish(Uint8Array.from(Buffer.from(groups.one[0].receipt.sha256,"hex")).buffer);await pending;empty(v,"empty");assert.equal(v.get("order").textContent,"—");
});
test("new input selection invalidates pending result",async()=>{
 const {bundles,references}=inputs(groups.one);let finish;const v=view({subtle:{digest:()=>new Promise(r=>{finish=r;})}});v.select(bundles,references,file(records.one));const pending=v.submit();while(!finish)await new Promise(r=>setImmediate(r));v.select(bundles,references,file("{}"));finish(Uint8Array.from(Buffer.from(groups.one[0].receipt.sha256,"hex")).buffer);await pending;empty(v,"empty");
});
test("retired maximum batch stops after current digest, not another pair",async()=>{
 const {bundles,references}=inputs(groups.max);let finish,calls=0;
 const v=view({subtle:{digest:()=>{calls++;if(calls===1)return new Promise(r=>{finish=r;});throw Error("retired batch attempted more work");}}});
 v.select(bundles,references,file(records.max));const pending=v.submit();while(!finish)await new Promise(r=>setImmediate(r));v.clear();finish(Uint8Array.from(Buffer.from(groups.max[0].receipt.sha256,"hex")).buffer);await pending;assert.equal(calls,1);empty(v,"empty");
});
test("retirement before record read leaves all input files unread",async()=>{
 let reads=0;const unused={size:100,arrayBuffer:async()=>{reads++;return new ArrayBuffer(100);}};
 await assert.rejects(verify([unused],[unused],unused,webcrypto.subtle,()=>false),/retired/);assert.equal(reads,0);
});
test("retirement during record read never starts a digest",async()=>{
 let active=true,digests=0;const {bundles,references}=inputs(groups.max),encoded=new TextEncoder().encode(records.max);
 const record={size:encoded.byteLength,arrayBuffer:async()=>{active=false;return encoded.buffer;}};
 await assert.rejects(verify(bundles,references,record,{digest(){digests++;throw Error("unexpected digest");}},()=>active),/retired/);assert.equal(digests,0);
});
function noDownload(v){assert.equal(v.get("download").hidden,true);assert.equal(v.get("download").href,"");}
for(const [group,selected] of Object.entries(groups))test("generate canonical record and re-import in generated HTML: "+group,async()=>{
 const {bundles,references}=inputs(selected),v=view();
 assert.equal(await generate(bundles,references,webcrypto.subtle),records[group]);
 v.select(bundles,references,null);noDownload(v);await v.generate();assert.equal(v.get("status").dataset.state,"generated");assert.equal(v.get("pairs").textContent,String(selected.length));assert.equal(v.get("authority").textContent,"권한 없음");assert.equal(v.get("download").hidden,false);
 const prefix="data:application/json;charset=utf-8,";assert(v.get("download").href.startsWith(prefix));const saved=decodeURIComponent(v.get("download").href.slice(prefix.length));assert.equal(saved,records[group]);
 v.select(bundles,references,file(saved));noDownload(v);await v.submit();assert.equal(v.get("status").dataset.state,"ready");noDownload(v);v.clear();empty(v,"empty");noDownload(v);
});
test("generation never exposes partial download and mode switch removes previous export",async()=>{
 const {bundles,references}=inputs(groups.max),v=view();v.select(bundles,references,null);await v.generate();assert.equal(v.get("status").dataset.state,"generated");await v.submit();empty(v,"unavailable");noDownload(v);
 v.select(bundles,[...references.slice(0,-1),file("{}")],null);await v.generate();empty(v,"unavailable");noDownload(v);
 v.select(bundles.slice(0,1),references,null);await v.generate();empty(v,"unavailable");noDownload(v);
});
test("generation cancelled during digest publishes nothing and retires remaining pairs",async()=>{
 const {bundles,references}=inputs(groups.max);let finish,calls=0;const v=view({subtle:{digest:()=>{calls++;if(calls===1)return new Promise(r=>{finish=r;});throw Error("retired batch attempted more work");}}});
 v.select(bundles,references,null);const pending=v.generate();while(!finish)await new Promise(r=>setImmediate(r));noDownload(v);v.clear();finish(Uint8Array.from(Buffer.from(groups.max[0].receipt.sha256,"hex")).buffer);await pending;assert.equal(calls,1);empty(v,"empty");noDownload(v);
});
function move(v,which,direction,position){v.get("position").value=String(position);v.get(which+"-"+direction).dispatch("click");}
test("explicit receipt order restores CLI record and original file list is preserved",async()=>{
 const {bundles,references}=inputs(groups.max),v=view();const swapped=[references[1],references[0],...references.slice(2)];
 v.select(bundles,swapped,file(records.max));await v.submit();empty(v,"unavailable");
 move(v,"reference","down",1);assert(v.get("order").textContent.includes("1. 0-bundle.json ↔ 0-receipt.json"));empty(v,"empty");await v.submit();assert.equal(v.get("status").dataset.state,"ready");assert.equal(v.get("references").files[0],references[1]);
 v.get("reset-order").dispatch("click");empty(v,"empty");await v.submit();empty(v,"unavailable");
});
test("independent reorder produces exact explicit new sequence and invalidates prior save link",async()=>{
 const {bundles,references}=inputs(groups.max.slice(0,2)),v=view();v.select(bundles,references,null);await v.generate();assert.equal(v.get("status").dataset.state,"generated");
 move(v,"bundle","down",1);empty(v,"empty");noDownload(v);move(v,"reference","up",2);
 const expected=await generate([bundles[1],bundles[0]],[references[1],references[0]],webcrypto.subtle);await v.generate();assert.equal(v.get("status").dataset.state,"generated");assert.equal(decodeURIComponent(v.get("download").href.split(",")[1]),expected);assert(v.get("order").textContent.startsWith("1. 1-bundle.json ↔ 1-receipt.json"));assert.equal(v.get("bundles").files[0],bundles[0]);
 v.get("record").files=[file(expected)];v.get("record").dispatch("change");noDownload(v);await v.submit();assert.equal(v.get("status").dataset.state,"ready");
 v.get("bundles").files=bundles;v.get("bundles").dispatch("change");assert(v.get("order").textContent.startsWith("1. 0-bundle.json ↔ 1-receipt.json"));await v.submit();empty(v,"unavailable");
});
test("invalid positions and edge moves do not mutate valid input order",async()=>{
 const {bundles,references}=inputs(groups.one),v=view();v.select(bundles,references,file(records.one));await v.submit();assert.equal(v.get("status").dataset.state,"ready");const order=v.get("order").textContent;
 for(const value of ["0","65","1.5","1","999999999999999999999","", " 1"]){move(v,"bundle","up",value);assert.equal(v.get("order").textContent,order);assert.equal(v.get("status").dataset.state,"ready");}
 move(v,"reference","down",1);assert.equal(v.get("order").textContent,order);assert.equal(v.get("status").dataset.state,"ready");
});
test("unequal selections show available names and cannot generate",async()=>{
 const {bundles,references}=inputs(groups.max.slice(0,2)),v=view();v.select(bundles,references.slice(0,1),null);assert(v.get("order").textContent.includes("2. 1-bundle.json ↔ —"));await v.generate();empty(v,"unavailable");noDownload(v);
 v.select(Array(65).fill(bundles[0]),references,null);await v.generate();empty(v,"unavailable");noDownload(v);
});
test("changing pairing during digest retires pending operation",async()=>{
 const {bundles,references}=inputs(groups.max);let finish,calls=0;const v=view({subtle:{digest:()=>{calls++;if(calls===1)return new Promise(r=>{finish=r;});throw Error("retired batch attempted more work");}}});
 v.select(bundles,references,file(records.max));const pending=v.submit();while(!finish)await new Promise(r=>setImmediate(r));move(v,"bundle","down",1);empty(v,"empty");finish(Uint8Array.from(Buffer.from(groups.max[0].receipt.sha256,"hex")).buffer);await pending;assert.equal(calls,1);empty(v,"empty");noDownload(v);
});
function diagnostic(v,code,pair=""){empty(v,"unavailable");noDownload(v);assert.equal(v.get("status").dataset.failure,code);assert.equal(v.get("status").dataset.pair,pair);}
for(const index of [0,63])test(`failed local pair ${index+1} displays only its position`,async()=>{
 const {bundles,references}=inputs(groups.max),v=view();const wrong=references.slice();wrong[index]=file("{}","LOCAL_PRIVATE_NAME.json");
 await assert.rejects(generate(bundles,wrong,webcrypto.subtle),e=>e.code==="pair"&&e.pair===index+1&&!e.message.includes("LOCAL_PRIVATE_NAME"));
 v.select(bundles,wrong,file(records.max));await v.submit();diagnostic(v,"pair",String(index+1));assert(v.get("status").textContent.includes(`${index+1}번 쌍`));assert(!v.get("status").textContent.includes("LOCAL_PRIVATE_NAME"));
 await v.generate();diagnostic(v,"pair",String(index+1));v.select(bundles,references,file(records.max));assert.equal(v.get("status").dataset.failure,"");assert.equal(v.get("status").dataset.pair,"");await v.submit();assert.equal(v.get("status").dataset.state,"ready");
});
test("stored-record read failure is distinct from canonical mismatch",async()=>{
 const {bundles,references}=inputs(groups.one),v=view();const unreadable={size:10,arrayBuffer:async()=>{throw Error("PRIVATE_READER_DETAIL");}};
 v.select(bundles,references,unreadable);await v.submit();diagnostic(v,"record-read");assert(!v.get("status").textContent.includes("PRIVATE_READER_DETAIL"));
 v.select(bundles,references,file(records.one+" "));await v.submit();diagnostic(v,"record-mismatch");
 v.select(bundles,references,null);await v.submit();diagnostic(v,"selection");
});
test("missing local Web Crypto is not reported as a bad file pair",async()=>{
 const {bundles,references}=inputs(groups.one),v=view({});v.select(bundles,references,null);await v.generate();diagnostic(v,"crypto");assert(v.get("status").textContent.includes("SHA-256"));
});
test("retired digest rejection cannot publish diagnostic for new inputs",async()=>{
 const {bundles,references}=inputs(groups.max);let reject;const v=view({subtle:{digest:()=>new Promise((_,r)=>{reject=r;})}});v.select(bundles,references,file(records.max));const pending=v.submit();while(!reject)await new Promise(r=>setImmediate(r));v.clear();reject(Error("PRIVATE_DIGEST_DETAIL"));await pending;empty(v,"empty");noDownload(v);assert.equal(v.get("status").dataset.failure,"");assert.equal(v.get("status").dataset.pair,"");
});
