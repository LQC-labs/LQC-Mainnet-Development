// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Local TEST report workflow. No network, database or wallet access.
// Source records are never rewritten. SAVE publishes only a distinct new file.
import {openSync, fstatSync, readSync, closeSync, constants, mkdtempSync, writeFileSync, fsyncSync, linkSync, unlinkSync, rmdirSync} from "node:fs";
import {dirname,join,resolve} from "node:path";
import {createHash} from "node:crypto";
import {isDeepStrictEqual} from "node:util";
import {fileURLToPath} from "node:url";
import {readRecoveryReportTextFile,recoveryReportSeparators,recoveryContinuityReport} from "./recovery-continuity-report.mjs";
import {exportRecoveryReportBundle, recoveryReportBundleState, exportRecoveryReportComparison} from "./recovery-report-comparison.mjs";

const REPORT_MAX=16384, BUNDLE_MAX=73728, RECEIPT_MAX=16384;
async function readLocal(filename, max){
  const fd=openSync(filename,constants.O_RDONLY|(constants.O_NONBLOCK??0)|(constants.O_NOFOLLOW??0));
  try{
    const before=fstatSync(fd);
    if(!before.isFile()||before.size<1||before.size>max)throw Error("Unsupported TEST input");
    const buf=Buffer.alloc(max+1);
    let size=0;
    while(size<buf.length){
      const n=readSync(fd,buf,size,buf.length-size,null);
      if(n===0)break;
      size+=n;
    }
    const after=fstatSync(fd);
    if(size!==before.size||size!==after.size||size>max||
      before.mtimeMs!==after.mtimeMs||before.ctimeMs!==after.ctimeMs)
      throw Error("TEST input changed while reading");
    const text=await readRecoveryReportTextFile({
      size,
      arrayBuffer:async()=>buf.buffer.slice(buf.byteOffset,buf.byteOffset+size),
    },max);
    return {text, bytes:buf.subarray(0,size)};
  }finally{closeSync(fd);}
}

const usage="Usage: export LEFT.json RIGHT.json | verify BUNDLE.json | save LEFT.json RIGHT.json NEW.json | inspect BUNDLE.json | check-receipt BUNDLE.json RECEIPT.json | check-batch BUNDLE.json RECEIPT.json [BUNDLE.json RECEIPT.json ...] | save-batch NEW.json BUNDLE.json RECEIPT.json [...] | check-batch-record RECORD.json BUNDLE.json RECEIPT.json [...] | save-restore-set NEW.json BATCH-REFERENCE.json REPORT1.json ... REPORT6.json | check-restore-set SET.json BATCH-REFERENCE.json | check-restore-set-summary SET.json BATCH-REFERENCE.json SUMMARY.json";
async function build(leftPath,rightPath){
  const left=await readLocal(leftPath,REPORT_MAX),right=await readLocal(rightPath,REPORT_MAX);
  const output=exportRecoveryReportBundle(left.text,right.text);
  if(output===null)throw Error("Invalid TEST source reports");
  return output;
}
function compare(raw){
  if(recoveryReportBundleState(raw).kind!=="ready")throw Error("Inconsistent TEST bundle");
  const b=JSON.parse(raw);
  const record=exportRecoveryReportComparison(b.leftReportJSON,b.rightReportJSON);
  if(record===null)throw Error("Invalid TEST source reports");
  return record;
}
function receipt(text,bytes){
  return JSON.stringify({
    schema:"PQC06-TEST-BUNDLE-FILE-RECEIPT-V1",
    scope:"PQC06-LOCAL-TEST-FILE-RECHECK-NOT-A-CHAIN",
    sha256:createHash("sha256").update(bytes).digest("hex"),
    bytes:bytes.length,
    comparison:JSON.parse(compare(text)),
    authority:"NO_AUTHORIZATION",
    rolloutStatus:"MAINNET_NO_GO",
  });
}
// Stage a complete file in a private directory on the output filesystem.
// A hard link publishes it only if the destination does not yet exist.
// No overwrite fallback is allowed on filesystems without hard-link support.
function saveNew(output,bytes){
  const destination=resolve(output);
  const tmp=mkdtempSync(join(dirname(destination),".pqc06-report-"));
  const stage=join(tmp,"bundle.json");
  let created=false;
  try{
    const fd=openSync(stage,"wx",0o600);
    created=true;
    try{writeFileSync(fd,bytes);fsyncSync(fd);}finally{closeSync(fd);}
    linkSync(stage,destination);
  }finally{
    // These paths belong only to this invocation, never to the user input.
    if(created)unlinkSync(stage);
    rmdirSync(tmp);
  }
}

