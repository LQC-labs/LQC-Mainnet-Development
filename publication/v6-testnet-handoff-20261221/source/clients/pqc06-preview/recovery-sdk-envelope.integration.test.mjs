import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {parseRecoveryRequestState,recoveryRequestState} from "./recovery-request-state.mjs";
const read=n=>readFileSync(new URL(n,import.meta.url),"utf8");
const outputs=JSON.parse(read("./testdata/recovery-request-state/sdk-output-envelopes.json"));
const fields=["status-value","revision","tick","expiry","authority","rollout"];
function docDouble(names){const elements=Object.fromEntries(names.map(id=>{const h=new Map();return [id,{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){h.set(n,f);},dispatch(n){return h.get(n)({preventDefault(){}});}}]}));return {elements,getElementById(id){return elements[id];}};}
test("six preserved Core SDK outputs parse directly into TEST state",()=>{
 assert.equal(outputs.length,6);
 for(const x of outputs){const r=parseRecoveryRequestState(JSON.stringify(x));assert.deepEqual(r,x.core.request);assert.equal(x.walletRegistered,false);assert.equal(x.walletStorageVersion,x.core.storageVersion);assert.equal(recoveryRequestState(JSON.stringify(x)).kind,"ready");}
 assert.deepEqual(outputs.map(x=>x.core.request.status),["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"]);
});
test("SDK checkpoint mismatch, identity, authorization and hash tampering are rejected",()=>{
 const base=outputs[2];
 for(const x of [
  {...base,walletRegistered:true},
  {...base,walletStorageVersion:base.walletStorageVersion+1},
  {...base,relationship:"ACCOUNT_LINKED"},
  {...base,core:{...base.core,scope:"CHAIN"}},
  {...base,core:{...base.core,authority:"APPROVED"}},
  {...base,core:{...base.core,rolloutStatus:"MAINNET_GO"}},
  {...base,core:{...base.core,commitHash:"bad"}},
  {...base,core:{...base.core,storageVersion:0}},
 ])assert.equal(recoveryRequestState(JSON.stringify(x)).kind,"unavailable");
});
test("generated isolated client displays the complete SDK envelope without granting authority",()=>{
 const html=read("./preview.html"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
 const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);const d=docDouble(ids);
 new Script(script).runInContext(createContext({document:d}),{timeout:1000});
 d.elements["sample-requeststate"].dispatch("click");
 assert.equal(d.elements["requeststate-status-value"].textContent,"검토 중 (TEST)");
 assert.equal(d.elements["requeststate-authority"].textContent,"권한 없음");
 assert.equal(d.elements["requeststate-rollout"].textContent,"MAINNET NO-GO");
});
