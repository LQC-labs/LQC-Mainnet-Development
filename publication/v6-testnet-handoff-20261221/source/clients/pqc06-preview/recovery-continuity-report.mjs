// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Read-only single-file report. Never authenticates supplied records or accesses a DB.
import {bindLocalDataForm} from "./client.mjs";
import {compareRecoverySourceContinuity} from "./recovery-consistency.mjs";
const recoveryReportMax=16384;
const recoveryReportFields=Object.freeze(["schema","scope","sourceBefore","restored","reopened","sourceAfter","restoreDiagnostic","reopenDiagnostic","consistency","authority","rolloutStatus"]);
// Both the single and pair readers apply the same UTF-8 byte boundary to
// supplied text. Reject unpaired UTF-16 surrogates before interpreting JSON.
export function recoveryReportTextInRange(raw,max){
 if(!Number.isSafeInteger(max)||max<1||typeof raw!=="string"||raw.length>max)return false;
 let bytes=0;
 for(const ch of raw){
  const code=ch.codePointAt(0);
  if(code>=0xd800&&code<=0xdfff)return false;
  bytes+=code<=0x7f?1:code<=0x7ff?2:code<=0xffff?3:4;
  if(bytes>max)return false;
 }
 return true;
}
export function recoveryReportInRange(raw){return recoveryReportTextInRange(raw,recoveryReportMax);}
// Read the supplied File bytes directly; text() can silently normalize invalid
// UTF-8 or remove a BOM. Share this decoder between single and pair views.
export async function readRecoveryReportTextFile(file,max){
 if(!Number.isSafeInteger(max)||max<1||!file||!Number.isInteger(file.size)||file.size<1||file.size>max||typeof file.arrayBuffer!=="function")
  throw new Error("Invalid TEST report file size or reader");
 const raw=await file.arrayBuffer();
 if(Object.prototype.toString.call(raw)!=="[object ArrayBuffer]"||raw.byteLength!==file.size||raw.byteLength>max)
  throw new Error("Invalid TEST report byte length");
 const bytes=new Uint8Array(raw);
 if(bytes[0]===0xef&&bytes[1]===0xbb&&bytes[2]===0xbf)
  throw new Error("Unexpected UTF-8 BOM");
 const decoded=new TextDecoder("utf-8",{fatal:true,ignoreBOM:true}).decode(bytes);
 if(!recoveryReportTextInRange(decoded,max))throw new Error("Invalid TEST report text");
 return decoded;
}
export async function readRecoveryReportFile(file){return readRecoveryReportTextFile(file,recoveryReportMax);}
// Called only after JSON.parse establishes JSON grammar. All numeric fields
// in the TEST report are bounded non-negative integers. Check their original
// tokens before reserializing nested observations, to preserve SDK semantics.
export function recoveryReportSeparators(raw){
 let separators=0;
 for(const match of raw.matchAll(/"(?:[^"\\]|\\.)*"|:|-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?/g)){
  const token=match[0];
  if(token[0]==='"')continue;
  if(token===":"){separators++;continue;}
  if(!/^(?:0|[1-9][0-9]*)$/.test(token))return -1;
 }
 return separators;
}
export function recoveryContinuityReport(raw){
 const unavailable=()=>Object.freeze({kind:"unavailable",message:"지원하지 않거나 일치하지 않는 TEST 연속성 보고서입니다.",data:null});
 if(!recoveryReportInRange(raw))return unavailable();
 if(raw.trim()==="")return Object.freeze({kind:"empty",message:"격리 TEST 연속성 보고서를 불러오세요.",data:null});
 let r;try{r=JSON.parse(raw);}catch{return unavailable();}
 // 11 report fields + 4 exact SDK envelopes (19 separators each) + 2 diagnostics (9 each).
 // Count separators outside string literals before reserializing child records, so duplicate
 // keys at any depth cannot silently disappear during JSON.parse.
 const separators=recoveryReportSeparators(raw);
 if(r===null||typeof r!=="object"||Array.isArray(r)||Object.keys(r).length!==recoveryReportFields.length||!recoveryReportFields.every(k=>Object.hasOwn(r,k))||separators!==105||
 r.schema!=="PQC06-TEST-SOURCE-CONTINUITY-REPORT-V1"||r.scope!=="PQC06-SUPPLIED-LOCAL-TEST-OBSERVATIONS-NOT-A-CHAIN"||r.consistency!=="MATCHING_SUPPLIED_TEST_RECORDS"||r.authority!=="NO_AUTHORIZATION"||r.rolloutStatus!=="MAINNET_NO_GO")return unavailable();
 const values=[r.restoreDiagnostic,r.reopenDiagnostic,r.restored,r.sourceBefore,r.reopened,r.sourceAfter];
 if(values.some(v=>v===null||typeof v!=="object"||Array.isArray(v)))return unavailable();
 const match=compareRecoverySourceContinuity(...values.map(v=>JSON.stringify(v)));
 if(match.kind!=="matched"||match.data.sourceCheck!=="일치")return unavailable();
 return Object.freeze({kind:"ready",message:"제공된 4개 SDK 관찰 및 2개 진단 기록의 일치만 표시합니다. 기록의 진위·실제 DB 상태·복구 승인 또는 권한의 증거가 아닙니다.",data:Object.freeze({status:match.data.status,revision:match.data.revision,version:match.data.version,hash:match.data.hash,sourceCheck:"일치",authority:"권한 없음",rollout:"MAINNET NO-GO"})});
}
export function bindRecoveryContinuityReport(doc){
 return bindLocalDataForm(doc,"recoveryreport",recoveryContinuityReport,{status:"status-value",revision:"revision",version:"version",hash:"hash",sourceCheck:"source-check",authority:"authority",rollout:"rollout"},recoveryReportMax,readRecoveryReportFile);
}
