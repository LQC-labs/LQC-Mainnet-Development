// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Presentation-only regression using prior actual empty TEST DB observations.
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { Script,createContext } from "node:vm";
import { test } from "node:test";
import assert from "node:assert/strict";
import { parsePersistentObservation,persistentObservationState,bindPersistentObservationForm,parsePreview,parseWalletObservation } from "./client.mjs";
const dir=new URL("./testdata/persistent-observation/",import.meta.url);
const fixture=n=>readFileSync(new URL(n+".json",dir));
const sha=b=>createHash("sha256").update(b).digest("hex");
const raw=n=>fixture(n).toString("utf8");
const original=raw("created"),restored=raw("reopened");
const expectedHash="f9a5c389207247e83162c19f1670cd9faab1c99608d421c19f0c078ebbd238e0";
const expected=["1","미등록 (빈 TEST)","0","0","MAINNET NO-GO",expectedHash];
const ids=["persistent-storage-version","persistent-registered","persistent-version","persistent-sequence","persistent-rollout","persistent-commit-hash"];
const visible=d=>ids.map(id=>d.elements[id].textContent);
const blank=()=>Array(6).fill("—");
function docDouble(ids){
  const elements=Object.fromEntries(ids.map(id=>{
    const handlers=new Map();
    return [id,{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];
  }));
  return {elements,getElementById(id){return elements[id];}};
}
const doc=()=>docDouble([...ids,"persistent-json","persistent-status","persistent-form","persistent-clear","persistent-file"]);
test("actual prior Go checkpoint creation and restored JSON are identical",()=>{
  assert.deepEqual(fixture("created"),fixture("reopened"));
  const r=parsePersistentObservation(restored);
  assert.deepEqual(r,parsePersistentObservation(original));
  assert.equal(r.storageVersion,1);assert.equal(r.commitHash,expectedHash);
  assert.equal(r.registered,false);assert.equal(r.version,0);assert.equal(r.registrationSequence,0);
  assert.equal(r.rolloutStatus,"MAINNET_NO_GO");
  console.log("PERSISTENT_FIXTURE_SHA256 "+sha(fixture("reopened")));
});
test("persistent storage observation has a distinct presentation schema",()=>{
  const p=readFileSync(new URL("./testdata/go-export/normal.json",import.meta.url),"utf8");
  const o=readFileSync(new URL("./testdata/wallet-observation/observation-unregistered.json",import.meta.url),"utf8");
  assert.throws(()=>parsePersistentObservation(p));assert.throws(()=>parsePersistentObservation(o));
  assert.throws(()=>parsePreview(restored));assert.throws(()=>parseWalletObservation(restored));
  assert.match(persistentObservationState(restored).message,/파일 진위는 확인하지 않습니다/);
});
test("actual creation and restore files render identically via file input",async()=>{
  const d=doc(),c=bindPersistentObservationForm(d);
  assert.deepEqual(visible(d),blank());
  for(const n of ["created","reopened"]){
    const b=fixture(n),before=sha(b);
    d.elements["persistent-file"].files=[new File([b],n+".json",{type:"application/json"})];
    assert.equal((await d.elements["persistent-file"].dispatch("change")).kind,"ready");
    assert.deepEqual(visible(d),expected);assert.equal(sha(fixture(n)),before);
  }
  c.load("");assert.deepEqual(visible(d),blank());
});
test("unsupported storage fixture format clears earlier displayed values",()=>{
  const d=doc(),c=bindPersistentObservationForm(d),base=JSON.parse(restored);
  for(const edit of [{storageVersion:"1"},{storageVersion:2},{registered:true},{version:1},
      {registrationSequence:1},{rolloutStatus:"UNKNOWN"},{commitHash:"unavailable"},{extra:"unused"}]){
    c.load(restored);assert.equal(c.load(JSON.stringify({...base,...edit})).kind,"unavailable");
    assert.deepEqual(visible(d),blank());
  }
});
test("unreadable local fixture clears previous display",async()=>{
  const d=doc(),c=bindPersistentObservationForm(d);c.load(restored);
  assert.equal((await c.loadFile({size:20,text(){throw Error("unavailable")}})).kind,"unavailable");
  assert.deepEqual(visible(d),blank());
});
test("clear supersedes pending persistent fixture file read",async()=>{
  const d=doc(),c=bindPersistentObservationForm(d);let resolve;
  const pending=c.loadFile({size:300,text(){return new Promise(r=>resolve=r)}});
  assert.equal(d.elements["persistent-status"].dataset.state,"loading");
  c.load("");resolve(restored);assert.equal((await pending).kind,"superseded");
  assert.deepEqual(visible(d),blank());
});
test("exact generated viewer retains three independent TEST panels",async()=>{
  const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
  const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
  const allIDs=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
  assert.equal(new Set(allIDs).size,allIDs.length);
  const d=docDouble(allIDs),e=d.elements;
  new Script(script).runInContext(createContext({document:d}),{timeout:1000});
  e["sample-normal"].dispatch("click");e["sample-registered"].dispatch("click");
  e["sample-persistent"].dispatch("click");
  assert.deepEqual(visible(d),expected);
  assert.equal(e["preview-height"].textContent,"23");
  assert.equal(e["observation-registered"].textContent,"등록됨 (합성)");
  e["persistent-file"].files=[new File([fixture("created")],"created.json")];
  await e["persistent-file"].dispatch("change");assert.deepEqual(visible(d),expected);
  e["persistent-clear"].dispatch("click");assert.deepEqual(visible(d),blank());
  assert.equal(e["preview-height"].textContent,"23");
  assert.equal(e["observation-registered"].textContent,"등록됨 (합성)");
  e["sample-persistent"].dispatch("click");e["observation-clear"].dispatch("click");e["preview-clear"].dispatch("click");
  assert.deepEqual(visible(d),expected);
  assert.equal(e["preview-height"].textContent,"—");assert.equal(e["observation-registered"].textContent,"—");
});
test("generated sample import preserves the exact prior restored JSON bytes",()=>{
  const d=docDouble([...readFileSync(new URL("./preview.html",import.meta.url),"utf8").matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]));
  const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
  new Script(html.match(/<script>([\s\S]*?)<\/script>/)[1]).runInContext(createContext({document:d}),{timeout:1000});
  d.elements["sample-persistent"].dispatch("click");
  assert.equal(d.elements["persistent-json"].value,restored);
});
