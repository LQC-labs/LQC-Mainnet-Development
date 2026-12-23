import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {test} from "node:test";
import assert from "node:assert/strict";
import {parseNativeTestAmount,nativeTestAmountState,bindNativeTestAmountForm} from "./client.mjs";
const raw=name=>readFileSync(new URL("./testdata/native-asset/"+name+".json",import.meta.url),"utf8");
const actual=raw("dual-test-mixed"), normal=raw("normal-test-mixed");
const clone=()=>JSON.parse(actual);
const modify=fn=>{const r=clone();fn(r);return JSON.stringify(r);};
const expected="1.234567890123456789";
test("actual normal and dual Go CLI exports identical and precise",()=>{
  assert.equal(actual,normal);
  for(const input of [actual,normal,JSON.stringify(clone(),null,2)]){
    const v=parseNativeTestAmount(input);
    assert.equal(v.amount,expected);assert.equal(v.baseUnits,"1234567890123456789");
    assert.equal(v.cosmosChainId,"lqc-devnet-test-1");assert.equal(v.evmChainId,917001);
    assert.equal(v.baseDenom,"atest");assert.equal(v.symbol,"TEST");assert.equal(v.decimals,18);
    assert(Object.isFrozen(v));
  }
});
const max="115792089237316195423570985008687907853269984665640564039457584007913129639935";
const maxDisplay="115792089237316195423570985008687907853269984665640564039457.584007913129639935";
for(const [label,units,amount] of [
  ["zero","0","0"],["minimum unit","1","0.000000000000000001"],
  ["whole","1000000000000000000","1"],["trailing zero","1234500000000000000","1.2345"],
  ["256-bit maximum",max,maxDisplay]
]){
  test("exact synthetic amount: "+label,()=>{
    const r=modify(r=>Object.assign(r.display,{baseUnits:units,amount}));
    assert.equal(parseNativeTestAmount(r).amount,amount);
  });
}
const badCases=[
 ["mainnet draft actual export",()=>raw("dual-draft-one")],
 ["non-TEST Cosmos ID",()=>modify(r=>r.cosmosChainId="lqc-1")],
 ["non-TEST EVM ID",()=>modify(r=>r.evmChainId=768167)],
 ["wrong scope or approval",()=>modify(r=>r.rolloutStatus="GO")],
 ["wrong denom",()=>modify(r=>r.display.baseDenom="alqc")],
 ["wrong precision",()=>modify(r=>r.display.decimals=6)],
 ["wrong symbol",()=>modify(r=>r.display.symbol="LQC")],
 ["mismatched amount",()=>modify(r=>r.display.amount="1.2345678901234568")],
 ["exponent notation and numeric amount",()=>modify(r=>r.display.amount=1.23456789)],
 ["leading zero",()=>modify(r=>r.display.baseUnits="01")],
 ["negative",()=>modify(r=>r.display.baseUnits="-1")],
 ["trailing line break",()=>modify(r=>r.display.baseUnits="1\n")],
 ["out of range",()=>modify(r=>r.display.baseUnits=(BigInt(max)+1n).toString())],
 ["extra root key",()=>modify(r=>r.extra=true)],
 ["missing nested key",()=>modify(r=>delete r.display.amount)],
 ["duplicate root key",()=>actual.replace('"profile":"test"','"profile":"mainnet-draft","profile":"test"')],
 ["duplicate nested key",()=>actual.replace('"symbol":"TEST"','"symbol":"LQC","symbol":"TEST"')],
 ["malformed and oversized",()=>"{".repeat(4097)],
];
for(const [label,make] of badCases)test("reject "+label,()=>{
  const input=make();assert.throws(()=>parseNativeTestAmount(input));
  const s=nativeTestAmountState(input);assert.equal(s.kind,"unavailable");assert.equal(s.data,null);
});
function documentDouble(ids){
  const elements=Object.fromEntries(ids.map(id=>{
    const h=new Map();
    return [id,{value:"",textContent:"",dataset:{},files:[],addEventListener(n,fn){h.set(n,fn);},
      dispatch(n){return h.get(n)({preventDefault(){}});}}];
  }));
  return {elements,getElementById:id=>elements[id]};
}
const ids=["form","json","status","clear","file","amount","units","decimals","network"].map(k=>"native-"+k);
function shown(doc){return ["amount","units","decimals","network"].map(k=>doc.elements["native-"+k].textContent);}
const empty=["—","—","—","—"];
test("read actual local file then reject actual draft and clear all values",async()=>{
  const doc=documentDouble(ids),ctl=bindNativeTestAmountForm(doc);
  assert.deepEqual(shown(doc),empty);
  assert.equal((await ctl.loadFile(new File([actual],"core-test.json"))).kind,"ready");
  assert.deepEqual(shown(doc),[expected+" TEST","1234567890123456789 atest","18","lqc-devnet-test-1 / 917001"]);
  assert.equal((await ctl.loadFile(new File([raw("dual-draft-one")],"draft.json"))).kind,"unavailable");
  assert.deepEqual(shown(doc),empty);
});
test("pending TEST file cannot overwrite newer invalid edited input",async()=>{
  const doc=documentDouble(ids),ctl=bindNativeTestAmountForm(doc);
  ctl.load(actual);let resolve;
  const pending=ctl.loadFile({size:actual.length,text:()=>new Promise(r=>resolve=r)});
  assert.deepEqual(shown(doc),empty);
  doc.elements["native-json"].value="{";
  doc.elements["native-json"].dispatch("input");
  doc.elements["native-form"].dispatch("submit");
  resolve(actual);
  assert.equal((await pending).kind,"superseded");
  assert.equal(doc.elements["native-status"].dataset.state,"unavailable");assert.deepEqual(shown(doc),empty);
});
test("oversized and failed local file never retains amount",async()=>{
  const doc=documentDouble(ids),ctl=bindNativeTestAmountForm(doc);
  ctl.load(actual);
  assert.equal((await ctl.loadFile({size:4097,text(){assert.fail("must not read");}})).kind,"unavailable");
  assert.deepEqual(shown(doc),empty);
  ctl.load(actual);
  assert.equal((await ctl.loadFile({size:42,text(){return Promise.reject(Error("unavailable"));}})).kind,"unavailable");
  assert.deepEqual(shown(doc),empty);
});
test("exact built HTML Core sample, invalidation and clear run together with existing client",()=>{
  const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
  const allIds=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
  assert.equal(allIds.length,new Set(allIds).size);
  const doc=documentDouble(allIds);
  const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
  new Script(script).runInContext(createContext({document:doc}),{timeout:1000});
  const e=doc.elements;
  assert.deepEqual(shown(doc),empty);
  e["sample-native"].dispatch("click");
  assert.deepEqual(shown(doc),[expected+" TEST","1234567890123456789 atest","18","lqc-devnet-test-1 / 917001"]);
  e["sample-normal"].dispatch("click");assert.equal(e["preview-height"].textContent,"23");
  e["native-json"].value=raw("dual-draft-one");e["native-json"].dispatch("input");assert.deepEqual(shown(doc),empty);
  e["native-form"].dispatch("submit");assert.equal(e["native-status"].dataset.state,"unavailable");
  e["sample-native"].dispatch("click");e["native-clear"].dispatch("click");
  assert.deepEqual(shown(doc),empty);assert.equal(e["native-status"].dataset.state,"empty");
  assert.equal(e["preview-height"].textContent,"23");
});
