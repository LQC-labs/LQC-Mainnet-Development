// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Read-only local TEST handoff verification: no network, signing or DB access.
import {readRecoveryReportTextFile,recoveryContinuityReport} from "./recovery-continuity-report.mjs";
import {exportRecoveryReportBundle} from "./recovery-report-comparison.mjs";
import {exportRecoveryReportBatchFiles} from "./recovery-report-batch-view.mjs";

const restoreSetViewStates=Object.freeze(["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"]);
const restoreSetViewMax=2*1024*1024;
const restoreSetReferenceMax=64*16384+4096;
const restoreSetSummaryMax=4096;
function restoreSetCurrent(isCurrent){
  if(!isCurrent())throw Error("TEST restore set verification retired");
}
function restoreSetTextFile(text){
  const bytes=new TextEncoder().encode(text);
  return {size:bytes.byteLength,arrayBuffer:async()=>bytes.buffer};
}
async function restoreSetDigest(raw,subtle,isCurrent){
  restoreSetCurrent(isCurrent);
  const digest=new Uint8Array(await subtle.digest("SHA-256",new TextEncoder().encode(raw)));
  restoreSetCurrent(isCurrent);
  if(digest.byteLength!==32)throw Error("Invalid local digest");
  return Array.from(digest,n=>n.toString(16).padStart(2,"0")).join("");
}
function restoreSetRequireCrypto(subtle,isCurrent){
  restoreSetCurrent(isCurrent);
  if(!subtle||typeof subtle.digest!=="function")throw Error("Local SHA-256 unavailable");
}
function restoreSetReportStatus(raw){
  if(recoveryContinuityReport(raw).kind!=="ready")throw Error("Invalid TEST restore report");
  const status=JSON.parse(raw).restored.core.request.status;
  if(!restoreSetViewStates.includes(status))throw Error("Unknown TEST restore state");
  return status;
}
async function assembleRestoreSetView(ordered,reference,subtle,isCurrent){
  restoreSetRequireCrypto(subtle,isCurrent);
  const ref=JSON.parse(reference);
  if(ordered.length!==restoreSetViewStates.length||!ref||!Array.isArray(ref.rows)||ref.rows.length!==36)
    throw Error("Invalid TEST restore set or independent reference");
  for(const [i,raw] of ordered.entries()){
    if(restoreSetReportStatus(raw)!==restoreSetViewStates[i])throw Error("Invalid TEST restore state");
  }
  const bundles=[],receipts=[];
  for(const left of ordered)for(const right of ordered){
    const bundle=exportRecoveryReportBundle(left,right),row=ref.rows[bundles.length];
    if(bundle===null||!row||!row.receipt)throw Error("Invalid TEST pair");
    const receipt=JSON.stringify(row.receipt);
    bundles.push(restoreSetTextFile(bundle));receipts.push(restoreSetTextFile(receipt));
  }
  // Recalculate all file receipts using the separately supplied reference, not
  // the embedded batch. The exact canonical comparison rejects normalized extras.
  const batch=await exportRecoveryReportBatchFiles(bundles,receipts,subtle,isCurrent);
  restoreSetCurrent(isCurrent);
  if(reference!==batch&&reference!==batch+"\n")throw Error("Independent TEST batch reference mismatch");
  const exact=JSON.stringify({schema:"PQC06-TEST-RESTORE-SET-V1",scope:"PQC06-SUPPLIED-LOCAL-TEST-RESTORE-SET-NOT-A-CHAIN",
    reports:ordered.map((reportJSON,i)=>({status:restoreSetViewStates[i],reportJSON})),
    batchRecordJSON:batch,authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"});
  const raw=exact;
  if(new TextEncoder().encode(raw).byteLength>restoreSetViewMax)throw Error("TEST restore set too large");
  const checked=JSON.parse(batch),sha256=await restoreSetDigest(raw,subtle,isCurrent),batchSHA256=await restoreSetDigest(batch,subtle,isCurrent);
  restoreSetCurrent(isCurrent);
  const summary=Object.freeze({schema:"PQC06-TEST-RESTORE-SET-CHECK-V1",scope:"PQC06-SUPPLIED-LOCAL-TEST-RESTORE-SET-NOT-A-CHAIN",
    reports:ordered.length,pairs:checked.pairs,counts:Object.freeze(checked.counts),bytes:new TextEncoder().encode(raw).byteLength,
    sha256,batchSHA256,authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"});
  return Object.freeze({raw,summary});
}
export async function verifyRecoveryRestoreSetFiles(setFile,referenceFile,subtle=globalThis.crypto?.subtle,isCurrent=()=>true){
  restoreSetRequireCrypto(subtle,isCurrent);
  const raw=await readRecoveryReportTextFile(setFile,restoreSetViewMax);
  restoreSetCurrent(isCurrent);
  const reference=await readRecoveryReportTextFile(referenceFile,restoreSetReferenceMax);
  restoreSetCurrent(isCurrent);
  const pkg=JSON.parse(raw);
  if(!pkg||!Array.isArray(pkg.reports)||pkg.reports.length!==restoreSetViewStates.length)
    throw Error("Invalid TEST restore set");
  const ordered=pkg.reports.map((item,i)=>{
    if(!item||item.status!==restoreSetViewStates[i])throw Error("Invalid TEST restore state");
    return item.reportJSON;
  });
  const result=await assembleRestoreSetView(ordered,reference,subtle,isCurrent);
  restoreSetCurrent(isCurrent);
  if(raw!==result.raw)throw Error("Noncanonical TEST restore set");
  return result.summary;
}
export async function exportRecoveryRestoreSetFiles(reportFiles,referenceFile,subtle=globalThis.crypto?.subtle,isCurrent=()=>true){
  restoreSetRequireCrypto(subtle,isCurrent);
  if(!Array.isArray(reportFiles)||reportFiles.length!==restoreSetViewStates.length)
    throw Error("Select exactly six TEST reports");
  const selected=Array.from(reportFiles),byState=new Map();
  const reference=await readRecoveryReportTextFile(referenceFile,restoreSetReferenceMax);
  restoreSetCurrent(isCurrent);
  for(const file of selected){
    restoreSetCurrent(isCurrent);
    const raw=await readRecoveryReportTextFile(file,16384);
    restoreSetCurrent(isCurrent);
    const state=restoreSetReportStatus(raw);
    if(byState.has(state))throw Error("Duplicate TEST restore state");
    byState.set(state,raw);
  }
  const ordered=restoreSetViewStates.map(state=>byState.get(state));
  return assembleRestoreSetView(ordered,reference,subtle,isCurrent);
}
// Compare only against a newly recomputed summary. The stored summary is not
// evidence of DB origin or authority, and never replaces the batch reference.
async function checkStoredRestoreSetSummary(summary,summaryFile,isCurrent){
  restoreSetCurrent(isCurrent);
  const stored=await readRecoveryReportTextFile(summaryFile,restoreSetSummaryMax);
  restoreSetCurrent(isCurrent);
  const canonical=JSON.stringify(summary);
  if(stored!==canonical&&stored!==canonical+"\n")throw Error("Stored TEST verification summary mismatch");
  return summary;
}
export async function verifyRecoveryRestoreSetSummaryFiles(setFile,referenceFile,summaryFile,subtle=globalThis.crypto?.subtle,isCurrent=()=>true){
  restoreSetRequireCrypto(subtle,isCurrent);
  if(!summaryFile)throw Error("Stored TEST verification summary required");
  const summary=await verifyRecoveryRestoreSetFiles(setFile,referenceFile,subtle,isCurrent);
  return checkStoredRestoreSetSummary(summary,summaryFile,isCurrent);
}
export function bindRecoveryRestoreSetView(doc){
  const get=id=>doc.getElementById("restoreset-"+id);
  const input=get("file"),reference=get("reference"),status=get("status");
  const reports=get("report-files"),download=get("download"),stored=get("stored-summary"),summaryDownload=get("summary-download");
  const fields=["reports","pairs","bytes","matched","same-version-different","different-version","sha","batch-sha","authority","rollout","summary-match"];
  let generation=0;
  function render(kind,message,values={},raw="",summaryRaw=""){
    status.dataset.state=kind;status.textContent=message;
    for(const key of fields)get(key).textContent=values[key]??"—";
    download.hidden=!raw;download.href=raw?"data:application/json;charset=utf-8,"+encodeURIComponent(raw):"";
    summaryDownload.hidden=!summaryRaw;summaryDownload.href=summaryRaw?"data:application/json;charset=utf-8,"+encodeURIComponent(summaryRaw):"";
  }
  function reset(){generation++;render("empty","별도 배치 기준과 인계 파일 또는 복원 보고서 6개를 선택하세요.");}
  for(const el of [input,reference,reports,stored])el.addEventListener("change",reset);
  get("clear").addEventListener("click",()=>{input.value="";reference.value="";reports.value="";stored.value="";reset();});
  function values(result,compared){
    return {reports:String(result.reports),pairs:String(result.pairs),bytes:String(result.bytes),
      matched:String(result.counts.matched),"same-version-different":String(result.counts["same-version-different"]),
      "different-version":String(result.counts["different-version"]),sha:result.sha256,"batch-sha":result.batchSHA256,
      authority:"권한 없음",rollout:"MAINNET NO-GO","summary-match":compared?"일치":"미선택"};
  }
  async function execute(mode){
    const current=++generation,isCurrent=()=>current===generation;
    if(reference.files?.length!==1||(mode==="generate"?reports.files?.length!==6:input.files?.length!==1)){
      render("unavailable","별도 기준과 필요한 TEST 파일을 선택하세요.");return;
    }
    const summaryFile=stored.files?.length===1?stored.files[0]:null;
    if((stored.files?.length??0)>1){render("unavailable","저장 기록은 한 개만 선택하세요.");return;}
    render("loading","6개 복원 기록과 36개 비교를 다시 계산하는 중입니다.");
    try{
      if(mode==="generate"){
        const result=await exportRecoveryRestoreSetFiles(Array.from(reports.files),reference.files[0],undefined,isCurrent);
        if(summaryFile)await checkStoredRestoreSetSummary(result.summary,summaryFile,isCurrent);
        if(!isCurrent())return;
        render("generated","별도 기준과 일치하는 TEST 인계 파일을 생성했습니다. 실제 DB의 진위·작성자·복구 권한을 증명하지 않습니다.",values(result.summary,!!summaryFile),result.raw,JSON.stringify(result.summary)+"\n");
      }else{
        const result=summaryFile?await verifyRecoveryRestoreSetSummaryFiles(input.files[0],reference.files[0],summaryFile,undefined,isCurrent):await verifyRecoveryRestoreSetFiles(input.files[0],reference.files[0],undefined,isCurrent);
        if(!isCurrent())return;
        render("ready","별도 기준과 모든 TEST 기록이 일치합니다. 실제 DB의 진위·작성자·복구 권한을 증명하지 않습니다.",values(result,!!summaryFile),"",JSON.stringify(result)+"\n");
      }
    }catch{if(isCurrent())render("unavailable","TEST 인계 파일과 별도 기준을 검증할 수 없습니다. 파일 및 형식을 확인하세요.");}
  }
  get("generate").addEventListener("click",()=>execute("generate"));
  get("form").addEventListener("submit",event=>{event.preventDefault();return execute("verify");});
  reset();
}
