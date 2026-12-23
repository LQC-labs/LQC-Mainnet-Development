// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// This fixture is extracted from the new isolated Go test's actual pass records.
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {compareRecoverySourceContinuity} from "./recovery-consistency.mjs";
const observations=JSON.parse(readFileSync(new URL("./testdata/source-continuity/fresh-observations.json",import.meta.url),"utf8"));
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
const slots=["restore","reopen","sdk","sourceBefore","reopenedSDK","sourceAfter"];
const statuses=["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"];
assert.equal(observations.length,statuses.length);
function documentForActual(){
 const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(ids.length,new Set(ids).size);
 const els=Object.fromEntries(ids.map(id=>{const handlers=new Map();return [id,{textContent:"",value:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];}));
 new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({document:{getElementById:id=>els[id]}}),{timeout:1000});return {get:id=>els["recoverycompare-"+id]};
}
function actualInputs(x){return [x.restoreDiagnostic,x.reopenDiagnostic,x.restored,x.sourceBefore,x.reopened,x.sourceAfter].map(v=>JSON.stringify(v));}
for(const [i,x] of observations.entries())test(`fresh isolated Go source-before/restored/reopened/source-after ${statuses[i]}`,()=>{
 assert.equal(x.restored.core.request.status,statuses[i]);assert.deepEqual(x.sourceBefore,x.sourceAfter);assert.deepEqual(x.sourceBefore,x.restored);assert.deepEqual(x.sourceBefore,x.reopened);
 const raw=actualInputs(x),result=compareRecoverySourceContinuity(...raw);assert.equal(result.kind,"matched");assert.equal(result.data.sourceCheck,"일치");
 const doc=documentForActual();slots.forEach((k,j)=>{doc.get(k+"-json").value=raw[j];});doc.get("form").dispatch("submit");
 assert.equal(doc.get("status").dataset.state,"matched");assert.equal(doc.get("sourceCheck").textContent,"일치");assert.equal(doc.get("version").textContent,String(x.restored.core.storageVersion));assert.equal(doc.get("hash").textContent,x.restored.core.commitHash);
});
for(let i=0;i<observations.length;i++)for(let j=i+1;j<observations.length;j++){
 const x=observations[i],y=observations[j];if(x.restored.core.storageVersion!==y.restored.core.storageVersion||x.restored.core.commitHash===y.restored.core.commitHash)continue;
 test(`fresh equal-version distinct states ${statuses[i]} / ${statuses[j]} reject mixed source`,()=>{
  const raw=actualInputs(x);raw[5]=JSON.stringify(y.sourceAfter);const state=compareRecoverySourceContinuity(...raw);assert.equal(state.kind,"different");assert.equal(state.data.sourceCheck,"불일치");assert.equal(state.data.versionCheck,"일치");assert.equal(state.data.hashCheck,"불일치");assert.equal(state.data.hash,"—");
 });
}
