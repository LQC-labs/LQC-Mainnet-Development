# 4-validator TEST 자료 대조 및 신규 Genesis 기능

## 후속 통합: topology ↔ Genesis binding

- `tools/lqc-testnet-preflight/sample-manifest.json`을 확정된 4-validator TEST 구성으로 맞추고 각 loopback 노드에 validator index/description ID/operator address/consensus 공개키 SHA-256/voting power를 연결했다. P2P node ID는 별도 값이며 consensus key와 혼동하지 않는다.
- `unified_runner.py --genesis <synthetic-test-genesis.json>`는 raw Genesis SHA-256을 계산하고 4개 노드가 모두 같은 Genesis 해시를 참조하는지, 정확한 validator 집합·투표권·bonded 초기 상태·last power·chain profile과 일치하는지 확인한다. 선택 증거 bundle도 topology의 정확한 네 node ID를 모두 포함해야 한다.
- 실제 CLI가 만든 synthetic Genesis fixture와 topology 실행 결과: `TESTNET_GENESIS_BOUND_STATIC`, Genesis binding PASS, validator 4/4, unique consensus keys 4, `can_start_nodes=false`, `can_write_storage=false`. 이 상태는 정적 binding만 뜻하며 live Testnet PASS가 아니다.
- Python 사전검증/통합시험 17/17 PASS, Python compile PASS. SHA/hash mismatch, node 중복/누락, power/validator ID/network mismatch 거부도 통과.
- 추가 Go 집중시험에서 4개 별도 test process/Core MemDB가 같은 synthetic Genesis SHA-256, InitChain AppHash, 첫 상태 AppHash 및 4개 validator update/power를 반환함을 실제 확인했다. 전역 chain-config singleton은 subprocess 격리로 해결했다. InitChain AppHash는 초기 LastCommit hash이고, Core의 first-state AppHash는 비커밋 `FinalizeBlock` 계산값이다. 전체 결과는 `source/verification-20261220-multivalidator/core-pqc-independent-initchain-regression.log`에 기록했다.
- PQC SDK offline test는 같은 4-validator TEST Genesis에서 validator count/total power/bonded native supply/TEST profile을 읽고 synthetic wallet query 결과와 chain profile 일치를 확인했다. wallet query의 fixture commitment는 독립 테스트 identity이며 Genesis hash 연계/실제 chain proof는 아니다.

## 기존 4-validator 자료와 단일 validator CLI

- `source/app/qshield_comet_test.go:TestQShieldCometFourValidators`는 별도 환경 변수 opt-in 시 네 개 Comet validator, 임시 key/home, loopback P2P/RPC listener를 사용한다. `source/app/qshield_pqc04_cross_test.go`에는 PQC-04 ML-DSA 테스트용 키 경로도 있다. 이는 memory/localhost QShield quorum, snapshot, recovery 검증 자료다. 실제 LQC Cosmos `app_state` 기반 다중 validator Genesis CLI는 아니다.
- 현재 `source/cmd/lqcd/single_validator.go`는 단일 validator를 위해 ephemeral account/consensus private key를 만들고 signed gentx를 생성한다. 해당 명령은 수정하거나 이번 시험에서 실행하지 않았다.
- 신규 흐름은 TEST 전용 CLI `genesis multi-validator-test create|validate`와 `genesis.CreateSyntheticMultiValidatorTestGenesis`다. 고정 domain-separated SHA-256 공개 바이트만 사용하고 account key, validator private key, gentx/signatures, node home, listener를 만들지 않는다. 출력은 `LQC-SYNTHETIC-MULTIVALIDATOR-TEST-NOT-A-CHAIN` 표식의 새 파일(0600)이며 기존 파일은 `O_EXCL`로 덮어쓰기를 거부한다.

## Genesis 완료 검사

