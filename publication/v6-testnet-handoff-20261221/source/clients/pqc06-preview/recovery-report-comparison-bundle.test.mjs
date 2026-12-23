// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {exportRecoveryReportBundle,recoveryReportBundleState} from "./recovery-report-comparison.mjs";
import {recoveryReportInRange,recoveryReportTextInRange} from "./recovery-continuity-report.mjs";
const names=["draft","submitted","review","closed","cancelled","expired"];
const reports=Object.fromEntries(names.map(n=>[n,readFileSync(new URL("./testdata/continuity-reports/"+n+".json",import.meta.url),"utf8")]));
const sdk=JSON.parse(readFileSync(new URL("./testdata/continuity-reports/sdk-comparison-pairs.json",import.meta.url),"utf8"));
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
const fields=["kind","left-status","right-status","left-version","right-version","left-hash","right-hash","authority","rollout"];
const localPrefix="data:application/json;charset=utf-8,";
function viewer(){
 const els=Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(m=>{const handlers=new Map();return [m[1],{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({TextDecoder,document:{getElementById:id=>els[id]}}),{timeout:1000});
 const get=x=>els["reportbundle-"+x],pair=x=>els["reportpair-"+x];
 const compare=(a,b)=>{pair("left-json").value=a;pair("right-json").value=b;pair("form").dispatch("submit");};
 const submit=raw=>{get("json").value=raw;return get("form").dispatch("submit");};
 const choose=(...files)=>{get("file").files=files;return get("file").dispatch("change");};
 const exported=()=>{const link=pair("bundle-download");assert.equal(link.hidden,false);assert(link.href.startsWith(localPrefix));return decodeURIComponent(link.href.slice(localPrefix.length));};
 return {get,pair,compare,submit,choose,exported};
}
const makeFile=(...parts)=>new File(parts,"bundle.json",{type:"application/json"});
const a=reports.draft,b=reports.submitted,raw=exportRecoveryReportBundle(a,b);
function unavailable(v){assert.equal(v.get("status").dataset.state,"unavailable");for(const f of fields)assert.equal(v.get(f).textContent,"—",f);}
assert.equal(sdk.length,36);
for(const {leftCase,rightCase,result} of sdk)test("self-contained TEST comparison bundle: "+leftCase+" / "+rightCase,async()=>{
 const left=reports[leftCase],right=reports[rightCase],exported=exportRecoveryReportBundle(left,right);
 assert.equal(exported,exportRecoveryReportBundle(left,right));
 const bundle=JSON.parse(exported);assert.equal(bundle.leftReportJSON,left);assert.equal(bundle.rightReportJSON,right);
 assert.deepEqual(JSON.parse(bundle.comparisonJSON),result);
 const state=recoveryReportBundleState(exported);assert.equal(state.kind,"ready");assert.equal(state.data.kind,result.kind);
 assert.equal(state.data.leftVersion,String(result.left.version));assert.equal(state.data.rightHash,result.right.hash);
 const v=viewer();v.compare(left,right);assert.equal(v.exported(),exported);
 await v.choose(makeFile(exported));assert.equal(v.get("status").dataset.state,"ready");
 assert.equal(v.get("kind").textContent,result.kind);assert.equal(v.get("left-hash").textContent,result.left.hash);
 assert.equal(v.get("right-hash").textContent,result.right.hash);assert.equal(v.get("rollout").textContent,"MAINNET NO-GO");
 assert.match(v.get("status").textContent,/증명하지 않습니다/);
});
test("independent recheck accepts harmless outer formatting and exact original input text",()=>{
 const a2=" \n"+a+"\r\n",b2="\t"+b;
 const text=exportRecoveryReportBundle(a2,b2),bundle=JSON.parse(text);
 assert.equal(bundle.leftReportJSON,a2);assert.equal(bundle.rightReportJSON,b2);
 assert.equal(recoveryReportBundleState(JSON.stringify(Object.fromEntries(Object.entries(bundle).reverse()),null,2)).kind,"ready");
});
test("valid sources at 16384 bytes export and recheck within bundle limit",()=>{
 const left=a+"\n".repeat(16384-Buffer.byteLength(a)),right=b+"\t".repeat(16384-Buffer.byteLength(b));
 const text=exportRecoveryReportBundle(left,right);
 assert(text);assert(Buffer.byteLength(text)>32768&&Buffer.byteLength(text)<=73728);
 assert.equal(recoveryReportBundleState(text).kind,"ready");
 const exactly=text+" ".repeat(73728-Buffer.byteLength(text));
 assert.equal(recoveryReportBundleState(exactly).kind,"ready");
 assert.equal(recoveryReportBundleState(exactly+" ").kind,"unavailable");
 assert(recoveryReportInRange("a".repeat(16384)));assert(!recoveryReportInRange("a".repeat(16385)));
 assert(recoveryReportTextInRange("é".repeat(36864),73728));assert(!recoveryReportTextInRange("é".repeat(36865),73728));
});
test("bundle rejects invalid source report before generation",()=>{
 for(const [left,right] of [["",b],[a,""],["{}",b],[a,b+" ".repeat(16384)],[a,b.replace('"revision":1','"revision":1e0')]]){
  assert.equal(exportRecoveryReportBundle(left,right),null);
 }
});
const mutations=[
 ["schema",x=>{x.schema="OTHER";}],["scope",x=>{x.scope="OTHER";}],["authority",x=>{x.authority="OTHER";}],
 ["rollout",x=>{x.rolloutStatus="OTHER";}],["missing field",x=>{delete x.rightReportJSON;}],["unknown field",x=>{x.extra="OTHER";}],
 ["source object instead of text",x=>{x.rightReportJSON=JSON.parse(x.rightReportJSON);}],
 ["comparison object instead of text",x=>{x.comparisonJSON=JSON.parse(x.comparisonJSON);}],
 ["different left source",x=>{x.leftReportJSON=reports.review;}],
 ["different stored comparison",x=>{x.comparisonJSON=JSON.stringify({...JSON.parse(x.comparisonJSON),authority:"OTHER"});}],
 ["numeric representation in original input",x=>{x.leftReportJSON=x.leftReportJSON.replace('"revision":0','"revision":-0');}],
 ["numerical representation in claim",x=>{x.comparisonJSON=x.comparisonJSON.replace('"revision":0','"revision":0.0');}],
 ["duplicate inner member",x=>{x.leftReportJSON=x.leftReportJSON.replace('"revision":0','"revision":0,"revision":0');}],
 ["duplicate outer member",x=>JSON.stringify(x).replace('"schema":','"schema":"OTHER","schema":')],
 ["oversize inner report",x=>{x.rightReportJSON+= " ".repeat(16384);}],
 ["invalid inner UTF16",x=>{x.leftReportJSON+="\ud800";}],
 ["malformed outer",()=>"{"] , ["BOM",x=>"\ufeff"+JSON.stringify(x)],
];
for(const [name,mutate] of mutations)test("invalid bundle clears all previous output: "+name,()=>{
 const x=JSON.parse(raw),returned=mutate(x),bad=typeof returned==="string"?returned:JSON.stringify(x);
 const v=viewer();v.submit(raw);assert.equal(v.get("status").dataset.state,"ready");
 assert.equal(recoveryReportBundleState(bad).kind,"unavailable");v.submit(bad);unavailable(v);
});
test("bundle link is hidden and cleared on source edit or clear",()=>{
 const v=viewer();v.compare(a,b);assert.equal(v.exported(),raw);
 assert.match(html,/<a id="reportpair-bundle-download" download="LQC-PQC06-TEST-Report-Comparison-Bundle\.json" hidden>/);
 v.pair("left-json").dispatch("input");assert.equal(v.pair("bundle-download").hidden,true);assert.equal(v.pair("bundle-download").href,"");
 v.compare(a,b);v.pair("clear").dispatch("click");assert.equal(v.pair("bundle-download").hidden,true);assert.equal(v.pair("bundle-download").href,"");
});
test("invalid bundle file bytes and length clear earlier display",async()=>{
 const v=viewer();
 for(const file of [makeFile(Uint8Array.of(0xef,0xbb,0xbf),raw),makeFile(Uint8Array.of(0xff),raw),makeFile(raw+" ".repeat(73728)),{size:5,arrayBuffer:()=>makeFile(raw).arrayBuffer()},makeFile("")]){
  await v.choose(makeFile(raw));assert.equal(v.get("status").dataset.state,"ready");
  await v.choose(file);unavailable(v);
 }
});
test("clear during bundle file read suppresses obsolete result",async()=>{
 const v=viewer();let resolve;const task=v.choose({size:Buffer.byteLength(raw),arrayBuffer:()=>new Promise(r=>resolve=r)});
 assert.equal(v.get("status").dataset.state,"loading");v.get("clear").dispatch("click");
 resolve(await makeFile(raw).arrayBuffer());await task;assert.equal(v.get("status").dataset.state,"empty");assert.equal(v.get("json").value,"");
});
test("newer bundle input wins over pending file read",async()=>{
 const v=viewer();let resolve;const task=v.choose({size:Buffer.byteLength(raw),arrayBuffer:()=>new Promise(r=>resolve=r)});
 const next=exportRecoveryReportBundle(b,b);
 await v.choose(makeFile(next));assert.equal(v.get("kind").textContent,"matched");
 resolve(await makeFile(raw).arrayBuffer());await task;assert.equal(v.get("json").value,next);assert.equal(v.get("kind").textContent,"matched");
});
