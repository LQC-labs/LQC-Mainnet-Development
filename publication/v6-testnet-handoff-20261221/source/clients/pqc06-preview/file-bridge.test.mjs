import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { Script, createContext } from "node:vm";
import { test } from "node:test";
import assert from "node:assert/strict";
import { bindPreviewForm } from "./client.mjs";

const goDir = new URL("./testdata/go-export/",import.meta.url);
const readFile = name => readFileSync(new URL(name+".json",goDir));
const expected = {
  normal:["23","1","1"],
  large:["9,223,372,036,854,775,807","18,446,744,073,709,551,614","18,446,744,073,709,551,613"]
};
function docDouble(ids) {
  const elements=Object.fromEntries(ids.map(id=>{
    const handlers=new Map();
    return [id,{value:"",textContent:"",dataset:{},files:[],
      addEventListener(name,fn){handlers.set(name,fn);},
      dispatch(name){
        const event={preventDefault(){}};
        return handlers.get(name)(event);
      }
    }];
  }));
  return {elements,getElementById(id){return elements[id];}};
}
const baseIds=["preview-json","preview-status","preview-form","preview-clear","preview-height","preview-version","preview-sequence","preview-file"];
const visible=doc=>["preview-height","preview-version","preview-sequence"].map(id=>doc.elements[id].textContent);
const status=doc=>doc.elements["preview-status"].dataset.state;
const cleared=doc=>assert.deepEqual(visible(doc),["—","—","—"]);
const select=async(doc,file)=>{
  doc.elements["preview-file"].files=[file];
  return await doc.elements["preview-file"].dispatch("change");
};
function deferredFile(raw){
  let finish;
  const ready=new Promise(resolve=>{finish=resolve;});
  return {file:{size:Buffer.byteLength(raw),text(){return ready;}},complete(){finish(raw);}};
}
for(const name of ["normal","large"]){
  test("direct Go file via local client input: "+name, async()=>{
    const doc=docDouble(baseIds); bindPreviewForm(doc);
    const bytes=readFile(name);
    const hash=createHash("sha256").update(bytes).digest("hex");
    const file=new File([bytes],name+".json",{type:"application/json"});
    const state=await select(doc,file);
    assert.equal(state.kind,"ready");
    assert.deepEqual(visible(doc),expected[name]);
    assert.equal(state.raw.height,expected[name][0].replaceAll(",",""));
    assert.equal(state.raw.version,expected[name][1].replaceAll(",",""));
    assert.equal(state.raw.registrationSequence,expected[name][2].replaceAll(",",""));
    assert.equal(createHash("sha256").update(readFile(name)).digest("hex"),hash);
  });
}
test("empty or oversized file does not retain previous values", async()=>{
  const doc=docDouble(baseIds); const c=bindPreviewForm(doc);
  c.load(readFile("normal").toString());
  let reads=0;
  for(const size of [0,4097]){
    const state=await c.loadFile({size,text(){reads++;return "unused";}});
    assert.equal(state.kind,"unavailable");cleared(doc);
  }
  assert.equal(reads,0);
});
test("unreadable or malformed file clears current display", async()=>{
  const doc=docDouble(baseIds);const c=bindPreviewForm(doc);
  c.load(readFile("normal").toString());
  assert.equal((await c.loadFile({size:20,text(){return Promise.reject(Error("read unavailable"));}})).kind,"unavailable");cleared(doc);
  assert.equal((await c.loadFile(new File(["{"],"record.json"))).kind,"unavailable");cleared(doc);
});
test("clear discards pending local read",async()=>{
  const doc=docDouble(baseIds); const c=bindPreviewForm(doc);
  c.load(readFile("normal").toString());
  const d=deferredFile(readFile("large").toString());
  const pending=c.loadFile(d.file);
  assert.equal(status(doc),"loading");cleared(doc);
  doc.elements["preview-clear"].dispatch("click");
  d.complete();
  assert.equal((await pending).kind,"superseded");assert.equal(status(doc),"empty");cleared(doc);
});
test("typing and manual submission supersede pending local read",async()=>{
  const doc=docDouble(baseIds);const c=bindPreviewForm(doc);
  const d=deferredFile(readFile("large").toString());
  const pending=c.loadFile(d.file);
  doc.elements["preview-json"].value=readFile("normal").toString();
  doc.elements["preview-json"].dispatch("input");
  assert.equal(status(doc),"empty");cleared(doc);
  doc.elements["preview-form"].dispatch("submit");
  d.complete();
  assert.equal((await pending).kind,"superseded");
  assert.equal(status(doc),"ready");assert.deepEqual(visible(doc),expected.normal);
});
test("latest file selection wins even if the prior read finishes later",async()=>{
  const doc=docDouble(baseIds);const c=bindPreviewForm(doc);
  const a=deferredFile(readFile("normal").toString());
  const b=deferredFile(readFile("large").toString());
  const first=c.loadFile(a.file); const second=c.loadFile(b.file);
  b.complete();
  assert.equal((await second).kind,"ready");
  a.complete();
  assert.equal((await first).kind,"superseded");
  assert.deepEqual(visible(doc),expected.large);
});
test("older file read error does not remove newer selection",async()=>{
  const doc=docDouble(baseIds);const c=bindPreviewForm(doc);
  let reject;
  const promise=new Promise((_,r)=>{reject=r;});
  const old=c.loadFile({size:12,text(){return promise;}});
  const newer=await c.loadFile(new File([readFile("normal")],"normal.json"));
  assert.equal(newer.kind,"ready");
  reject(Error("read unavailable"));
  assert.equal((await old).kind,"superseded");assert.deepEqual(visible(doc),expected.normal);
});
test("exact generated HTML program loads actual Go file through local input",async()=>{
  const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
  const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
  assert(html.includes("script-src 'sha256-"+createHash("sha256").update(script).digest("base64")+"'"));
  assert(html.includes("connect-src 'none'"));
  assert(html.includes('type="file" accept=".json,application/json"'));
  const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
  const doc=docDouble(ids);
  new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({document:doc}),{timeout:1000});
  assert.equal(status(doc),"empty");cleared(doc);
  await select(doc,new File([readFile("large")],"large.json"));
  assert.equal(status(doc),"ready");assert.deepEqual(visible(doc),expected.large);
  doc.elements["preview-clear"].dispatch("click");
  cleared(doc);assert.equal(status(doc),"empty");
});
