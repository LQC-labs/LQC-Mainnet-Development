// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Compare supplied local TEST records only. No DB access, authentication or approval.
import {parseRecoveryDiagnostic} from "./recovery-diagnostic.mjs";
import {parseRecoveryRequestState} from "./recovery-request-state.mjs";
const recoveryConsistencySlots=Object.freeze(["restore","reopen","sdk","sourceBefore","reopenedSDK","sourceAfter"]);
const recoveryConsistencyFields=Object.freeze(["versionCheck","hashCheck","sourceCheck","status","revision","version","hash"]);
const recoveryConsistencyStatus=Object.freeze({DRAFT:"초안",SUBMITTED:"접수됨 (TEST)",IN_REVIEW:"검토 중 (TEST)",CLOSED_NO_ACTION:"조치 없이 종료",CANCELLED:"취소",EXPIRED:"만료"});
function recoveryConsistencyResult(kind,message,data=null){return Object.freeze({kind,message,data:data===null?null:Object.freeze(data)});}
export function compareRecoveryConsistency(restoreRaw,reopenRaw,sdkRaw){
 const sources=[restoreRaw,reopenRaw,sdkRaw];
 if(sources.some(raw=>typeof raw!=="string"||raw.length>4096))return recoveryConsistencyResult("unavailable","TEST JSON은 각각 4096자 이내여야 합니다.");
 if(sources.every(raw=>raw.trim()===""))return recoveryConsistencyResult("empty","복원·재개방·Core SDK 조회 기록을 각각 불러오세요.");
 if(sources.some(raw=>raw.trim()===""))return recoveryConsistencyResult("incomplete","세 가지 TEST 기록이 모두 필요합니다.");
 let restore,reopen,request,sdk;
 try{
  restore=parseRecoveryDiagnostic(restoreRaw);
  if(restore.operation!=="RESTORE")throw Error();
 }catch{return recoveryConsistencyResult("unavailable","백업 복원 진단 기록을 확인하세요.");}
 try{
  reopen=parseRecoveryDiagnostic(reopenRaw);
  if(reopen.operation!=="REOPEN")throw Error();
 }catch{return recoveryConsistencyResult("unavailable","복원 DB 재개방 진단 기록을 확인하세요.");}
 try{
  // This parser validates all envelope and nested request fields, including duplicate keys.
  // A standalone request state is valid elsewhere but cannot supply a checkpoint here.
  request=parseRecoveryRequestState(sdkRaw);sdk=JSON.parse(sdkRaw);
  if(!Object.hasOwn(sdk,"core"))throw Error();
 }catch{return recoveryConsistencyResult("unavailable","전체 Core·SDK TEST 조회 JSON이 필요합니다.");}
 if(restore.result!=="COMPLETE"||reopen.result!=="COMPLETE"){
  const failures=[restore.result!=="COMPLETE"?"복원":null,reopen.result!=="COMPLETE"?"재개방":null].filter(Boolean).join("·");
  return recoveryConsistencyResult("failed",`${failures} 실패 기록입니다. 일치하는 체크포인트를 판정할 수 없습니다.`);
 }
 const sameVersion=restore.storageVersion===reopen.storageVersion&&restore.storageVersion===sdk.core.storageVersion;
 const sameHash=restore.commitHash===reopen.commitHash&&restore.commitHash===sdk.core.commitHash;
 const versionCheck=sameVersion?"일치":"불일치",hashCheck=sameHash?"일치":"불일치";
 if(!sameVersion||!sameHash)return recoveryConsistencyResult("different","제공된 TEST 기록의 체크포인트가 일치하지 않습니다.",{versionCheck,hashCheck,status:"—",revision:"—",version:"—",hash:"—"});
 return recoveryConsistencyResult("matched","제공된 세 TEST 기록의 저장 버전과 커밋 해시가 일치합니다. 기록의 진위나 실제 DB 상태, 복구 권한의 검증은 아닙니다.",{versionCheck,hashCheck,status:recoveryConsistencyStatus[request.status],revision:String(request.revision),version:String(sdk.core.storageVersion),hash:sdk.core.commitHash});
}
// All additional records are optional as a group, never as partial evidence.
// Do not infer that equal bytes attest to their origin or actual DB state.
export function compareRecoverySourceContinuity(restoreRaw,reopenRaw,sdkRaw,sourceBeforeRaw,reopenedSDKRaw,sourceAfterRaw){
 const extra=[sourceBeforeRaw,reopenedSDKRaw,sourceAfterRaw];
 if(extra.some(raw=>typeof raw!=="string"||raw.length>4096))return recoveryConsistencyResult("unavailable","추가 TEST 관찰 기록 범위를 확인하세요.");
 const base=compareRecoveryConsistency(restoreRaw,reopenRaw,sdkRaw);
 if(extra.every(raw=>raw.trim()==="")){
  if(base.kind!=="matched")return base;
  return recoveryConsistencyResult("matched",base.message+" 원본 연속성 기록은 제공되지 않았습니다.",{...base.data,sourceCheck:"미제공"});
 }
 if(extra.some(raw=>raw.trim()===""))return recoveryConsistencyResult("incomplete","원본 사전·복원 DB 재개방·원본 사후 관찰 기록을 모두 입력하세요.");
 if(base.kind!=="matched")return base;
 function validatedObservation(raw){
  const request=parseRecoveryRequestState(raw),envelope=JSON.parse(raw);
  if(!Object.hasOwn(envelope,"core"))throw Error();
  return {request,version:envelope.core.storageVersion,hash:envelope.core.commitHash};
 }
 let views;
 try{views=[sdkRaw,...extra].map(validatedObservation);}catch{return recoveryConsistencyResult("unavailable","원본·재개방의 전체 Core·SDK TEST 조회 JSON을 확인하세요.");}
 const [restored,...others]=views;
 const sameVersion=others.every(v=>v.version===restored.version);
 const sameHash=others.every(v=>v.hash===restored.hash);
 const sameRequest=others.every(v=>JSON.stringify(v.request)===JSON.stringify(restored.request));
 if(!sameVersion||!sameHash||!sameRequest)return recoveryConsistencyResult("different","원본·복원·재개방 SDK 관찰 기록이 일치하지 않습니다. 공통 원본 연속성 판정이 없습니다.",{versionCheck:sameVersion?"일치":"불일치",hashCheck:sameHash?"일치":"불일치",sourceCheck:"불일치",status:"—",revision:"—",version:"—",hash:"—"});
 return recoveryConsistencyResult("matched","제공된 원본 사전·복원·재개방·원본 사후 SDK 관찰과 두 진단 기록이 일치합니다. 기록의 진위나 실제 DB 상태, 복구 권한의 검증은 아닙니다.",{...base.data,sourceCheck:"일치"});
}
export function bindRecoveryConsistency(doc){
 const byId=id=>{const el=doc.getElementById("recoverycompare-"+id);if(!el)throw Error("Missing recovery comparison element: "+id);return el;};
 const inputs=Object.fromEntries(recoveryConsistencySlots.map(k=>[k,byId(k+"-json")]));
 const files=Object.fromEntries(recoveryConsistencySlots.map(k=>[k,byId(k+"-file")]));
 const targets=Object.fromEntries(recoveryConsistencyFields.map(k=>[k,byId(k==="status"?"status-value":k)]));
 const status=byId("status"),form=byId("form"),clear=byId("clear");
 const generation=Object.fromEntries(recoveryConsistencySlots.map(k=>[k,0]));
 const pending=new Set(),errors=new Set();
 function render(result){status.textContent=result.message;status.dataset.state=result.kind;for(const k of recoveryConsistencyFields)targets[k].textContent=result.data?.[k]??"—";return result;}
 function invalidate(slot){generation[slot]++;pending.delete(slot);errors.delete(slot);files[slot].value="";return generation[slot];}
 function waiting(){
  if(pending.size)return render(recoveryConsistencyResult("loading","TEST 기록을 읽는 중입니다."));
  if(errors.size)return render(recoveryConsistencyResult("unavailable","읽을 수 없는 TEST 기록이 있습니다. 해당 파일 또는 JSON을 다시 입력하세요."));
  return render(recoveryConsistencyResult("empty","기록을 입력하고 대조 버튼을 누르세요."));
 }
 function compare(){
  if(pending.size||errors.size)return waiting();
  return render(compareRecoverySourceContinuity(...recoveryConsistencySlots.map(slot=>inputs[slot].value)));
 }
 async function loadFile(slot,file){
  const ticket=invalidate(slot);inputs[slot].value="";
  if(!file||!Number.isInteger(file.size)||file.size<1||file.size>4096||typeof file.text!=="function"){
   errors.add(slot);return waiting();
  }
  pending.add(slot);waiting();
  let raw;try{raw=await file.text();}catch{if(ticket!==generation[slot])return;pending.delete(slot);errors.add(slot);return waiting();}
  if(ticket!==generation[slot])return;
  pending.delete(slot);
  if(typeof raw!=="string"||raw.length>4096||raw.trim()===""){errors.add(slot);return waiting();}
  inputs[slot].value=raw;return waiting();
 }
 for(const slot of recoveryConsistencySlots){
  inputs[slot].addEventListener("input",()=>{invalidate(slot);waiting();});
  files[slot].addEventListener("change",()=>{const chosen=files[slot].files;return loadFile(slot,chosen&&chosen.length===1?chosen[0]:null);});
 }
 form.addEventListener("submit",event=>{event.preventDefault();return compare();});
 clear.addEventListener("click",()=>{for(const slot of recoveryConsistencySlots){invalidate(slot);inputs[slot].value="";}return render(compareRecoveryConsistency("","",""));});
 render(compareRecoveryConsistency("","",""));
 return Object.freeze({compare});
}
