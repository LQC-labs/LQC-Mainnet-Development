# 확정 계획 — 소스/증거 연결 대조 (2026-12-20)

공식 마스터 원문: `evidence/fixed-15-step-plan-audit-extract.txt`, `evidence/fixed-master-35-task-plan-extract.txt`. 이 표는 추적 링크를 보강하며 공식 ID/상태를 수정하지 않는다. 기존 공식 검증 PASS는 0이다. `EVIDENCE REPORTED`는 현재 HEAD와의 최종 운영증거 승인이 아니며 PASS로 계산하지 않는다.

## 2026-12-20 다중 validator TEST Genesis 후속 증거

`source/verification-20261220-multivalidator/`의 결과는 아래 코드 경로와 연결된 synthetic TEST 증거다. 03.01/03.02의 정식 Genesis·운영 validator 완료조건을 충족하거나 공식 상태를 승격하지 않는다. 10/15 BLOCKED와 MAINNET NO-GO는 유지한다.

| 계획 연결 | 구현/증거 | 한계 및 남은 조건 |
|---|---|---|
| 02.03 CLI surface | `source/cmd/lqcd/multi_validator_testnet.go`; `cli-regression-final.log` | TEST-only 합성 fixture; 운영 key/gentx 생성 금지 |
| 03.01 Genesis validation | `source/genesis/multi_validator_testnet.go`; `genesis-regression-final.log` | MemDB `InitChain` update 검증만 수행; 정식 Genesis/consensus 미검증 |
| 03.02 validator set | `synthetic-four-validator-test-genesis-final.json`; CLI create/validate log | 4 unique synthetic public keys/equal power; private key/signature/node 없음 |
| 10 공개 Testnet | `testnet-preflight-static-final.json` | `TESTNET_STATIC_PREFLIGHT_ONLY`; endpoint, live multi-node/R2 및 운영 승인은 여전히 BLOCKED |
| PQC SDK/client config alignment | `network-genesis-client-binding-final.json`; `pqc-regression.log`; client TAP | offline/display와 정적 chain profile 일치만 확인; PQC 합의/검증자 서명 미검증 |
| 03.01/03.02 ↔ 10 topology | `source/tools/lqc-testnet-preflight/sample-manifest.json`; `topology-genesis-binding-final.json`; `source/verification-20261220-multivalidator/core-pqc-independent-initchain-regression.log` | Four isolated Core TEST InitChain results match in Genesis hash, AppHash, validator public keys and power; Python binds all four node IDs to the same Genesis hash. Live nodes/consensus remain untested. |
| 03.01/03.02 persistent TEST state | `source/genesis/multi_validator_persistent_test.go`; `source/verification-20261220-persistent-initchain/RESULTS.ko.md` and Go-version logs | Four independent TEST DB commits match; close/reopen and closed-copy restore preserve version, AppHash and validator state. PQC SDK profile lookup passes against synthetic TEST values; no live consensus or production identity is implied. |
| 03.01/03.02 block/restore continuation | `source/genesis/multi_validator_block_continuity_test.go`; updated `source/app/pqc05wallet/pqc06_core_native_integration_test.go`; `source/verification-20261220-block-continuity/RESULTS.ko.md` | Four isolated DBs match per synthetic block; height-2 backup replay at heights 3–4 and Core/PQC fixture observations survive restore. Offline deterministic TEST only; not multi-node consensus. |
| 03.01/03.02 state-changing TEST transaction and PQC DB query | `source/app/qshield_wallet_transaction_db_consistency_test.go`; `source/verification-20261220-transaction-db/RESULTS.ko.md` | One shared signed TEST enrollment changes state; four DBs and restored-copy duplicate rejection match. PQC SDK reads through the actual in-process Core `BaseApp.Query` router. Offline synthetic TEST only, not multi-node consensus. |
| PQC rotation + request state recovery | `source/app/qshield_wallet_transaction_db_consistency_test.go`; `source/app/pqc05wallet/pqc06_test_request_service_test.go`; `source/verification-20261220-pqc-rotation-recovery/RESULTS.ko.md` | Four Core TEST DBs match registration/key replacement and reject stale rotation after restore; four separate request TEST DBs match state/SDK reads across backup/restore. Request/account relationship remains explicitly unlinked. Not multi-node consensus. |

## 고정 15단계

