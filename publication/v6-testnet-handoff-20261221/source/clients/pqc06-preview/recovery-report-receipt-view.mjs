// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Read-only local TEST File receipt check; no network, wallet or DB.
import {readRecoveryReportTextFile,recoveryReportSeparators} from "./recovery-continuity-report.mjs";
import {recoveryReportBundleState,exportRecoveryReportComparison} from "./recovery-report-comparison.mjs";

function receiptViewExact(expected,actual){
  if(expected===null||typeof expected!=="object")return Object.is(expected,actual);
  if(actual===null||typeof actual!=="object"||Array.isArray(actual))return false;
  const keys=Object.keys(expected);
  return Object.keys(actual).length===keys.length&&keys.every(k=>Object.hasOwn(actual,k)&&receiptViewExact(expected[k],actual[k]));
}
const requestStatusLabels=Object.freeze({DRAFT:"초안",SUBMITTED:"제출됨",IN_REVIEW:"검토 중",
  CLOSED_NO_ACTION:"조치 없이 종료",CANCELLED:"취소됨",EXPIRED:"만료됨"});
const comparisonKindLabels=Object.freeze({matched:"기록 일치", "same-version-different":"같은 저장 버전·다른 상태",
  "different-version":"저장 버전 다름"});
export function recoveryReportStatusLabel(status){return requestStatusLabels[status]??"상태 확인 불가";}
export function recoveryReportComparisonLabel(kind){return comparisonKindLabels[kind]??"비교 결과 확인 불가";}
const receiptErrorMessages=Object.freeze({
  CRYPTO_UNAVAILABLE:"브라우저에서 로컬 SHA-256을 사용할 수 없습니다. 승인된 브라우저 환경에서 다시 열어 주세요.",
  REPORT_FILE_INVALID:"보고서 파일을 읽을 수 없습니다. 73,728바이트 이하의 UTF-8 JSON 파일을 선택해 주세요.",
  REPORT_CONTENT_INVALID:"TEST 보고서 묶음 형식이 맞지 않습니다. 로컬 TEST 보고서 CLI에서 생성한 묶음인지 확인해 주세요.",
  RECEIPT_FILE_INVALID:"별도 receipt 파일을 읽을 수 없습니다. 16,384바이트 이하의 UTF-8 JSON 파일을 선택해 주세요.",
  RECEIPT_FORMAT_INVALID:"receipt 형식이 지원되지 않습니다. 생성 당시 별도로 보관한 원본 receipt를 선택해 주세요.",
  DIGEST_FAILED:"이 브라우저에서 SHA-256 계산에 실패했습니다. 파일을 바꾸지 말고 승인된 환경에서 다시 확인해 주세요.",
  INTEGRITY_MISMATCH:"보고서와 별도 receipt가 일치하지 않습니다. 파일 변경 여부와 원본 receipt 짝을 확인해 주세요. 불일치 상태를 PASS로 처리하지 마세요.",
});
export function recoveryReportReceiptErrorMessage(error){return receiptErrorMessages[error?.code]??"보고서 검증을 완료하지 못했습니다. 입력 파일과 로컬 검증 환경을 확인해 주세요.";}
class RecoveryReportReceiptError extends Error {constructor(code){super(code);this.name="RecoveryReportReceiptError";this.code=code;}}
export async function checkRecoveryReportReceiptFiles(bundleFile,referenceFile,subtle=globalThis.crypto?.subtle){
  if(!subtle||typeof subtle.digest!=="function")throw new RecoveryReportReceiptError("CRYPTO_UNAVAILABLE");
  let raw;
  try{raw=await readRecoveryReportTextFile(bundleFile,73728);}catch{throw new RecoveryReportReceiptError("REPORT_FILE_INVALID");}
  if(recoveryReportBundleState(raw).kind!=="ready")throw new RecoveryReportReceiptError("REPORT_CONTENT_INVALID");
  const b=JSON.parse(raw),comparison=exportRecoveryReportComparison(b.leftReportJSON,b.rightReportJSON);
  if(comparison===null)throw new RecoveryReportReceiptError("REPORT_CONTENT_INVALID");
  // The strict file decoder rejects BOM and malformed UTF-8. Re-encoding
  // its text without normalization gives the exact supplied file bytes.
  const bytes=new TextEncoder().encode(raw);
  if(bytes.byteLength!==bundleFile.size)throw new RecoveryReportReceiptError("REPORT_FILE_INVALID");
  let hash;
  try{hash=new Uint8Array(await subtle.digest("SHA-256",bytes));}catch{throw new RecoveryReportReceiptError("DIGEST_FAILED");}
  if(hash.byteLength!==32)throw new RecoveryReportReceiptError("DIGEST_FAILED");
  const calculated={
    schema:"PQC06-TEST-BUNDLE-FILE-RECEIPT-V1",scope:"PQC06-LOCAL-TEST-FILE-RECHECK-NOT-A-CHAIN",
    sha256:Array.from(hash,n=>n.toString(16).padStart(2,"0")).join(""),bytes:bytes.byteLength,
    comparison:JSON.parse(comparison),authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO",
  };
  let reference;
  try{reference=await readRecoveryReportTextFile(referenceFile,16384);}catch{throw new RecoveryReportReceiptError("RECEIPT_FILE_INVALID");}
  let parsed;
  try{parsed=JSON.parse(reference);}catch{throw new RecoveryReportReceiptError("RECEIPT_FORMAT_INVALID");}
  if(recoveryReportSeparators(reference)!==29)throw new RecoveryReportReceiptError("RECEIPT_FORMAT_INVALID");
  if(!receiptViewExact(calculated,parsed))throw new RecoveryReportReceiptError("INTEGRITY_MISMATCH");
  return calculated;
}

export function bindRecoveryReportReceiptView(doc){
  const get=id=>doc.getElementById("reportreceipt-"+id);
  const bundle=get("bundle-file"),reference=get("reference-file"),status=get("status");
  const fields=["sha","bytes","kind","left-status","right-status","authority","rollout"];
  let generation=0;
  function render(kind,message,values={}){
    status.dataset.state=kind;status.textContent=message;
    for(const field of fields)get(field).textContent=values[field]??"—";
  }
  function reset(){generation++;render("empty","TEST 묶음과 별도 기준 영수증을 선택하세요.");}
  bundle.addEventListener("change",reset);reference.addEventListener("change",reset);
  get("clear").addEventListener("click",()=>{bundle.value="";reference.value="";reset();});
  get("form").addEventListener("submit",async event=>{
    event.preventDefault();const current=++generation;
    const left=bundle.files?.[0],right=reference.files?.[0];
    if(!left||!right){render("unavailable","두 TEST 파일을 모두 선택하세요.");return;}
    render("loading","파일 바이트와 비교 결과를 재계산 중입니다.");
    try{
      const checked=await checkRecoveryReportReceiptFiles(left,right);
      if(current!==generation)return;
      render("ready","기준 TEST 영수증과 파일이 일치합니다. 작성자·실제 DB·복구 권한을 증명하지 않습니다.",
        {sha:checked.sha256,bytes:String(checked.bytes),kind:recoveryReportComparisonLabel(checked.comparison.kind),
          "left-status":recoveryReportStatusLabel(checked.comparison.left.status),"right-status":recoveryReportStatusLabel(checked.comparison.right.status),
          authority:"권한 없음",rollout:"MAINNET NO-GO"});
    }catch(error){
      if(current===generation)render("unavailable",recoveryReportReceiptErrorMessage(error));
    }
  });
  reset();
}
