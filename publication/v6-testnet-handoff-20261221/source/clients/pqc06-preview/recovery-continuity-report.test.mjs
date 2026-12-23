// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {recoveryContinuityReport} from "./recovery-continuity-report.mjs";
const historical=JSON.parse(readFileSync(new URL("./testdata/source-continuity/fresh-observations.json",import.meta.url),"utf8"));
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
const fields=["source-check","status-value","revision","version","hash","authority","rollout"],statuses=["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"];
function reportDoc(){
 const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(ids.length,new Set(ids).size);
 const elements=Object.fromEntries(ids.map(id=>{const handlers=new Map();return [id,{textContent:"",value:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({TextDecoder,document:{getElementById:id=>elements[id]}}),{timeout:1000});return {get:id=>elements["recoveryreport-"+id],elements};
}
function reportFixture(i=0){const {case:_,...r}=structuredClone(historical[i]);return {schema:"PQC06-TEST-SOURCE-CONTINUITY-REPORT-V1",scope:"PQC06-SUPPLIED-LOCAL-TEST-OBSERVATIONS-NOT-A-CHAIN",...r,consistency:"MATCHING_SUPPLIED_TEST_RECORDS",authority:"NO_AUTHORIZATION",rolloutStatus:"MAINNET_NO_GO"};}
function submit(doc,raw){doc.get("json").value=raw;return doc.get("form").dispatch("submit");}
function blank(doc){for(const id of fields)assert.equal(doc.get(id).textContent,"—",id);}
function shown(doc,kind){assert.equal(doc.get("status").dataset.state,kind);}
function valid(doc,raw,r){submit(doc,raw);shown(doc,"ready");assert.equal(doc.get("source-check").textContent,"일치");assert.equal(doc.get("hash").textContent,r.restored.core.commitHash);assert.equal(doc.get("version").textContent,String(r.restored.core.storageVersion));assert.equal(doc.get("authority").textContent,"권한 없음");assert.equal(doc.get("rollout").textContent,"MAINNET NO-GO");assert.match(doc.get("status").textContent,/증거가 아닙니다/);}
// Synthetic envelopes built from previous actual records verify the parser contract.
// Actual new Go-generated reports are exercised in a separate test file.
for(const [i,name] of statuses.entries())test(`report parser contract for ${name}`,()=>{const r=reportFixture(i),doc=reportDoc();valid(doc,JSON.stringify(r),r);valid(doc,JSON.stringify(r,null,2),r);});
const invalid=[
 ["malformed",()=>"{"],["array",r=>JSON.stringify([r])],["empty object",()=>"{}"],
 ["unknown schema",r=>{r.schema="OTHER";}],["unknown scope",r=>{r.scope="OTHER";}],["false consistency claim",r=>{r.consistency="OTHER";}],
 ["incorrect authority",r=>{r.authority="OTHER";}],["incorrect rollout",r=>{r.rolloutStatus="OTHER";}],["missing view",r=>{delete r.sourceBefore;}],
 ["extra top-level field",r=>{r.extra="OTHER";}],["nested view field",r=>{r.sourceBefore.extra="OTHER";}],["nested diagnostic field",r=>{r.restoreDiagnostic.extra="OTHER";}],
 ["duplicate outer property",r=>JSON.stringify(r).replace('{','{"schema":"PQC06-TEST-SOURCE-CONTINUITY-REPORT-V1",')],
 ["escaped duplicate outer property",r=>JSON.stringify(r).replace('{','{"\\u0073chema":"PQC06-TEST-SOURCE-CONTINUITY-REPORT-V1",')],
 ["duplicate nested request revision",r=>JSON.stringify(r).replace('"revision":0','"revision":0,"revision":0')],
 ["duplicate nested diagnostic",r=>JSON.stringify(r).replace('"operation":"RESTORE"','"operation":"RESTORE","operation":"RESTORE"')],
 ["invalid nested status",r=>{r.sourceBefore.core.request.status="IN_REVIEW";}],["equal checkpoint but different expiry",r=>{r.sourceAfter.core.request.expiryTick=6;}],
 ["different original hash",r=>{r.sourceBefore.core.commitHash="b".repeat(64);}], ["different reopened version",r=>{r.reopened=historical[1].reopened;}],
 ["failed diagnostic",r=>{r.restoreDiagnostic.result="FAILED";r.restoreDiagnostic.stage="INTEGRITY";r.restoreDiagnostic.storageVersion=0;r.restoreDiagnostic.commitHash="";}],
 ["swapped operation roles",r=>{[r.restoreDiagnostic,r.reopenDiagnostic]=[r.reopenDiagnostic,r.restoreDiagnostic];}],
 ["wrong nested wallet version",r=>{r.restored.walletStorageVersion=2;}], ["non-object nested record",r=>{r.sourceBefore="invalid";}],
 ["overlong input",r=>JSON.stringify(r)+" ".repeat(16384)]
];
for(const [name,mutate] of invalid)test(`report ${name} rejects and clears previous display`,()=>{const doc=reportDoc();const r=reportFixture();valid(doc,JSON.stringify(r),r);const result=mutate(r),raw=typeof result==="string"?result:JSON.stringify(r);assert.equal(recoveryContinuityReport(raw).kind,"unavailable");submit(doc,raw);shown(doc,"unavailable");blank(doc);});
function file(raw){return {size:Buffer.byteLength(raw),text:async()=>raw,arrayBuffer:async()=>new Blob([raw]).arrayBuffer()};}
function select(doc,f){doc.get("file").files=[f];return doc.get("file").dispatch("change");}
test("report accepts local JSON larger than old 4096-byte limit but existing form limit stays 4096",async()=>{const doc=reportDoc(),r=reportFixture(2);let raw=JSON.stringify(r);raw+=" ".repeat(Math.max(0,4500-Buffer.byteLength(raw)));assert(Buffer.byteLength(raw)>4096&&Buffer.byteLength(raw)<=16384);await select(doc,file(raw));shown(doc,"ready");assert.equal(doc.get("hash").textContent,r.restored.core.commitHash);const other=doc.elements["requeststate-file"];other.files=[file(raw)];await other.dispatch("change");assert.match(doc.elements["requeststate-status"].textContent,/4096/);assert.equal(doc.elements["requeststate-status"].dataset.state,"unavailable");});
test("report file over 16 KiB rejected with no stale fields",async()=>{const doc=reportDoc(),r=reportFixture();valid(doc,JSON.stringify(r),r);await select(doc,{size:16385,arrayBuffer:async()=>new Blob([JSON.stringify(r)]).arrayBuffer()});shown(doc,"unavailable");blank(doc);assert.match(doc.get("status").textContent,/16384/);});
test("report file error and delayed read clear previous values",async()=>{const doc=reportDoc(),r=reportFixture(),raw=JSON.stringify(r);valid(doc,raw,r);await select(doc,{size:raw.length,arrayBuffer:async()=>{throw Error("unavailable");}});shown(doc,"unavailable");blank(doc);let resolve;const p=select(doc,{size:raw.length,arrayBuffer:()=>new Promise(r=>resolve=r)});shown(doc,"loading");blank(doc);doc.get("clear").dispatch("click");resolve(await new Blob([raw]).arrayBuffer());await p;shown(doc,"empty");blank(doc);assert.equal(doc.get("json").value,"");});
test("edited report invalidates displayed checkpoint",()=>{const doc=reportDoc(),r=reportFixture();valid(doc,JSON.stringify(r),r);doc.get("json").value="{";doc.get("json").dispatch("input");shown(doc,"empty");blank(doc);});
