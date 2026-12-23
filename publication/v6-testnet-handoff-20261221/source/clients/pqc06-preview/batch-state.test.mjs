import test from 'node:test';
import assert from 'node:assert/strict';
import {parseTestBatchSDKView} from './batch-state.mjs';

const request={schema:'PQC06-TEST-REQUEST-STATE-V1',scope:'PQC06-SYNTHETIC-REQUEST-QUEUE-NOT-A-CHAIN',requestId:'fixture-request-0001',status:'SUBMITTED',revision:1,tick:1,expiryTick:100,authority:'NO_AUTHORIZATION',rolloutStatus:'MAINNET_NO_GO'};
const view={core:{scope:'PQC06-LOCAL-REQUEST-PROCESSOR-NOT-A-CHAIN',storageVersion:4,commitHash:'a'.repeat(64),count:10000,recordId:'pqc06-test-request-00010000',request,authority:'NO_AUTHORIZATION',rolloutStatus:'MAINNET_NO_GO'},walletRegistered:false,walletStorageVersion:4,relationship:'SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK'};
test('parses a complete Core and SDK batch observation at the exact checkpoint',()=>{const parsed=parseTestBatchSDKView(JSON.stringify(view));assert.equal(parsed.count,10000);assert.equal(parsed.request.status,'SUBMITTED');assert(Object.isFrozen(parsed));});
test('rejects checkpoint, authorization, and record count mismatches',()=>{for(const x of [{...view,walletRegistered:true},{...view,walletStorageVersion:3},{...view,core:{...view.core,count:10001}},{...view,core:{...view.core,commitHash:'0'.repeat(64)}}])assert.throws(()=>parseTestBatchSDKView(JSON.stringify(x)));});
test('rejects an invalid transition state and duplicate object fields',()=>{assert.throws(()=>parseTestBatchSDKView(JSON.stringify({...view,core:{...view.core,request:{...request,status:'IN_REVIEW'}}})));assert.throws(()=>parseTestBatchSDKView(JSON.stringify(view).replace('"count":10000','"count":1,"count":10000')));});
test('rejects oversized client data',()=>assert.throws(()=>parseTestBatchSDKView(' '.repeat(4097))));
