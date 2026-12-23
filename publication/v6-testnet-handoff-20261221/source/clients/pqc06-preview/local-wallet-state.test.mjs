import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {createHash} from "node:crypto";
import {Script,createContext} from "node:vm";
import {parseLocalWalletState,localWalletState,bindLocalWalletState} from "./local-wallet-state.mjs";
import {parseWalletObservation,parsePersistentObservation,parsePreview} from "./client.mjs";
const read=name=>readFileSync(new URL(name,import.meta.url));
const sample=read("./testdata/local-wallet-state/observation.json"),raw=sample.toString("utf8"),obj=JSON.parse(raw);
const view=["1","미등록 (빈 메모리 TEST)","조회 기록만 표시","MAINNET NO-GO"];
const fields=["storage-version","registered","disposition","rollout"];
const ids=["localwallet-json","localwallet-status","localwallet-form","localwallet-clear","localwallet-file",...fields.map(f=>"localwallet-"+f)];
function documentDouble(names=ids){
 const e=Object.fromEntries(names.map(id=>{const h=new Map();return [id,{value:"",textContent:"",dataset:{},files:[],
 addEventListener(n,f){h.set(n,f);},dispatch(n){return h.get(n)({preventDefault(){}});}}]}));
 return {elements:e,getElementById(id){return e[id];}};
}
const visible=d=>fields.map(f=>d.elements["localwallet-"+f].textContent);
const invalid=d=>{assert.equal(d.elements["localwallet-status"].dataset.state,"unavailable");assert.deepEqual(visible(d),Array(4).fill("—"));};
test("real fixed Core SDK output parses unchanged",()=>{
 const actual=parseLocalWalletState(raw);assert.deepEqual(actual,obj);assert(Object.isFrozen(actual));
 assert.equal(localWalletState(raw).kind,"ready");
 assert.equal(createHash("sha256").update(sample).digest("hex"),"8eca390658655e15584f3f49a68627397d852766e020f10f3f7f29b66bfa77eb");
});
test("local memory observation is not a synthetic or persistent wallet record",()=>{
 for(const n of ["./testdata/wallet-observation/observation-registered-metadata.json","./testdata/wallet-observation/observation-unregistered.json","./testdata/persistent-observation/reopened.json","./testdata/go-export/normal.json"])assert.throws(()=>parseLocalWalletState(read(n).toString("utf8")));
 for(const parse of [parseWalletObservation,parsePersistentObservation,parsePreview])assert.throws(()=>parse(raw));
});
test("strict five fields, every missing and extra field rejected",()=>{
 for(const k of Object.keys(obj)){const r={...obj};delete r[k];assert.throws(()=>parseLocalWalletState(JSON.stringify(r)));}
 for(const k of ["version","registrationSequence","publicKey","height","account","authority"]){assert.throws(()=>parseLocalWalletState(JSON.stringify({...obj,[k]:"0"})));}
});
test("fixed empty-state values and rollout boundary enforced",()=>{
 for(const [key,v] of [["scope","OTHER"],["rolloutStatus","GO"],["storageVersion",1],["storageVersion","2"],["registered",true],["registered",0],["registered","false"],["disposition","APPROVED"]])assert.throws(()=>parseLocalWalletState(JSON.stringify({...obj,[key]:v})));
});
test("duplicate members including escaped key spelling rejected",()=>{
 for(const prefix of ['"registered":true,','"scope":"other",','"regist\\u0065red":false,'])assert.throws(()=>parseLocalWalletState("{"+prefix+raw.trim().slice(1)));
});
test("reordered valid fields and ordinary whitespace accepted",()=>{
 const v=JSON.stringify(Object.fromEntries(Object.entries(obj).reverse()),null,2);assert.deepEqual(parseLocalWalletState(v),obj);
});
test("malformed, non-object, oversized and non-string rejected",()=>{
 for(const v of [null,17,{},[],true,"[{}]","{}","null","{"," ".repeat(4097)])assert.equal(localWalletState(v).kind,"unavailable");
 assert.equal(localWalletState("").kind,"empty");
});
test("pasting valid record and editing invalidates visible state",()=>{
 const d=documentDouble(),c=bindLocalWalletState(d);c.load(raw);assert.deepEqual(visible(d),view);
 d.elements["localwallet-json"].value="{";d.elements["localwallet-json"].dispatch("input");assert.deepEqual(visible(d),Array(4).fill("—"));
 d.elements["localwallet-form"].dispatch("submit");invalid(d);
});
test("one actual local file shows recorded metadata only",async()=>{
 const d=documentDouble(),c=bindLocalWalletState(d);
 d.elements["localwallet-file"].files=[new File([sample],"local.json",{type:"application/json"})];
 assert.equal((await d.elements["localwallet-file"].dispatch("change")).kind,"ready");assert.deepEqual(visible(d),view);
 assert.equal(c.load(raw).data.registered,view[1]);
});
test("invalid and unreadable local files clear prior values",async()=>{
 const d=documentDouble(),c=bindLocalWalletState(d);
 for(const f of [{size:0,text:()=>raw},{size:4097,text:()=>raw},{size:1,text:()=>Promise.reject(Error("read"))},new File(["{}"],"other.json")]){
  c.load(raw);assert.equal((await c.loadFile(f)).kind,"unavailable");invalid(d);
 }
});
test("clearing pending asynchronous read never restores outdated state",async()=>{
 const d=documentDouble(),c=bindLocalWalletState(d);let resolve;
 const pending=c.loadFile({size:sample.length,text:()=>new Promise(r=>resolve=r)});
 assert.equal(d.elements["localwallet-status"].dataset.state,"loading");d.elements["localwallet-clear"].dispatch("click");
 resolve(raw);assert.equal((await pending).kind,"superseded");assert.deepEqual(visible(d),Array(4).fill("—"));
});
test("new invalid input supersedes older asynchronous valid file",async()=>{
 const d=documentDouble(),c=bindLocalWalletState(d);let resolve;
 const pending=c.loadFile({size:sample.length,text:()=>new Promise(r=>resolve=r)});
 c.load("{}");resolve(raw);assert.equal((await pending).kind,"superseded");invalid(d);
});
test("exact generated HTML binds actual output and preserves adjacent wallet display independently",()=>{
 const html=read("./preview.html").toString("utf8"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
 const pageIds=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(new Set(pageIds).size,pageIds.length);
 const d=documentDouble(pageIds);new Script(script).runInContext(createContext({document:d}),{timeout:1000});
 d.elements["sample-localwallet"].dispatch("click");assert.deepEqual(visible(d),view);
 d.elements["sample-registered"].dispatch("click");assert.equal(d.elements["observation-registered"].textContent,"등록됨 (합성)");
 d.elements["localwallet-clear"].dispatch("click");assert.deepEqual(visible(d),Array(4).fill("—"));
 assert.equal(d.elements["observation-registered"].textContent,"등록됨 (합성)");
});

test("registered Core TEST DB observation from the SDK renders only version, sequence and fingerprint",()=>{
 const r={scope:"PQC06-CORE-TEST-DB-WALLET-OBSERVATION",rolloutStatus:"MAINNET_NO_GO",storageVersion:7,registered:true,keyVersion:2,registrationSequence:1,publicKeySha256:"a".repeat(64),disposition:"OBSERVATION_ONLY"};
 const raw=JSON.stringify(r),parsed=parseLocalWalletState(raw);assert.equal(parsed.registered,true);assert.equal(parsed.keyVersion,2);
 const d=documentDouble(),result=bindLocalWalletState(d).load(raw);assert.equal(result.kind,"ready");
 assert.equal(d.elements["localwallet-storage-version"].textContent,"7");
 assert.equal(d.elements["localwallet-registered"].textContent,"등록 · 키 버전 2 · 순서 1");
 assert.match(d.elements["localwallet-disposition"].textContent,/a{64}/);
 for(const bad of [{...r,keyVersion:0},{...r,registrationSequence:0},{...r,publicKeySha256:"x".repeat(64)},{...r,account:"wallet1secret"},{...r,rolloutStatus:"GO"}])assert.equal(localWalletState(JSON.stringify(bad)).kind,"unavailable");
 const duplicate=raw.replace('"registered":true','"registered":true,"registered":false');assert.equal(localWalletState(duplicate).kind,"unavailable");
});