| 단계 | 완료 조건 | 현재 구현/증거 연결 | 판정 |
|---|---|---|---|
| 01 | Core 통합 source/build/test | `source/go.mod`, `source/cmd/lqcd`, `verification-20261220/full-go-build.log` | 기존 로컬 빌드 증거 보존; 공식 통합 판정 필요 |
| 02 | chain config/경계 검사 | `source/chain/config`, `source/config/flow/lqc-devnet.json`, `source/tools/lqc-testnet-preflight` | 로컬 TEST 정적 검증 가능; official settings 승인 전 단계 미완료 |
| 03 | lqcd init/start | `source/cmd/lqcd`, `source/node` | CLI 준비 경로 확인; 현 변경에서 실제 서버 기동 없음 |
| 04 | single validator block/restart | `source/genesis`, `source/cmd/lqcd`, `verification-20261220/full-go-test-isolated-remainder.log` | 격리된 Go regression exit 0 보존; 현재 인프라 기동 판정 아님 |
| 05 | real EVM tx/contract/RPC | `source/config/flow/lqc-devnet.json`, `source/clients/pqc06-preview` | loopback/offline tool만. 실 RPC/계약 완료 증거 부족 |
| 06 | multi-node consensus/recovery | `source/tools/lqc-testnet-preflight`, `source/tools/lqc-infra-evidence` | 정적 망과 증거 형식 준비; 합의/복원 실측 미실행 |
| 07 | actual Flow compatibility | `source/config/flow`, `source/clients/pqc06-preview` | offline compatibility only; chain E2E 미완료 |
| 08 | required security tests | historical security records only | 독립 필수 심사/완료 승인 없음 |
| 09 | long runtime/sync/fault/regression | `source/tools/lqc-infra-evidence`, previous DB/recovery logs | isolated regressions pass; real infrastructure long-run criterion not proven |
| 10 | public Testnet live | `TESTNET-SERVER-HANDOFF.ko.md` | BLOCKED: public infra/approval/runtime evidence absent |
| 11 | public Testnet scenarios | same handoff; evidence bundle gates | step 10 unavailable, not run |
| 12 | reproducible release candidate | source/hash manifests | release acceptance/reproducibility gate remains |
| 13 | independent security/ops GO | official plan record | review/GO missing |
| 14 | user-approved launch | official plan record | not started; MAINNET NO-GO |
| 15 | post-launch stability | official plan record | not applicable pre-launch |

## 고정 35개 개발 작업

| ID | 완료 조건 source/evidence | 현재 공식 상태/판정 |
|---|---|---|
| 01.01 | master plan source extract + whitepaper/Flow requirements | REVIEW; requirement approval missing |
| 01.02 | master plan source extract + `source/chain`, `source/app` | REVIEW; architecture acceptance missing |
| 01.03 | `source/config/flow/lqc-devnet.json` is Devnet only; official network approval absent | NOT STARTED |
| 01.04 | official policy evidence absent | NOT STARTED |
| 02.01 | `source/go.mod`, prior build logs | EVIDENCE REPORTED; pin evidence not promoted |
| 02.02 | `source/chain/config`, `source/tools/lqc-testnet-preflight`, focused tests | EVIDENCE REPORTED; official boundary evidence recheck |
| 02.03 | `source/cmd/lqcd`, `verification-20261220/full-go-build.log` | EVIDENCE REPORTED |
| 02.04 | `source/config/flow/lqc-devnet.json`, client config tests | REVIEW |
| 03.01 | `source/genesis`, `source/node/devnet_genesis_test.go` | EVIDENCE REPORTED |
| 03.02 | `source/genesis/single_validator.go`, `source/cmd/lqcd/single_validator.go` | EVIDENCE REPORTED |
| 03.03 | `source/genesis/*_test.go`, `verification-20261220/full-go-test-isolated-remainder.log` | EVIDENCE REPORTED; current-node evidence review |
| 03.04 | official genesis/hash not present | NOT STARTED |
| 03.05 | official validator keys/rights absent | NOT STARTED |
| 04.01 | `source/cmd/lqcd`, prior RPC/test logs | EVIDENCE REPORTED |
| 04.02 | `source/config/flow/lqc-devnet.json`; real contract evidence absent | REVIEW |
| 04.03 | prior restart/timeout logs | EVIDENCE REPORTED |
| 04.04 | `verification-20261220/full-go-test-isolated-remainder.log`, `full-go-vet.log`, current focused Python logs | EVIDENCE REPORTED; isolated run is exit 0 |
| 05.01 | `source/clients/pqc06-preview`, `verification-20261220/full-client-node-test-isolated.tap` | EVIDENCE REPORTED; isolated full client run 945/945 |
| 05.02 | retained Vault historic evidence in `evidence/` | EVIDENCE REPORTED |
| 05.03 | Flow deploy harness/manifest offline tests | EVIDENCE REPORTED |
| 05.04 | ABI/artifact verification sources and logs | EVIDENCE REPORTED |
| 05.05 | offline backend/profile sources | EVIDENCE REPORTED |
| 05.06 | client path-safety tests | EVIDENCE REPORTED |
| 05.07 | isolated live RPC bootstrap evidence absent | BLOCKED |
| 05.08 | actual deployment evidence absent | NOT STARTED |
| 05.09 | actual ledger/Oracle source evidence absent | NOT STARTED |
| 05.10 | actual Flow E2E and 17 skips not resolved | NOT STARTED |
| 06.01 | independent official genesis reproduction absent | NOT STARTED |
| 06.02 | official network/firewall/backup restore evidence absent | NOT STARTED |
| 06.03 | independent security/economic/ops decision absent | NOT STARTED |
| 06.04 | release hash/approval GO missing | NOT STARTED |
| 06.05 | first block evidence absent and gated by GO | NOT STARTED |
| 07.01 | post-launch monitoring evidence absent | NOT STARTED |
| 07.02 | post-launch Flow activation evidence absent | NOT STARTED |
| 07.03 | post-launch report evidence absent | NOT STARTED |

