// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Read-only local TEST batch record verification; no network or DB access.
import {readRecoveryReportTextFile} from "./recovery-continuity-report.mjs";
import {checkRecoveryReportReceiptFiles} from "./recovery-report-receipt-view.mjs";
const batchViewMaxPairs=64,batchViewRecordMax=64*16384+4096;
// Only fixed diagnostic categories and one-based local input positions are
// exposed. Never propagate raw inputs, filenames, or partial receipts.
class BatchViewFailure extends Error {
  constructor(code,message,pair=null){super(message);this.code=code;this.pair=pair;}
}
function batchViewValidatePairs(bundles,references){
  if(!Array.isArray(bundles)||!Array.isArray(references)||bundles.length<1||bundles.length>batchViewMaxPairs||bundles.length!==references.length)
    throw new BatchViewFailure("selection","Select 1 to 64 ordered TEST pairs");
}
function batchViewEnsureCurrent(isCurrent){if(!isCurrent())throw new BatchViewFailure("retired","TEST batch verification retired");}
async function calculateRecoveryReportBatch(bundles,references,subtle,isCurrent){
  batchViewValidatePairs(bundles,references);
  batchViewEnsureCurrent(isCurrent);
  if(!subtle||typeof subtle.digest!=="function")throw new BatchViewFailure("crypto","Local SHA-256 unavailable");
  const counts={matched:0,"same-version-different":0,"different-version":0},rows=[];
  let totalBytes=0;
  // Each pair is independently recalculated; display no partial successes.
  for(let i=0;i<bundles.length;i++){
    batchViewEnsureCurrent(isCurrent);
    let receipt;
    try{receipt=await checkRecoveryReportReceiptFiles(bundles[i],references[i],subtle);}
    catch{batchViewEnsureCurrent(isCurrent);throw new BatchViewFailure("pair","TEST file pair verification incomplete",i+1);}
    batchViewEnsureCurrent(isCurrent);
    counts[receipt.comparison.kind]++;totalBytes+=receipt.bytes;rows.push({index:i+1,receipt});
  }
  return {schema:"PQC06-TEST-BUNDLE-BATCH-V1",scope:"PQC06-SUPPLIED-LOCAL-TEST-FILE-PAIRS-NOT-A-CHAIN",pairs:rows.length,totalBytes,counts,rows,authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"};
}
export async function exportRecoveryReportBatchFiles(bundles,references,subtle=globalThis.crypto?.subtle,isCurrent=()=>true){
  const result=await calculateRecoveryReportBatch(bundles,references,subtle,isCurrent);
  batchViewEnsureCurrent(isCurrent);
  const raw=JSON.stringify(result);
  if(new TextEncoder().encode(raw).byteLength>batchViewRecordMax)throw new BatchViewFailure("record-size","TEST batch record too large");
  return raw;
}
export async function verifyRecoveryReportBatchFiles(bundles,references,record,subtle=globalThis.crypto?.subtle,isCurrent=()=>true){
  batchViewValidatePairs(bundles,references);
  if(!record)throw new BatchViewFailure("selection","Select a stored TEST batch record");
  batchViewEnsureCurrent(isCurrent);
  let supplied;
  try{supplied=await readRecoveryReportTextFile(record,batchViewRecordMax);}
  catch{batchViewEnsureCurrent(isCurrent);throw new BatchViewFailure("record-read","Stored TEST batch record unavailable");}
  batchViewEnsureCurrent(isCurrent);
  const canonical=await exportRecoveryReportBatchFiles(bundles,references,subtle,isCurrent);
  batchViewEnsureCurrent(isCurrent);
  if(supplied!==canonical&&supplied!==canonical+"\n")throw new BatchViewFailure("record-mismatch","TEST batch record mismatch");
  return JSON.parse(canonical);
}
export function bindRecoveryReportBatchView(doc){
  const get=id=>doc.getElementById("reportbatch-"+id);
  const bundles=get("bundles"),references=get("references"),record=get("record"),status=get("status");
  const download=get("download");
  const fields=["pairs","bytes","matched","same-version-different","different-version","authority","rollout"];
  let generation=0;
  function render(kind,message,values={},raw=""){
    status.dataset.state=kind;status.dataset.failure="";status.dataset.pair="";status.textContent=message;
    for(const field of fields)get(field).textContent=values[field]??"—";
    download.hidden=!raw;download.href=raw?"data:application/json;charset=utf-8,"+encodeURIComponent(raw):"";
  }
  function renderFailure(error){
    let message="로컬 TEST 검증을 완료할 수 없습니다.",code="unavailable",pair="";
    if(error instanceof BatchViewFailure){
      code=error.code;
      if(code==="pair"&&Number.isInteger(error.pair)&&error.pair>=1&&error.pair<=batchViewMaxPairs){
        pair=String(error.pair);message=`${pair}번 쌍의 묶음과 영수증을 확인하세요. 해당 쌍의 검증을 완료하지 못했습니다.`;
      }else if(code==="selection")message="검증할 1~64개 파일 쌍과 필요한 저장 기록을 선택하세요.";
      else if(code==="crypto")message="이 환경에서 로컬 SHA-256을 사용할 수 없습니다.";
      else if(code==="record-read")message="저장된 일괄 기록 파일을 읽을 수 없습니다. 파일과 형식을 확인하세요.";
      else if(code==="record-mismatch")message="저장된 일괄 기록과 재계산한 결과가 일치하지 않습니다. 순서와 기록을 확인하세요.";
      else if(code==="record-size")message="생성한 TEST 기록이 크기 한계를 초과했습니다.";
    }
    render("unavailable",message);status.dataset.failure=code;status.dataset.pair=pair;
  }
  // Maintain explicit ordered snapshots. Reordering changes only these local
  // arrays; the selected File objects and underlying files are never written.
  const selected=input=>input.files&&input.files.length<=batchViewMaxPairs?Array.from(input.files):[];
  let bundleOrder=selected(bundles),referenceOrder=selected(references);
  const position=get("position"),orderStatus=get("order-status");
  function reset(message="—"){
    generation++;render("empty","TEST 묶음과 영수증을 선택하세요. 재검증에는 저장 기록도 필요합니다.");
    const a=bundleOrder,b=referenceOrder;
    const length=Math.max(a.length,b.length);
    get("order").textContent=length?Array.from({length},(_,i)=>`${i+1}. ${a[i]?.name??"—"} ↔ ${b[i]?.name??"—"}`).join("\n"):"—";
    orderStatus.textContent=message;
  }
  bundles.addEventListener("change",()=>{bundleOrder=selected(bundles);position.value="1";reset();});
  references.addEventListener("change",()=>{referenceOrder=selected(references);position.value="1";reset();});
  record.addEventListener("change",()=>reset());
  function move(which,delta){
    const list=which==="bundles"?bundleOrder:referenceOrder;
    const i=/^[1-9][0-9]*$/.test(position.value)?Number(position.value)-1:-1,next=i+delta;
    if(!Number.isSafeInteger(i)||i<0||i>=list.length||next<0||next>=list.length){orderStatus.textContent="이동 가능한 위치를 선택하세요.";return;}
    [list[i],list[next]]=[list[next],list[i]];
    position.value=String(next+1);reset(`${which==="bundles"?"묶음":"영수증"} 순서를 ${i+1}번에서 ${next+1}번으로 변경했습니다.`);
  }
  for(const [which,prefix] of [["bundles","bundle"],["references","reference"]]){
    get(prefix+"-up").addEventListener("click",()=>move(which,-1));
    get(prefix+"-down").addEventListener("click",()=>move(which,1));
  }
  get("reset-order").addEventListener("click",()=>{bundleOrder=selected(bundles);referenceOrder=selected(references);position.value="1";reset("원래 파일 선택 순서로 되돌렸습니다.");});
  get("clear").addEventListener("click",()=>{bundles.value="";references.value="";record.value="";bundleOrder=[];referenceOrder=[];position.value="1";reset();});
  function summaryValues(r){return {pairs:String(r.pairs),bytes:String(r.totalBytes),matched:String(r.counts.matched),"same-version-different":String(r.counts["same-version-different"]),"different-version":String(r.counts["different-version"]),authority:"권한 없음",rollout:"MAINNET NO-GO"};}
  async function execute(mode){
    const current=++generation;
    const a=bundleOrder,b=referenceOrder;
    if(!a||!b||a.length<1||a.length>batchViewMaxPairs||a.length!==b.length||(mode==="verify"&&record.files?.length!==1)){
      renderFailure(new BatchViewFailure("selection","Invalid TEST selection"));return;
    }
    const isCurrent=()=>current===generation;
    render("loading","모든 파일 쌍을 대조하는 중입니다.");
    try{
      if(mode==="generate"){
        const raw=await exportRecoveryReportBatchFiles(Array.from(a),Array.from(b),undefined,isCurrent);
        if(!isCurrent())return;
        render("generated","모든 파일 쌍을 대조해 새 TEST 기록을 생성했습니다. 별도 저장 기록과의 대조는 수행하지 않았습니다.",summaryValues(JSON.parse(raw)),raw);
      }else{
        const r=await verifyRecoveryReportBatchFiles(Array.from(a),Array.from(b),record.files[0],undefined,isCurrent);
        if(!isCurrent())return;
        render("ready","저장 기록과 모든 TEST 파일 쌍이 일치합니다. 실제 DB·작성자·복구 권한을 확인한 것은 아닙니다.",summaryValues(r));
      }
    }catch(error){if(isCurrent())renderFailure(error);}
  }
  get("generate").addEventListener("click",()=>execute("generate"));
  get("form").addEventListener("submit",event=>{event.preventDefault();return execute("verify");});
  position.value="1";reset();
}
