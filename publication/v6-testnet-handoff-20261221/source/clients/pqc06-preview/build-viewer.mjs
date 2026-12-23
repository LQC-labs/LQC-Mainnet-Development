// Build a self-contained browser document from the actual tested module.
// No packages or network access are required.
import { readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
const read = name => readFileSync(new URL(name, import.meta.url), "utf8");
const viewSource = read("./continuity-view.mjs").replace('import {validateLocalContinuityRecords} from "./continuity.mjs";', "");
const replaySource = read("./archived-replay-view.mjs").replace('import {validateLocalContinuityRecords} from "./continuity.mjs";', "");
const localWalletSource = read("./local-wallet-state.mjs").replace('import {bindLocalDataForm} from "./client.mjs";', "");
const localWalletSample = read("./testdata/local-wallet-state/observation.json");
const requestStateSource = read("./recovery-request-state.mjs").replace('import {bindLocalDataForm} from "./client.mjs";', "");
const requestStateSamples = JSON.parse(read("./testdata/recovery-request-state/views.json"));
const requestStateSDKOutputs = JSON.parse(read("./testdata/recovery-request-state/sdk-output-envelopes.json"));
const diagnosticSource = read("./recovery-diagnostic.mjs").replace('import {bindLocalDataForm} from "./client.mjs";', "");
const recoveryConsistencySource = read("./recovery-consistency.mjs").replace('import {parseRecoveryDiagnostic} from "./recovery-diagnostic.mjs";', "").replace('import {parseRecoveryRequestState} from "./recovery-request-state.mjs";', "");
const recoveryReportSource = read("./recovery-continuity-report.mjs").replace('import {bindLocalDataForm} from "./client.mjs";', "").replace('import {compareRecoverySourceContinuity} from "./recovery-consistency.mjs";', "");
const reportPairSource = read("./recovery-report-comparison.mjs").replace('import {bindLocalDataForm} from "./client.mjs";', "").replace('import {recoveryContinuityReport,recoveryReportInRange,readRecoveryReportFile,recoveryReportSeparators,recoveryReportTextInRange,readRecoveryReportTextFile} from "./recovery-continuity-report.mjs";', "");
const receiptViewSource = read("./recovery-report-receipt-view.mjs").replace('import {readRecoveryReportTextFile,recoveryReportSeparators} from "./recovery-continuity-report.mjs";', "").replace('import {recoveryReportBundleState,exportRecoveryReportComparison} from "./recovery-report-comparison.mjs";', "");
const batchViewSource = read("./recovery-report-batch-view.mjs").replace('import {readRecoveryReportTextFile} from "./recovery-continuity-report.mjs";', "").replace('import {checkRecoveryReportReceiptFiles} from "./recovery-report-receipt-view.mjs";', "");
const restoreSetViewSource = read("./recovery-report-restore-set-view.mjs").replace('import {readRecoveryReportTextFile,recoveryContinuityReport} from "./recovery-continuity-report.mjs";', "").replace('import {exportRecoveryReportBundle} from "./recovery-report-comparison.mjs";', "").replace('import {exportRecoveryReportBatchFiles} from "./recovery-report-batch-view.mjs";', "");
const moduleSource = [read("./client.mjs"), read("./continuity.mjs"), viewSource, replaySource, localWalletSource, requestStateSource, diagnosticSource, recoveryConsistencySource, recoveryReportSource, reportPairSource, receiptViewSource, batchViewSource, restoreSetViewSource].join("\n").replaceAll(/\bexport\s+(?=(?:const|function|async function)\s)/g, "");
const continuityRecords = read("./testdata/persistent-continuity/observations.json");
const archivedReplayRecords = read("./testdata/archived-replay/replay-observations.json");
const fixtures = JSON.parse(read("./testdata/actual-go-displays.json"));
const observations = {
  registered: JSON.parse(read("./testdata/wallet-observation/observation-registered-metadata.json")),
  unregistered: JSON.parse(read("./testdata/wallet-observation/observation-unregistered.json")),
};
const nativeSample = read("./testdata/native-asset/dual-test-mixed.json");
const persistentSample = read("./testdata/persistent-observation/reopened.json");
const persistentOriginal = read("./testdata/persistent-observation/created.json");
const script = moduleSource + "\n" +
  "const samples = " + JSON.stringify({
    normal: fixtures["TestPQC06DisplayFromSyntheticQuery/fixture"],
    large: fixtures["TestPQC06DisplayDecimalPrecision/largest_supported"],
  }) + ";\n" +
  "const controller = bindPreviewForm(document);\n"+
  "document.getElementById('sample-normal').addEventListener('click',()=>controller.load(JSON.stringify(samples.normal,null,2)));\n"+
  "document.getElementById('sample-large').addEventListener('click',()=>controller.load(JSON.stringify(samples.large,null,2)));\n" +
  "const observationSamples = " + JSON.stringify(observations) + ";\n" +
  "const observationController = bindWalletObservationForm(document);\n" +
  "document.getElementById('sample-registered').addEventListener('click',()=>observationController.load(JSON.stringify(observationSamples.registered,null,2)));\n" +
  "document.getElementById('sample-unregistered').addEventListener('click',()=>observationController.load(JSON.stringify(observationSamples.unregistered,null,2)));\n" +
  "const persistentController = bindPersistentObservationForm(document);\n" +
  "const persistentSample = " + JSON.stringify(persistentSample) + ";\n" +
  "document.getElementById('sample-persistent').addEventListener('click',()=>persistentController.load(persistentSample));\n" +
  "const compareController = bindPersistentComparison(document);\n" +
  "const persistentOriginal = " + JSON.stringify(persistentOriginal) + ";\n" +
  "document.getElementById('sample-compare').addEventListener('click',()=>compareController.loadPair(persistentOriginal,persistentSample));\n"+ 
  "const nativeController = bindNativeTestAmountForm(document);\n"+
  "const nativeSample = "+JSON.stringify(nativeSample)+";\n"+
  "document.getElementById('sample-native').addEventListener('click',()=>nativeController.load(nativeSample));\n"+
  "const continuityController = bindContinuityForm(document);\n"+
  "const continuityRecords = "+ JSON.stringify(continuityRecords)+";\n"+
  "document.getElementById('sample-continuity').addEventListener('click',()=>continuityController.load(continuityRecords));\n"+
  "const replayController = bindArchivedReplayForm(document);\n"+
  "const archivedReplayRecords = "+JSON.stringify(archivedReplayRecords)+";\n"+
  "document.getElementById('sample-replay').addEventListener('click',()=>replayController.loadPair(continuityRecords,archivedReplayRecords));\n"+
  "const localWalletController = bindLocalWalletState(document);\n"+
  "const localWalletSample = "+JSON.stringify(localWalletSample)+";\n"+
  "document.getElementById('sample-localwallet').addEventListener('click',()=>localWalletController.load(localWalletSample));\n"+
  "const requestStateController = bindRecoveryRequestState(document);\n"+
  "const requestStateSamples = "+JSON.stringify(requestStateSamples)+";\n"+
  "const requestStateSDKOutputs = "+JSON.stringify(requestStateSDKOutputs)+";\n"+
  "document.getElementById('sample-requeststate').addEventListener('click',()=>requestStateController.load(JSON.stringify(requestStateSDKOutputs[2])));\n"+
  "bindRecoveryDiagnostic(document);\n"+
  "bindRecoveryConsistency(document);\n"+
  "bindRecoveryContinuityReport(document);\n"+
  "bindRecoveryReportComparison(document);\n" +
  "bindRecoveryReportBundle(document);\n"+
  "bindRecoveryReportReceiptView(document);\n"+
  "bindRecoveryReportBatchView(document);\n"+
  "bindRecoveryRestoreSetView(document);\n";
const css = read("./viewer.css");
if (/<\/script/i.test(script) || /<\/style/i.test(css)) throw new Error("Unsafe build content");
const hash = text => createHash("sha256").update(text).digest("base64");
const csp = "default-src 'none'; script-src 'sha256-"+hash(script)+"'; style-src 'sha256-"+hash(css)+"'; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'";
const html = `<!doctype html>
<html lang="ko"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="${csp}">
<title>LQC PQC-06 TEST 조회 미리보기</title><style>${css}</style></head>
<body><main><header><div class="brand">LQC MAINNET DEVELOPMENT</div>
<h1>양자저항 TEST 지갑 조회</h1><p>Core와 PQC SDK의 격리 TEST 출력을 읽기 전용으로 표시합니다.</p>
<div class="boundary"><strong>MAINNET NO-GO</strong> · 실제 지갑, 복구 승인, 거래 또는 네트워크 연결 기능은 없습니다.</div></header>
<section class="panel" aria-labelledby="native-title"><h2 id="native-title">Core TEST 네이티브 자산 표시</h2>
<p>Core의 로컬 금액 변환 출력만 표시합니다. 실제 잔액 또는 거래 정보가 아닙니다.</p>
<dl class="native-values"><div><dt>표시 금액</dt><dd id="native-amount">—</dd></div><div><dt>정확한 원시 단위</dt><dd id="native-units">—</dd></div><div><dt>소수 자릿수</dt><dd id="native-decimals">—</dd></div><div class="native-network"><dt>격리 TEST 프로필</dt><dd id="native-network">—</dd></div></dl>
<p id="native-status" role="status" aria-live="polite">Core TEST 자산 표시 JSON을 불러오세요.</p>
<form id="native-form"><label for="native-file">Core TEST 자산 표시 JSON 파일</label><input id="native-file" type="file" accept=".json,application/json"><label for="native-json">또는 Core 출력 JSON</label><textarea id="native-json" spellcheck="false" maxlength="4096" placeholder="Core의 TEST 자산 표시 JSON을 붙여 넣으세요."></textarea><div class="actions"><button class="primary" type="submit">금액 표시</button><button type="button" id="sample-native">실제 Core TEST 예시</button><button type="button" id="native-clear">지우기</button></div></form>
</section>
<section class="panel" aria-labelledby="result-title"><h2 id="result-title">기존 키 조회 미리보기</h2>
<dl><div><dt>합성 조회 높이</dt><dd id="preview-height">—</dd></div>
<div><dt>키 버전</dt><dd id="preview-version">—</dd></div>
<div><dt>등록 순번</dt><dd id="preview-sequence">—</dd></div></dl>
<p id="preview-status" role="status" aria-live="polite">TEST 조회 데이터를 불러오세요.</p></section>
<section class="panel"><h2>TEST 데이터 불러오기</h2>
<form id="preview-form"><label for="preview-file">SDK에서 내보낸 TEST JSON 파일</label><input id="preview-file" type="file" accept=".json,application/json"><label for="preview-json">또는 SDK 표시 JSON</label><textarea id="preview-json" spellcheck="false" maxlength="4096" placeholder="PQC-06 TEST 표시 JSON을 붙여 넣으세요."></textarea>
<div class="actions"><button class="primary" type="submit">조회 표시</button><button type="button" id="preview-clear">지우기</button><button type="button" id="sample-normal">실제 TEST 예시</button><button type="button" id="sample-large">최대 범위 예시</button></div></form></section>
<section class="panel" aria-labelledby="observation-title"><h2 id="observation-title">TEST 지갑 상태 관찰</h2>
<dl class="observation-values"><div><dt>등록 상태</dt><dd id="observation-registered">—</dd></div><div><dt>합성 조회 높이</dt><dd id="observation-height">—</dd></div><div><dt>키 버전</dt><dd id="observation-version">—</dd></div><div><dt>등록 순번</dt><dd id="observation-sequence">—</dd></div><div><dt>일관성 표시</dt><dd id="observation-consistency">—</dd></div></dl>
<p id="observation-status" role="status" aria-live="polite">합성 TEST 지갑 관찰 파일을 불러오세요.</p>
<form id="observation-form"><label for="observation-file">SDK 합성 관찰 JSON 파일</label><input id="observation-file" type="file" accept=".json,application/json"><label for="observation-json">또는 합성 관찰 JSON</label><textarea id="observation-json" spellcheck="false" maxlength="4096" placeholder="SDK 관찰 JSON을 붙여 넣으세요."></textarea><div class="actions"><button class="primary" type="submit">관찰 표시</button><button type="button" id="observation-clear">지우기</button><button type="button" id="sample-registered">등록 예시</button><button type="button" id="sample-unregistered">미등록 예시</button></div></form></section>
<section class="panel" aria-labelledby="localwallet-title"><h2 id="localwallet-title">Core · PQC SDK 로컬 지갑 조회</h2>
<p>Core의 빈 메모리 TEST 저장소를 SDK가 조회한 기록입니다. 블록 높이, 현재 지갑 등록 정보 또는 복구 요청 결과가 아닙니다.</p>
<dl><div><dt>저장 버전</dt><dd id="localwallet-storage-version">—</dd></div><div><dt>기록된 등록 상태</dt><dd id="localwallet-registered">—</dd></div><div><dt>처리 범위</dt><dd id="localwallet-disposition">—</dd></div><div><dt>출시 상태</dt><dd id="localwallet-rollout">—</dd></div></dl>
<p id="localwallet-status" role="status" aria-live="polite">Core와 PQC SDK의 로컬 관찰 JSON을 불러오세요.</p>
<form id="localwallet-form"><label for="localwallet-file">Core SDK 로컬 관찰 JSON 파일</label><input id="localwallet-file" type="file" accept=".json,application/json">
<label for="localwallet-json">또는 로컬 관찰 JSON</label><textarea id="localwallet-json" spellcheck="false" maxlength="4096" placeholder="Core TEST 관찰 JSON을 붙여 넣으세요."></textarea>
<div class="actions"><button class="primary" type="submit">관찰 표시</button><button type="button" id="sample-localwallet">실제 로컬 TEST 예시</button><button type="button" id="localwallet-clear">지우기</button></div></form>
</section>
<section class="panel" aria-labelledby="requeststate-title"><h2 id="requeststate-title">복구 요청 상태 모형 (격리 TEST)</h2>
<p>Go TEST 상태 모델의 출력 기록을 표시합니다. 실제 지갑 복구 신청·승인·실행과 연결되어 있지 않습니다.</p>
<dl><div><dt>기록 상태</dt><dd id="requeststate-status-value">—</dd></div><div><dt>기록 순번</dt><dd id="requeststate-revision">—</dd></div><div><dt>TEST 진행값</dt><dd id="requeststate-tick">—</dd></div><div><dt>TEST 만료값</dt><dd id="requeststate-expiry">—</dd></div><div><dt>복구 권한</dt><dd id="requeststate-authority">—</dd></div><div><dt>출시 상태</dt><dd id="requeststate-rollout">—</dd></div></dl>
<p id="requeststate-status" role="status" aria-live="polite">격리 TEST 요청 상태 기록을 불러오세요.</p>
<form id="requeststate-form"><label for="requeststate-file">Go SDK TEST 출력 JSON 파일 또는 Go SDK 전체 출력 / 상태 기록 JSON</label><input id="requeststate-file" type="file" accept=".json,application/json">
<label for="requeststate-json">또는 Go SDK 전체 출력 / 상태 기록 JSON</label><textarea id="requeststate-json" spellcheck="false" maxlength="4096"></textarea>
<div class="actions"><button class="primary" type="submit">기록 표시</button><button type="button" id="sample-requeststate">Go TEST 검토 중 예시</button><button type="button" id="requeststate-clear">지우기</button></div></form>
</section>
<section class="panel" aria-labelledby="recoverydiag-title"><h2 id="recoverydiag-title">복구 진단 기록 (격리 TEST)</h2>
<p>제공된 Core·SDK 진단 기록만 표시합니다. 파일 진위 검증이나 실제 DB 복구 기능은 없습니다.</p>
<dl><div><dt>작업</dt><dd id="recoverydiag-operation">—</dd></div><div><dt>결과</dt><dd id="recoverydiag-result">—</dd></div><div><dt>진단 단계</dt><dd id="recoverydiag-stage">—</dd></div><div><dt>저장 버전</dt><dd id="recoverydiag-version">—</dd></div><div><dt>커밋 해시</dt><dd id="recoverydiag-hash">—</dd></div><div><dt>복구 권한</dt><dd id="recoverydiag-authority">—</dd></div><div><dt>출시 상태</dt><dd id="recoverydiag-rollout">—</dd></div></dl>
<p id="recoverydiag-status" role="status" aria-live="polite">격리 TEST 복구 진단 기록을 불러오세요.</p>
<form id="recoverydiag-form"><label for="recoverydiag-file">SDK TEST 진단 JSON 파일</label><input id="recoverydiag-file" type="file" accept=".json,application/json"><label for="recoverydiag-json">또는 TEST 진단 JSON</label><textarea id="recoverydiag-json" spellcheck="false" maxlength="4096"></textarea><div class="actions"><button class="primary" type="submit">진단 표시</button><button type="button" id="recoverydiag-clear">지우기</button></div></form>
</section>
<section class="panel" aria-labelledby="recoverycompare-title"><h2 id="recoverycompare-title">복원·재개방·SDK 요청 상태 대조 (격리 TEST)</h2>
<p>복원과 재개방 완료 기록, 동일 체크포인트의 전체 Core·SDK 조회 기록을 비교합니다. 실제 DB 검증이나 복구 승인이 아닙니다.</p>
<form id="recoverycompare-form">
<label for="recoverycompare-restore-file">백업 복원 진단 파일 (RESTORE)</label><input id="recoverycompare-restore-file" type="file" accept=".json,application/json"><label for="recoverycompare-restore-json">또는 복원 진단 JSON</label><textarea id="recoverycompare-restore-json" spellcheck="false" maxlength="4096"></textarea>
<label for="recoverycompare-reopen-file">복원 DB 재개방 진단 파일 (REOPEN)</label><input id="recoverycompare-reopen-file" type="file" accept=".json,application/json"><label for="recoverycompare-reopen-json">또는 재개방 진단 JSON</label><textarea id="recoverycompare-reopen-json" spellcheck="false" maxlength="4096"></textarea>
<label for="recoverycompare-sdk-file">Core·PQC SDK 전체 조회 파일</label><input id="recoverycompare-sdk-file" type="file" accept=".json,application/json"><label for="recoverycompare-sdk-json">또는 전체 SDK 조회 JSON</label><textarea id="recoverycompare-sdk-json" spellcheck="false" maxlength="4096"></textarea>
<details><summary>원본 DB 연속성 추가 대조 (선택)</summary>
<p>백업 전 원본, 복원 DB 재개방, 복원 후 원본의 전체 SDK 조회 기록 세 가지를 모두 입력하면 요청 상태의 각 필드도 함께 대조합니다.</p>
<label for="recoverycompare-sourceBefore-file">백업 전 원본 SDK 조회 파일</label><input id="recoverycompare-sourceBefore-file" type="file" accept=".json,application/json"><label for="recoverycompare-sourceBefore-json">또는 백업 전 원본 SDK JSON</label><textarea id="recoverycompare-sourceBefore-json" spellcheck="false" maxlength="4096"></textarea>
<label for="recoverycompare-reopenedSDK-file">복원 DB 재개방 SDK 조회 파일</label><input id="recoverycompare-reopenedSDK-file" type="file" accept=".json,application/json"><label for="recoverycompare-reopenedSDK-json">또는 복원 DB 재개방 SDK JSON</label><textarea id="recoverycompare-reopenedSDK-json" spellcheck="false" maxlength="4096"></textarea>
<label for="recoverycompare-sourceAfter-file">복원 후 원본 SDK 조회 파일</label><input id="recoverycompare-sourceAfter-file" type="file" accept=".json,application/json"><label for="recoverycompare-sourceAfter-json">또는 복원 후 원본 SDK JSON</label><textarea id="recoverycompare-sourceAfter-json" spellcheck="false" maxlength="4096"></textarea>
</details><div class="actions"><button class="primary" type="submit">기록 대조</button><button type="button" id="recoverycompare-clear">지우기</button></div></form>
<p id="recoverycompare-status" role="status" aria-live="polite">복원·재개방·Core SDK 조회 기록을 각각 불러오세요.</p>
<dl><div><dt>저장 버전 대조</dt><dd id="recoverycompare-versionCheck">—</dd></div><div><dt>커밋 해시 대조</dt><dd id="recoverycompare-hashCheck">—</dd></div><div><dt>원본 연속성 대조</dt><dd id="recoverycompare-sourceCheck">—</dd></div><div><dt>요청 상태</dt><dd id="recoverycompare-status-value">—</dd></div><div><dt>기록 순번</dt><dd id="recoverycompare-revision">—</dd></div><div><dt>공통 저장 버전</dt><dd id="recoverycompare-version">—</dd></div><div><dt>공통 커밋 해시</dt><dd id="recoverycompare-hash">—</dd></div></dl>
</section>
<section class="panel" aria-labelledby="recoveryreport-title"><h2 id="recoveryreport-title">원본 연속성 통합 보고서 (격리 TEST)</h2>
<p>Go SDK에서 내보낸 단일 JSON 보고서의 6개 기록을 다시 대조합니다. 실제 DB 검증이나 복구 기능은 없습니다.</p>
<dl><div><dt>연속성 대조</dt><dd id="recoveryreport-source-check">—</dd></div><div><dt>요청 상태</dt><dd id="recoveryreport-status-value">—</dd></div><div><dt>기록 순번</dt><dd id="recoveryreport-revision">—</dd></div><div><dt>저장 버전</dt><dd id="recoveryreport-version">—</dd></div><div><dt>커밋 해시</dt><dd id="recoveryreport-hash">—</dd></div><div><dt>복구 권한</dt><dd id="recoveryreport-authority">—</dd></div><div><dt>출시 상태</dt><dd id="recoveryreport-rollout">—</dd></div></dl>
<p id="recoveryreport-status" role="status" aria-live="polite">격리 TEST 연속성 보고서를 불러오세요.</p>
<form id="recoveryreport-form"><label for="recoveryreport-file">Go SDK TEST 연속성 보고서 JSON 파일</label><input id="recoveryreport-file" type="file" accept=".json,application/json"><label for="recoveryreport-json">또는 보고서 JSON</label><textarea id="recoveryreport-json" spellcheck="false" maxlength="16384"></textarea><div class="actions"><button class="primary" type="submit">보고서 표시</button><button type="button" id="recoveryreport-clear">지우기</button></div></form>
</section>
<section class="panel" aria-labelledby="reportpair-title"><h2 id="reportpair-title">TEST 연속성 보고서 두 개 비교</h2>
<p>각 보고서의 내부 일치를 확인한 후 저장 버전·해시·요청 상태를 나란히 표시합니다. 실제 시간 순서나 운영 상태를 판단하지 않습니다.</p>
<p id="reportpair-status" role="status" aria-live="polite">두 TEST 보고서를 입력하세요.</p>
<dl class="reportpair-values"><div><dt>왼쪽 요청 상태</dt><dd id="reportpair-leftStatus">—</dd></div><div><dt>오른쪽 요청 상태</dt><dd id="reportpair-rightStatus">—</dd></div>
<div><dt>왼쪽 저장 버전</dt><dd id="reportpair-leftVersion">—</dd></div><div><dt>오른쪽 저장 버전</dt><dd id="reportpair-rightVersion">—</dd></div>
<div><dt>왼쪽 기록 tick</dt><dd id="reportpair-leftTick">—</dd></div><div><dt>오른쪽 기록 tick</dt><dd id="reportpair-rightTick">—</dd></div>
<div><dt>왼쪽 만료 tick</dt><dd id="reportpair-leftExpiry">—</dd></div><div><dt>오른쪽 만료 tick</dt><dd id="reportpair-rightExpiry">—</dd></div>
<div><dt>왼쪽 커밋 해시</dt><dd id="reportpair-leftHash">—</dd></div><div><dt>오른쪽 커밋 해시</dt><dd id="reportpair-rightHash">—</dd></div>
<div><dt>저장 버전 비교</dt><dd id="reportpair-versionCheck">—</dd></div><div><dt>해시 비교</dt><dd id="reportpair-hashCheck">—</dd></div><div><dt>전체 요청 필드 비교</dt><dd id="reportpair-requestCheck">—</dd></div></dl>
<form id="reportpair-form"><div class="comparison-files"><div><label for="reportpair-left-file">왼쪽 TEST JSON 파일</label><input id="reportpair-left-file" type="file" accept=".json,application/json"><label for="reportpair-left-json">또는 왼쪽 보고서 JSON</label><textarea id="reportpair-left-json" spellcheck="false" maxlength="16384"></textarea></div>
<div><label for="reportpair-right-file">오른쪽 TEST JSON 파일</label><input id="reportpair-right-file" type="file" accept=".json,application/json"><label for="reportpair-right-json">또는 오른쪽 보고서 JSON</label><textarea id="reportpair-right-json" spellcheck="false" maxlength="16384"></textarea></div></div>
<div class="actions"><button class="primary" type="submit">보고서 대조</button><button type="button" id="reportpair-clear">지우기</button></div></form>
<label for="reportpair-export-json">비교 결과 JSON</label><textarea id="reportpair-export-json" readonly spellcheck="false" aria-describedby="reportpair-status"></textarea>
<div class="actions"><a id="reportpair-export-download" download="LQC-PQC06-TEST-Report-Comparison.json" hidden>비교 결과 JSON 파일 저장</a><a id="reportpair-bundle-download" download="LQC-PQC06-TEST-Report-Comparison-Bundle.json" hidden>두 입력 보고서 포함 TEST 묶음 저장</a></div>
<label for="reportpair-verify-file">저장된 SDK 호환 비교 결과 JSON 파일</label><input id="reportpair-verify-file" type="file" accept=".json,application/json">
<label for="reportpair-verify-json">또는 비교 결과 JSON 입력</label><textarea id="reportpair-verify-json" maxlength="16384" spellcheck="false"></textarea>
<div class="actions"><button type="button" id="reportpair-verify">공급된 결과 대조</button></div><p id="reportpair-verify-status" role="status" aria-live="polite"></p>
</section>
<section class="panel" aria-labelledby="reportbundle-title"><h2 id="reportbundle-title">저장된 TEST 보고서 묶음 대조</h2>
<p>묶음은 두 입력 보고서의 JSON 텍스트와 계산 결과를 포함합니다. 외부 진위·실제 DB·권한을 확인하지 않습니다.</p>
<p id="reportbundle-status" role="status" aria-live="polite">TEST 비교 묶음을 불러오세요.</p>
<dl><div><dt>비교 유형</dt><dd id="reportbundle-kind">—</dd></div><div><dt>왼쪽 요청 상태</dt><dd id="reportbundle-left-status">—</dd></div><div><dt>오른쪽 요청 상태</dt><dd id="reportbundle-right-status">—</dd></div>
<div><dt>왼쪽 저장 버전</dt><dd id="reportbundle-left-version">—</dd></div><div><dt>오른쪽 저장 버전</dt><dd id="reportbundle-right-version">—</dd></div>
<div><dt>왼쪽 커밋 해시</dt><dd id="reportbundle-left-hash">—</dd></div><div><dt>오른쪽 커밋 해시</dt><dd id="reportbundle-right-hash">—</dd></div>
<div><dt>복구 권한</dt><dd id="reportbundle-authority">—</dd></div><div><dt>출시 상태</dt><dd id="reportbundle-rollout">—</dd></div></dl>
<form id="reportbundle-form"><label for="reportbundle-file">TEST 묶음 JSON 파일</label><input id="reportbundle-file" type="file" accept=".json,application/json">
<label for="reportbundle-json">또는 묶음 JSON 입력</label><textarea id="reportbundle-json" maxlength="73728" spellcheck="false"></textarea>
<div class="actions"><button class="primary" type="submit">묶음 대조</button><button type="button" id="reportbundle-clear">지우기</button></div></form>
</section>
<section class="panel" aria-labelledby="reportreceipt-title"><h2 id="reportreceipt-title">TEST 비교 묶음 파일 무결성 검증</h2>
<p>별도로 보관한 기준 영수증과 파일 바이트 및 비교 결과를 대조합니다. 외부 진위·작성자·복구 권한 확인은 아닙니다.</p>
<p id="reportreceipt-status" role="status" aria-live="polite">TEST 묶음과 별도 기준 영수증을 선택하세요.</p>
<dl><div><dt>SHA-256</dt><dd id="reportreceipt-sha">—</dd></div><div><dt>파일 크기 (바이트)</dt><dd id="reportreceipt-bytes">—</dd></div><div><dt>비교 유형</dt><dd id="reportreceipt-kind">—</dd></div>
<div><dt>왼쪽 요청 상태</dt><dd id="reportreceipt-left-status">—</dd></div><div><dt>오른쪽 요청 상태</dt><dd id="reportreceipt-right-status">—</dd></div>
<div><dt>복구 권한</dt><dd id="reportreceipt-authority">—</dd></div><div><dt>출시 상태</dt><dd id="reportreceipt-rollout">—</dd></div></dl>
<form id="reportreceipt-form"><label for="reportreceipt-bundle-file">TEST 비교 묶음 파일</label><input id="reportreceipt-bundle-file" type="file" accept=".json,application/json">
<label for="reportreceipt-reference-file">별도 기준 영수증 파일</label><input id="reportreceipt-reference-file" type="file" accept=".json,application/json">
<div class="actions"><button class="primary" type="submit">무결성 검증</button><button type="button" id="reportreceipt-clear">지우기</button></div></form></section>
<section class="panel" aria-labelledby="reportbatch-title"><h2 id="reportbatch-title">TEST 일괄 기록 생성·재검증</h2>
<p>두 파일 목록의 같은 위치가 한 쌍입니다. 아래 순서에서 묶음과 영수증이 같은 위치에 오도록 조정하세요. 최대 64쌍으로 새 기록을 만들거나 기존 기록과 비교합니다.</p>
<p id="reportbatch-status" role="status" aria-live="polite">TEST 묶음과 영수증을 선택하세요. 재검증에는 저장 기록도 필요합니다.</p>
<dl><div><dt>검증된 쌍</dt><dd id="reportbatch-pairs">—</dd></div><div><dt>총 묶음 바이트</dt><dd id="reportbatch-bytes">—</dd></div><div><dt>일치</dt><dd id="reportbatch-matched">—</dd></div><div><dt>같은 버전·다른 내용</dt><dd id="reportbatch-same-version-different">—</dd></div><div><dt>다른 버전</dt><dd id="reportbatch-different-version">—</dd></div><div><dt>권한</dt><dd id="reportbatch-authority">—</dd></div><div><dt>출시 상태</dt><dd id="reportbatch-rollout">—</dd></div></dl>
<form id="reportbatch-form"><label for="reportbatch-bundles">TEST 묶음 파일 (1~64개)</label><input id="reportbatch-bundles" type="file" multiple accept=".json,application/json">
<label for="reportbatch-references">기준 영수증 파일 (같은 순서)</label><input id="reportbatch-references" type="file" multiple accept=".json,application/json">
<label for="reportbatch-record">저장된 일괄 기록 파일 (재검증용)</label><input id="reportbatch-record" type="file" accept=".json,application/json">
<label>선택된 쌍 순서</label><pre id="reportbatch-order">—</pre>
<label for="reportbatch-position">이동할 항목 번호</label><input id="reportbatch-position" type="text" inputmode="numeric" maxlength="2" value="1">
<div class="actions reportbatch-order-actions"><button type="button" id="reportbatch-bundle-up">묶음 ↑</button><button type="button" id="reportbatch-bundle-down">묶음 ↓</button><button type="button" id="reportbatch-reference-up">영수증 ↑</button><button type="button" id="reportbatch-reference-down">영수증 ↓</button><button type="button" id="reportbatch-reset-order">원래 순서로</button></div>
<p id="reportbatch-order-status" role="status" aria-live="polite">—</p>
<div class="actions"><button type="button" id="reportbatch-generate">새 TEST 기록 생성</button><button class="primary" type="submit">일괄 재검증</button><button type="button" id="reportbatch-clear">지우기</button></div>
<a id="reportbatch-download" download="LQC-PQC06-TEST-Batch-Record.json" hidden>생성된 TEST 기록 저장</a></form></section>
<section class="panel" aria-labelledby="restoreset-title"><h2 id="restoreset-title">TEST 단일 인계 파일 생성·재검증</h2>
<p>별도 배치 기준을 선택하고 복원 보고서 6개로 인계 파일을 생성하거나 기존 인계 파일을 재검증합니다. 36개 비교는 로컬에서 재계산합니다.</p>
<p id="restoreset-status" role="status" aria-live="polite">별도 배치 기준과 인계 파일 또는 복원 보고서 6개를 선택하세요.</p>
<dl><div><dt>복원 기록</dt><dd id="restoreset-reports">—</dd></div><div><dt>비교 조합</dt><dd id="restoreset-pairs">—</dd></div>
<div><dt>인계 파일 바이트</dt><dd id="restoreset-bytes">—</dd></div><div><dt>일치</dt><dd id="restoreset-matched">—</dd></div>
<div><dt>같은 버전·다른 내용</dt><dd id="restoreset-same-version-different">—</dd></div><div><dt>다른 버전</dt><dd id="restoreset-different-version">—</dd></div>
<div><dt>인계 파일 SHA-256</dt><dd id="restoreset-sha" class="hash-value">—</dd></div><div><dt>배치 기준 SHA-256</dt><dd id="restoreset-batch-sha" class="hash-value">—</dd></div>
<div><dt>저장 검증 기록 대조</dt><dd id="restoreset-summary-match">—</dd></div><div><dt>권한</dt><dd id="restoreset-authority">—</dd></div><div><dt>출시 상태</dt><dd id="restoreset-rollout">—</dd></div></dl>
<form id="restoreset-form"><label for="restoreset-file">TEST 단일 인계 파일</label><input id="restoreset-file" type="file" accept=".json,application/json">
<label for="restoreset-reference">별도 배치 기준 파일</label><input id="restoreset-reference" type="file" accept=".json,application/json">
<label for="restoreset-report-files">복원 보고서 6개 (새 파일 생성용)</label><input id="restoreset-report-files" type="file" multiple accept=".json,application/json">
<label for="restoreset-stored-summary">저장 검증 기록 (선택: 별도 대조용)</label><input id="restoreset-stored-summary" type="file" accept=".json,application/json">
<div class="actions"><button type="button" id="restoreset-generate">새 TEST 인계 파일 생성</button><button class="primary" type="submit">인계 파일 재검증</button><button type="button" id="restoreset-clear">지우기</button></div>
<a id="restoreset-download" download="LQC-PQC06-TEST-Restore-Set.json" hidden>생성된 TEST 인계 파일 저장</a>
<a id="restoreset-summary-download" download="LQC-PQC06-TEST-Restore-Set-Check.json" hidden>TEST 검증 기록 저장</a></form></section>
<section class="panel" aria-labelledby="persistent-title"><h2 id="persistent-title">빈 TEST 저장 체크포인트</h2>
<dl class="persistent-values"><div><dt>저장 버전 (블록 높이 아님)</dt><dd id="persistent-storage-version">—</dd></div><div><dt>등록 상태</dt><dd id="persistent-registered">—</dd></div>
<div><dt>키 버전</dt><dd id="persistent-version">—</dd></div><div><dt>등록 순번</dt><dd id="persistent-sequence">—</dd></div><div><dt>출시 상태</dt><dd id="persistent-rollout">—</dd></div><div class="persistent-hash"><dt>파일에 기록된 커밋 해시</dt><dd id="persistent-commit-hash">—</dd></div></dl>
<p id="persistent-status" role="status" aria-live="polite">빈 TEST 저장 관찰 파일을 불러오세요.</p>
<form id="persistent-form"><label for="persistent-file">Core 복원·SDK TEST 관찰 JSON 파일</label><input id="persistent-file" type="file" accept=".json,application/json"><label for="persistent-json">또는 관찰 JSON</label><textarea id="persistent-json" spellcheck="false" maxlength="4096" placeholder="빈 TEST 저장 관찰 JSON을 붙여 넣으세요."></textarea><div class="actions"><button class="primary" type="submit">저장 관찰 표시</button><button type="button" id="persistent-clear">지우기</button><button type="button" id="sample-persistent">복원 시험 예시</button></div></form></section>
<section class="panel" aria-labelledby="compare-title"><h2 id="compare-title">저장·복원 TEST 기록 비교</h2>
<p>같은 빈 TEST 저장 체크포인트의 원본 기록과 복원 기록을 비교합니다. 파일 진위나 실제 DB 상태의 검증은 아닙니다.</p>
<div class="comparison-files"><div><label for="compare-left-file">원본 TEST 관찰 파일</label><input id="compare-left-file" type="file" accept=".json,application/json"></div>
<div><label for="compare-right-file">복원 TEST 관찰 파일</label><input id="compare-right-file" type="file" accept=".json,application/json"></div></div>
<p id="compare-status" role="status" aria-live="polite">원본·복원 TEST 관찰 파일을 각각 선택하세요.</p>
<dl class="comparison-values"><div><dt>원본 파일에 기록된 해시</dt><dd id="compare-left-hash">—</dd></div><div><dt>복원 파일에 기록된 해시</dt><dd id="compare-right-hash">—</dd></div></dl>
<div class="actions"><button type="button" id="sample-compare">실제 TEST 예시 비교</button><button type="button" id="compare-clear">지우기</button></div></section>
<section class="panel" aria-labelledby="continuity-title"><h2 id="continuity-title">TEST 저장 상태 연속성</h2>
<p>실제 격리 시험에서 생성한 무해한 TEST 저장값 3개와 복구 기록을 비교합니다. 저장 버전은 블록 높이가 아닙니다.</p>
<dl class="continuity-metrics"><div><dt>저장 체크포인트</dt><dd id="continuity-count">—</dd></div><div><dt>일치 복구 기록</dt><dd id="continuity-recovery">—</dd></div><div><dt>관측 기록</dt><dd id="continuity-observations">—</dd></div></dl>
<p id="continuity-status" role="status" aria-live="polite">TEST 복구 기록을 불러오세요.</p>
<div class="continuity-table"><table><thead><tr><th scope="col">저장 버전</th><th scope="col">저장 시 해시</th><th scope="col">복구 시 해시</th><th scope="col">비교</th></tr></thead><tbody><tr><th scope="row">1</th><td id="continuity-stored-1">—</td><td id="continuity-restored-1">—</td><td id="continuity-match-1">—</td></tr><tr><th scope="row">2</th><td id="continuity-stored-2">—</td><td id="continuity-restored-2">—</td><td id="continuity-match-2">—</td></tr><tr><th scope="row">3</th><td id="continuity-stored-3">—</td><td id="continuity-restored-3">—</td><td id="continuity-match-3">—</td></tr></tbody></table></div>
<form id="continuity-form"><label for="continuity-file">Core·SDK 상태 연속성 TEST JSON 파일</label><input id="continuity-file" type="file" accept=".json,application/json"><label for="continuity-json">또는 관측 JSON</label><textarea id="continuity-json" spellcheck="false" maxlength="12000" placeholder="저장·복구 관측 6개가 담긴 JSON을 붙여 넣으세요."></textarea><div class="actions"><button class="primary" type="submit">기록 비교</button><button type="button" id="sample-continuity">실제 복구 TEST 예시</button><button type="button" id="continuity-clear">지우기</button></div></form>
</section>
<section class="panel" aria-labelledby="replay-title"><h2 id="replay-title">TEST 복구 재개방 기록 대조</h2>
<p>이전 Core·SDK의 저장·복구 6개 기록과 별도 재개방 시험의 4개 기록을 대조합니다. 합성 지갑 높이를 저장 버전이나 실제 지갑 복구 권한으로 해석하지 않습니다.</p>
<dl class="continuity-metrics"><div><dt>일치 항목</dt><dd id="replay-count">—</dd></div><div><dt>기록된 지갑 상태</dt><dd id="replay-observation">—</dd></div><div><dt>출시 상태</dt><dd id="replay-rollout">—</dd></div></dl>
<p id="replay-status" role="status" aria-live="polite">연속성 기록과 실제 재개방 관측 기록을 각각 선택하세요.</p>
<div class="continuity-table"><table><thead><tr><th scope="col">TEST 단계</th><th scope="col">연속성 기록 해시</th><th scope="col">재개방 관측 해시</th><th scope="col">대조</th></tr></thead><tbody><tr><th scope="row">저장 버전 1</th><td id="replay-reference-0">—</td><td id="replay-archive-0">—</td><td id="replay-match-0">—</td></tr><tr><th scope="row">저장 버전 2</th><td id="replay-reference-1">—</td><td id="replay-archive-1">—</td><td id="replay-match-1">—</td></tr><tr><th scope="row">저장 버전 3</th><td id="replay-reference-2">—</td><td id="replay-archive-2">—</td><td id="replay-match-2">—</td></tr><tr><th scope="row">최종 재개방</th><td id="replay-reference-3">—</td><td id="replay-archive-3">—</td><td id="replay-match-3">—</td></tr></tbody></table></div>
<div class="comparison-files"><div><label for="replay-reference-file">연속성 6개 기록 JSON</label><input id="replay-reference-file" type="file" accept=".json,application/json"></div><div><label for="replay-archive-file">독립 재개방 4개 기록 JSON</label><input id="replay-archive-file" type="file" accept=".json,application/json"></div></div>
<div class="actions"><button type="button" id="sample-replay">실제 재개방 TEST 예시 대조</button><button type="button" id="replay-clear">지우기</button></div>
</section>
<p class="footnote">표시 형식 확인은 데이터 진위, 키 소유권 또는 복구 권한의 검증이 아닙니다. 예시는 이전 SDK 합성 TEST의 실제 출력입니다.</p></main><script>${script}</script></body></html>`;
writeFileSync(new URL("./preview.html", import.meta.url), html);
console.log("Built self-contained offline preview:", Buffer.byteLength(html), "bytes");
