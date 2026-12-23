// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Offline synthetic TEST export replay only. No live data, signer or chain.
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { createHash } from "node:crypto";
import { Script, createContext } from "node:vm";
import { test } from "node:test";
import assert from "node:assert/strict";
import { parsePreview, parseWalletObservation } from "./client.mjs";

const names = ["normal.json","large.json","combined.json","observation-registered-metadata.json","observation-unregistered.json"];
const digest = b => createHash("sha256").update(b).digest("hex");
const manifest = d => Object.fromEntries(names.map(n => [n,digest(readFileSync(join(d,n)))]));
const previewIDs = ["preview-height","preview-version","preview-sequence"];
const observationIDs = ["observation-registered","observation-height","observation-version","observation-sequence","observation-consistency"];
const blanks = n => Array(n).fill("—");
const readFixture = (dir,name) => readFileSync(join(dir,name));
const raw = (dir,name) => readFixture(dir,name).toString("utf8");

async function replay(dir) {
  const html = readFileSync(new URL("./preview.html",import.meta.url),"utf8");
  const script = html.match(/<script>([\s\S]*?)<\/script>/)[1];
  const ids = [...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
  assert.equal(ids.length,new Set(ids).size);
  const elements = Object.fromEntries(ids.map(id=>{
    const listeners=new Map();
    return [id,{value:"",textContent:"",dataset:{},files:[],
      addEventListener(n,fn){listeners.set(n,fn);},
      dispatch(n){return listeners.get(n)({preventDefault(){}});}
    }];
  }));
  const doc={getElementById(id){return elements[id];}};
  new Script(script).runInContext(createContext({document:doc}),{timeout:1000});
  const visible = ids => ids.map(id=>elements[id].textContent);
  const initial={preview:visible(previewIDs),observation:visible(observationIDs)};
  async function load(panel,name) {
    const input=elements[panel+"-file"];
    input.files=[new File([readFixture(dir,name)],name,{type:"application/json"})];
    const result=await input.dispatch("change");
    assert.equal(result.kind,"ready");
    assert.equal(elements[panel+"-status"].dataset.state,"ready");
    return visible(panel==="preview"?previewIDs:observationIDs);
  }
  const normal = await load("preview","normal.json");
  const large = await load("preview","large.json");
  const combined = await load("preview","combined.json");
  const registered = await load("observation","observation-registered-metadata.json");
  const previewAfterRegistered=visible(previewIDs);
  const unregistered = await load("observation","observation-unregistered.json");
  const previewAfterUnregistered=visible(previewIDs);
  elements["observation-clear"].dispatch("click");
  const afterClear={preview:visible(previewIDs),observation:visible(observationIDs)};
  const registeredAgain=await load("observation","observation-registered-metadata.json");
  elements["preview-clear"].dispatch("click");
  return {initial,normal,large,combined,registered,unregistered,previewAfterRegistered,
    previewAfterUnregistered,afterClear,registeredAgain,
    afterPreviewClear:{preview:visible(previewIDs),observation:visible(observationIDs)}};
}
if (process.argv[2]==="--synthetic-replay-child") {
  console.log(JSON.stringify(await replay(process.argv[3])));
} else {
  const source=process.env.LQC_PQC06_SNAPSHOT_FIXTURE_DIR;
  assert.ok(source,"Set the runner-owned synthetic fixture directory");
  const restored=process.env.LQC_PQC06_SNAPSHOT_RESTORED_DIR;
  const originalResult=process.env.LQC_PQC06_SNAPSHOT_ORIGINAL_RESULT;
  const restoredResult=process.env.LQC_PQC06_SNAPSHOT_RESTORED_RESULT;
  assert.ok(restored && originalResult && restoredResult,"Set runner-owned restored fixture and replay results");
  const before=manifest(source);
  const a=JSON.parse(readFileSync(originalResult,"utf8"));
  const b=JSON.parse(readFileSync(restoredResult,"utf8"));
    test("all five archived Go export files restored byte-for-byte",()=>{
      assert.deepEqual(readdirSync(restored).sort(),[...names].sort());
      for(const n of names) assert.deepEqual(readFixture(restored,n),readFixture(source,n));
      assert.deepEqual(manifest(restored),before);
      console.log("FIXTURE_SHA256 "+JSON.stringify(before));
    });
    test("fresh isolated client processes replay the same restored file data",()=>{
      assert.deepEqual(a,b);
      assert.deepEqual(a.initial,{preview:blanks(3),observation:blanks(5)});
      console.log("REPLAY_RESULT "+JSON.stringify(b));
    });
    test("restored preview keeps normal and maximum precision values",()=>{
      assert.deepEqual(b.normal,["23","1","1"]);
      assert.deepEqual(b.large,["9,223,372,036,854,775,807","18,446,744,073,709,551,614","18,446,744,073,709,551,613"]);
      const large=parsePreview(raw(restored,"large.json"));
      assert.equal(large.height,"9223372036854775807");
      assert.equal(large.version,"18446744073709551614");
      assert.equal(large.registrationSequence,"18446744073709551613");
    });
    test("paired SDK preview and registered observation preserve exact metadata",()=>{
      const p=parsePreview(raw(restored,"combined.json"));
      const o=parseWalletObservation(raw(restored,"observation-registered-metadata.json"));
      assert.equal(p.height,o.fixtureHeight);assert.equal(p.version,o.version);
      assert.equal(p.registrationSequence,o.registrationSequence);
      assert.equal(o.rolloutStatus,"MAINNET_NO_GO");
      assert.deepEqual(b.combined,["9,007,199,254,740,993","9,007,199,254,740,995","9,007,199,254,740,997"]);
      assert.deepEqual(b.registered.slice(1,4),b.combined);
      assert.equal(b.registered[0],"등록됨 (합성)");
    });
    test("unregistered observation and both independent panels retain correct display",()=>{
      const o=parseWalletObservation(raw(restored,"observation-unregistered.json"));
      assert.equal(o.registered,false);assert.equal(o.version,"0");assert.equal(o.registrationSequence,"0");
      assert.deepEqual(b.unregistered,["미등록 (합성)","9,007,199,254,740,993","0","0","두 조회 일치 (파일 표시)"]);
      assert.deepEqual(b.previewAfterRegistered,b.combined);
      assert.deepEqual(b.previewAfterUnregistered,b.combined);
      assert.deepEqual(b.afterClear,{preview:b.combined,observation:blanks(5)});
      assert.deepEqual(b.registeredAgain,b.registered);
      assert.deepEqual(b.afterPreviewClear,{preview:blanks(3),observation:b.registered});
    });
    test("source and restored file hashes stay unchanged after replay",()=>{
      assert.deepEqual(manifest(source),before);assert.deepEqual(manifest(restored),before);
    });
}
