// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Presentation-only client for a synthetic PQC-06 TEST preview. This module
// does not contact a chain, sign a transaction, or authorize a recovery.
export const SCHEMA = "PQC06-TEST-PREVIEW-DISPLAY-V1";
export const SCOPE = "PQC06-SYNTHETIC-POLICY-NOT-A-CHAIN";
export const DISPOSITION = "PREVIEW_ONLY";
const FIELDS = ["schema", "scope", "height", "version", "registrationSequence", "disposition"];
const MAX_HEIGHT = "9223372036854775807";
const MAX_COUNTER = "18446744073709551614";

function decimal(value, maximum) {
  return typeof value === "string" && /^[1-9][0-9]*$/.test(value)
    && (value.length < maximum.length ||
        (value.length === maximum.length && value <= maximum));
}
function grouped(value) {
  return value.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
}

export function parsePreview(raw) {
  if (typeof raw !== "string" || raw.length > 4096 || raw.trim() === "")
    throw new Error("TEST 조회 데이터가 비어 있거나 지원 범위를 벗어났습니다.");
  let r;
  try { r = JSON.parse(raw); }
  catch { throw new Error("JSON 형식을 확인하세요."); }
  if (!r || typeof r !== "object" || Array.isArray(r) ||
      Object.keys(r).length !== FIELDS.length ||
      !FIELDS.every(key => Object.hasOwn(r, key)) ||
      r.schema !== SCHEMA || r.scope !== SCOPE || r.disposition !== DISPOSITION) {
    throw new Error("지원하는 PQC-06 TEST 표시 형식이 아닙니다.");
  }
  if (!decimal(r.height, MAX_HEIGHT) ||
      !decimal(r.version, MAX_COUNTER) ||
      !decimal(r.registrationSequence, MAX_COUNTER)) {
    throw new Error("블록 높이, 키 버전 또는 등록 순번 형식을 확인하세요.");
  }
  // Always retain the exact original decimal strings. This is a view only,
  // not a claim that the file or its contents were authenticated by a chain.
  return Object.freeze({
    schema: SCHEMA, scope: SCOPE, disposition: DISPOSITION,
    height: r.height, version: r.version, registrationSequence: r.registrationSequence,
  });
}

export function previewState(raw) {
  if (typeof raw === "string" && raw.length <= 4096 && raw.trim() === "") {
    return Object.freeze({ kind: "empty", message: "TEST 조회 데이터를 불러오세요.", data: null });
  }
  try {
    const record = parsePreview(raw);
    return Object.freeze({
      kind: "ready",
      message: "TEST 조회 표시 데이터 형식을 확인했습니다.",
      data: Object.freeze({
        height: grouped(record.height),
        version: grouped(record.version),
        registrationSequence: grouped(record.registrationSequence),
      }),
      raw: record,
    });
  } catch (err) {
    // Do not retain a previous successful value after an invalid input.
    return Object.freeze({ kind: "unavailable", message: err.message, data: null });
  }
}

