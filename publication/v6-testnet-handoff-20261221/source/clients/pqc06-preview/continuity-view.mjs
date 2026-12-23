// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// View layer for actual, local TEST fixture records only. No chain interaction.
import {validateLocalContinuityRecords} from "./continuity.mjs";

const CONTINUITY_LIMIT = 12000;
const continuityMessage = "저장 버전 1·2·3의 TEST 복구 기록 JSON을 불러오세요.";
const continuityBad = "지원하는 TEST 기록이 아니거나 저장·복구 기록이 일치하지 않습니다.";
function continuityBlank(kind,message) {
  return Object.freeze({kind,message,data:null});
}
export function continuityViewState(raw) {
  if (typeof raw === "string" && raw.length <= CONTINUITY_LIMIT && raw.trim() === "")
    return continuityBlank("empty",continuityMessage);
  // Parse and validate once; the records are local to this call.
  const records = validateLocalContinuityRecords(raw);
  if (records === null)
    return continuityBlank("unavailable",continuityBad);
  const checkpoints = Object.freeze([0,2,4].map(i => Object.freeze({
    storageVersion:String(records[i].storageVersion),
    storedHash:records[i].commitHash,
    restoredHash:records[i+1].commitHash,
    comparison:"기록 일치"
  })));
  return Object.freeze({kind:"ready",message:"세 저장·복구 기록 쌍이 일치합니다. 파일 진위나 실제 DB 상태를 인증하지 않습니다.",
    data:Object.freeze({checkpointCount:"3",recoveryCount:"3",observationCount:"6",
      rolloutStatus:"MAINNET NO-GO",checkpoints})});
}

export function bindContinuityForm(doc) {
  const get=id=>{const el=doc.getElementById(id);if(!el)throw new Error("Missing continuity element: "+id);return el;};
  const fileInput=get("continuity-file"),input=get("continuity-json"),status=get("continuity-status");
  const form=get("continuity-form"),clearButton=get("continuity-clear");
  const metrics={checkpointCount:get("continuity-count"),recoveryCount:get("continuity-recovery"),observationCount:get("continuity-observations")};
  const rows=[1,2,3].map(i=>({storedHash:get("continuity-stored-"+i),restoredHash:get("continuity-restored-"+i),comparison:get("continuity-match-"+i)}));
  let revision=0;
  function render(state) {
    status.textContent=state.message;status.dataset.state=state.kind;
    for(const [k,e] of Object.entries(metrics)) e.textContent=state.data?.[k]??"—";
    rows.forEach((row,i)=>{for(const [k,e] of Object.entries(row)) e.textContent=state.data?.checkpoints[i]?.[k]??"—";});
    return state;
  }
  function cancel(){revision++;fileInput.value="";return revision;}
  function load(raw) {
    cancel();
    input.value=typeof raw==="string" && raw.length<=CONTINUITY_LIMIT?raw:"";
    return render(continuityViewState(raw));
  }
  async function loadFile(file) {
    const ticket=cancel();input.value="";
    if(!file || !Number.isInteger(file.size) || file.size<1 || file.size>CONTINUITY_LIMIT || typeof file.text!=="function")
      return render(continuityBlank("unavailable","1~12000바이트의 TEST JSON 파일을 선택하세요."));
    render(continuityBlank("loading","TEST 기록 파일을 읽는 중입니다."));
    let raw;
    try {raw=await file.text();}
    catch {
      if(ticket!==revision)return continuityBlank("superseded","");
      return render(continuityBlank("unavailable","TEST 기록 파일을 읽을 수 없습니다."));
    }
    if(ticket!==revision)return continuityBlank("superseded","");
    if(typeof raw!=="string" || raw.trim()==="" || raw.length>CONTINUITY_LIMIT)
      return render(continuityBlank("unavailable",continuityBad));
    return load(raw);
  }
  form.addEventListener("submit",event=>{event.preventDefault();return load(input.value);});
  clearButton.addEventListener("click",()=>load(""));
  input.addEventListener("input",()=>{cancel();return render(continuityViewState(""));});
  fileInput.addEventListener("change",()=>fileInput.files?.length===1?loadFile(fileInput.files[0]):load(""));
  load("");
  return Object.freeze({load,loadFile});
}
