// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// New actual Go SDK report bytes, extracted only from passing isolated tests.
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {recoveryContinuityReport} from "./recovery-continuity-report.mjs";
const cases=["draft","submitted","review","closed","cancelled","expired"],statuses=["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"];
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8"),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
const reports=cases.map(c=>readFileSync(new URL(`./testdata/continuity-reports/${c}.json`,import.meta.url),"utf8"));
function actualReportDoc(){
 const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(ids.length,new Set(ids).size);
 const els=Object.fromEntries(ids.map(id=>{const handlers=new Map();return [id,{textContent:"",value:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({TextDecoder,document:{getElementById:id=>els[id]}}),{timeout:1000});return {get:id=>els["recoveryreport-"+id]};
}
for(const [i,raw] of reports.entries())test(`actual newly generated Go continuity report ${statuses[i]}`,async()=>{
 const r=JSON.parse(raw);assert.equal(r.restored.core.request.status,statuses[i]);assert.deepEqual(r.sourceBefore,r.restored);assert.deepEqual(r.reopened,r.restored);assert.deepEqual(r.sourceAfter,r.restored);
 const projected=recoveryContinuityReport(raw);assert.equal(projected.kind,"ready");assert.equal(projected.data.hash,r.restored.core.commitHash);
 const doc=actualReportDoc();doc.get("file").files=[new File([raw],"test-report.json")];await doc.get("file").dispatch("change");assert.equal(doc.get("status").dataset.state,"ready");assert.equal(doc.get("hash").textContent,r.restored.core.commitHash);assert.equal(doc.get("source-check").textContent,"일치");
});
for(let i=0;i<reports.length;i++)for(let j=i+1;j<reports.length;j++){
 const x=JSON.parse(reports[i]),y=JSON.parse(reports[j]);if(x.restored.core.storageVersion!==y.restored.core.storageVersion||x.restored.core.commitHash===y.restored.core.commitHash)continue;
 test(`actual distinct terminal reports ${statuses[i]} / ${statuses[j]} cannot be mixed`,()=>{const r=JSON.parse(reports[i]);r.sourceAfter=y.sourceAfter;const projected=recoveryContinuityReport(JSON.stringify(r));assert.equal(projected.kind,"unavailable");assert.equal(projected.data,null);});
}