지원 count는 2–16, 현재 생성 fixture는 4개다. 검증기는 exact `lqc-devnet-test-1 / EVM 917001 / lqctest / atest` profile, unique deterministic synthetic consensus keys/operator/account, bonded validator 수와 delegation 수, 초기 voting power, last validator power/total power, bonded pool bank balance 및 supply conservation, `atest` denom metadata, empty gentx를 함께 확인한다. 잘못된 키/중복/전력 합계/프로필/denom은 거부한다.

단위시험의 `BaseApp.InitChain` 호출은 MemDB 앱에서 validator update 4개를 대조한 뒤 height 0, commit hash/version 불변을 확인한다. 실제 `lqcd start`, listener, 파일 기반 node home, 운영 Genesis 서명은 호출하지 않는다. 합성 공개 바이트는 실제 consensus 참가용 키가 아니며 이 JSON은 운영 체인이나 실제 node에 쓸 수 없다.

## 실제 시험 결과

- `genesis`의 4-validator 생성/검증/메모리 InitChain test PASS. Duplicate key, vote power mismatch, wrong profile rejection PASS.
- `lqcd` build with `-buildvcs=false` PASS; CLI help/scope/create/validate/no-overwrite tests PASS.
- 실 CLI는 4-validator Genesis artifact 생성 후 별도 `validate` 성공. 파일 mode 0600, gentx count 0.
- `app/pqc05wallet`의 `TestPQC06CoreNativeOfflineIntegration` cross-tag 시험 PASS. 4-validator Genesis/PQC SDK profile data의 TEST denom/chain 값을 기존 client native asset export 및 Testnet preflight와 추가 대조해 일치.
- Legacy 4-validator localhost Comet 시험은 의도대로 실행하지 않았다. 이번 결과는 해당 합의/복원/네트워크 운영 시험을 대체하지 않는다.

공식 개발 6단계의 다중 노드 합의 완료 조건은 실제 다중 노드 실행이 남아 있으므로 완료/승격하지 않았다. 공식 번호 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.

## Persistent commit/restart/restore follow-up

Four separate temporary disk DBs were initialized in isolated test processes, committed once, shut down and verified both after reopening and from an independent closed-DB copy. All four retained the same first commit AppHash/version/height and validator state. See `source/verification-20261220-persistent-initchain/RESULTS.ko.md` and adjacent logs. Go 1.25.9 and Go 1.26.11 focused tests passed; independent Go 1.25.9 vet passed. This remains TEST-only evidence and does not establish network consensus.

## Block-by-block restore continuity

Four independent disk-backed TEST DBs applied the same synthetic block inputs at heights 2–4. Per-height AppHash, commit version, input digest and validator state matched. One DB was closed and copied at height 2; restoring that copy and replaying heights 3–4 reproduced the original and peer records. The separate Core/PQC read-only integration check preserved height/version/AppHash and SDK fixture display after DB restore. See `source/verification-20261220-block-continuity/RESULTS.ko.md`. This is deterministic offline TEST evidence only, not consensus evidence.

## State-changing transaction and actual PQC DB query

A shared signed TEST-only PQC wallet registration was committed at height 2 in four isolated persistent DBs. Per-DB AppHash, transaction result, key state and validator record matched. Replaying the same transaction at height 3 was rejected identically without changing the registered key. The actual PQC SDK read-only query traversed the Core in-process `BaseApp.Query` route against each DB and a restored height-2 copy. This remains offline TEST execution, not distributed consensus. See `source/verification-20261220-transaction-db/RESULTS.ko.md`.

## PQC rotation and recovery state follow-up

Four persistent TEST DBs applied identical registration and key-replacement transactions, queried the replacement state through the Core DB-backed PQC SDK route, then replayed the stale rotation after a height-3 backup/restore. All five DB continuations agreed and rejected the stale input. A separate four-DB recovery-request run matched SUBMITTED/IN_REVIEW/CANCELLED checkpoints and preserved each source across restore. The request record stays unlinked from a wallet/account. See `source/verification-20261220-pqc-rotation-recovery/RESULTS.ko.md`; this is local TEST evidence, not multi-node consensus.
