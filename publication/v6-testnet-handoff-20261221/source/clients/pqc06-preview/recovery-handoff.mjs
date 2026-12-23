// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// Deterministic local TEST record handoff. Never authenticates a DB,
// wallet, key, recovery decision, or a live chain.
import {createHash} from "node:crypto";
import {archivedReplayState} from "./archived-replay-view.mjs";
export const HANDOFF_INPUT_LIMIT=12000;
const handoffSteps=Object.freeze(["create","advance-two","advance-three","reopen-final"]);
function inputBytes(value){
 if(!(value instanceof Uint8Array)||value.byteLength<1||value.byteLength>HANDOFF_INPUT_LIMIT)
  throw new Error("Unsupported TEST input size");
 const data=Buffer.from(value);
 const raw=new TextDecoder("utf-8",{fatal:true,ignoreBOM:true}).decode(data);
 if(!Buffer.from(raw,"utf8").equals(data))throw new Error("Input encoding mismatch");
 return {raw,data};
}
function fingerprint(data,count){
 return {sha256:createHash("sha256").update(data).digest("hex"),bytes:data.length,records:count};
}
export function createRecoveryHandoff(referenceBytes,archiveBytes){
 const ref=inputBytes(referenceBytes),arc=inputBytes(archiveBytes);
 const comparison=archivedReplayState(ref.raw,arc.raw);
 if(comparison.kind!=="matched"||comparison.data.rows.length!==handoffSteps.length)
  throw new Error("Matching complete local TEST records required");
 const rows=comparison.data.rows.map((r,i)=>({
  step:handoffSteps[i],storageVersion:Number(r.storageVersion),
  continuityHash:r.referenceHash,reopenHash:r.archiveHash
 }));
 const report={
  schema:"PQC06-LOCAL-RECOVERY-HANDOFF-V1",
  scope:"PQC06-ARCHIVED-REPLAY-RECORD-HANDOFF-NOT-A-CHAIN",
  rolloutStatus:"MAINNET_NO_GO",
  recordStatus:"MATCHED_RECORD_VALUES_ONLY",
  authority:"NO_AUTHORIZATION",
  source:{continuity:fingerprint(ref.data,6),archivedReplay:fingerprint(arc.data,4)},
  recordedWalletState:{registered:false,keyVersion:"0",registrationSequence:"0"},
  rows
 };
 return Buffer.from(JSON.stringify(report,null,2)+"\n","utf8");
}