// The UI can use this controller with a real document or a test double.
// The optional asynchronous local file input never contacts a server,
// stores data, or invokes an approval or wallet API.
export function bindLocalDataForm(doc, prefix, stateFor, fieldIDs, maxFileSize = 4096, readFile = null) {
  const byId = id => {
    const element = doc.getElementById(id);
    if (!element) throw new Error("Missing preview element: " + id);
    return element;
  };
  const input = byId(prefix + "-json");
  const status = byId(prefix + "-status");
  const form = byId(prefix + "-form");
  const clear = byId(prefix + "-clear");
  const fileInput = doc.getElementById(prefix + "-file");
  let revision = 0;
  const values = Object.fromEntries(Object.entries(fieldIDs).map(([key,id]) => [key,byId(prefix + "-" + id)]));
  function render(state) {
    status.textContent = state.message;
    status.dataset.state = state.kind;
    for (const key of Object.keys(values))
      values[key].textContent = state.data ? state.data[key] : "—";
    return state;
  }
  function cancelPending() {
    revision += 1;
    if (fileInput) fileInput.value = "";
    return revision;
  }
  function load(raw) {
    cancelPending();
    input.value = raw;
    return render(stateFor(raw));
  }
  async function loadFile(file) {
    const ticket = cancelPending();
    input.value = "";
    const unavailable = message =>
      Object.freeze({ kind: "unavailable", message, data: null });
    const superseded = () =>
      Object.freeze({ kind: "superseded", data: null });
    if (!file || !Number.isInteger(file.size) || file.size < 1 ||
        file.size > maxFileSize || (!readFile && typeof file.text !== "function")) {
      return render(unavailable(`1~${maxFileSize}바이트의 TEST JSON 파일을 선택하세요.`));
    }
    render(Object.freeze({ kind: "loading", message: "TEST 파일을 읽는 중입니다.", data: null }));
    let raw;
    try {
      raw = await (readFile ? readFile(file) : file.text());
    } catch {
      if (ticket !== revision) return superseded();
      return render(unavailable("TEST 파일을 읽을 수 없습니다."));
    }
    if (ticket !== revision) return superseded();
    if (typeof raw !== "string" || raw.length > maxFileSize || raw.trim() === "")
      return render(unavailable("TEST JSON 파일 내용이 비어 있거나 지원 범위를 벗어났습니다."));
    return load(raw);
  }
  form.addEventListener("submit", event => {
    event.preventDefault();
    load(input.value);
  });
  clear.addEventListener("click", () => load(""));
  // An edit invalidates any pending file read and the previous display.
  input.addEventListener("input", () => {
    cancelPending();
    render(stateFor(""));
  });
  if (fileInput) fileInput.addEventListener("change", () => {
    const files = fileInput.files;
    if (!files || files.length !== 1) return load("");
    return loadFile(files[0]);
  });
  load("");
  return Object.freeze({ load, loadFile });
}

// Retain the original client API and presentation behavior.
export function bindPreviewForm(doc) {
  return bindLocalDataForm(doc, "preview", previewState, {
    height:"height", version:"version", registrationSequence:"sequence",
  });
}

export const OBSERVATION_SCHEMA = "PQC06-SYNTHETIC-WALLET-OBSERVATION-V1";
const OBSERVATION_FIELDS = ["schema","scope","fixtureHeight","registered","version","registrationSequence","consistency","rolloutStatus"];
const OBSERVATION_MAX_COUNTER = "18446744073709551615";

// This is a separate presentation schema. The content is not an authenticated
// wallet/chain statement; no permission, signature or transaction is created.
export function parseWalletObservation(raw) {
  if (typeof raw !== "string" || raw.length > 4096 || raw.trim() === "")
    throw new Error("합성 TEST 관찰 데이터가 비어 있거나 지원 범위를 벗어났습니다.");
  let r;
  try { r = JSON.parse(raw); } catch { throw new Error("JSON 형식을 확인하세요."); }
  if (!r || typeof r !== "object" || Array.isArray(r) ||
      Object.keys(r).length !== OBSERVATION_FIELDS.length ||
      !OBSERVATION_FIELDS.every(key => Object.hasOwn(r,key)) ||
      r.schema !== OBSERVATION_SCHEMA || r.scope !== SCOPE ||
      r.consistency !== "MATCHED_READS_ONLY" || r.rolloutStatus !== "MAINNET_NO_GO" ||
      typeof r.registered !== "boolean") {
    throw new Error("지원하는 합성 TEST 관찰 형식이 아닙니다.");
  }
  if (!decimal(r.fixtureHeight,MAX_HEIGHT) ||
      (r.registered ? !(decimal(r.version,OBSERVATION_MAX_COUNTER) && decimal(r.registrationSequence,OBSERVATION_MAX_COUNTER)) :
        (r.version !== "0" || r.registrationSequence !== "0"))) {
    throw new Error("합성 등록 상태와 관찰 값이 일치하지 않습니다.");
  }
  return Object.freeze({
    schema:OBSERVATION_SCHEMA, scope:SCOPE, fixtureHeight:r.fixtureHeight,
    registered:r.registered, version:r.version, registrationSequence:r.registrationSequence,
    consistency:"MATCHED_READS_ONLY", rolloutStatus:"MAINNET_NO_GO",
  });
}

