import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {recoveryContinuityReport,recoveryReportInRange} from "./recovery-continuity-report.mjs";
import {compareRecoveryReports} from "./recovery-report-comparison.mjs";

const names=["draft","submitted","review","closed","cancelled","expired"];
const fixtures=names.map(name=>readFileSync(new URL("./testdata/continuity-reports/"+name+".json",import.meta.url),"utf8"));
function numericMembers(raw){
 return [...raw.matchAll(/"(storageVersion|walletStorageVersion|revision|tick|expiryTick)":([0-9]+)/g)].map(m=>({key:m[1],value:m[2],start:m.index+m[0].length-m[2].length}));
}
function replaceMember(raw,member,value){return raw.slice(0,member.start)+value+raw.slice(member.start+member.value.length);}
function assertRejected(raw,canonical){
 assert.equal(recoveryContinuityReport(raw).kind,"unavailable");
 for(const [a,b] of [[canonical,raw],[raw,canonical]]){
  const result=compareRecoveryReports(a,b);assert.equal(result.kind,"unavailable");assert.equal(result.data,null);
 }
}
for(const [i,name] of names.entries()){
 test("canonical Go report and harmless formatting variants: "+name,()=>{
  const raw=fixtures[i],record=JSON.parse(raw);
  const reordered=JSON.stringify(Object.fromEntries(Object.entries(record).reverse()),null,2);
  const escapedKey=raw.replace('"schema":','"\\u0073chema":');
  const escapedDigit=raw.replace('"fixture-request-0001"','"fixture-request-\\u0030001"');
  for(const x of [raw,reordered,escapedKey,escapedDigit]){
   assert.deepEqual(JSON.parse(x),record);
   assert.equal(recoveryContinuityReport(x).kind,"ready");
   assert.equal(compareRecoveryReports(raw,x).kind,"matched");
  }
 });
 test("original number notation at every TEST report field: "+name,()=>{
  const raw=fixtures[i],members=numericMembers(raw);
  assert.equal(members.length,22);
  for(const m of members){
   for(const repr of [m.value+".0",m.value+"e0"]){
    const changed=replaceMember(raw,m,repr);
    assert.deepEqual(JSON.parse(changed),JSON.parse(raw)); // same value; unsupported representation
    assertRejected(changed,raw);
   }
   if(m.value==="0"){
    const changed=replaceMember(raw,m,"-0");
    assert.equal(JSON.stringify(JSON.parse(changed)),JSON.stringify(JSON.parse(raw)));
    assertRejected(changed,raw);
   }
  }
 });
}
test("shared UTF-8 size bound uses bytes, including multibyte characters",()=>{
 assert(recoveryReportInRange("a".repeat(16384)));
 assert(!recoveryReportInRange("a".repeat(16385)));
 assert(recoveryReportInRange("é".repeat(8192)));
 assert(!recoveryReportInRange("é".repeat(8193)));
 assert(recoveryReportInRange("😀".repeat(4096)));
 assert(!recoveryReportInRange("😀".repeat(4097)));
 assert(!recoveryReportInRange("\ud800"));assert(!recoveryReportInRange("\udfff"));
 assert(!recoveryReportInRange(null));
});
test("exact report byte boundary unchanged",()=>{
 const raw=fixtures[0],padded=raw+" ".repeat(16384-Buffer.byteLength(raw));
 assert.equal(Buffer.byteLength(padded),16384);
 assert.equal(recoveryContinuityReport(padded).kind,"ready");
 assert.equal(compareRecoveryReports(raw,padded).kind,"matched");
 assertRejected(padded+" ",raw);
});
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
function doc(){
 const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(ids.length,new Set(ids).size);
 const elements=Object.fromEntries(ids.map(id=>{const handlers=new Map();return [id,{textContent:"",value:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({TextDecoder,document:{getElementById:id=>elements[id]}}),{timeout:1000});
 return id=>elements[id];
}
function single(get,raw){get("recoveryreport-json").value=raw;return get("recoveryreport-form").dispatch("submit");}
function pair(get,a,b){get("reportpair-left-json").value=a;get("reportpair-right-json").value=b;return get("reportpair-form").dispatch("submit");}
test("generated viewer rejects non-integer representations and clears prior outputs",()=>{
 const get=doc(),raw=fixtures[0];
 const member=numericMembers(raw).find(m=>m.key==="revision");
 for(const value of ["0.0","0e0","-0"]){
  single(get,raw);pair(get,raw,raw);
  assert.equal(get("recoveryreport-status").dataset.state,"ready");assert.equal(get("reportpair-status").dataset.state,"matched");
  const other=replaceMember(raw,member,value);
  single(get,other);pair(get,raw,other);
  assert.equal(get("recoveryreport-status").dataset.state,"unavailable");assert.equal(get("recoveryreport-hash").textContent,"—");
  assert.equal(get("reportpair-status").dataset.state,"unavailable");
  assert.equal(get("reportpair-leftHash").textContent,"—");assert.equal(get("reportpair-rightHash").textContent,"—");
 }
});
test("local file presentation uses the same text rules",async()=>{
 const get=doc(),raw=fixtures[0],m=numericMembers(raw).find(m=>m.key==="revision"),other=replaceMember(raw,m,"0e0");
 const f=x=>({size:Buffer.byteLength(x),arrayBuffer:async()=>new Blob([x]).arrayBuffer()});
 single(get,raw);pair(get,raw,raw);
 get("recoveryreport-file").files=[f(other)];await get("recoveryreport-file").dispatch("change");
 assert.equal(get("recoveryreport-status").dataset.state,"unavailable");
 for(const [slot,x] of [["left",raw],["right",other]]){
  get("reportpair-"+slot+"-file").files=[f(x)];
  await get("reportpair-"+slot+"-file").dispatch("change");
 }
 get("reportpair-form").dispatch("submit");
 assert.equal(get("reportpair-status").dataset.state,"unavailable");
 assert.equal(get("reportpair-leftHash").textContent,"—");assert.equal(get("reportpair-rightHash").textContent,"—");
});
