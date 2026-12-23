// End-to-end handoff from real offline Core TEST DB -> PQC SDK -> lqcd CLI -> client parser.
import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {join} from "node:path";
import {localWalletState,bindLocalWalletState} from "./local-wallet-state.mjs";
import {recoveryRequestState,bindRecoveryRequestState} from "./recovery-request-state.mjs";

const dir=process.env.LQC_CORE_SDK_CLI_CLIENT_E2E_DIR;
function documentDouble(ids){
 const elements=Object.fromEntries(ids.map(id=>{const listeners=new Map();return [id,{value:"",textContent:"",dataset:{},files:[],addEventListener(name,fn){listeners.set(name,fn);},dispatch(name){return listeners.get(name)({preventDefault(){}});}}];}));
 return {elements,getElementById(id){return elements[id];}};
}
test("actual Core TEST SDK and receipt-pinned CLI outputs reach independent client views",{skip:!dir},()=>{
 const read=name=>readFileSync(join(dir,name),"utf8");
 const registration=JSON.parse(read("wallet-registration-cli.json"));
 const rotation=JSON.parse(read("wallet-rotation-cli.json"));
 const registrationView=localWalletState(JSON.stringify(registration));
 const rotationView=localWalletState(JSON.stringify(rotation));
 const walletIDs=["localwallet-json","localwallet-status","localwallet-form","localwallet-clear","localwallet-file","localwallet-storage-version","localwallet-registered","localwallet-disposition","localwallet-rollout"];
 const walletDoc=documentDouble(walletIDs),walletScreen=bindLocalWalletState(walletDoc);
 assert.equal(registrationView.kind,"ready");
 assert.equal(rotationView.kind,"ready");
 assert.equal(registrationView.raw.scope,"PQC06-CORE-TEST-DB-WALLET-OBSERVATION");
 assert.equal(registrationView.raw.storageVersion,2);
 assert.equal(registrationView.raw.keyVersion,1);
 assert.equal(rotationView.raw.storageVersion,3);
 assert.equal(rotationView.raw.keyVersion,2);
 assert.equal(rotationView.raw.registrationSequence,2);
 assert.notEqual(registrationView.raw.publicKeySha256,rotationView.raw.publicKeySha256);
 assert.match(rotationView.data.registered,/키 버전 2/);
 walletScreen.load(JSON.stringify(registration));
 assert.equal(walletDoc.elements["localwallet-storage-version"].textContent,"2");
 assert.match(walletDoc.elements["localwallet-registered"].textContent,/키 버전 1/);
 walletScreen.load(JSON.stringify(rotation));
 assert.equal(walletDoc.elements["localwallet-storage-version"].textContent,"3");
 assert.match(walletDoc.elements["localwallet-registered"].textContent,/키 버전 2/);
 const states=[
  ["in_review","IN_REVIEW","검토 중 (TEST)",3],
  ["closed_no_action","CLOSED_NO_ACTION","조치 없이 종료",4],
  ["cancelled","CANCELLED","취소",4],
  ["expired","EXPIRED","만료",4]
 ];
 for(const [file,status,label,version] of states){
  const raw=read(`request-${file}-cli.json`),request=JSON.parse(raw),view=recoveryRequestState(raw);
  const requestIDs=["requeststate-json","requeststate-status","requeststate-form","requeststate-clear","requeststate-file","requeststate-status-value","requeststate-revision","requeststate-tick","requeststate-expiry","requeststate-authority","requeststate-rollout"];
  const requestDoc=documentDouble(requestIDs),requestScreen=bindRecoveryRequestState(requestDoc);
  assert.equal(view.kind,"ready",`${status} output should parse`);
  assert.equal(request.core.request.status,status);
  assert.equal(request.core.request.revision,status==="IN_REVIEW"?2:3);
  assert.equal(request.core.storageVersion,version);
  assert.equal(request.walletStorageVersion,version);
  assert.equal(view.data.status,label,`${status} should be shown accurately`);
  requestScreen.load(raw);
  assert.equal(requestDoc.elements["requeststate-status-value"].textContent,label);
  assert.equal(requestDoc.elements["requeststate-revision"].textContent,String(request.core.request.revision));
  assert.equal(requestDoc.elements["requeststate-expiry"].textContent,String(request.core.request.expiryTick));
  assert.equal(view.raw.requestId,"fixture-request-0001");
  assert.equal(request.relationship,"SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK");
  assert.equal(request.walletRegistered,false);
  assert.equal(recoveryRequestState(JSON.stringify({...request,walletRegistered:true})).kind,"unavailable");
  assert.equal(Object.hasOwn(request,"account"),false);
  assert.equal(Object.hasOwn(request,"authorization"),false);
 }
 for(const value of [registration,rotation]){
  assert.equal(Object.hasOwn(value,"account"),false);
  assert.equal(Object.hasOwn(value,"authorization"),false);
 }
 assert.equal(localWalletState(JSON.stringify({...rotation,keyVersion:0})).kind,"unavailable");
});