export function walletObservationState(raw) {
  if (typeof raw === "string" && raw.length <= 4096 && raw.trim() === "")
    return Object.freeze({kind:"empty",message:"합성 TEST 지갑 관찰 파일을 불러오세요.",data:null});
  try {
    const record=parseWalletObservation(raw);
    return Object.freeze({kind:"ready",message:"합성 관찰 데이터 형식을 확인했습니다. 파일의 진위는 검증하지 않습니다.",
      data:Object.freeze({fixtureHeight:grouped(record.fixtureHeight),registered:record.registered?"등록됨 (합성)":"미등록 (합성)",version:grouped(record.version),registrationSequence:grouped(record.registrationSequence),consistency:"두 조회 일치 (파일 표시)"}),raw:record});
  } catch(err) { return Object.freeze({kind:"unavailable",message:err.message,data:null}); }
}

export function bindWalletObservationForm(doc) {
  return bindLocalDataForm(doc,"observation",walletObservationState,{
    fixtureHeight:"height",registered:"registered",version:"version",registrationSequence:"sequence",consistency:"consistency",
  });
}

// Separate representation for the one empty, disk-backed TEST checkpoint.
// Unlike the synthetic wallet preview, its storageVersion is not a chain height.
export const PERSISTENT_OBSERVATION_SCOPE = "PQC06-EMPTY-PERSISTENT-TEST-FIXTURE-NOT-A-CHAIN";
const PERSISTENT_OBSERVATION_FIELDS = ["scope","rolloutStatus","storageVersion","commitHash","registered","version","registrationSequence"];

export function parsePersistentObservation(raw) {
  if (typeof raw !== "string" || raw.length > 4096 || raw.trim() === "")
    throw new Error("빈 TEST 저장 관찰 파일이 비어 있거나 지원 범위를 벗어났습니다.");
  let r;
  try { r = JSON.parse(raw); } catch { throw new Error("JSON 형식을 확인하세요."); }
  if (!r || typeof r !== "object" || Array.isArray(r) ||
      Object.keys(r).length !== PERSISTENT_OBSERVATION_FIELDS.length ||
      !PERSISTENT_OBSERVATION_FIELDS.every(key => Object.hasOwn(r,key)) ||
      r.scope !== PERSISTENT_OBSERVATION_SCOPE || r.rolloutStatus !== "MAINNET_NO_GO" ||
      r.storageVersion !== 1 || r.registered !== false || r.version !== 0 ||
      r.registrationSequence !== 0 || typeof r.commitHash !== "string" ||
      !/^[a-f0-9]{64}$/.test(r.commitHash)) {
    throw new Error("지원하는 빈 TEST 저장 체크포인트 관찰 형식이 아닙니다.");
  }
  return Object.freeze({scope:r.scope,rolloutStatus:r.rolloutStatus,
    storageVersion:r.storageVersion,commitHash:r.commitHash,registered:r.registered,
    version:r.version,registrationSequence:r.registrationSequence});
}

export function persistentObservationState(raw) {
  if (typeof raw === "string" && raw.length <= 4096 && raw.trim() === "")
    return Object.freeze({kind:"empty",message:"빈 TEST 저장 관찰 파일을 불러오세요.",data:null});
  try {
    const r = parsePersistentObservation(raw);
    return Object.freeze({kind:"ready",message:"파일 표시 형식을 확인했습니다. 실제 DB·체인 상태 및 파일 진위는 확인하지 않습니다.",
      raw:r,data:Object.freeze({storageVersion:String(r.storageVersion),commitHash:r.commitHash,
        registered:"미등록 (빈 TEST)",version:String(r.version),registrationSequence:String(r.registrationSequence),
        rolloutStatus:"MAINNET NO-GO"})});
  } catch(err) {
    return Object.freeze({kind:"unavailable",message:err.message,data:null});
  }
}

