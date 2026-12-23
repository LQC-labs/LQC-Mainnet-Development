import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {parseRecoveryRequestState,recoveryRequestState,bindRecoveryRequestState} from "./recovery-request-state.mjs";
const read=n=>readFileSync(new URL(n,import.meta.url),"utf8");
const samples=JSON.parse(read("./testdata/recovery-request-state/views.json"));
const raw=r=>JSON.stringify(r);
const review=samples[2];
const fields=["status-value","revision","tick","expiry","authority","rollout"];
const ids=["requeststate-json","requeststate-status","requeststate-form","requeststate-clear","requeststate-file",...fields.map(f=>"requeststate-"+f)];
function docDouble(names=ids){const e=Object.fromEntries(names.map(id=>{const h=new Map();return [id,{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){h.set(n,f);},dispatch(n){return h.get(n)({preventDefault(){}});}}]}));return {elements:e,getElementById(id){return e[id];}};}
const visible=d=>fields.map(f=>d.elements["requeststate-"+f].textContent);
const view=["검토 중 (TEST)","2","2","5","권한 없음","MAINNET NO-GO"];
const reject=r=>assert.throws(()=>parseRecoveryRequestState(raw(r)));
test("all six actual Go output states parse without value changes",()=>{
 assert.equal(samples.length,6);
 for(const r of samples){const result=parseRecoveryRequestState(raw(r));assert.deepEqual(result,r);assert(Object.isFrozen(result));assert.equal(recoveryRequestState(raw(r)).kind,"ready");}
 assert.deepEqual(samples.map(s=>s.status),["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"]);
});
test("actual states preserve fixed no-authority and NO-GO metadata",()=>{
 for(const r of samples){const s=recoveryRequestState(raw(r));assert.equal(s.data.authority,"권한 없음");assert.equal(s.data.rolloutStatus,"MAINNET NO-GO");}
});
test("required fields and even additional fields rejected",()=>{
 for(const key of Object.keys(review)){const r={...review};delete r[key];reject(r);}
 for(const key of ["account","publicKey","authorization","signature","balance"])reject({...review,[key]:"fixture"});
});
test("different request identity, scope, schema and authority rejected",()=>{
 for(const [k,v] of [["requestId","other"],["scope","OTHER"],["schema","OTHER"],["authority","APPROVED"],["rolloutStatus","GO"]])reject({...review,[k]:v});
});
test("no approving, executing or real-wallet status",()=>{
 for(const s of ["APPROVED","EXECUTED","RECOVERED","ROTATED","UNKNOWN",["IN_REVIEW"],null])reject({...review,status:s});
});
test("revision, tick and expiry bounds require correct number types",()=>{
 for(const r of [{revision:"2"},{tick:"2"},{revision:4},{tick:-1},{tick:1001},{expiryTick:1},{expiryTick:1001},{tick:1.5},{revision:null},{expiryTick:true}])reject({...review,...r});
});
test("numeric state constraints reject inconsistent revision or synthetic time",()=>{
 for(const r of [{revision:1},{tick:1},{tick:5},{status:"DRAFT"},{status:"EXPIRED"},{status:"CLOSED_NO_ACTION"},{status:"SUBMITTED"}])reject({...review,...r});
 for(const r of [{...samples[3],tick:5},{...samples[4],tick:5},{...samples[5],tick:4},{...samples[0],revision:1}])reject(r);
});
test("duplicate JSON member, including escaped spelling rejected",()=>{
 for(const prefix of ['"status":"APPROVED",','"status":"IN_REVIEW",','"statu\\u0073":"IN_REVIEW",'])assert.throws(()=>parseRecoveryRequestState("{"+prefix+raw(review).slice(1)));
});
test("invalid different-record schema and malformed input never give a view",()=>{
 for(const n of ["./testdata/local-wallet-state/observation.json","./testdata/persistent-observation/reopened.json","./testdata/recovery-handoff/actual-recovery-handoff.json"])assert.equal(recoveryRequestState(read(n)).kind,"unavailable");
 for(const v of [null,0,{},[],true,"null","{"," ".repeat(4097)])assert.equal(recoveryRequestState(v).kind,"unavailable");
 assert.equal(recoveryRequestState("").kind,"empty");
});
test("all valid fixture displays use separate state labels",()=>{
 const names=samples.map(r=>recoveryRequestState(raw(r)).data.status);
 assert.deepEqual(names,["초안","접수됨 (TEST)","검토 중 (TEST)","조치 없이 종료","취소","만료"]);
});
test("actual Go record file displayed and invalid input clears prior record",async()=>{
 const d=docDouble(),c=bindRecoveryRequestState(d);
 d.elements["requeststate-file"].files=[new File([raw(review)],"test-fixture.json")];
 assert.equal((await d.elements["requeststate-file"].dispatch("change")).kind,"ready");assert.deepEqual(visible(d),view);
 c.load(raw({...review,status:"APPROVED"}));assert.equal(d.elements["requeststate-status"].dataset.state,"unavailable");assert.deepEqual(visible(d),Array(6).fill("—"));
});
test("clear pending input and retain no stale display",async()=>{
 const d=docDouble(),c=bindRecoveryRequestState(d);let resolve;
 const p=c.loadFile({size:raw(review).length,text:()=>new Promise(r=>resolve=r)});
 d.elements["requeststate-clear"].dispatch("click");resolve(raw(review));
 assert.equal((await p).kind,"superseded");assert.deepEqual(visible(d),Array(6).fill("—"));
});
test("latest valid record wins over older asynchronous file",async()=>{
 const d=docDouble(),c=bindRecoveryRequestState(d);let resolve;
 const p=c.loadFile({size:raw(review).length,text:()=>new Promise(r=>resolve=r)});
 assert.equal(c.load(raw(samples[3])).kind,"ready");resolve(raw(review));
 assert.equal((await p).kind,"superseded");assert.equal(visible(d)[0],"조치 없이 종료");
});
test("exact generated HTML displays the new sample and keeps local wallet state independent",()=>{
 const html=read("./preview.html"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
 const page=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(new Set(page).size,page.length);
 const d=docDouble(page);new Script(script).runInContext(createContext({document:d}),{timeout:1000});
 d.elements["sample-requeststate"].dispatch("click");assert.deepEqual(visible(d),view);
 d.elements["sample-localwallet"].dispatch("click");assert.equal(d.elements["localwallet-registered"].textContent,"미등록 (빈 메모리 TEST)");
 d.elements["requeststate-clear"].dispatch("click");assert.deepEqual(visible(d),Array(6).fill("—"));
 assert.equal(d.elements["localwallet-registered"].textContent,"미등록 (빈 메모리 TEST)");
});
