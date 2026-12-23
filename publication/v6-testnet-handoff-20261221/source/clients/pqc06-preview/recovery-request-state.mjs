// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// The Go TEST queue's read-only metadata, not a wallet recovery request API.
// No approval, execution, accounts, key material or chain state.
import {bindLocalDataForm} from "./client.mjs";
const requestFields=Object.freeze(["schema","scope","requestId","status","revision","tick","expiryTick","authority","rolloutStatus"]);
const requestNames=Object.freeze({
 DRAFT:"초안",SUBMITTED:"접수됨 (TEST)",IN_REVIEW:"검토 중 (TEST)",
 CANCELLED:"취소",EXPIRED:"만료",CLOSED_NO_ACTION:"조치 없이 종료"
});
function isRecord(value){return value!==null&&typeof value==="object"&&!Array.isArray(value);}
function hasExactKeys(value,keys){return isRecord(value)&&Object.keys(value).length===keys.length&&keys.every(k=>Object.hasOwn(value,k));}
const coreFields=Object.freeze(["scope","storageVersion","commitHash","request","authority","rolloutStatus"]);
const envelopeFields=Object.freeze(["core","walletRegistered","walletStorageVersion","relationship"]);
function requestFromJSON(raw){
 let parsed;try{parsed=JSON.parse(raw);}catch{throw Error("TEST 요청 기록 JSON을 확인하세요.");}
 if(isRecord(parsed)&&Object.hasOwn(parsed,"core")){
  const separators=(raw.match(/"(?:[^"\\]|\\.)*"|:/g)??[]).filter(t=>t===":").length;
  const c=parsed.core;
  if(separators!==19||!hasExactKeys(parsed,envelopeFields)||!hasExactKeys(c,coreFields)||
   c.scope!=="PQC06-LOCAL-REQUEST-PROCESSOR-NOT-A-CHAIN"||
   !Number.isSafeInteger(c.storageVersion)||c.storageVersion<1||
   !isRecord(c.request)||!Number.isInteger(c.request.revision)||c.storageVersion!==c.request.revision+1||
   typeof c.commitHash!=="string"||!/^[0-9a-f]{64}$/.test(c.commitHash)||
   parsed.walletRegistered!==false||parsed.walletStorageVersion!==c.storageVersion||
   parsed.relationship!=="SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK"||
   c.authority!=="NO_AUTHORIZATION"||c.rolloutStatus!=="MAINNET_NO_GO")
   throw Error("SDK TEST 체크포인트와 요청 상태가 일치하지 않습니다.");
  return c.request;
 }
 const separators=(raw.match(/"(?:[^"\\]|\\.)*"|:/g)??[]).filter(t=>t===":").length;
 if(separators!==requestFields.length)throw Error("지원하지 않는 TEST 요청 상태입니다.");
 return parsed;
}
export function parseRecoveryRequestState(raw){
 if(typeof raw!=="string"||raw.length<1||raw.length>4096)throw Error("TEST 요청 기록 범위를 확인하세요.");
 const r=requestFromJSON(raw);
 if(!hasExactKeys(r,requestFields)||
 !requestFields.every(k=>Object.hasOwn(r,k))||
 r.schema!=="PQC06-TEST-REQUEST-STATE-V1"||r.scope!=="PQC06-SYNTHETIC-REQUEST-QUEUE-NOT-A-CHAIN"||
 r.requestId!=="fixture-request-0001"||r.authority!=="NO_AUTHORIZATION"||r.rolloutStatus!=="MAINNET_NO_GO"||
 typeof r.status!=="string"||!Object.hasOwn(requestNames,r.status)||!Number.isInteger(r.revision)||r.revision<0||r.revision>3||
 !Number.isInteger(r.tick)||r.tick<0||r.tick>1000||!Number.isInteger(r.expiryTick)||r.expiryTick<2||r.expiryTick>1000)
 throw Error("지원하지 않는 TEST 요청 상태입니다.");
 const {status,revision,tick,expiryTick}=r;
 const before=tick<expiryTick;
 let valid=false;
 switch(status){
 case "DRAFT": valid=revision===0&&tick===0;break;
 case "SUBMITTED": valid=revision===1&&tick>=1&&before;break;
 case "IN_REVIEW": valid=revision===2&&tick>=2&&before;break;
 case "CANCELLED": valid=revision>=1&&tick>=revision&&before;break;
 case "EXPIRED": valid=revision>=1&&tick>=revision&&!before;break;
 case "CLOSED_NO_ACTION": valid=revision===3&&tick>=3&&before;break;
 }
 if(!valid)throw Error("TEST 요청 상태와 기록 순번이 일치하지 않습니다.");
 return Object.freeze(Object.fromEntries(requestFields.map(k=>[k,r[k]])));
}
export function recoveryRequestState(raw){
 if(typeof raw==="string"&&raw.length<=4096&&raw.trim()==="")
 return Object.freeze({kind:"empty",message:"격리 TEST 요청 상태 기록을 불러오세요.",data:null});
 try{
  const r=parseRecoveryRequestState(raw);
  return Object.freeze({kind:"ready",raw:r,message:"합성 TEST 기록 표시입니다. 실제 지갑의 복구 요청·권한·승인을 나타내지 않습니다.",
   data:Object.freeze({status:requestNames[r.status],revision:String(r.revision),tick:String(r.tick),expiryTick:String(r.expiryTick),authority:"권한 없음",rolloutStatus:"MAINNET NO-GO"})});
 }catch(err){return Object.freeze({kind:"unavailable",message:err.message,data:null});}
}
export function bindRecoveryRequestState(doc){
 return bindLocalDataForm(doc,"requeststate",recoveryRequestState,{
  status:"status-value",revision:"revision",tick:"tick",expiryTick:"expiry",authority:"authority",rolloutStatus:"rollout"
 });
}
