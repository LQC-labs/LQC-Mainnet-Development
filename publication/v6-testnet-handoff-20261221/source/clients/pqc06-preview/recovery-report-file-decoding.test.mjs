// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {readRecoveryReportFile,recoveryContinuityReport} from "./recovery-continuity-report.mjs";
import {compareRecoveryReports} from "./recovery-report-comparison.mjs";

const names=["draft","submitted","review","closed","cancelled","expired"];
const inputs=names.map(n=>readFileSync(new URL("./testdata/continuity-reports/"+n+".json",import.meta.url),"utf8"));
const makeFile=(...parts)=>new File(parts,"test-report.json",{type:"application/json"});
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
function viewer(){
 const elements=Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(m=>{const events=new Map();return [m[1],{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){events.set(n,f);},dispatch(n){return events.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({TextDecoder,document:{getElementById:id=>elements[id]}}),{timeout:1000});
 const get=id=>elements[id],select=(id,file)=>{get(id).files=[file];return get(id).dispatch("change");};
 const single=raw=>{get("recoveryreport-json").value=raw;get("recoveryreport-form").dispatch("submit");};
 const pair=(a,b)=>{get("reportpair-left-json").value=a;get("reportpair-right-json").value=b;get("reportpair-form").dispatch("submit");};
 return {get,select,single,pair};
}
function assertBlank(v,prefix,fields){for(const k of fields)assert.equal(v.get(prefix+k).textContent,"—",k);}
const singleFields=["status-value","revision","version","hash","source-check","authority","rollout"];
const pairFields=["leftStatus","rightStatus","leftVersion","rightVersion","leftHash","rightHash","leftTick","rightTick","leftExpiry","rightExpiry","versionCheck","hashCheck","requestCheck"];
for(const [i,name] of names.entries())test("native File bytes preserve canonical Go report: "+name,async()=>{
 const raw=inputs[i],file=makeFile(raw);
 assert.equal(await readRecoveryReportFile(file),raw);
 assert.equal(recoveryContinuityReport(await readRecoveryReportFile(file)).kind,"ready");
 const v=viewer();
 await v.select("recoveryreport-file",file);
 assert.equal(v.get("recoveryreport-status").dataset.state,"ready");
 await v.select("reportpair-left-file",file);
 await v.select("reportpair-right-file",file);
 v.get("reportpair-form").dispatch("submit");
 assert.equal(v.get("reportpair-status").dataset.state,"matched");
 assert.equal(v.get("recoveryreport-hash").textContent,JSON.parse(raw).restored.core.commitHash);
});
test("valid CRLF and exact byte cap remain allowed",async()=>{
 const raw=JSON.stringify(JSON.parse(inputs[0]),null,2).replaceAll("\n","\r\n");
 const padded=raw+" ".repeat(16384-Buffer.byteLength(raw));
 assert.equal(await readRecoveryReportFile(makeFile(padded)),padded);
 assert.equal(compareRecoveryReports(inputs[0],padded).kind,"matched");
 await assert.rejects(readRecoveryReportFile(makeFile(padded+" ")));
});
test("reader preserves valid non-ASCII bytes without normalization",async()=>{
 const raw='{"text":"한글 é 😀 �"}';
 assert.equal(await readRecoveryReportFile(makeFile(raw)),raw);
});
const sample=inputs[0];
const cases=[
 ["leading UTF-8 BOM",()=>makeFile(Uint8Array.of(0xef,0xbb,0xbf),sample)],
 ["invalid UTF-8 leading byte",()=>makeFile(Uint8Array.of(0xff),sample)],
 ["truncated multibyte sequence",()=>makeFile(sample,Uint8Array.of(0xe2,0x82))],
 ["invalid UTF-8 surrogate encoding",()=>makeFile(sample,Uint8Array.of(0xed,0xa0,0x80))],
 ["UTF-16LE encoded text",()=>makeFile(Buffer.from(sample,"utf16le"))],
 ["zero byte length",()=>makeFile("")],
 ["oversize",()=>makeFile(sample," ".repeat(16384))],
 ["length mismatch",()=>({size:1,arrayBuffer:()=>makeFile(sample).arrayBuffer()})],
 ["missing byte reader",()=>({size:Buffer.byteLength(sample),text:async()=>sample})],
 ["rejected read",()=>({size:Buffer.byteLength(sample),arrayBuffer:async()=>{throw Error("read failed");}})],
 ["non-buffer return",()=>({size:Buffer.byteLength(sample),arrayBuffer:async()=>sample})],
];
for(const [name,make] of cases)test("local report file error clears every displayed field: "+name,async()=>{
 // UTF-16LE here is not valid JSON after UTF-8 decoding (NULs), although
 // the ASCII subset itself is valid UTF-8. Test the complete read + parse path.
 if(name==="UTF-16LE encoded text"){
  const decoded=await readRecoveryReportFile(make());
  assert.equal(recoveryContinuityReport(decoded).kind,"unavailable");
 }else await assert.rejects(readRecoveryReportFile(make()));
 const v=viewer();v.single(sample);
 assert.equal(v.get("recoveryreport-status").dataset.state,"ready");
 await v.select("recoveryreport-file",make());
 assert.equal(v.get("recoveryreport-status").dataset.state,"unavailable");assertBlank(v,"recoveryreport-",singleFields);
 for(const slot of ["left","right"]){
  v.pair(sample,sample);
  assert.equal(v.get("reportpair-status").dataset.state,"matched");
  await v.select("reportpair-"+slot+"-file",make());
  v.get("reportpair-form").dispatch("submit");
  assert.equal(v.get("reportpair-status").dataset.state,"unavailable");assertBlank(v,"reportpair-",pairFields);
  // Clear file error and return to valid local input.
  v.get("reportpair-clear").dispatch("click");
 }
});
test("normal BOM-stripping text API is not used",async()=>{
 const f=makeFile(Uint8Array.of(0xef,0xbb,0xbf),sample);
 assert.equal(await f.text(),sample);
 await assert.rejects(readRecoveryReportFile(f));
 const file={size:Buffer.byteLength(sample),arrayBuffer:()=>makeFile(sample).arrayBuffer(),text:async()=>assert.fail("text() must not run")};
 assert.equal(await readRecoveryReportFile(file),sample);
});
test("oversize metadata refuses read before calling arrayBuffer",async()=>{
 let calls=0;
 await assert.rejects(readRecoveryReportFile({size:16385,arrayBuffer:async()=>{calls++;return new ArrayBuffer(16385);}}));
 assert.equal(calls,0);
});
