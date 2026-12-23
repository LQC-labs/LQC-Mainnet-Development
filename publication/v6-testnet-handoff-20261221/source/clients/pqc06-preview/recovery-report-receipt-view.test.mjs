// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync,writeFileSync,mkdtempSync,rmSync} from "node:fs";
import {join} from "node:path";
import {tmpdir} from "node:os";
import {fileURLToPath} from "node:url";
import {webcrypto} from "node:crypto";
import {Script,createContext} from "node:vm";
import {checkRecoveryReportReceiptFiles,recoveryReportStatusLabel,recoveryReportComparisonLabel,recoveryReportReceiptErrorMessage} from "./recovery-report-receipt-view.mjs";
import {recoveryContinuityReport} from "./recovery-continuity-report.mjs";
import {runRecoveryReportBundleCLI} from "./recovery-report-bundle-cli.mjs";
const read=name=>JSON.parse(readFileSync(new URL(name,import.meta.url),"utf8"));
const go=read("./testdata/continuity-reports/sdk-generated-file-receipts.json");
const a=read("../../app/pqc05wallet/testdata/pqc06-client-comparison-bundles.json");
const b=read("./testdata/continuity-reports/sdk-generated-comparison-bundles.json");
const reports=new Map([...a.map(x=>["client/"+x.leftCase+"_"+x.rightCase,x.bundle]),...b.map(x=>["go/"+x.test.split("/").at(-1),x.bundle])]);
assert.equal(go.length,72);assert.equal(reports.size,72);
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
const file=raw=>new File([raw],"test.json",{type:"application/json"});
function view(crypto=webcrypto){
 const elements=Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(m=>{
  const events=new Map();
  return [m[1],{textContent:"",value:"",files:[],dataset:{},addEventListener(n,fn){events.set(n,fn);},dispatch(n){return events.get(n)({preventDefault(){}});}}];
 }));
 const doc={getElementById:id=>elements[id]};
 new Script(script).runInContext(createContext({document:doc,TextEncoder,TextDecoder,crypto}),{timeout:1000});
 const get=id=>elements["reportreceipt-"+id];
 function select(left,right){
  get("bundle-file").files=left?[left]:[];get("bundle-file").dispatch("change");
  get("reference-file").files=right?[right]:[];get("reference-file").dispatch("change");
 }
 return {get,select,submit:()=>get("form").dispatch("submit"),clear:()=>get("clear").dispatch("click")};
}
const fields=["sha","bytes","kind","left-status","right-status","authority","rollout"];
function empty(v,kind){
 assert.equal(v.get("status").dataset.state,kind);
 for(const id of fields)assert.equal(v.get(id).textContent,"—",id);
}
const actualCoreDir=process.env.LQC_PQC06_REPORT_EXPORT_DIR;
test("actual Core TEST DB to PQC SDK report to lqcd CLI to receipt viewer",{skip:!actualCoreDir},async()=>{
 const reportPath=join(actualCoreDir,"expired-cli.json"),raw=readFileSync(reportPath,"utf8");
 assert.equal(recoveryContinuityReport(raw).kind,"ready");
 const bundlePath=join(actualCoreDir,"client-recovery-bundle.json");
 const receiptRaw=await runRecoveryReportBundleCLI(["save",reportPath,reportPath,bundlePath]);
 const bundle=file(readFileSync(bundlePath)),receipt=file(receiptRaw);
 const checked=await checkRecoveryReportReceiptFiles(bundle,receipt,webcrypto.subtle);
 const screen=view();screen.select(bundle,receipt);await screen.submit();
 assert.equal(checked.comparison.kind,"matched");
 assert.equal(screen.get("status").dataset.state,"ready");
 assert.equal(screen.get("kind").textContent,"기록 일치");
 assert.equal(screen.get("left-status").textContent,"만료됨");
 assert.equal(screen.get("right-status").textContent,"만료됨");
 assert.equal(screen.get("authority").textContent,"권한 없음");
 assert.equal(screen.get("rollout").textContent,"MAINNET NO-GO");
});
test("Core-exported report to CLI receipt to generated viewer display",async()=>{
 const root=mkdtempSync(join(tmpdir(),"pqc06-report-view-e2e-"));
 try{
  const reportPath=name=>fileURLToPath(new URL(`./testdata/continuity-reports/${name}.json`,import.meta.url));
  const bundlePath=join(root,"bundle.json"),receiptPath=join(root,"receipt.json");
  const receiptRaw=await runRecoveryReportBundleCLI(["save",reportPath("closed"),reportPath("expired"),bundlePath]);
  writeFileSync(receiptPath,receiptRaw,{flag:"wx",mode:0o600});
  const bundle=file(readFileSync(bundlePath)),reference=file(readFileSync(receiptPath));
  const checked=await checkRecoveryReportReceiptFiles(bundle,reference,webcrypto.subtle);
  const screen=view();screen.select(bundle,reference);await screen.submit();
  assert.equal(screen.get("status").dataset.state,"ready");
  assert.equal(screen.get("sha").textContent,checked.sha256);
  assert.equal(screen.get("kind").textContent,"같은 저장 버전·다른 상태");
  assert.equal(screen.get("left-status").textContent,"조치 없이 종료");
  assert.equal(screen.get("right-status").textContent,"만료됨");
  assert.equal(screen.get("authority").textContent,"권한 없음");
  assert.equal(screen.get("rollout").textContent,"MAINNET NO-GO");
 }finally{rmSync(root,{recursive:true,force:true});}
});
for(const row of go)test("Web Crypto and actual generated HTML receipt: "+row.test.split("/").slice(1).join("/"),async()=>{
 const key=row.test.split("/").slice(1).join("/"),raw=reports.get(key);assert(raw);
 const r=JSON.stringify(row.receipt);
 const direct=await checkRecoveryReportReceiptFiles(file(raw),file(r),webcrypto.subtle);
 assert.deepEqual(direct,row.receipt);
 const v=view();v.select(file(raw),file(r));await v.submit();
 assert.equal(v.get("status").dataset.state,"ready");
 assert.equal(v.get("sha").textContent,row.receipt.sha256);
 assert.equal(v.get("bytes").textContent,String(row.receipt.bytes));
 assert.equal(v.get("kind").textContent,recoveryReportComparisonLabel(row.receipt.comparison.kind));
 assert.equal(v.get("left-status").textContent,recoveryReportStatusLabel(row.receipt.comparison.left.status));
 assert.equal(v.get("right-status").textContent,recoveryReportStatusLabel(row.receipt.comparison.right.status));
 assert.equal(v.get("authority").textContent,"권한 없음");
 assert.equal(v.get("rollout").textContent,"MAINNET NO-GO");
 v.clear();empty(v,"empty");
});
const r=go[0].receipt,raw=reports.get(go[0].test.split("/").slice(1).join("/")),canonical=JSON.stringify(r);
test("same semantic report with different bytes is refused and displayed data cleared",async()=>{
 const v=view();v.select(file(raw),file(canonical));await v.submit();assert.equal(v.get("status").dataset.state,"ready");
 v.select(file(raw+"\n"),file(canonical));empty(v,"empty");await v.submit();empty(v,"unavailable");
});
test("reference formatting and exact limit accepted; over limit rejected",async()=>{
 const text=JSON.stringify(Object.fromEntries(Object.entries(r).reverse()),null,2);
 const padded=text+" ".repeat(16384-Buffer.byteLength(text));
 assert.deepEqual(await checkRecoveryReportReceiptFiles(file(raw),file(padded),webcrypto.subtle),r);
 await assert.rejects(checkRecoveryReportReceiptFiles(file(raw),file(padded+" "),webcrypto.subtle));
});
test("invalid receipt fields, duplicate properties and malformed bytes are refused",async()=>{
 const bad=[JSON.stringify({...r,bytes:r.bytes+1}),JSON.stringify({...r,sha256:"0".repeat(64)}),
 JSON.stringify({...r,authority:"OTHER"}),JSON.stringify({...r,rolloutStatus:"OTHER"}),
 JSON.stringify({...r,comparison:{...r.comparison,kind:"OTHER"}}),
 canonical.replace('"schema":','"schema":"OTHER","schema":'),
 canonical.replace('"revision":0','"revision":0.0'),"{","\ufeff"+canonical,Uint8Array.of(0xff)];
 for(const badFile of bad)await assert.rejects(checkRecoveryReportReceiptFiles(file(raw),file(badFile),webcrypto.subtle));
});
test("receipt screen distinguishes browser, file-format and integrity failures",async()=>{
 const noCrypto=view({});noCrypto.select(file(raw),file(canonical));await noCrypto.submit();
 assert.equal(noCrypto.get("status").dataset.state,"unavailable");
 assert.match(noCrypto.get("status").textContent,/로컬 SHA-256/);
 const badReceipt=view();badReceipt.select(file(raw),file("{"));await badReceipt.submit();
 assert.equal(badReceipt.get("status").dataset.state,"unavailable");
 assert.match(badReceipt.get("status").textContent,/원본 receipt/);
 const alteredReport=view();alteredReport.select(file(raw+" "),file(canonical));await alteredReport.submit();
 assert.equal(alteredReport.get("status").dataset.state,"unavailable");
 assert.match(alteredReport.get("status").textContent,/일치하지 않습니다/);
 assert.equal(recoveryReportReceiptErrorMessage({code:"UNKNOWN"}),"보고서 검증을 완료하지 못했습니다. 입력 파일과 로컬 검증 환경을 확인해 주세요.");
});
test("unavailable SHA-256 and missing files show no results",async()=>{
 const v=view({});v.select(file(raw),file(canonical));await v.submit();empty(v,"unavailable");
 const second=view();second.select(file(raw),null);await second.submit();empty(second,"unavailable");
});
test("clearing while digest pending discards stale response",async()=>{
 let resolve;
 const v=view({subtle:{digest:()=>new Promise(r=>{resolve=r;})}});
 v.select(file(raw),file(canonical));const pending=v.submit();
 // The file decoder and comparison precede the digest.
 while(!resolve)await new Promise(r=>setImmediate(r));
 assert.equal(v.get("status").dataset.state,"loading");
 v.clear();resolve(Uint8Array.from(Buffer.from(r.sha256,"hex")).buffer);
 await pending;empty(v,"empty");
});
test("new file selection during old digest cannot display old result",async()=>{
 let resolve;
 const v=view({subtle:{digest:()=>new Promise(r=>{resolve=r;})}});
 v.select(file(raw),file(canonical));const pending=v.submit();
 while(!resolve)await new Promise(r=>setImmediate(r));
 v.select(file(raw+" "),file(canonical));resolve(Uint8Array.from(Buffer.from(r.sha256,"hex")).buffer);
 await pending;empty(v,"empty");
});
