// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Compare two supplied TEST observations. No history, provenance or authorization assertion.
import {bindLocalDataForm} from "./client.mjs";
import {recoveryContinuityReport,recoveryReportInRange,readRecoveryReportFile,recoveryReportSeparators,recoveryReportTextInRange,readRecoveryReportTextFile} from "./recovery-continuity-report.mjs";
const reportPairMax = 16384;
const reportPairSlots = Object.freeze(["left","right"]);
const reportPairFields = Object.freeze([
  "leftStatus","rightStatus","leftVersion","rightVersion","leftHash","rightHash",
  "leftTick","rightTick","leftExpiry","rightExpiry","versionCheck","hashCheck","requestCheck",
]);
function reportPairResult(kind,message,data=null,record=null){
  return Object.freeze({kind,message,data:data===null?null:Object.freeze(data),record});
}
function calculateRecoveryReportComparison(leftRaw,rightRaw){
  const inputs=[leftRaw,rightRaw];
  if(!inputs.every(recoveryReportInRange))return reportPairResult("unavailable","각 TEST 보고서는 UTF-8 16,384바이트 이내여야 합니다.");
  if(inputs.every(raw=>raw.trim()===""))return reportPairResult("empty","두 TEST 보고서를 입력하세요.");
  if(inputs.some(raw=>raw.trim()===""))return reportPairResult("incomplete","두 TEST 보고서가 모두 필요합니다.");
  // Only use fields from both fully validated reports. Never retain one-sided data.
  if(inputs.some(raw=>recoveryContinuityReport(raw).kind!=="ready"))
    return reportPairResult("unavailable","일치 조건을 충족하는 TEST 보고서 두 개가 필요합니다.");
  const [left,right]=inputs.map(raw=>JSON.parse(raw).restored.core);
  const a=left.request,b=right.request;
  const sameVersion=left.storageVersion===right.storageVersion;
  const sameHash=left.commitHash===right.commitHash;
  // All remaining envelope and diagnostic fields are fixed or
  // already tied to these values by the single report validator.
  const sameRequest=["schema","scope","requestId","status","revision","tick","expiryTick","authority","rolloutStatus"].every(k=>a[k]===b[k]);
  const data={
    leftStatus:a.status,rightStatus:b.status,leftVersion:String(left.storageVersion),rightVersion:String(right.storageVersion),
    leftHash:left.commitHash,rightHash:right.commitHash,leftTick:String(a.tick),rightTick:String(b.tick),
    leftExpiry:String(a.expiryTick),rightExpiry:String(b.expiryTick),
    versionCheck:sameVersion?"일치":left.storageVersion<right.storageVersion?"왼쪽 < 오른쪽":"왼쪽 > 오른쪽",
    hashCheck:sameHash?"일치":"다름",requestCheck:sameRequest?"일치":"다름",
  };
  const boundary=" 제공된 기록의 비교이며, 실제 시간 순서·DB 진위·변경 승인 또는 권한의 증거가 아닙니다.";
  const kind=sameVersion?(sameHash&&sameRequest?"matched":"same-version-different"):"different-version";
  const side=core=>Object.freeze({status:core.request.status,version:core.storageVersion,
    revision:core.request.revision,tick:core.request.tick,expiryTick:core.request.expiryTick,hash:core.commitHash});
  const record=Object.freeze({
    schema:"PQC06-TEST-REPORT-COMPARISON-V1",
    scope:"PQC06-SUPPLIED-LOCAL-TEST-COMPARISON-NOT-A-CHAIN",
    kind,left:side(left),right:side(right),
    versionOrder:sameVersion?"EQUAL":left.storageVersion<right.storageVersion?"LEFT_LOWER":"LEFT_HIGHER",
    hashEqual:sameHash,requestEqual:sameRequest,authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO",
  });
  const messages={matched:"두 TEST 보고서의 기록이 일치합니다.","same-version-different":"같은 저장 버전에서 기록이 다릅니다. 별도 TEST 분기일 수 있습니다.","different-version":"서로 다른 저장 버전의 기록입니다."};
  return reportPairResult(kind,messages[kind]+boundary,data,record);
}
// Keep the existing presentation API shape. Machine-readable records use the
// SDK comparison schema, calculated only from fully validated source reports.
export function compareRecoveryReports(leftRaw,rightRaw){
  const {kind,message,data}=calculateRecoveryReportComparison(leftRaw,rightRaw);
  return Object.freeze({kind,message,data});
}
export function exportRecoveryReportComparison(leftRaw,rightRaw){
  const record=calculateRecoveryReportComparison(leftRaw,rightRaw).record;
  return record?JSON.stringify(record):null;
}
function comparisonRecordEqual(expected,actual){
  if(expected===null||typeof expected!=="object")return Object.is(expected,actual);
  if(actual===null||typeof actual!=="object"||Array.isArray(actual))return false;
  const keys=Object.keys(expected);
  return Object.keys(actual).length===keys.length&&keys.every(key=>Object.hasOwn(actual,key)&&comparisonRecordEqual(expected[key],actual[key]));
}
// This is a correspondence check, not independent proof of authenticity.
export function verifyRecoveryReportComparison(leftRaw,rightRaw,claimedRaw){
  const {record}=calculateRecoveryReportComparison(leftRaw,rightRaw);
  if(!record||!recoveryReportInRange(claimedRaw)||claimedRaw.trim()==="")return "unavailable";
  let claimed;try{claimed=JSON.parse(claimedRaw);}catch{return "unavailable";}
  // Exact 10 root members plus two 6-member observations. Original lexical
  // integer notation and member count also exclude normalized duplicate keys.
  if(recoveryReportSeparators(claimedRaw)!==22)return "unavailable";
  return comparisonRecordEqual(record,claimed)?"matched":"different";
}
// Keep the original input text in the bundle, rather than accepting a
// reserialized object that could mask unsupported number syntax.
const comparisonBundleMax=73728;
const bundleFields=Object.freeze(["schema","scope","leftReportJSON","rightReportJSON","comparisonJSON","authority","rolloutStatus"]);
const bundleSchema="PQC06-TEST-REPORT-COMPARISON-BUNDLE-V1";
const bundleScope="PQC06-SUPPLIED-LOCAL-TEST-BUNDLE-NOT-A-CHAIN";
function encodeComparisonBundle(leftRaw,rightRaw,record){
  if(!record)return null;
  const text=JSON.stringify({schema:bundleSchema,scope:bundleScope,leftReportJSON:leftRaw,rightReportJSON:rightRaw,
    comparisonJSON:JSON.stringify(record),authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"});
  return recoveryReportTextInRange(text,comparisonBundleMax)?text:null;
}
export function exportRecoveryReportBundle(leftRaw,rightRaw){
  const {record}=calculateRecoveryReportComparison(leftRaw,rightRaw);
  return encodeComparisonBundle(leftRaw,rightRaw,record);
}
export function recoveryReportBundleState(raw){
  const result=(kind,message,data=null)=>Object.freeze({kind,message,data:data===null?null:Object.freeze(data)});
  const invalid=()=>result("unavailable","완전하고 서로 대응하는 TEST 보고서 묶음이 필요합니다.");
  if(!recoveryReportTextInRange(raw,comparisonBundleMax))return invalid();
  if(raw.trim()==="")return result("empty","TEST 비교 묶음을 불러오세요.");
  let b;try{b=JSON.parse(raw);}catch{return invalid();}
  if(!b||typeof b!=="object"||Array.isArray(b)||Object.keys(b).length!==bundleFields.length||
     !bundleFields.every(k=>Object.hasOwn(b,k)&&typeof b[k]==="string")||
     recoveryReportSeparators(raw)!==bundleFields.length||b.schema!==bundleSchema||b.scope!==bundleScope||
     b.authority!=="NO_AUTHORIZATION"||b.rolloutStatus!=="MAINNET_NO_GO")return invalid();
  if(verifyRecoveryReportComparison(b.leftReportJSON,b.rightReportJSON,b.comparisonJSON)!=="matched")return invalid();
  const r=JSON.parse(b.comparisonJSON);
  return result("ready","묶음 내부의 두 TEST 보고서와 재계산 결과가 대응합니다. 기록 진위·실제 DB 상태·권한을 증명하지 않습니다.",
    {kind:r.kind,leftStatus:r.left.status,rightStatus:r.right.status,leftVersion:String(r.left.version),rightVersion:String(r.right.version),
    leftHash:r.left.hash,rightHash:r.right.hash,authority:"권한 없음",rollout:"MAINNET NO-GO"});
}
export function bindRecoveryReportBundle(doc){
  return bindLocalDataForm(doc,"reportbundle",recoveryReportBundleState,
    {kind:"kind",leftStatus:"left-status",rightStatus:"right-status",leftVersion:"left-version",rightVersion:"right-version",
      leftHash:"left-hash",rightHash:"right-hash",authority:"authority",rollout:"rollout"},
    comparisonBundleMax,file=>readRecoveryReportTextFile(file,comparisonBundleMax));
}
export function bindRecoveryReportComparison(doc){
  const byId=id=>{const element=doc.getElementById("reportpair-"+id);if(!element)throw Error("Missing report comparison element");return element;};
  const inputs=Object.fromEntries(reportPairSlots.map(slot=>[slot,byId(slot+"-json")]));
  const files=Object.fromEntries(reportPairSlots.map(slot=>[slot,byId(slot+"-file")]));
  const targets=Object.fromEntries(reportPairFields.map(key=>[key,byId(key)]));
  const output=byId("export-json"),claimed=byId("verify-json"),verification=byId("verify-status");
  const download=byId("export-download"),claimedFile=byId("verify-file"),bundleDownload=byId("bundle-download");
  let claimedGeneration=0,claimedPending=false,claimedError=false;
  const status=byId("status"),generation={left:0,right:0},pending=new Set(),errors=new Set();
  function renderVerification(kind,message){
    verification.dataset.state=kind;verification.textContent=message;
  }
  function resetVerificationDisplay(){
    if(claimedPending)return renderVerification("loading","비교 결과 파일을 읽는 중입니다.");
    if(claimedError)return renderVerification("unavailable","비교 결과 파일을 읽을 수 없습니다.");
    return renderVerification("empty","공급된 비교 결과 JSON을 확인할 수 있습니다.");
  }
  function render(state){
    output.value=state.record?JSON.stringify(state.record):"";
    // A local data URL is generated only after two valid TEST records have
    // been compared. The browser saves it only on a user's explicit click.
    download.hidden=!state.record;
    download.href=state.record?"data:application/json;charset=utf-8,"+encodeURIComponent(output.value):"";
    const bundle=state.record?encodeComparisonBundle(inputs.left.value,inputs.right.value,state.record):null;
    bundleDownload.hidden=!bundle;
    bundleDownload.href=bundle?"data:application/json;charset=utf-8,"+encodeURIComponent(bundle):"";
    resetVerificationDisplay();
    status.textContent=state.message;status.dataset.state=state.kind;
    for(const key of reportPairFields)targets[key].textContent=state.data?.[key]??"—";
    return state;
  }
  function invalidate(slot){generation[slot]++;pending.delete(slot);errors.delete(slot);files[slot].value="";return generation[slot];}
  function waiting(){
    if(pending.size)return render(reportPairResult("loading","TEST 보고서를 읽는 중입니다."));
    if(errors.size)return render(reportPairResult("unavailable","읽을 수 없는 TEST 보고서가 있습니다. 해당 입력을 확인하세요."));
    return render(reportPairResult("empty","보고서를 입력하고 대조 버튼을 누르세요."));
  }
  function compare(){
    if(pending.size||errors.size)return waiting();
    return render(calculateRecoveryReportComparison(...reportPairSlots.map(slot=>inputs[slot].value)));
  }
  async function loadFile(slot,file){
    const ticket=invalidate(slot);inputs[slot].value="";
    if(!file||!Number.isInteger(file.size)||file.size<1||file.size>reportPairMax||typeof file.arrayBuffer!=="function"){
      errors.add(slot);return waiting();
    }
    pending.add(slot);waiting();
    let raw;
    try{raw=await readRecoveryReportFile(file);}
    catch{
      if(ticket!==generation[slot])return;
      pending.delete(slot);errors.add(slot);return waiting();
    }
    if(ticket!==generation[slot])return;
    pending.delete(slot);
    if(!recoveryReportInRange(raw)||raw.trim()===""){errors.add(slot);return waiting();}
    inputs[slot].value=raw;return waiting();
  }
  for(const slot of reportPairSlots){
    inputs[slot].addEventListener("input",()=>{invalidate(slot);waiting();});
    files[slot].addEventListener("change",()=>{const chosen=files[slot].files;return loadFile(slot,chosen&&chosen.length===1?chosen[0]:null);});
  }
  byId("form").addEventListener("submit",e=>{e.preventDefault();return compare();});
  function invalidateClaim(){
    claimedGeneration++;
    claimedPending=false;
    claimedError=false;
    claimedFile.value="";
    return claimedGeneration;
  }
  async function loadClaimFile(file){
    const ticket=invalidateClaim();
    claimed.value="";
    claimedPending=true;resetVerificationDisplay();
    let raw;
    try{raw=await readRecoveryReportFile(file);}
    catch{
      if(ticket!==claimedGeneration)return;
      claimedPending=false;claimedError=true;resetVerificationDisplay();return;
    }
    if(ticket!==claimedGeneration)return;
    claimedPending=false;
    if(raw.trim()===""){claimedError=true;resetVerificationDisplay();return;}
    claimed.value=raw;
    resetVerificationDisplay(); // no implicit verification
  }
  claimedFile.addEventListener("change",()=>{
    const chosen=claimedFile.files;
    return loadClaimFile(chosen&&chosen.length===1?chosen[0]:null);
  });
  claimed.addEventListener("input",()=>{invalidateClaim();resetVerificationDisplay();});
  byId("verify").addEventListener("click",()=>{
    if(claimedPending||claimedError)return resetVerificationDisplay();
    const kind=pending.size||errors.size?"unavailable":verifyRecoveryReportComparison(...reportPairSlots.map(slot=>inputs[slot].value),claimed.value);
    const messages={matched:"두 공급 보고서의 재계산 결과와 일치합니다. 기록 진위·권한을 증명하지 않습니다.",different:"두 공급 보고서의 재계산 결과와 일치하지 않습니다.",unavailable:"완전한 두 TEST 보고서와 비교 결과 JSON이 필요합니다."};
    renderVerification(kind,messages[kind]);
  });
  byId("clear").addEventListener("click",()=>{
    invalidateClaim();
    claimed.value="";
    for(const slot of reportPairSlots){invalidate(slot);inputs[slot].value="";}
    return render(compareRecoveryReports("",""));
  });
  render(compareRecoveryReports("",""));
  return Object.freeze({compare});
}