이번 새 통합 명령의 변경 기능 시험은 아래 `verification-20261220-unified/`에 저장한다. 기존 Go/client 전체 시험 로그는 변경하지 않았고 이 Python 통합기에서 Core 구현을 수정하지 않았으므로 반복 실행하지 않는다.

## 2026-12-20 SDK → CLI → client TEST DB observation

The additional local completion evidence is limited to an offline sanitized wallet observation contract and a receipt-pinned recovery-request backup reader. Real Core DB registration/rotation query serialization is exercised by `source/app/qshield_wallet_transaction_db_consistency_test.go`; request backup SDK observation and CLI invocation are exercised by `source/cmd/lqcd/pqc06_wallet_observation_test.go`; strict browser-client parsing is in `source/clients/pqc06-preview/local-wallet-state.test.mjs` and `recovery-request-state.test.mjs`. Build/vet and result logs are in `source/verification-20261220-pqc-sdk-cli-client/`. This remains TEST-only; it does not close any external review, network, security or mainnet gate.

## Node 22 client completion and CLI read bound

The expanded client runner completed 946/946 tests with the existing network deny fence and isolated synthetic TEST fixtures; its result note is `source/verification-20261220-node22-client/CLIENT-RESULTS.ko.md`. The CLI TEST wallet observation command reads at most 4097 bytes before strict schema validation and has an oversized-input rejection regression. This is local TEST tooling evidence only.

## Node 22 full client regression / CLI observation file bound

The existing isolated expanded runner completed 946/946 client tests on Node v22.16.0 and verified runner fixture/source hashes (`source/verification-20261220-node22-client/CLIENT-RESULTS.ko.md`). CLI TEST wallet observation input is capped before schema validation and tested with oversized input. Go 1.25.9 changed-package integration, build and vet evidence is in the same directory. This evidence does not change the official MAINNET NO-GO gate.

## Actual Core DB export handoff to CLI and client

`source/verification-20261220-core-sdk-cli-client-e2e-run2/RESULTS.ko.md` connects actual local Core TEST DB registration/rotation SDK query exports to the CLI validator and then to the client parser/display. It also checks a receipt-pinned restored recovery request through its independent CLI/client path. The expanded Node suite passes 947/947 with the preserved network deny policy. This remains TEST-only evidence and leaves all mainnet gates unchanged.

## Latest wallet rotation / recovery terminal-state display

`source/verification-20261220-terminal-state-e2e/RESULTS.ko.md` ties actual Core TEST DB key rotation and request close/cancel/expire checkpoints to SDK query output, CLI output, and client status display. It verifies revisions/storage versions, status-specific labels, invalid-data handling, and no wallet/request link. Node 22 suite passes 947/947; Go 1.25.9 tests/build/vet pass. Mainnet and PQC gates are unchanged.
