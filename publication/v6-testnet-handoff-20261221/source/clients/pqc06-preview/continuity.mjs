// Read-only continuity comparison for six observations from a dedicated
// inert temporary TEST store. Never a chain, wallet authorization or proof.
const scope = "PQC06-INERT-PERSISTENT-CONTINUITY-TEST-NOT-A-CHAIN";
const fields = Object.freeze(["scope","rolloutStatus","storageVersion","commitHash","marker","registered","version","registrationSequence"]);
const sequence = Object.freeze([1,1,2,2,3,3]);
const markers = Object.freeze(["checkpoint-1","checkpoint-1","checkpoint-2","checkpoint-2","checkpoint-3","checkpoint-3"]);
const continuityHashPattern = /^[0-9a-f]{64}$/;
const continuityZeroHash = "0".repeat(64);

// Each invocation parses and validates the current input independently.
// Only fixed schema constants are shared; no previous observation or
// verification result is retained or reused. The caller receives a new
// local array, which is not evidence of file authenticity or chain state.
export function validateLocalContinuityRecords(raw) {
  if (typeof raw !== "string" || raw.length > 12000) return null;
  try {
    const records = JSON.parse(raw);
    if (!Array.isArray(records) || records.length !== sequence.length) return null;
    for (let i=0; i<records.length; i++) {
      const r=records[i];
      if (r === null || typeof r !== "object" || Array.isArray(r) ||
          Object.keys(r).length !== fields.length ||
          r.scope!==scope || r.rolloutStatus!=="MAINNET_NO_GO" ||
          r.storageVersion!==sequence[i] || r.marker!==markers[i] ||
          typeof r.commitHash!=="string" || !continuityHashPattern.test(r.commitHash) ||
          r.commitHash===continuityZeroHash || r.registered!==false ||
          r.version!==0 || r.registrationSequence!==0) return null;
      for (const key of fields) if (!Object.hasOwn(r,key)) return null;
    }
    const a=records[0].commitHash, b=records[2].commitHash, c=records[4].commitHash;
    if (a!==records[1].commitHash || b!==records[3].commitHash || c!==records[5].commitHash ||
        a===b || a===c || b===c) return null;
    return records;
  } catch { return null; }
}

export function compareLocalContinuity(raw) {
  if (validateLocalContinuityRecords(raw)===null)
    return Object.freeze({status:"INCOMPLETE",scope,rolloutStatus:"MAINNET_NO_GO"});
  return Object.freeze({status:"MATCHED_LOCAL_RECORDS_ONLY",scope,rolloutStatus:"MAINNET_NO_GO",
      checkpoints:3,recoveries:3,observations:6});
}
