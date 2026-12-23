// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {exportRecoveryReportComparison,verifyRecoveryReportComparison} from "./recovery-report-comparison.mjs";
const names=["draft","submitted","review","closed","cancelled","expired"];
const reports=Object.fromEntries(names.map(n=>[n,readFileSync(new URL("./testdata/continuity-reports/"+n+".json",import.meta.url),"utf8")]));
// Actual Go results from the earlier isolated full integration run.
const prior=JSON.parse(readFileSync(new URL("./testdata/continuity-reports/sdk-comparison-pairs.json",import.meta.url),"utf8"));
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
function viewer(){
 const elements=Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(m=>{const handlers=new Map();return [m[1],{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({TextDecoder,document:{getElementById:id=>elements[id]}}),{timeout:1000});
 const get=x=>elements["reportpair-"+x];
 const compare=(a,b)=>{get("left-json").value=a;get("right-json").value=b;get("form").dispatch("submit");};
 const verify=raw=>{get("verify-json").value=raw;get("verify").dispatch("click");return get("verify-status").dataset.state;};
 const select=(slot,file)=>{get(slot+"-file").files=[file];return get(slot+"-file").dispatch("change");};
 return {get,compare,verify,select};
}
assert.equal(prior.length,36);
for(const {leftCase,rightCase,result} of prior)test("SDK comparison JSON export / recheck: "+leftCase+" / "+rightCase,()=>{
 const a=reports[leftCase],b=reports[rightCase],raw=exportRecoveryReportComparison(a,b);
 assert.deepEqual(JSON.parse(raw),result);
 assert.equal(raw,exportRecoveryReportComparison(a,b)); // deterministic
 assert.equal(verifyRecoveryReportComparison(a,b,raw),"matched");
 assert.equal(verifyRecoveryReportComparison(a,b,JSON.stringify(result,null,2)),"matched");
 const reversed=JSON.stringify(Object.fromEntries(Object.entries(result).reverse()));
 assert.equal(verifyRecoveryReportComparison(a,b,reversed),"matched");
 const v=viewer();v.compare(a,b);assert.equal(v.get("export-json").value,raw);
 assert.equal(v.verify(JSON.stringify(result)),"matched");
 assert.match(v.get("verify-status").textContent,/증명하지 않습니다/);
});
const a=reports.draft,b=reports.submitted,raw=exportRecoveryReportComparison(a,b);
test("no export or verification without two valid source records",()=>{
 for(const [left,right] of [["",b],[a,""],["{",b],[a,b.replace('"revision":1','"revision":1.0')]]){
  assert.equal(exportRecoveryReportComparison(left,right),null);
  assert.equal(verifyRecoveryReportComparison(left,right,raw),"unavailable");
  const v=viewer();v.compare(a,b);assert(v.get("export-json").value);
  v.compare(left,right);assert.equal(v.get("export-json").value,"");assert.equal(v.verify(raw),"unavailable");
 }
});
test("comparison result fields retain exact SDK types and identifiers",()=>{
 for(const [field,value] of Object.entries({schema:"OTHER",scope:"OTHER",kind:"matched",versionOrder:"EQUAL",hashEqual:true,requestEqual:true,authority:"AUTHORIZED",rolloutStatus:"MAINNET_GO",left:null,right:[]})){
  const r=JSON.parse(raw);r[field]=value;
  assert.equal(verifyRecoveryReportComparison(a,b,JSON.stringify(r)),field==="left"||field==="right"?"unavailable":"different",field);
 }
 for(const side of ["left","right"])for(const [field,value] of Object.entries({status:"OTHER",version:"1",revision:"0",tick:null,expiryTick:false,hash:"a".repeat(64)})){
  const r=JSON.parse(raw);r[side][field]=value;
  assert.equal(verifyRecoveryReportComparison(a,b,JSON.stringify(r)),"different",side+"."+field);
 }
});
test("duplicate, extra, missing, noninteger and oversize inputs are not verified",()=>{
 const variants=[
  raw.replace('"schema":','"schema":"OTHER","schema":'),
  raw.replace('"version":1','"version":1,"version":1'),
  raw.replace('"version":1','"version":1.0'),
  raw.replace('"version":1','"version":1e0'),
  raw.replace('"revision":0','"revision":-0'),
  raw.replace('"authority":"NO_AUTHORIZATION",',''),
  raw.replace('"authority":','"extra":false,"authority":'),
  raw+" ".repeat(16384),
  "{", "null", "", "\ufeff"+raw
 ];
 const v=viewer();v.compare(a,b);
 for(const x of variants){assert.equal(verifyRecoveryReportComparison(a,b,x),"unavailable",x.slice(0,100));assert.equal(v.verify(x),"unavailable");}
 assert.equal(v.verify(raw),"matched");
});
test("switching the pair or editing the claim invalidates the earlier verification",()=>{
 const v=viewer();v.compare(a,b);assert.equal(v.verify(raw),"matched");
 v.get("verify-json").dispatch("input");assert.equal(v.get("verify-status").dataset.state,"empty");
 assert.equal(v.verify(raw),"matched");
 v.get("right-json").value=reports.review;v.get("right-json").dispatch("input");
 assert.equal(v.get("export-json").value,"");assert.equal(v.get("verify-status").dataset.state,"empty");
 assert.equal(v.verify(raw),"different");
 v.get("form").dispatch("submit");assert.notEqual(v.get("export-json").value,raw);
 v.get("clear").dispatch("click");assert.equal(v.get("verify-json").value,"");assert.equal(v.get("export-json").value,"");assert.equal(v.get("verify-status").dataset.state,"empty");
});
test("pending and failed file reads cannot retain an old export or verify it",async()=>{
 const v=viewer();v.compare(a,b);assert.equal(v.verify(raw),"matched");
 let resolve;const pending=v.select("right",{size:Buffer.byteLength(b),arrayBuffer:()=>new Promise(r=>resolve=r)});
 assert.equal(v.get("export-json").value,"");assert.equal(v.verify(raw),"unavailable");
 v.get("form").dispatch("submit");assert.equal(v.get("export-json").value,"");
 v.get("clear").dispatch("click");
 resolve(await new File([b],"test.json").arrayBuffer());await pending;
 assert.equal(v.get("export-json").value,"");assert.equal(v.verify(raw),"unavailable");
 v.compare(a,b);await v.select("right",new File([Uint8Array.of(0xff),b],"test.json"));
 assert.equal(v.get("export-json").value,"");assert.equal(v.verify(raw),"unavailable");
});
test("local File records can be exported and verified without clipboard or network",async()=>{
 const v=viewer();await v.select("left",new File([a],"a.json"));await v.select("right",new File([b],"b.json"));
 assert.equal(v.get("export-json").value,"");
 v.get("form").dispatch("submit");assert.equal(v.get("export-json").value,raw);assert.equal(v.verify(raw),"matched");
});
