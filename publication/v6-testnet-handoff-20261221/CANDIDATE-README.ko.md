# v6 four-validator topology/Genesis bound candidate

## 2026-12-21 결정적 4-validator CLI 인계 후속

`FINAL-PLAN-RECONCILIATION-372.ko.md`에 source 372개 기준의 미완료 기능과 고정 개발계획을 대조했다. synthetic TEST Genesis가 현재 시각에 따라 달라져 CLI 결과와 fixed preflight hash가 다를 수 있던 결함을 수정했다. 실제 CLI create/validate 및 4-node unified preflight binding을 완료했고, Genesis SHA-256이 고정 fixture와 일치한다. 두 독립 cold-cache 오프라인 CLI 빌드도 SHA-256 `796df4350525ca1c0002fdd43946c3692f74a1c3afd22db9cc3fa81931c81db9`로 재현됐다. 생성 time을 고정하고 CLI output file을 sync한다. 노드 시작/저장 쓰기/운영 서명은 수행하지 않았다. 공식 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.

## 2026-12-21 최종 복구 보고서 통합 후속

`RECOVERY-REPORT-FINAL-INTEGRATION.ko.md`에 Core TEST DB→PQC SDK→CLI→receipt/viewer 실제 교차 프로세스 회귀 결과와 계획 대조를 기록했다. 상태별 6개 보고서 생성, CLI schema/canonical 출력, 정식 Node runner 950 pass/1 skip, 전체 Go 회귀·build·vet 결과를 보존했다. multi-validator TEST의 chain-config 순서 충돌은 시험 자식 프로세스 격리로 해결했으며 운영 보호 경계는 변경하지 않았다. 공식 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.

## 2026-12-21 PQC receipt 사용자 안내

오류별 actionable 안내, 비교 결과 및 lifecycle 상태의 한글 표시, generated viewer 동기화를 개선했다. CLI 생성부터 무결성 검증/화면 표시까지 Node 22.16.0 시험 80개 통과. 기록은 `evidence/pqc-report-guidance-20261221/`. 네트워크/복구 권한/출시 scope는 변경하지 않았다.

## 2026-12-21 PQC 보고서 생성·검증·화면 통합

receipt 화면의 machine enum 표기를 한국어로 바꾸고 stale `preview.html`을 재생성했다. CLI가 TEST report bundle/receipt를 만들고 생성 HTML이 file hash 및 상태를 검증·표시하는 통합 시험 79개 통과. 실행 증거는 `evidence/pqc-recovery-e2e-20261221/`; 전체 회귀는 반복하지 않았다.

## 2026-12-21 로컬 PQC 보고서 보강

로컬 복구 보고서 CLI의 파일 입력을 `O_NOFOLLOW`로 열어 심볼릭 링크를 거부한다. 전용 test module 결과는 `evidence/local-pqc-recovery-ux-20261221/`에 보존했다. 기존 Testnet 이중 cold-cache build / handoff 검증과 전체 Go/client 시험은 반복하지 않았다. 개발 번호·PQC·Mainnet gate는 그대로다.

## 2026-12-21 인계 준비 후속

`FINAL-PLAN-RECONCILIATION-370.ko.md`에 확정계획 대조를 갱신했다. 새 `handoff.py`가 source/toolchain/TEST Genesis를 검증하고, offline reproducible build 옵션은 서로 다른 빈 Go cache 두 개에서 Core를 빌드한다. Go 1.25.9/Node 22.16.0의 실제 이중 cold-cache 빌드 hash가 일치했다. 재시작·복원·sync evidence용 checker는 기존 verifier와 연동하고 실제 장치/노드 evidence 부재는 명시한다. 전체 Go/client 회귀는 변경되지 않아 반복하지 않았다. 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.

## 2026-12-20 후속 정리

