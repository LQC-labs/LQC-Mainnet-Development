import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {compareLocalContinuity,validateLocalContinuityRecords} from "./continuity.mjs";
import {continuityViewState} from "./continuity-view.mjs";
const raw=readFileSync(new URL("./testdata/persistent-continuity/observations.json",import.meta.url),"utf8");
const records=JSON.parse(raw);
const keys=Object.keys(records[0]);
const verifyBad=copy=>{
 const json=JSON.stringify(copy);
 assert.equal(validateLocalContinuityRecords(json),null);
 assert.equal(compareLocalContinuity(json).status,"INCOMPLETE");
 assert.equal(continuityViewState(json).kind,"unavailable");
};
test("validated local records are fresh and display every paired hash",()=>{
 const a=validateLocalContinuityRecords(raw),b=validateLocalContinuityRecords(raw);
 assert.deepEqual(a,records);assert.deepEqual(b,records);
 assert.notEqual(a,b);assert.notEqual(a[0],b[0]);
 a[0].commitHash="changed only in caller copy";assert.deepEqual(validateLocalContinuityRecords(raw),records);
 const view=continuityViewState(raw);
 assert.equal(view.kind,"ready");
 for(let i=0;i<3;i++){
  assert.equal(view.data.checkpoints[i].storedHash,records[i*2].commitHash);
  assert.equal(view.data.checkpoints[i].restoredHash,records[i*2+1].commitHash);
 }
 assert(Object.isFrozen(view)&&Object.isFrozen(view.data)&&Object.isFrozen(view.data.checkpoints));
});
test("every required field in every record cannot be missing",()=>{
 for(let i=0;i<6;i++)for(const key of keys){
  const copy=structuredClone(records);delete copy[i][key];verifyBad(copy);
 }
});
test("every required field in every record has an enforced value or type",()=>{
 for(let i=0;i<6;i++)for(const key of keys){
  const copy=structuredClone(records);copy[i][key]=null;verifyBad(copy);
 }
});
test("extra own fields and non-record values remain unavailable",()=>{
 for(let i=0;i<6;i++){
  const extra=structuredClone(records);extra[i].extra="unrecognized";verifyBad(extra);
  for(const value of [null,[],false,"record"]){const copy=structuredClone(records);copy[i]=value;verifyBad(copy);}
 }
});
test("all three hash pairs must agree and have distinct nonzero hashes",()=>{
 for(let i=0;i<3;i++){
  const copy=structuredClone(records);copy[i*2+1].commitHash="a".repeat(64);verifyBad(copy);
  const zero=structuredClone(records);zero[i*2].commitHash=zero[i*2+1].commitHash="0".repeat(64);verifyBad(zero);
 }
 for(const [a,b] of [[0,2],[0,4],[2,4]]){
  const copy=structuredClone(records);
  copy[b].commitHash=copy[b+1].commitHash=copy[a].commitHash;verifyBad(copy);
 }
});
test("key order and exact record input remain consistent",()=>{
 const reordered=records.map(r=>Object.fromEntries(Object.entries(r).reverse()));
 assert.deepEqual(compareLocalContinuity(JSON.stringify(reordered)),compareLocalContinuity(raw));
 assert.deepEqual(continuityViewState(JSON.stringify(reordered)),continuityViewState(raw));
});
test("invalid input never reuses previous successful validation",()=>{
 assert.equal(continuityViewState(raw).kind,"ready");
 for(const x of ["{", " ".repeat(12001), "[]", null, 17]){
  assert.equal(compareLocalContinuity(x).status,"INCOMPLETE");
  assert.equal(continuityViewState(x).kind,"unavailable");
 }
 assert.equal(continuityViewState(raw).kind,"ready");
});
test("successful view makes one JSON parse not two",()=>{
 const original=JSON.parse;let calls=0;
 try{
  JSON.parse=function(...args){calls++;return original.apply(this,args);};
  assert.equal(continuityViewState(raw).kind,"ready");assert.equal(calls,1);
 }finally{JSON.parse=original;}
});
