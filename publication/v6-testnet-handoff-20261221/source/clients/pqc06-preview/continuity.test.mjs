import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import {compareLocalContinuity} from "./continuity.mjs";
const raw=fs.readFileSync(process.env.LQC_CONTINUITY_RECORDS,"utf8");
const records=JSON.parse(raw);
function deny(change){
  const copy=structuredClone(records);
  change(copy);
  const result=compareLocalContinuity(JSON.stringify(copy));
  assert.equal(result.status,"INCOMPLETE");
  assert.equal(result.rolloutStatus,"MAINNET_NO_GO");
}
test("actual Core SDK records reconcile",()=>{
  const r=compareLocalContinuity(raw);
  assert.equal(r.status,"MATCHED_LOCAL_RECORDS_ONLY");
  assert.equal(r.checkpoints,3);assert.equal(r.recoveries,3);assert.equal(r.observations,6);
  assert.equal(r.rolloutStatus,"MAINNET_NO_GO");
});
test("missing observation",()=>deny(r=>r.pop()));
test("version differs",()=>deny(r=>r[2].storageVersion=3));
test("reopened checkpoint differs",()=>deny(r=>r[1].commitHash=r[2].commitHash));
test("successive checkpoint unchanged",()=>deny(r=>{r[2].commitHash=r[0].commitHash;r[3].commitHash=r[0].commitHash;}));
test("inert marker differs",()=>deny(r=>r[4].marker="local"));
test("not an empty wallet observation",()=>deny(r=>r[0].registered=true));
test("rollout label differs",()=>deny(r=>r[0].rolloutStatus="OTHER"));
test("incomplete JSON representation",()=>assert.equal(compareLocalContinuity("{").status,"INCOMPLETE"));
test("deterministic read-only repeated comparison",()=>{
  const copy=JSON.stringify(records);
  assert.deepEqual(compareLocalContinuity(raw),compareLocalContinuity(raw));
  assert.equal(JSON.stringify(records),copy);
  assert.equal(Object.isFrozen(compareLocalContinuity(raw)),true);
});