`FINAL-PLAN-RECONCILIATION-369.ko.md`에 15단계/35개 고정 작업 대조와 남은 조건을 기록했다. Testnet preflight의 중복 JSON key, malformed endpoint, 잘못된 Genesis 내부 자료형 입력 처리를 보강했다. 369개 기준 후보를 별도 복제해 변경했고, 21개 preflight/integrated-runner 및 8개 infra-evidence 단위 시험을 수행했다. 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.

Based on `v6-multivalidator-test-genesis-candidate-20261220`. This followup adds an exact four-node TEST topology ↔ synthetic Genesis SHA-256 and validator identity binding. Previous candidate folders and existing artifacts remain present.

- Official plan/source extract and source/plan distinction: `PLAN-15-TRACE.ko.md`
- Change and integration result: `MULTIVALIDATOR-TEST-GENESIS-RESULTS.ko.md`, `INTEGRATION-RESULTS.ko.md`
- Core InitChain expanded-test status: `source/verification-20261220-multivalidator/core-four-independent-initchain-status.ko.md`
- Actual logs and exits: `evidence/`
- No network policy change and no GitHub remote operation.
- Official 10/15 BLOCKED, PQC-06 BLOCKED and MAINNET NO-GO.
- No node start, listener, operational Genesis signature, private key or gentx was created.
- Persistent four-database InitChain/commit/reopen/backup-restore and Go 1.25.9/1.26.11 evidence: `source/verification-20261220-persistent-initchain/RESULTS.ko.md`
- The previous topology-bound candidate with 363 source-manifest entries is preserved unchanged as the baseline for this block-continuity follow-up.
- Height-by-height synthetic TEST block AppHash, mid-height restore/replay and Core/PQC SDK observation evidence: `source/verification-20261220-block-continuity/RESULTS.ko.md`
- This follow-up contains 364 source-manifest entries; the 363-source baseline candidate remains preserved.
- State-changing signed TEST transaction, four-DB AppHash/state comparison, duplicate replay after restore, and actual Core DB-backed PQC SDK read evidence: `source/verification-20261220-transaction-db/RESULTS.ko.md`
- This follow-up contains 365 source-manifest entries; the 364-source baseline remains preserved.
- Four-DB PQC registration/rotation, stale replay after restore, and recovery-request state/SDK read continuity evidence: `source/verification-20261220-pqc-rotation-recovery/RESULTS.ko.md`
- Source-manifest count remains 365; the preceding 365-source transaction candidate is preserved unchanged.
- 365-source rotation/recovery candidate is preserved unchanged. This follow-up adds a sanitized registered Core TEST DB wallet observation schema for SDK → CLI → client display, plus a receipt-pinned recovery-request backup observation CLI path. Wallet and request identity/authorization remain unlinked.
- Changed package, CLI, and wallet/request client test evidence: `source/verification-20261220-pqc-sdk-cli-client/`; local disk free space at run time is recorded there.
- Node 22.16.0 expanded client runner: 946/946 passed under the existing seccomp network-deny fence; results: `source/verification-20261220-node22-client/CLIENT-RESULTS.ko.md`.
- The local CLI wallet observation reader now caps input at 4097 bytes before schema validation; oversized-input regression added.
- Full Node v22.16.0 client run via existing isolated expanded runner passed 946/946 (`source/verification-20261220-node22-client/CLIENT-RESULTS.ko.md`).
- CLI wallet TEST observation input is bounded to 4097 bytes before exact schema validation; oversized-input test passes.
- Actual Core TEST DB registration/rotation SDK output is now passed through the built CLI and Node 22 client parser; receipt-pinned recovery request output follows its separate path. E2E evidence: `source/verification-20261220-core-sdk-cli-client-e2e-run2/RESULTS.ko.md`.
- Full client suite including the real-output handoff test passed 947/947 under the preserved network deny fence.
- Actual post-rotation wallet state and four recovery request states (IN_REVIEW, CLOSED_NO_ACTION, CANCELLED, EXPIRED) now pass Core TEST DB → PQC SDK → CLI → client display checks. Full client regression: 947/947. See `source/verification-20261220-terminal-state-e2e/RESULTS.ko.md`.