export function bindPersistentObservationForm(doc) {
  return bindLocalDataForm(doc,"persistent",persistentObservationState,{
    storageVersion:"storage-version",commitHash:"commit-hash",registered:"registered",
    version:"version",registrationSequence:"sequence",rolloutStatus:"rollout"});
}

// Compare only the recorded fields in two imported empty TEST DTOs.
// Matching content is not evidence of file authenticity, keys or chain state.
export function comparePersistentObservations(leftRaw,rightRaw) {
  const left=parsePersistentObservation(leftRaw),right=parsePersistentObservation(rightRaw);
  const equal=PERSISTENT_OBSERVATION_FIELDS.every(k=>left[k]===right[k]);
  return Object.freeze({kind:equal?"matched":"different",leftHash:left.commitHash,rightHash:right.commitHash,
    message:equal?"두 파일의 기록값이 일치합니다. 파일 진위나 실제 DB 상태를 인증하지 않습니다.":
      "두 파일의 기록값이 다릅니다. 원본 기록과 복원 결과를 다시 확인하세요."});
}

export function bindPersistentComparison(doc) {
  const get=id=>{
    const e=doc.getElementById(id); if(!e)throw new Error("Missing comparison element: "+id); return e;
  };
  const fields={left:get("compare-left-file"),right:get("compare-right-file")};
  const output=get("compare-status"), hashes={left:get("compare-left-hash"),right:get("compare-right-hash")};
  const empty=()=>({kind:"empty",raw:null});
  const slots={left:empty(),right:empty()},revision={left:0,right:0};
  const encode=raw=>{
    try {parsePersistentObservation(raw);return {kind:"ready",raw};}
    catch {return {kind:"unavailable",raw:null};}
  };
  function render(){
    let state;
    if(Object.values(slots).some(s=>s.kind==="unavailable"))state={kind:"unavailable",message:"지원하는 TEST 관찰 파일 두 개를 선택하세요."};
    else if(Object.values(slots).some(s=>s.kind==="loading"))state={kind:"loading",message:"TEST 파일을 읽는 중입니다."};
    else if(slots.left.kind==="ready"&&slots.right.kind==="ready")state=comparePersistentObservations(slots.left.raw,slots.right.raw);
    else if(Object.values(slots).some(s=>s.kind==="ready"))state={kind:"incomplete",message:"나머지 TEST 관찰 파일을 선택하세요."};
    else state={kind:"empty",message:"원본·복원 TEST 관찰 파일을 각각 선택하세요."};
    output.dataset.state=state.kind;output.textContent=state.message;
    hashes.left.textContent=state.leftHash??"—";hashes.right.textContent=state.rightHash??"—";
    return Object.freeze(state);
  }
  function clear(){
    for(const side of ["left","right"]){revision[side]++;slots[side]=empty();fields[side].value="";}
    return render();
  }
  function loadPair(left,right){
    for(const side of ["left","right"]){revision[side]++;fields[side].value="";}
    slots.left=encode(left);slots.right=encode(right);return render();
  }
  async function loadFile(side,file){
    if(side!=="left"&&side!=="right")throw new Error("Unknown comparison input");
    const ticket=++revision[side];
    slots[side]={kind:"loading",raw:null};
    if(!file){slots[side]=empty();return render();}
    if(!Number.isInteger(file.size)||file.size<1||file.size>4096||typeof file.text!=="function"){
      slots[side]={kind:"unavailable",raw:null};return render();
    }
    render();
    let raw;
    try {raw=await file.text();}
    catch {
      if(ticket!==revision[side])return Object.freeze({kind:"superseded"});
      slots[side]={kind:"unavailable",raw:null};return render();
    }
    if(ticket!==revision[side])return Object.freeze({kind:"superseded"});
    slots[side]=encode(raw);return render();
  }
  for(const side of ["left","right"])fields[side].addEventListener("change",()=>{
    const files=fields[side].files;
    return loadFile(side,files?.length===1?files[0]:null);
  });
  get("compare-clear").addEventListener("click",clear);
  clear();
  return Object.freeze({loadPair,loadFile,clear});
}

