// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
import {test} from "node:test";
import assert from "node:assert/strict";
import {replayFreshFullRunBatch,verifyFreshFullRunReports} from "./fresh-full-run-batch-replay.mjs";
for(const r of verifyFreshFullRunReports())test("latest actual Go restored TEST report: "+r.status,()=>{
  assert.match(r.reportSHA256,/^[0-9a-f]{64}$/);
  assert.match(r.commitHash,/^[0-9a-f]+$/);
});
test("latest actual Go TEST restore records: all 36 CLI, receipt, batch and HTML VM comparisons",async()=>{
  const r=await replayFreshFullRunBatch();
  assert.equal(r.record.pairs,36);
  assert.equal(r.generatedHTMLVMExact,true);
  assert.equal(r.finalPairRejectedWithoutPartialResult,true);
});
