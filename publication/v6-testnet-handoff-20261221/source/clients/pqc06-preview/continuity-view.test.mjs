import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {createHash} from "node:crypto";
import {Script,createContext} from "node:vm";
import {continuityViewState,bindContinuityForm} from "./continuity-view.mjs";
const read=n=>readFileSync(new URL(n,import.meta.url),"utf8");
const raw=read("./testdata/persistent-continuity/observations.json");
const actual=JSON.parse(raw), hashes=[0,2,4].map(i=>actual[i].commitHash);
const sha=s=>createHash("sha256").update(s).digest("hex");
const ids=["continuity-file","continuity-json","continuity-status","continuity-form","continuity-clear","continuity-count","continuity-recovery","continuity-observations",...[1,2,3].flatMap(i=>["continuity-stored-"+i,"continuity-restored-"+i,"continuity-match-"+i])];
function doc(ids){
  const elements=Object.fromEntries(ids.map(id=>{
    const handlers=new Map();
    return [id,{value:"",textContent:"",dataset:{},files:[],addEventListener(k,f){handlers.set(k,f);},dispatch(k){return handlers.get(k)({preventDefault(){}});}}];
  }));
  return {elements,getElementById(id){return elements[id];}};
}
const make=()=>{const d=doc(ids);return [d,bindContinuityForm(d)];};
const metric=d=>["count","recovery","observations"].map(k=>d.elements["continuity-"+k].textContent);
const shown=d=>[1,2,3].flatMap(i=>["stored","restored","match"].map(k=>d.elements["continuity-"+k+"-"+i].textContent));
const expected=hashes.flatMap(h=>[h,h,"기록 일치"]);
const blank=d=>{assert.deepEqual(metric(d),["—","—","—"]);assert.deepEqual(shown(d),Array(9).fill("—"));};
test("actual fixture maps to exact three stored and restored hash pairs",()=>{
  const s=continuityViewState(raw);assert.equal(s.kind,"ready");
  assert.deepEqual(s.data.checkpoints.map(r=>[r.storedHash,r.restoredHash]),hashes.map(h=>[h,h]));
  assert.equal(s.data.rolloutStatus,"MAINNET NO-GO");assert.match(s.message,/인증하지 않습니다/);
  assert.ok(Object.isFrozen(s.data.checkpoints)&&Object.isFrozen(s.data.checkpoints[0]));
});
test("blank and incomplete records have no data",()=>{
  assert.equal(continuityViewState(" ").kind,"empty");
  for(const r of ["{",JSON.stringify(actual.slice(1)),read("./testdata/persistent-observation/created.json")]){
    const s=continuityViewState(r);assert.equal(s.kind,"unavailable");assert.equal(s.data,null);
  }
});
test("different recorded pair and incorrect scope not shown",()=>{
  const changed=structuredClone(actual);changed[1].commitHash=hashes[1];
  assert.equal(continuityViewState(JSON.stringify(changed)).kind,"unavailable");
  changed[1].commitHash=hashes[0];changed[0].scope="OTHER";
  assert.equal(continuityViewState(JSON.stringify(changed)).kind,"unavailable");
});
test("real archived JSON file loads and renders all observations",async()=>{
  const [d,c]=make();blank(d);
  d.elements["continuity-file"].files=[new File([raw],"observations.json",{type:"application/json"})];
  assert.equal((await d.elements["continuity-file"].dispatch("change")).kind,"ready");
  assert.deepEqual(metric(d),["3","3","6"]);assert.deepEqual(shown(d),expected);
  assert.equal(d.elements["continuity-json"].value,raw);
});
test("paste submit and edit clear stale values",()=>{
  const [d]=make();const e=d.elements;
  e["continuity-json"].value=raw;e["continuity-form"].dispatch("submit");
  assert.deepEqual(shown(d),expected);
  e["continuity-json"].value="[";e["continuity-json"].dispatch("input");blank(d);
  assert.equal(e["continuity-status"].dataset.state,"empty");
  e["continuity-form"].dispatch("submit");assert.equal(e["continuity-status"].dataset.state,"unavailable");blank(d);
});
test("invalid and oversized file clear previous output",async()=>{
  const [d,c]=make();c.load(raw);
  const r=await c.loadFile(new File(["bad JSON"],"bad.json"));assert.equal(r.kind,"unavailable");blank(d);
  c.load(raw);let reads=0;
  const tooBig=await c.loadFile({size:12001,text(){reads++;return raw;}});
  assert.equal(tooBig.kind,"unavailable");assert.equal(reads,0);blank(d);
});
test("read failure clears previous output",async()=>{
  const [d,c]=make();c.load(raw);
  assert.equal((await c.loadFile({size:20,text(){return Promise.reject(Error("local error"));}})).kind,"unavailable");
  blank(d);
});
test("clear while file reading suppresses late result",async()=>{
  const [d,c]=make();c.load(raw);let finish;
  const pending=c.loadFile({size:raw.length,text(){return new Promise(r=>finish=r);}});
  blank(d);assert.equal(d.elements["continuity-status"].dataset.state,"loading");
  d.elements["continuity-clear"].dispatch("click");finish(raw);
  assert.equal((await pending).kind,"superseded");blank(d);
  assert.equal(d.elements["continuity-status"].dataset.state,"empty");
});
test("newer sample wins a pending unavailable file",async()=>{
  const [d,c]=make();let finish;
  const pending=c.loadFile({size:raw.length,text(){return new Promise(r=>finish=r);}});
  c.load(raw);finish("{");assert.equal((await pending).kind,"superseded");
  assert.deepEqual(shown(d),expected);
});
test("generated standalone HTML actual sample and prior panel isolation",()=>{
  const html=read("./preview.html");
  const all=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(all.length,new Set(all).size);
  const d=doc(all),e=d.elements;
  const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
  new Script(script).runInContext(createContext({document:d}),{timeout:1000});
  e["sample-persistent"].dispatch("click");e["sample-compare"].dispatch("click");
  e["sample-continuity"].dispatch("click");assert.deepEqual(shown(d),expected);
  assert.equal(e["continuity-json"].value,raw);
  e["continuity-clear"].dispatch("click");blank(d);
  assert.equal(e["persistent-status"].dataset.state,"ready");assert.equal(e["compare-status"].dataset.state,"matched");
  e["sample-continuity"].dispatch("click");e["compare-clear"].dispatch("click");
  assert.deepEqual(shown(d),expected);
});
test("generated inline hashes match offline CSP",()=>{
  const html=read("./preview.html");
  for(const [tag,which] of [["style","style-src"],["script","script-src"]]){
    const block=html.match(new RegExp("<"+tag+">([\\s\\S]*?)<\\/"+tag+">"))[1];
    const digest=createHash("sha256").update(block).digest("base64");
    assert.ok(html.includes(which+" 'sha256-"+digest+"'"));
  }
  assert.ok(html.includes("connect-src 'none'"));
  assert.ok(!/<(?:script|link)\s[^>]*(?:src|href)\s*=/.test(html));
});
test("actual record bytes remain unchanged",async()=>{
  assert.equal(sha(raw),"3c99cb2c86805a826e518bb64e82e7e637d464afdd6beed77edfb7324ac64dc7");
  const [d,c]=make();await c.loadFile(new File([raw],"observations.json"));
  assert.deepEqual(shown(d),expected);
  assert.equal(sha(read("./testdata/persistent-continuity/observations.json")),sha(raw));
});