// Core native-asset CLI interoperability: a display value, never a balance.
const nativeBaseMaximum = "115792089237316195423570985008687907853269984665640564039457584007913129639935";
const nativeRootKeys = ["scope","profile","rolloutStatus","cosmosChainId","evmChainId","display"];
const nativeDisplayKeys = ["baseUnits","baseDenom","amount","symbol","decimals"];
function nativeExactKeys(value, keys) {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    && Object.keys(value).length === keys.length && keys.every(k=>Object.hasOwn(value,k));
}
export function parseNativeTestAmount(raw) {
  if (typeof raw !== "string" || raw.length>4096 || !raw.trim())
    throw new Error("TEST 자산 JSON을 확인하세요.");
  const r = JSON.parse(raw);
  // Count actual key separators, skipping JSON quoted strings. Exact keys
  // plus this count disallow ambiguous repeated keys at either level.
  const keyCount = (raw.match(/"(?:[^"\\]|\\.)*"|:/g)??[]).filter(t=>t===":").length;
  if (!nativeExactKeys(r,nativeRootKeys) || !nativeExactKeys(r.display,nativeDisplayKeys)
      || keyCount!==nativeRootKeys.length+nativeDisplayKeys.length
      || r.scope!=="OFFLINE_DISPLAY_ONLY" || r.profile!=="test"
      || r.rolloutStatus!=="MAINNET_NO_GO" || r.cosmosChainId!=="lqc-devnet-test-1"
      || r.evmChainId!==917001 || r.display.baseDenom!=="atest"
      || r.display.symbol!=="TEST" || r.display.decimals!==18)
    throw new Error("격리 TEST 자산 표시 형식이 아닙니다.");
  const u=r.display.baseUnits;
  if(typeof u!=="string" || !u.length || /[^0-9]/.test(u) ||
     (u.length>1 && u[0]==="0") || u.length>nativeBaseMaximum.length ||
     (u.length===nativeBaseMaximum.length && u>nativeBaseMaximum))
    throw new Error("원시 단위가 지원되는 정수 범위를 벗어났습니다.");
  // Match Go PresentNativeAmount exactly, using strings (no float conversion).
  const padded=u.padStart(19,"0");
  const whole=padded.slice(0,-18), fraction=padded.slice(-18).replace(/0+$/,"");
  const expected=whole+(fraction?"."+fraction:"");
  if (r.display.amount!==expected)
    throw new Error("원시 단위와 표시 금액이 일치하지 않습니다.");
  return Object.freeze({baseUnits:u,amount:expected,baseDenom:"atest",symbol:"TEST",
    decimals:18,cosmosChainId:"lqc-devnet-test-1",evmChainId:917001});
}
export function nativeTestAmountState(raw) {
  if(typeof raw==="string" && raw.length<=4096 && !raw.trim())
    return Object.freeze({kind:"empty",data:null,message:"Core TEST 자산 표시 JSON을 불러오세요."});
  try {
    const v=parseNativeTestAmount(raw);
    return Object.freeze({kind:"ready",message:"TEST 단위와 소수 정밀도가 일치합니다. 잔액 조회나 자산 인증이 아닙니다.",
      data:Object.freeze({amount:v.amount+" TEST",baseUnits:v.baseUnits+" atest",
        decimals:String(v.decimals),network:v.cosmosChainId+" / "+v.evmChainId})});
  } catch {
    return Object.freeze({kind:"unavailable",data:null,message:"TEST 형식·단위·금액 또는 체인 식별자가 일치하지 않습니다."});
  }
}
export function bindNativeTestAmountForm(doc) {
  return bindLocalDataForm(doc,"native",nativeTestAmountState,{
    amount:"amount",baseUnits:"units",decimals:"decimals",network:"network"
  });
}
