// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
const names=["draft","submitted","review","closed","cancelled","expired"];
const reports=Object.fromEntries(names.map(n=>[n,readFileSync(new URL("./testdata/continuity-reports/"+n+".json",import.meta.url),"utf8")]));
const sdk=JSON.parse(readFileSync(new URL("./testdata/continuity-reports/sdk-comparison-pairs.json",import.meta.url),"utf8"));
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
const localPrefix="data:application/json;charset=utf-8,";
const makeFile=(...parts)=>new File(parts,"result.json",{type:"application/json"});
function viewer(){
 const els=Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(m=>{const events=new Map();return [m[1],{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){events.set(n,f);},dispatch(n){return events.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({TextDecoder,document:{getElementById:id=>els[id]}}),{timeout:1000});
 const get=x=>els["reportpair-"+x], compare=(a,b)=>{get("left-json").value=a;get("right-json").value=b;get("form").dispatch("submit");};
 const select=(slot,...files)=>{get(slot+"-file").files=files;return get(slot+"-file").dispatch("change");};
 const verify=()=>{get("verify").dispatch("click");return get("verify-status").dataset.state;};
 const exported=()=>{assert.equal(get("export-download").hidden,false);const url=get("export-download").href;assert(url.startsWith(localPrefix));const raw=decodeURIComponent(url.slice(localPrefix.length));assert.equal(raw,get("export-json").value);return raw;};
 return {get,compare,select,verify,exported};
}
const a=reports.draft,b=reports.submitted;
assert.equal(sdk.length,36);
for(const {leftCase,rightCase,result} of sdk)test("SDK pair file interoperability: "+leftCase+" / "+rightCase,async()=>{
 const v=viewer();assert.equal(v.get("export-download").hidden,true);
 v.compare(reports[leftCase],reports[rightCase]);
 const raw=v.exported();assert.deepEqual(JSON.parse(raw),result);
 await v.select("verify",makeFile(JSON.stringify(result,null,2)));
 assert.equal(v.get("verify-status").dataset.state,"empty");assert.equal(v.verify(),"matched");
 // The exact generated local-download contents can be supplied again.
 await v.select("verify",makeFile(raw));
 assert.equal(v.get("verify-status").dataset.state,"empty");assert.equal(v.verify(),"matched");
});
test("download link is local, explicitly labeled and absent until validity",()=>{
 assert.match(html,/<a id="reportpair-export-download" download="LQC-PQC06-TEST-Report-Comparison\.json" hidden>/);
 const v=viewer();assert.equal(v.get("export-download").href,"");
 v.compare(a,b);assert(v.exported());
 v.get("left-json").dispatch("input");assert.equal(v.get("export-download").hidden,true);assert.equal(v.get("export-download").href,"");assert.equal(v.get("export-json").value,"");
 v.compare(a,b);v.get("clear").dispatch("click");assert.equal(v.get("export-download").hidden,true);assert.equal(v.get("export-download").href,"");
 v.compare(a,"{}");assert.equal(v.get("export-download").hidden,true);
});
test("malformed and differing file content does not match",async()=>{
 const v=viewer();v.compare(a,b);const raw=v.exported();
 for(const [text,expect] of [["{","unavailable"],[raw.replace('"revision":0','"revision":0.0'),"unavailable"],[raw.replace('"authority":"NO_AUTHORIZATION"','"authority":"OTHER"'),"different"]]){
  await v.select("verify",makeFile(text));assert.equal(v.get("verify-status").dataset.state,"empty");assert.equal(v.verify(),expect);
 }
 // The verification status and valid source export are independent.
 assert.equal(v.exported(),raw);
});
const bad=[
 ["BOM",raw=>makeFile(Uint8Array.of(0xef,0xbb,0xbf),raw)],
 ["invalid UTF-8",raw=>makeFile(Uint8Array.of(0xff),raw)],
 ["oversize",raw=>makeFile(raw," ".repeat(16384))],
 ["empty",()=>makeFile("")],
 ["whitespace",()=>makeFile("   ")],
 ["wrong length",raw=>({size:1,arrayBuffer:()=>makeFile(raw).arrayBuffer()})],
 ["bad reader",raw=>({size:Buffer.byteLength(raw),text:async()=>raw})],
 ["read error",raw=>({size:Buffer.byteLength(raw),arrayBuffer:async()=>{throw Error("read failed");}})],
];
for(const [name,create] of bad)test("failed claim file read clears previous verification: "+name,async()=>{
 const v=viewer();v.compare(a,b);const raw=v.exported();
 await v.select("verify",makeFile(raw));assert.equal(v.verify(),"matched");
 await v.select("verify",create(raw));assert.equal(v.get("verify-json").value,"");assert.equal(v.verify(),"unavailable");
 await v.select("verify",makeFile(raw));assert.equal(v.verify(),"matched");
});
test("file deselection or multiple files clears claim",async()=>{
 const v=viewer();v.compare(a,b);const raw=v.exported();const file=makeFile(raw);
 await v.select("verify",file);assert.equal(v.verify(),"matched");
 await v.select("verify");assert.equal(v.get("verify-json").value,"");assert.equal(v.verify(),"unavailable");
 await v.select("verify",file,file);assert.equal(v.get("verify-json").value,"");assert.equal(v.verify(),"unavailable");
});
function delayed(raw){
 let resolve;const file={size:Buffer.byteLength(raw),arrayBuffer:()=>new Promise(r=>resolve=r)};
 return {file,finish:async()=>resolve(await makeFile(raw).arrayBuffer())};
}
test("pending comparison file does not retain verification; clear invalidates old read",async()=>{
 const v=viewer();v.compare(a,b);const raw=v.exported(),slow=delayed(raw);
 await v.select("verify",makeFile(raw));assert.equal(v.verify(),"matched");
 const task=v.select("verify",slow.file);assert.equal(v.get("verify-json").value,"");assert.equal(v.verify(),"loading");
 v.get("form").dispatch("submit");assert.equal(v.verify(),"loading");
 v.get("clear").dispatch("click");await slow.finish();await task;
 assert.equal(v.get("verify-json").value,"");assert.equal(v.get("verify-status").dataset.state,"empty");assert.equal(v.get("export-download").hidden,true);
});
test("newer comparison file takes precedence over earlier pending file",async()=>{
 const v=viewer();v.compare(a,b);const raw=v.exported(),slow=delayed(raw);
 const task=v.select("verify",slow.file);
 const other=JSON.stringify({...JSON.parse(raw),authority:"OTHER"});
 await v.select("verify",makeFile(other));assert.equal(v.verify(),"different");
 await slow.finish();await task;assert.equal(v.get("verify-json").value,other);assert.equal(v.verify(),"different");
});
test("manual edit invalidates pending file and remains available after failed file",async()=>{
 const v=viewer();v.compare(a,b);const raw=v.exported(),slow=delayed(raw);
 const task=v.select("verify",slow.file);
 v.get("verify-json").value=raw;v.get("verify-json").dispatch("input");assert.equal(v.verify(),"matched");
 await slow.finish();await task;assert.equal(v.verify(),"matched");
 await v.select("verify",makeFile(Uint8Array.of(0xff),raw));assert.equal(v.verify(),"unavailable");
 v.get("verify-json").value=raw;v.get("verify-json").dispatch("input");assert.equal(v.verify(),"matched");
});
test("source file read invalidates export and pending pair never verifies",async()=>{
 const v=viewer();v.compare(a,b);const raw=v.exported(),slow=delayed(a);
 await v.select("verify",makeFile(raw));assert.equal(v.verify(),"matched");
 const task=v.select("left",slow.file);assert.equal(v.get("export-download").hidden,true);assert.equal(v.verify(),"unavailable");
 await slow.finish();await task;v.get("form").dispatch("submit");assert.equal(v.exported(),raw);assert.equal(v.verify(),"matched");
});
