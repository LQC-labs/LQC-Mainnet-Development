// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Display only: actual Core+SDK output for a fresh empty in-memory TEST app.
// No access to a wallet, database, network, account identity or chain.
import {bindLocalDataForm} from "./client.mjs";
export const LOCAL_WALLET_SCOPE="PQC06-LOCAL-EMPTY-STORE-NOT-A-CHAIN";
const localWalletFields=Object.freeze(["scope","rolloutStatus","storageVersion","registered","disposition"]);
export function parseLocalWalletState(raw){
 if(typeof raw!=="string"||raw.length<1||raw.length>4096)throw Error("지원하는 Core TEST 관찰 범위를 확인하세요.");
 let r;
 try{r=JSON.parse(raw);}catch{throw Error("Core TEST 관찰 JSON 형식을 확인하세요.");}
 // All five values are primitives. Count delimiters outside strings.
 const separators=(raw.match(/"(?:[^"\\]|\\.)*"|:/g)??[]).filter(t=>t===":").length;
 if(r!==null&&typeof r==="object"&&!Array.isArray(r)&&r.scope==="PQC06-CORE-TEST-DB-WALLET-OBSERVATION"){
  const keys=["scope","rolloutStatus","storageVersion","registered","keyVersion","registrationSequence","publicKeySha256","disposition"];
  if(Object.keys(r).length!==keys.length||!keys.every(k=>Object.hasOwn(r,k))||separators!==keys.length||
   r.rolloutStatus!=="MAINNET_NO_GO"||!Number.isSafeInteger(r.storageVersion)||r.storageVersion<1||
   typeof r.registered!=="boolean"||r.disposition!=="OBSERVATION_ONLY")throw Error("실제 TEST DB 관찰 형식을 확인하세요.");
  if(r.registered){if(!Number.isSafeInteger(r.keyVersion)||r.keyVersion<1||!Number.isSafeInteger(r.registrationSequence)||r.registrationSequence<1||typeof r.publicKeySha256!=="string"||!/^[0-9a-f]{64}$/.test(r.publicKeySha256))throw Error("등록된 TEST 키 관찰 값이 일치하지 않습니다.");}
  else if(r.keyVersion!==0||r.registrationSequence!==0||r.publicKeySha256!=="")throw Error("미등록 TEST 관찰에 키 정보가 포함되어 있습니다.");
  return Object.freeze(Object.fromEntries(keys.map(k=>[k,r[k]])));
 }
 if(r===null||typeof r!=="object"||Array.isArray(r)||Object.keys(r).length!==localWalletFields.length||
    !localWalletFields.every(k=>Object.hasOwn(r,k))||separators!==localWalletFields.length||
    r.scope!==LOCAL_WALLET_SCOPE||r.rolloutStatus!=="MAINNET_NO_GO"||r.storageVersion!=="1"||
    r.registered!==false||r.disposition!=="UNREGISTERED_OBSERVATION_ONLY")
    throw Error("빈 메모리 TEST 관찰 형식이 아닙니다.");
 return Object.freeze({scope:r.scope,rolloutStatus:r.rolloutStatus,storageVersion:r.storageVersion,
   registered:r.registered,disposition:r.disposition});
}
export function localWalletState(raw){
 if(typeof raw==="string"&&raw.length<=4096&&raw.trim()==="")
  return Object.freeze({kind:"empty",message:"Core와 PQC SDK의 로컬 관찰 JSON을 불러오세요.",data:null});
 try{
  const r=parseLocalWalletState(raw);
  if(r.scope==="PQC06-CORE-TEST-DB-WALLET-OBSERVATION")return Object.freeze({kind:"ready",message:"Core TEST DB의 PQC SDK 읽기 전용 관찰 기록입니다. 지갑 식별·권한·복구 연결을 증명하지 않습니다.",
   data:Object.freeze({storageVersion:String(r.storageVersion),registered:r.registered?`등록 · 키 버전 ${r.keyVersion} · 순서 ${r.registrationSequence}`:"미등록 (Core TEST DB)",disposition:r.registered?`관찰 전용 · 공개키 SHA-256 ${r.publicKeySha256}`:"관찰 전용",rolloutStatus:"MAINNET NO-GO"}),raw:r});
  return Object.freeze({kind:"ready",message:"빈 메모리 TEST 관찰 파일 형식 확인. 실제 지갑, 현재 상태 또는 복구 권한을 인증하지 않습니다.",
   data:Object.freeze({storageVersion:r.storageVersion,registered:"미등록 (빈 메모리 TEST)",disposition:"조회 기록만 표시",rolloutStatus:"MAINNET NO-GO"}),raw:r});
 }catch(err){return Object.freeze({kind:"unavailable",message:err.message,data:null});}
}
export function bindLocalWalletState(doc){
 return bindLocalDataForm(doc,"localwallet",localWalletState,{
  storageVersion:"storage-version",registered:"registered",disposition:"disposition",rolloutStatus:"rollout"
 });
}
