// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {fileURLToPath} from "node:url";
import {createHash,webcrypto} from "node:crypto";
import {Script,createContext} from "node:vm";
import {verifyRecoveryRestoreSetFiles as verify,exportRecoveryRestoreSetFiles as generate,verifyRecoveryRestoreSetSummaryFiles as verifySummary} from "./recovery-report-restore-set-view.mjs";
import {runRecoveryReportBundleCLI as cli} from "./recovery-report-bundle-cli.mjs";
const filePath=name=>fileURLToPath(new URL("./testdata/continuity-reports/"+name,import.meta.url));
const setPath=filePath("full-run-20261220-restore-set.json"),refPath=filePath("full-run-20261220-batch.json");
const setRaw=readFileSync(setPath,"utf8"),refRaw=readFileSync(refPath,"utf8");
const file=(raw,name="test.json")=>new File([raw],name,{type:"application/json"});
const set=()=>file(setRaw,"restore-set.json"),ref=()=>file(refRaw,"reference.json");
const rawReports=JSON.parse(readFileSync(filePath("full-run-20261220-reports.json"),"utf8"));
const reports=()=>rawReports.map(r=>file(r.reportJSON,r.case+".json"));
const hash=raw=>createHash("sha256").update(raw).digest("hex");
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
function view(crypto=webcrypto){
 const IDs=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(IDs.length,new Set(IDs).size);
 const els=Object.fromEntries(IDs.map(id=>{const handlers=new Map();return [id,{textContent:"",value:"",files:[],dataset:{},addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 new Script(script).runInContext(createContext({document:{getElementById:id=>els[id]},TextEncoder,TextDecoder,crypto}),{timeout:1000});
 const get=id=>els["restoreset-"+id];
 return {get,select(a,b){for(const [id,f] of [["file",a],["reference",b]]){get(id).files=f?[f]:[];get(id).dispatch("change");}},selectSummary(f){get("stored-summary").files=f?[f]:[];get("stored-summary").dispatch("change");},selectReports(files){get("report-files").files=files;get("report-files").dispatch("change");},generate:()=>get("generate").dispatch("click"),submit:()=>get("form").dispatch("submit"),clear:()=>get("clear").dispatch("click")};
}
const fields=["reports","pairs","bytes","matched","same-version-different","different-version","sha","batch-sha","authority","rollout","summary-match"];
function empty(v,state){assert.equal(v.get("status").dataset.state,state);for(const f of fields)assert.equal(v.get(f).textContent,"—");assert.equal(v.get("download").hidden,true);assert.equal(v.get("download").href,"");assert.equal(v.get("summary-download").hidden,true);assert.equal(v.get("summary-download").href,"");}
test("browser WebCrypto restore set summary is byte-for-byte equal to CLI",async()=>{
 const compiled=await verify(set(),ref(),webcrypto.subtle),expected=await cli(["check-restore-set",setPath,refPath]);
 assert.equal(JSON.stringify(compiled),expected);
 assert.equal(compiled.sha256,hash(setRaw));assert.equal(compiled.batchSHA256,hash(refRaw));
 assert.equal(compiled.reports,6);assert.equal(compiled.pairs,36);
 assert.deepEqual(compiled.counts,{matched:6,"same-version-different":6,"different-version":24});
 assert.deepEqual(await verify(set(),file(refRaw+"\n"),webcrypto.subtle),compiled);
});
test("generated HTML shows verified counts and both exact hashes",async()=>{
 const v=view();empty(v,"empty");v.select(set(),ref());await v.submit();
 assert.equal(v.get("status").dataset.state,"ready");assert.equal(v.get("reports").textContent,"6");assert.equal(v.get("pairs").textContent,"36");
 assert.equal(v.get("bytes").textContent,String(Buffer.byteLength(setRaw)));assert.equal(v.get("sha").textContent,hash(setRaw));
 assert.equal(v.get("batch-sha").textContent,hash(refRaw));assert.equal(v.get("matched").textContent,"6");
 assert.equal(v.get("same-version-different").textContent,"6");assert.equal(v.get("different-version").textContent,"24");
 assert.equal(v.get("authority").textContent,"권한 없음");assert.equal(v.get("rollout").textContent,"MAINNET NO-GO");
 v.clear();empty(v,"empty");
});
test("missing independent reference never shows previously verified data",async()=>{
 const v=view();v.select(set(),ref());await v.submit();assert.equal(v.get("status").dataset.state,"ready");
 v.select(set(),null);empty(v,"empty");await v.submit();empty(v,"unavailable");
});
test("bad reference or noncanonical package rejects all results",async()=>{
 const v=view(),p=JSON.parse(setRaw),r=JSON.parse(refRaw);
 const cases=[
  [set(),file("{}")],[set(),file(refRaw+" ")],
  [set(),file(JSON.stringify({...r,rows:r.rows.slice(0,-1)}))],
  [file(JSON.stringify({...p,batchRecordJSON:"{}"})),ref()],
  [file(JSON.stringify({...p,reports:p.reports.slice().reverse()})),ref()],
  [file(setRaw+"\n"),ref()],
  [file(JSON.stringify({...p,extra:"unexpected"})),ref()],
  [file(setRaw.replace('"schema":','"schema":"different","schema":')),ref()]
 ];
 for(const [a,b] of cases){
  v.select(a,b);await v.submit();empty(v,"unavailable");
  await assert.rejects(verify(a,b,webcrypto.subtle));
 }
});
test("bounded fatal UTF-8 decoding and unavailable crypto reject",async()=>{
 for(const a of [file(Buffer.from([0xff])),file("\ufeff"+setRaw),file(Buffer.alloc(2*1024*1024+1))])
  await assert.rejects(verify(a,ref(),webcrypto.subtle));
 await assert.rejects(verify(set(),ref(),null));
 const v=view(null);v.select(set(),ref());await v.submit();empty(v,"unavailable");
});
test("clearing during a digest prevents stale results or further digest calls",async()=>{
 let calls=0,finish;const v=view({subtle:{digest(){calls++;return new Promise(r=>{finish=r;});}}});
 v.select(set(),ref());const pending=v.submit();
 while(!finish)await new Promise(r=>setImmediate(r));
 empty(v,"loading");v.clear();empty(v,"empty");
 finish(new Uint8Array(32).buffer);await pending;
 empty(v,"empty");assert.equal(calls,1);
});
test("new file selection invalidates prior pending result",async()=>{
 let finish;const v=view({subtle:{digest(){return new Promise(r=>{finish=r;});}}});
 v.select(set(),ref());const first=v.submit();
 while(!finish)await new Promise(r=>setImmediate(r));
 v.select(null,ref());await v.submit();empty(v,"unavailable");
 finish(new Uint8Array(32).buffer);await first;empty(v,"unavailable");
});
test("retired check does not read any selected file",async()=>{
 let reads=0;const unused={size:1,arrayBuffer:async()=>{reads++;return new ArrayBuffer(1);}};
 await assert.rejects(verify(unused,unused,webcrypto.subtle,()=>false),/retired/);assert.equal(reads,0);
});
test("generate from six native SDK reports, exact portable file and independent reference",async()=>{
 const result=await generate(reports(),ref(),webcrypto.subtle);
 assert.equal(result.raw,setRaw);
 assert.equal(JSON.stringify(result.summary),await cli(["check-restore-set",setPath,refPath]));
 assert.deepEqual(await verify(file(result.raw),ref(),webcrypto.subtle),result.summary);
 assert.equal((await generate(reports().reverse(),file(refRaw+"\n"),webcrypto.subtle)).raw,setRaw);
});
test("generation rejects incomplete, duplicate, invalid, modified or oversized reports",async()=>{
 const valid=reports();
 for(const input of [[],valid.slice(0,5),[...valid,valid[0]],[...valid.slice(1),valid[1]],
   [file("{}"),...valid.slice(1)],[file(rawReports[0].reportJSON+" "),...valid.slice(1)],
   [file(Buffer.alloc(16385)),...valid.slice(1)],[file(Buffer.from([0xff])),...valid.slice(1)]])
  await assert.rejects(generate(input,ref(),webcrypto.subtle));
});
test("generation never accepts missing or noncanonical separate batch reference",async()=>{
 for(const reference of [null,file("{}"),file(refRaw+" "),file(JSON.stringify({...JSON.parse(refRaw),rows:JSON.parse(refRaw).rows.slice().reverse()}))])
  await assert.rejects(generate(reports(),reference,webcrypto.subtle));
 await assert.rejects(generate(reports(),ref(),null));
});
test("generated HTML downloads exact SDK restore set and reimports it",async()=>{
 const v=view();v.select(null,ref());v.selectReports(reports().reverse());
 await v.generate();
 assert.equal(v.get("status").dataset.state,"generated");
 assert.equal(v.get("download").hidden,false);
 const url=v.get("download").href,prefix="data:application/json;charset=utf-8,";
 assert.ok(url.startsWith(prefix));
 const raw=decodeURIComponent(url.slice(prefix.length));assert.equal(raw,setRaw);
 assert.equal(v.get("sha").textContent,hash(raw));assert.equal(v.get("pairs").textContent,"36");
 v.select(file(raw),ref());await v.submit();
 assert.equal(v.get("status").dataset.state,"ready");assert.equal(v.get("download").hidden,true);
 v.clear();empty(v,"empty");
});
test("invalid selection after generation clears download and summary",async()=>{
 const v=view();v.select(null,ref());v.selectReports(reports());await v.generate();
 assert.equal(v.get("status").dataset.state,"generated");
 v.selectReports(reports().slice(0,5));empty(v,"empty");await v.generate();empty(v,"unavailable");
});
test("generation cancellation retires pending digest, prevents download",async()=>{
 let calls=0,finish;
 const v=view({subtle:{digest(){calls++;return new Promise(r=>{finish=r;});}}});
 v.select(null,ref());v.selectReports(reports());const pending=v.generate();
 while(!finish)await new Promise(r=>setImmediate(r));
 empty(v,"loading");v.clear();empty(v,"empty");finish(new Uint8Array(32).buffer);await pending;
 empty(v,"empty");assert.equal(calls,1);
});
test("retired generation never reads inputs",async()=>{
 let reads=0;const unread={size:1,arrayBuffer:async()=>{reads++;return new ArrayBuffer(1);}};
 await assert.rejects(generate(Array(6).fill(unread),unread,webcrypto.subtle,()=>false),/retired/);
 assert.equal(reads,0);
});
test("saved verification summary matches freshly recomputed SDK-compatible result",async()=>{
 const expected=await cli(["check-restore-set",setPath,refPath]);
 for(const raw of [expected,expected+"\n"]){
  const checked=await verifySummary(set(),ref(),file(raw),webcrypto.subtle);
  assert.equal(JSON.stringify(checked),expected);
 }
});
test("stored summary never replaces the underlying set or independent batch",async()=>{
 const expected=await cli(["check-restore-set",setPath,refPath]);
 for(const [a,b,c] of [[null,ref(),file(expected)],[set(),null,file(expected)],[set(),ref(),null],[set(),file("{}"),file(expected)],[file("{}"),ref(),file(expected)]])
  await assert.rejects(verifySummary(a,b,c,webcrypto.subtle));
});
test("stored summary has bounded UTF-8 and exact canonical byte comparison",async()=>{
 const expected=await cli(["check-restore-set",setPath,refPath]),parsed=JSON.parse(expected);
 for(const raw of [expected+" ",expected+"\n\n","\ufeff"+expected,Buffer.from([0xff]),Buffer.alloc(4097),JSON.stringify({...parsed,authority:"OTHER"}),JSON.stringify({...parsed,bytes:1}),JSON.stringify({...parsed,sha256:"0".repeat(64)}),JSON.stringify({...parsed,extra:"unexpected"}),expected.replace('"schema":','"schema":"other","schema":')])
  await assert.rejects(verifySummary(set(),ref(),file(raw),webcrypto.subtle));
});
test("HTML summary export equals CLI stdout, and reimport is explicitly matched",async()=>{
 const expected=await cli(["check-restore-set",setPath,refPath]);
 const v=view();v.select(set(),ref());await v.submit();
 assert.equal(v.get("status").dataset.state,"ready");
 assert.equal(v.get("summary-match").textContent,"미선택");
 assert.equal(v.get("summary-download").hidden,false);
 const prefix="data:application/json;charset=utf-8,";
 const link=v.get("summary-download").href;
 assert.ok(link.startsWith(prefix));
 const downloaded=decodeURIComponent(link.slice(prefix.length));
 assert.equal(downloaded,expected+"\n");
 v.selectSummary(file(downloaded));empty(v,"empty");await v.submit();
 assert.equal(v.get("status").dataset.state,"ready");assert.equal(v.get("summary-match").textContent,"일치");
 v.selectSummary(file("{}"));empty(v,"empty");await v.submit();empty(v,"unavailable");
});
test("generation with optional stored summary publishes both outputs only on exact match",async()=>{
 const v=view();v.select(null,ref());v.selectReports(reports());
 const expected=await cli(["check-restore-set",setPath,refPath]);
 v.selectSummary(file(expected+"\n"));await v.generate();
 assert.equal(v.get("status").dataset.state,"generated");assert.equal(v.get("summary-match").textContent,"일치");
 assert.equal(v.get("download").hidden,false);assert.equal(v.get("summary-download").hidden,false);
 v.selectSummary(file("{}"));await v.generate();empty(v,"unavailable");
});
test("retiring while stored summary is being read clears all outputs",async()=>{
 const v=view();v.select(set(),ref());
 let finish;
 const bytes=new TextEncoder().encode(await cli(["check-restore-set",setPath,refPath]));
 v.selectSummary({size:bytes.length,arrayBuffer:()=>new Promise(r=>{finish=r;})});
 const pending=v.submit();while(!finish)await new Promise(r=>setImmediate(r));
 empty(v,"loading");v.clear();finish(bytes.buffer);await pending;empty(v,"empty");
});
