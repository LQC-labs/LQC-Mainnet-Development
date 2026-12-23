// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Read-only projection of supplied local TEST SDK diagnostics. No recovery API.
import {bindLocalDataForm} from "./client.mjs";
const diagnosticFields=Object.freeze(["schema","scope","operation","result","stage","storageVersion","commitHash","authority","rolloutStatus"]);
const diagnosticOperations=Object.freeze({RESTORE:"백업 복원",REOPEN:"DB 재개방"});
const diagnosticStages=Object.freeze({COMPLETE:"완료 기록",CONTEXT:"실행 문맥",TEST_HOME:"TEST 경로 검증",MANIFEST:"매니페스트 검증",RECEIPT:"영수증 검증",INTEGRITY:"무결성 검증",COPY:"복사",REOPEN:"DB 재개방",SDK_OBSERVATION:"SDK 관찰",UNKNOWN:"알 수 없는 단계"});
const diagnosticReopenStages=Object.freeze(["CONTEXT","TEST_HOME","REOPEN","SDK_OBSERVATION","UNKNOWN"]);
export function parseRecoveryDiagnostic(raw){
 const invalid=()=>Error("지원하지 않는 격리 TEST 복구 진단 기록입니다.");
 if(typeof raw!=="string"||raw.length<1||raw.length>4096)throw invalid();
 let r;try{r=JSON.parse(raw);}catch{throw invalid();}
 // Exact flat schema and separator count reject duplicate keys (including escaped keys).
 const separators=(raw.match(/"(?:[^"\\]|\\.)*"|:/g)??[]).filter(t=>t===":").length;
 if(r===null||typeof r!=="object"||Array.isArray(r)||separators!==diagnosticFields.length||Object.keys(r).length!==diagnosticFields.length||!diagnosticFields.every(k=>Object.hasOwn(r,k))||
    r.schema!=="PQC06-TEST-RECOVERY-DIAGNOSTIC-V1"||r.scope!=="PQC06-LOCAL-RECOVERY-DIAGNOSTIC-NOT-A-CHAIN"||
    typeof r.operation!=="string"||!Object.hasOwn(diagnosticOperations,r.operation)||typeof r.stage!=="string"||!Object.hasOwn(diagnosticStages,r.stage)||
    r.authority!=="NO_AUTHORIZATION"||r.rolloutStatus!=="MAINNET_NO_GO")throw invalid();
 if(r.result==="COMPLETE"){
  if(r.stage!=="COMPLETE"||!Number.isSafeInteger(r.storageVersion)||r.storageVersion<1||r.storageVersion>4||typeof r.commitHash!=="string"||!/^[0-9a-f]{64}$/.test(r.commitHash))throw invalid();
 }else if(r.result==="FAILED"){
  if(r.stage==="COMPLETE"||r.storageVersion!==0||r.commitHash!==""||(r.operation==="REOPEN"&&!diagnosticReopenStages.includes(r.stage)))throw invalid();
 }else throw invalid();
 return Object.freeze(Object.fromEntries(diagnosticFields.map(k=>[k,r[k]])));
}
export function recoveryDiagnostic(raw){
 if(typeof raw==="string"&&raw.length<=4096&&raw.trim()==="")return Object.freeze({kind:"empty",message:"격리 TEST 복구 진단 기록을 불러오세요.",data:null});
 try{
  const r=parseRecoveryDiagnostic(raw), complete=r.result==="COMPLETE";
  return Object.freeze({kind:complete?"ready":"failed",raw:r,message:complete?"제공된 TEST 완료 기록입니다. 실제 DB 검증, 복구 승인 또는 권한의 증거가 아닙니다.":"제공된 TEST 실패 기록입니다. 사용 가능한 체크포인트가 없습니다.",data:Object.freeze({operation:diagnosticOperations[r.operation],result:complete?"완료 기록":"실패 기록",stage:diagnosticStages[r.stage],version:complete?String(r.storageVersion):"—",hash:complete?r.commitHash:"—",authority:"권한 없음",rollout:"MAINNET NO-GO"})});
 }catch(err){return Object.freeze({kind:"unavailable",message:err.message,data:null});}
}
export function bindRecoveryDiagnostic(doc){
 return bindLocalDataForm(doc,"recoverydiag",recoveryDiagnostic,{operation:"operation",result:"result",stage:"stage",version:"version",hash:"hash",authority:"authority",rollout:"rollout"});
}
