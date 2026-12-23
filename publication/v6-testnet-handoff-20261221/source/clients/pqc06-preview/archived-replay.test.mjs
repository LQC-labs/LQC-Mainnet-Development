import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import {compareLocalContinuity} from "./continuity.mjs";
import {continuityViewState} from "./continuity-view.mjs";
const historical=JSON.parse(fs.readFileSync(new URL("./testdata/persistent-continuity/observations.json",import.meta.url)));
const replay=JSON.parse(fs.readFileSync(process.env.LQC_ARCHIVED_REPLAY_RECORDS,"utf8"));
const phases=["create","advance-two","advance-three","reopen-final"];
test("four independently reopened DB observations match the historical records",()=>{
    assert.deepEqual(Object.keys(replay),phases);
    for(const [i,phase] of phases.entries()) assert.deepEqual(replay[phase],historical[[0,2,4,5][i]]);
});
test("new SDK replay records reconcile with original checkpoint records in client",()=>{
    const raw=JSON.stringify([historical[0],replay.create,historical[2],replay["advance-two"],historical[4],replay["reopen-final"]]);
    assert.equal(compareLocalContinuity(raw).status,"MATCHED_LOCAL_RECORDS_ONLY");
    const display=continuityViewState(raw);
    assert.equal(display.kind,"ready");
    assert.deepEqual(display.data.checkpoints.map(x=>x.restoredHash),[replay.create.commitHash,replay["advance-two"].commitHash,replay["reopen-final"].commitHash]);
    assert.equal(display.data.rolloutStatus,"MAINNET NO-GO");
});
test("two independently reopened version three DB copies agree",()=>{
    assert.deepEqual(replay["advance-three"],replay["reopen-final"]);
});