async function checkReceipt(bundlePath,receiptPath){
  const {text,bytes}=await readLocal(bundlePath,BUNDLE_MAX);
  const supplied=(await readLocal(receiptPath,RECEIPT_MAX)).text;
  const calculated=receipt(text,bytes);
  // 7 receipt members, 10 comparison members, 6 members on each side.
  if(recoveryReportSeparators(supplied)!==29||
     !isDeepStrictEqual(JSON.parse(supplied),JSON.parse(calculated)))
    throw Error("TEST receipt does not correspond to supplied file");
  return calculated;
}

const BATCH_MAX_PAIRS=64;
// Space for at most 64 validated receipts plus row and summary metadata.
const BATCH_RECORD_MAX=BATCH_MAX_PAIRS*RECEIPT_MAX+4096;
async function checkBatch(paths){
  if(paths.length<2||paths.length%2!==0||paths.length>BATCH_MAX_PAIRS*2)
    throw Error("Provide 1 to 64 explicit TEST file pairs");
  let totalBytes=0;
  const counts={matched:0,"same-version-different":0,"different-version":0};
  const rows=[];
  // Sequential bounded reads. No directory enumeration or file writes.
  // The caller receives a complete summary only after every pair matches.
  for(let i=0;i<paths.length;i+=2){
    const r=JSON.parse(await checkReceipt(paths[i],paths[i+1]));
    totalBytes+=r.bytes;
    counts[r.comparison.kind]++;
    rows.push({index:i/2+1,receipt:r});
  }
  return JSON.stringify({schema:"PQC06-TEST-BUNDLE-BATCH-V1",
    scope:"PQC06-SUPPLIED-LOCAL-TEST-FILE-PAIRS-NOT-A-CHAIN",
    pairs:rows.length,totalBytes,counts,rows,authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"});
}

// Compact, deterministic TEST handoff: each source appears once, not in 36 bundles.
// A separately provided canonical batch is mandatory on both save and recheck.
const RESTORE_STATES=Object.freeze(["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"]);
const RESTORE_SET_MAX=2*1024*1024;
function assembleRestoreSet(rawReports,reference){
  if(!Array.isArray(rawReports)||rawReports.length!==RESTORE_STATES.length)throw Error("Six TEST reports required");
  const byState=new Map();
  for(const raw of rawReports){
    if(recoveryContinuityReport(raw).kind!=="ready")throw Error("Invalid TEST restore report");
    const status=JSON.parse(raw).restored.core.request.status;
    if(!RESTORE_STATES.includes(status)||byState.has(status))throw Error("Incomplete or duplicate TEST states");
    byState.set(status,raw);
  }
  const ordered=RESTORE_STATES.map(state=>byState.get(state));
  const counts={matched:0,"same-version-different":0,"different-version":0},rows=[];
  let totalBytes=0;
  for(const left of ordered)for(const right of ordered){
    const bundle=exportRecoveryReportBundle(left,right);
    if(bundle===null)throw Error("Invalid TEST restore comparison");
    const r=JSON.parse(receipt(bundle,Buffer.from(bundle,"utf8")));
    counts[r.comparison.kind]++;totalBytes+=r.bytes;
    rows.push({index:rows.length+1,receipt:r});
  }
  const canonical=JSON.stringify({schema:"PQC06-TEST-BUNDLE-BATCH-V1",
    scope:"PQC06-SUPPLIED-LOCAL-TEST-FILE-PAIRS-NOT-A-CHAIN",
    pairs:rows.length,totalBytes,counts,rows,authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"});
  if(reference!==canonical&&reference!==canonical+"\n")throw Error("Independent TEST batch reference mismatch");
  const text=JSON.stringify({schema:"PQC06-TEST-RESTORE-SET-V1",scope:"PQC06-SUPPLIED-LOCAL-TEST-RESTORE-SET-NOT-A-CHAIN",
    reports:ordered.map((raw,index)=>({status:RESTORE_STATES[index],reportJSON:raw})),
    batchRecordJSON:canonical,authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"});
  const bytes=Buffer.from(text,"utf8");
  if(bytes.length>RESTORE_SET_MAX)throw Error("TEST restore set too large");
  const digest=raw=>createHash("sha256").update(raw).digest("hex");
  return {text,bytes,summary:JSON.stringify({schema:"PQC06-TEST-RESTORE-SET-CHECK-V1",
    scope:"PQC06-SUPPLIED-LOCAL-TEST-RESTORE-SET-NOT-A-CHAIN",reports:ordered.length,pairs:rows.length,
    counts,bytes:bytes.length,sha256:digest(bytes),batchSHA256:digest(canonical),
    authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"})};
}
async function saveRestoreSet(output,referencePath,reportPaths){
  if(reportPaths.length!==RESTORE_STATES.length)throw Error("Six TEST report paths required");
  const reference=(await readLocal(referencePath,BATCH_RECORD_MAX)).text,raws=[];
  for(const path of reportPaths)raws.push((await readLocal(path,REPORT_MAX)).text);
  const assembled=assembleRestoreSet(raws,reference);
  saveNew(output,assembled.bytes);
  return assembled.summary;
}
async function checkRestoreSet(path,referencePath){
  const supplied=(await readLocal(path,RESTORE_SET_MAX)).text;
  const reference=(await readLocal(referencePath,BATCH_RECORD_MAX)).text;
  const parsed=JSON.parse(supplied);
  if(!parsed||!Array.isArray(parsed.reports)||parsed.reports.length!==RESTORE_STATES.length)throw Error("Invalid TEST restore set");
  const assembled=assembleRestoreSet(parsed.reports.map(r=>r?.reportJSON),reference);
  // Exact canonical bytes exclude duplicate members, extra fields, and altered
  // status labels or embedded batch records. The file publisher writes no LF.
  if(supplied!==assembled.text)throw Error("Noncanonical TEST restore set");
  return assembled.summary;
}

export async function runRecoveryReportBundleCLI(args){
  if(args.length===9&&args[0]==="save-restore-set")return saveRestoreSet(args[1],args[2],args.slice(3));
  if(args.length===3&&args[0]==="check-restore-set")return checkRestoreSet(args[1],args[2]);
  if(args.length===4&&args[0]==="check-restore-set-summary"){
    const result=await checkRestoreSet(args[1],args[2]);
    const stored=(await readLocal(args[3],4096)).text;
    if(stored!==result&&stored!==result+"\n")throw Error("Stored TEST verification summary mismatch");
    return result;
  }
  if(args.length===3&&args[0]==="export")return build(args[1],args[2]);
  if(args.length===2&&args[0]==="verify")return compare((await readLocal(args[1],BUNDLE_MAX)).text);
  if(args.length===4&&args[0]==="save"){
    const text=await build(args[1],args[2]);
    const bytes=Buffer.from(text,"utf8");
    const result=receipt(text,bytes);
    saveNew(args[3],bytes);
    return result;
  }
  if(args.length===2&&args[0]==="inspect"){
    const {text,bytes}=await readLocal(args[1],BUNDLE_MAX);
    return receipt(text,bytes);
  }
  if(args.length===3&&args[0]==="check-receipt")return checkReceipt(args[1],args[2]);
  if(args[0]==="check-batch")return checkBatch(args.slice(1));
  if(args[0]==="save-batch"&&args.length>=4){
    const result=await checkBatch(args.slice(2));
    const bytes=Buffer.from(result,"utf8");
    if(bytes.length>BATCH_RECORD_MAX)throw Error("TEST batch record too large");
    saveNew(args[1],bytes);
    return result;
  }
  if(args[0]==="check-batch-record"&&args.length>=4){
    const result=await checkBatch(args.slice(2));
    const supplied=(await readLocal(args[1],BATCH_RECORD_MAX)).text;
    // Exact canonical summary, or the same summary with the CLI stdout LF.
    // A supplied summary never substitutes for fresh verification of all pairs.
    if(supplied!==result&&supplied!==result+"\n")throw Error("TEST batch record does not correspond to supplied file pairs");
    return result;
  }
  throw Error(usage);
}

if(process.argv[1]===fileURLToPath(import.meta.url)){
  try{
    const result=await runRecoveryReportBundleCLI(process.argv.slice(2));
    process.stdout.write(result+"\n");
  }catch{
    // No source paths, raw data or partial JSON on error.
    process.stderr.write("TEST report operation failed. "+usage+"\n");
    process.exitCode=1;
  }
}
