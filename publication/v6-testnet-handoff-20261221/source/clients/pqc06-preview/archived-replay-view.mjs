// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Compare recorded values from the existing independent local TEST DB
// reopen and continuity experiments. This is not a recovery action,
// authentication, wallet ownership or a state proof.
import {validateLocalContinuityRecords} from "./continuity.mjs";

const replayLimit=12000;
const replayScope="PQC06-INERT-PERSISTENT-CONTINUITY-TEST-NOT-A-CHAIN";
const replayKeys=Object.freeze(["scope","rolloutStatus","storageVersion","commitHash","marker","registered","version","registrationSequence"]);
const replaySteps=Object.freeze([
 Object.freeze({name:"create",index:0,version:1,label:"저장 버전 1"}),
 Object.freeze({name:"advance-two",index:2,version:2,label:"저장 버전 2"}),
 Object.freeze({name:"advance-three",index:4,version:3,label:"저장 버전 3"}),
 Object.freeze({name:"reopen-final",index:5,version:3,label:"최종 재개방"})
]);
const replayHash=/^[0-9a-f]{64}$/;
const replayZero="0".repeat(64);
function replayRecordShape(value,keys){
 return value!==null&&typeof value==="object"&&!Array.isArray(value)&&
   Object.keys(value).length===keys.length&&keys.every(k=>Object.hasOwn(value,k));
}
function replayInput(raw){
 return typeof raw==="string"&&raw.length<=replayLimit&&raw.trim()!=="";
}
// JSON.parse has already provided syntax validation. Counting key
// separators outside quoted strings excludes duplicate/ambiguous fields
// from this new record-comparison interface.
function replayKeyCount(raw){
 return (raw.match(/"(?:[^"\\]|\\.)*"|:/g)??[]).filter(t=>t===":").length;
}
function replayHashValid(value){
 return typeof value==="string"&&value.length===64&&value!==replayZero&&replayHash.test(value);
}
function replayContinuity(raw){
 if(!replayInput(raw))return null;
 const records=validateLocalContinuityRecords(raw);
 if(!records||replayKeyCount(raw)!==6*replayKeys.length||records.some(r=>!replayHashValid(r.commitHash)))return null;
 return records;
}
function replayArchive(raw){
 if(!replayInput(raw))return null;
 try{
  const r=JSON.parse(raw);
  if(!replayRecordShape(r,replaySteps.map(s=>s.name))||
     replayKeyCount(raw)!==replaySteps.length*(1+replayKeys.length))return null;
  for(const s of replaySteps){
   const v=r[s.name];
   if(!replayRecordShape(v,replayKeys)||v.scope!==replayScope||
    v.rolloutStatus!=="MAINNET_NO_GO"||v.storageVersion!==s.version||
    v.marker!=="checkpoint-"+s.version||v.registered!==false||
    v.version!==0||v.registrationSequence!==0||!replayHashValid(v.commitHash))return null;
  }
  return r;
 }catch{return null;}
}
function replayBlank(kind,message){return Object.freeze({kind,message,data:null});}
export function archivedReplayState(referenceRaw,archiveRaw){
 const reference=replayContinuity(referenceRaw),archive=replayArchive(archiveRaw);
 if(!reference||!archive)return replayBlank("unavailable","지원하는 연속성 6개 기록과 재개방 4개 기록을 확인하세요.");
 const rows=Object.freeze(replaySteps.map(s=>{
   const before=reference[s.index],after=archive[s.name];
   const equal=replayKeys.every(k=>before[k]===after[k]);
   return Object.freeze({label:s.label,storageVersion:String(s.version),referenceHash:before.commitHash,
    archiveHash:after.commitHash,comparison:equal?"기록 일치":"기록 불일치",matched:equal});
 }));
 const matched=rows.filter(r=>r.matched).length;
 return Object.freeze({kind:matched===4?"matched":"different",
  message:matched===4?"네 재개방 기록이 연속성 기록과 일치합니다. 파일 진위나 실제 DB 상태 또는 복구 권한을 인증하지 않습니다.":
   "기록값이 다른 항목이 있습니다. 복구 완료로 판단하지 마세요.",
  data:Object.freeze({matchedCount:String(matched)+" / 4",observationState:"미등록 (빈 TEST 기록)",
   rolloutStatus:"MAINNET NO-GO",rows})});
}

export function bindArchivedReplayForm(doc){
 const get=id=>{const e=doc.getElementById(id);if(!e)throw Error("Missing replay element: "+id);return e;};
 const sides=["reference","archive"];
 const files={reference:get("replay-reference-file"),archive:get("replay-archive-file")};
 const status=get("replay-status"),metrics={
  matchedCount:get("replay-count"),observationState:get("replay-observation"),rolloutStatus:get("replay-rollout")
 };
 const rows=replaySteps.map((_,i)=>({referenceHash:get("replay-reference-"+i),archiveHash:get("replay-archive-"+i),comparison:get("replay-match-"+i)}));
 const revisions={reference:0,archive:0},slots={reference:{kind:"empty"},archive:{kind:"empty"}};
 function paint(state){
  status.textContent=state.message;status.dataset.state=state.kind;
  for(const [k,e] of Object.entries(metrics))e.textContent=state.data?.[k]??"—";
  rows.forEach((row,i)=>{for(const [k,e] of Object.entries(row))e.textContent=state.data?.rows[i]?.[k]??"—";});
  return state;
 }
 function render(){
  if(sides.some(s=>slots[s].kind==="loading"))return paint(replayBlank("loading","TEST 기록 파일을 읽는 중입니다."));
  if(sides.some(s=>slots[s].kind==="unavailable"))return paint(replayBlank("unavailable","지원하는 TEST 기록 파일을 확인하세요."));
  if(sides.every(s=>slots[s].kind==="ready"))return paint(archivedReplayState(slots.reference.raw,slots.archive.raw));
  if(sides.some(s=>slots[s].kind==="ready"))return paint(replayBlank("incomplete","나머지 TEST 기록을 선택하세요."));
  return paint(replayBlank("empty","연속성 기록과 실제 재개방 관측 기록을 각각 선택하세요."));
 }
 function encode(side,raw){
  const valid=side==="reference"?replayContinuity(raw):replayArchive(raw);
  return valid?{kind:"ready",raw}:{kind:"unavailable"};
 }
 function clear(){
  for(const side of sides){revisions[side]++;files[side].value="";slots[side]={kind:"empty"};}
  return render();
 }
 function loadPair(referenceRaw,archiveRaw){
  for(const side of sides){revisions[side]++;files[side].value="";}
  slots.reference=encode("reference",referenceRaw);slots.archive=encode("archive",archiveRaw);
  return render();
 }
 async function loadFile(side,file){
  if(!sides.includes(side))throw Error("Unknown replay input");
  const ticket=++revisions[side];
  if(!file){slots[side]={kind:"empty"};return render();}
  if(!Number.isInteger(file.size)||file.size<1||file.size>replayLimit||typeof file.text!=="function"){
   slots[side]={kind:"unavailable"};return render();
  }
  slots[side]={kind:"loading"};render();
  let raw;
  try{raw=await file.text();}
  catch{
   if(ticket!==revisions[side])return replayBlank("superseded","");
   slots[side]={kind:"unavailable"};return render();
  }
  if(ticket!==revisions[side])return replayBlank("superseded","");
  slots[side]=encode(side,raw);return render();
 }
 for(const side of sides)files[side].addEventListener("change",()=>loadFile(side,files[side].files?.length===1?files[side].files[0]:null));
 get("replay-clear").addEventListener("click",clear);
 clear();return Object.freeze({loadPair,loadFile,clear});
}
