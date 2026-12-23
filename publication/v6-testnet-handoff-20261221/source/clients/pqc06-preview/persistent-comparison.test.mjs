// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Compare the two archived actual empty TEST checkpoint observations only.
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { Script,createContext } from "node:vm";
import { test } from "node:test";
import assert from "node:assert/strict";
import { comparePersistentObservations,bindPersistentComparison } from "./client.mjs";
const dir=new URL("./testdata/persistent-observation/",import.meta.url);
const raw=n=>readFileSync(new URL(n+".json",dir),"utf8");
const original=raw("created"),restored=raw("reopened");
const hash=JSON.parse(original).commitHash;
const changedHash="1".repeat(64);
const different=JSON.stringify({...JSON.parse(restored),commitHash:changedHash});
const ids=["compare-left-file","compare-right-file","compare-status","compare-left-hash","compare-right-hash","compare-clear"];
function docDouble(ids){
  const elements=Object.fromEntries(ids.map(id=>{
    const handlers=new Map();
    return [id,{value:"",textContent:"",dataset:{},files:[],addEventListener(n,f){handlers.set(n,f);},dispatch(n){return handlers.get(n)({preventDefault(){}});}}];
  }));
  return {elements,getElementById(id){return elements[id];}};
}
const make=()=>{const d=docDouble(ids);return [d,bindPersistentComparison(d)];};
const values=d=>[d.elements["compare-left-hash"].textContent,d.elements["compare-right-hash"].textContent];
const assertBlank=d=>assert.deepEqual(values(d),["—","—"]);
const file=(raw,name="fixture.json")=>new File([raw],name,{type:"application/json"});
test("actual archived creation and restore observations match recorded values",()=>{
  assert.equal(original,restored);
  const r=comparePersistentObservations(original,restored);
  assert.equal(r.kind,"matched");assert.equal(r.leftHash,hash);assert.equal(r.rightHash,hash);
  assert.match(r.message,/인증하지 않습니다/);
});
test("semantically equal JSON formatting does not change comparison",()=>{
  const r=comparePersistentObservations(original,JSON.stringify(JSON.parse(restored)));
  assert.equal(r.kind,"matched");
});
test("different synthetic recorded hash is reported as different",()=>{
  const r=comparePersistentObservations(original,different);
  assert.equal(r.kind,"different");assert.equal(r.leftHash,hash);assert.equal(r.rightHash,changedHash);
});
test("other supported preview layouts cannot enter this comparison",()=>{
  const legacy=readFileSync(new URL("./testdata/go-export/normal.json",import.meta.url),"utf8");
  const observation=readFileSync(new URL("./testdata/wallet-observation/observation-unregistered.json",import.meta.url),"utf8");
  assert.throws(()=>comparePersistentObservations(original,legacy));
  assert.throws(()=>comparePersistentObservations(observation,restored));
});
test("compare on actual file selections requires both valid inputs",async()=>{
  const [d,c]=make(),e=d.elements;
  assert.equal(e["compare-status"].dataset.state,"empty");assertBlank(d);
  e["compare-left-file"].files=[file(original,"created.json")];
  assert.equal((await e["compare-left-file"].dispatch("change")).kind,"incomplete");assertBlank(d);
  e["compare-right-file"].files=[file(restored,"reopened.json")];
  assert.equal((await e["compare-right-file"].dispatch("change")).kind,"matched");
  assert.deepEqual(values(d),[hash,hash]);
  c.clear();assertBlank(d);assert.equal(e["compare-status"].dataset.state,"empty");
});
test("unavailable file or invalid format clears an earlier comparison",async()=>{
  const [d,c]=make();
  c.loadPair(original,restored);
  assert.equal((await c.loadFile("right",{size:20,text(){throw Error("read unavailable")}})).kind,"unavailable");
  assertBlank(d);
  c.loadPair(original,restored);
  assert.equal((await c.loadFile("left",file("not JSON"))).kind,"unavailable");assertBlank(d);
});
test("clearing during a pending file read prevents stale result",async()=>{
  const [d,c]=make();c.loadPair(original,restored);let resolve;
  const pending=c.loadFile("right",{size:300,text(){return new Promise(r=>resolve=r)}});
  assert.equal(d.elements["compare-status"].dataset.state,"loading");assertBlank(d);
  c.clear();resolve(restored);
  assert.equal((await pending).kind,"superseded");assertBlank(d);
  assert.equal(d.elements["compare-status"].dataset.state,"empty");
});
test("latest selected file wins a same-slot read race",async()=>{
  const [d,c]=make();c.loadPair(original,restored);let resolve;
  const pending=c.loadFile("right",{size:300,text(){return new Promise(r=>resolve=r)}});
  assert.equal((await c.loadFile("right",file(different))).kind,"different");
  resolve(restored);assert.equal((await pending).kind,"superseded");
  assert.deepEqual(values(d),[hash,changedHash]);
});
test("exact generated HTML sample button and independent panels",()=>{
  const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
  const allIDs=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
  assert.equal(new Set(allIDs).size,allIDs.length);
  const d=docDouble(allIDs),e=d.elements;
  new Script(html.match(/<script>([\s\S]*?)<\/script>/)[1]).runInContext(createContext({document:d}),{timeout:1000});
  e["sample-normal"].dispatch("click");e["sample-registered"].dispatch("click");e["sample-persistent"].dispatch("click");
  e["sample-compare"].dispatch("click");
  assert.equal(e["compare-status"].dataset.state,"matched");assert.deepEqual(values(d),[hash,hash]);
  e["compare-clear"].dispatch("click");assertBlank(d);
  assert.equal(e["preview-height"].textContent,"23");
  assert.equal(e["observation-registered"].textContent,"등록됨 (합성)");
  assert.equal(e["persistent-commit-hash"].textContent,hash);
  e["sample-compare"].dispatch("click");e["persistent-clear"].dispatch("click");
  assert.deepEqual(values(d),[hash,hash]);
});
test("actual two input files remain byte-identical after comparison",async()=>{
  const [d,c]=make();
  const digest=n=>createHash("sha256").update(readFileSync(new URL(n+".json",dir))).digest("hex");
  const before=[digest("created"),digest("reopened")];
  await c.loadFile("left",file(original));await c.loadFile("right",file(restored));
  assert.equal(d.elements["compare-status"].dataset.state,"matched");
  assert.deepEqual([digest("created"),digest("reopened")],before);
});
