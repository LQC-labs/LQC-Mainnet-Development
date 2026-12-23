// Local display of the bounded Core/PQC SDK synthetic batch observation.
const fields=Object.freeze(["schema","scope","requestId","status","revision","tick","expiryTick","authority","rolloutStatus"]);
const statuses=new Set(["DRAFT","SUBMITTED","IN_REVIEW","CANCELLED","EXPIRED","CLOSED_NO_ACTION"]);
const exact=(x,keys)=>x!==null&&typeof x==="object"&&!Array.isArray(x)&&Object.keys(x).length===keys.length&&keys.every(k=>Object.hasOwn(x,k));
function requireRequest(r){
 if(!exact(r,fields)||r.schema!=="PQC06-TEST-REQUEST-STATE-V1"||r.scope!=="PQC06-SYNTHETIC-REQUEST-QUEUE-NOT-A-CHAIN"||r.requestId!=="fixture-request-0001"||!statuses.has(r.status)||r.authority!=="NO_AUTHORIZATION"||r.rolloutStatus!=="MAINNET_NO_GO"||!Number.isInteger(r.revision)||r.revision<0||r.revision>3||!Number.isInteger(r.tick)||r.tick<0||r.tick>1000||!Number.isInteger(r.expiryTick)||r.expiryTick<2||r.expiryTick>1000)throw Error("unsupported synthetic TEST batch request");
 const valid={DRAFT:r.revision===0&&r.tick===0,SUBMITTED:r.revision===1&&r.tick>=1&&r.tick<r.expiryTick,IN_REVIEW:r.revision===2&&r.tick>=2&&r.tick<r.expiryTick,CANCELLED:r.revision>=1&&r.tick>=r.revision&&r.tick<r.expiryTick,EXPIRED:r.revision>=1&&r.tick>=r.expiryTick&&r.tick>=r.revision,CLOSED_NO_ACTION:r.revision===3&&r.tick>=3&&r.tick<r.expiryTick};
 if(!valid[r.status])throw Error("synthetic TEST batch state mismatch");
}
export function parseTestBatchSDKView(raw){
 if(typeof raw!=="string"||raw.length<1||raw.length>4096)throw Error("TEST batch envelope size invalid");
 let x;try{x=JSON.parse(raw)}catch{throw Error("TEST batch envelope JSON invalid")}
 const env=["core","walletRegistered","walletStorageVersion","relationship"], core=["scope","storageVersion","commitHash","count","recordId","request","authority","rolloutStatus"];
 const separators=(raw.match(/"(?:[^"\\]|\\.)*"\s*:/g)||[]).length;
 if(separators!==21||!exact(x,env)||!exact(x.core,core))throw Error("TEST batch envelope shape invalid");
 const c=x.core;
 if(c.scope!=="PQC06-LOCAL-REQUEST-PROCESSOR-NOT-A-CHAIN"||!Number.isSafeInteger(c.storageVersion)||c.storageVersion<1||!/^[0-9a-f]{64}$/.test(c.commitHash)||/^0+$/.test(c.commitHash)||!Number.isInteger(c.count)||c.count<1||c.count>10000||typeof c.recordId!=="string"||!/^pqc06-test-request-[0-9]{8}$/.test(c.recordId)||c.authority!=="NO_AUTHORIZATION"||c.rolloutStatus!=="MAINNET_NO_GO"||x.walletRegistered!==false||x.walletStorageVersion!==c.storageVersion||x.relationship!=="SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK")throw Error("TEST batch checkpoint mismatch");
 requireRequest(c.request);
 return Object.freeze({count:c.count,recordId:c.recordId,request:Object.freeze({...c.request}),storageVersion:c.storageVersion,commitHash:c.commitHash});
}
