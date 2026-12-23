# 통합 후보 검증 결과 — 2026-12-20

## 후속 검증: 4개 validator topology / Genesis 연결

- Sample topology를 3개에서 확정 우선안인 4개 loopback validator로 확장했다. 각 노드 P2P node ID와 Consensus validator ID를 별도 관리하고, validator index/operator address/public-key SHA-256/voting power와 같은 Genesis SHA-256을 노드별 binding으로 추가했다.
- unified preflight가 synthetic TEST Genesis의 raw SHA-256, TEST profile, bonded 초기 validator set, last validator powers/total power, 4개 고유 consensus 공개키와 topology 매핑을 검증하도록 개발했다. optional R2/multi-node evidence는 topology의 정확한 4개 node ID를 포함해야 한다.
- 실행 결과 `TESTNET_GENESIS_BOUND_STATIC`; binding PASS, 4 validators/4 unique keys, initial bonded/last-power parity. `can_start_nodes=false`, `can_write_storage=false`. 이 결과는 실제 node/consensus/storage 운영 PASS가 아니다.
- Python static/integration tests 17/17 PASS 및 py_compile PASS. 변경 영역 로그: `source/verification-20261220-multivalidator/`.
- 기존 Go 캐시로 `-vet=off` 집중시험을 완료했다. 네 validator에 대해 별도 Go test process/독립 MemDB Core app을 만들고 Genesis SHA-256 `a56e8c...9659bc57`, InitChain AppHash `e3b0c4...b855`, validator update 4개/power 1, first-state AppHash `c87134...c5560cc` 결과를 비교했다. 네 결과가 동일했고 height 0, commit unchanged였다. InitChain AppHash는 초기 LastCommit hash라 비어 있으며 첫 상태 AppHash는 `FinalizeBlock`의 in-memory 계산 결과다. commit/노드는 호출하지 않았다.
- Go 집중 회귀에 포함한 PQC offline 통합시험도 4-validator Genesis/투표권 4/TEST `atest` native state와 합성 wallet query를 검사해 PASS했다. wallet query commitment는 의도된 독립 synthetic fixture이며 실제 chain identity로 취급하지 않는다.

## 이번 후속 변경: 다중 validator TEST Genesis

- 기존 `app`의 4-validator QShield/Comet localhost 시험자료와 현재 단일 validator CLI를 대조했다. 기존 시험은 실제 LQC Cosmos Genesis 생성기가 아니며, opt-in 시 노드/loopback을 기동하므로 이번에는 실행하지 않았다.
- TEST 전용 `genesis multi-validator-test create|validate` 경로와 합성 공개키 전용 Genesis 구성/검증기를 추가했다. 실제 private key, gentx, 서명, node home, listener, DB commit은 생성하거나 실행하지 않는다.
- 4 validator fixture는 unique consensus/operator/account, 동일 voting power, bonded 초기 상태·self-delegation·last validator power·total power, TEST chain/denom/supply 일치를 검증한다. 중복 키, voting power/profile/denom/supply 불일치는 거부한다. MemDB `InitChain`은 4개 validator update를 내고 height 0과 commit 불변을 유지했다.
- `genesis` 집중 회귀와 negative cases PASS; CLI build 및 subprocess create/validate/no-overwrite 회귀 PASS; 실제 CLI 산출물은 mode 0600이며 validate PASS. PQC offline cross-tag와 Node native asset 시험도 PASS. 테스트 로그는 `source/verification-20261220-multivalidator/`에 있다.
- 생성물과 client/Testnet preflight의 chain ID, EVM ID, prefix, denom 연결은 정적 synthetic 검증 PASS다. Testnet preflight는 `TESTNET_STATIC_PREFLIGHT_ONLY`; live node, quorum, R2, 운영 genesis와 PQC chain consensus는 검증하지 않았다.
- 이전 358-source 후보는 보존했다. 현재 후속 후보의 소스 manifest는 365개 항목이다. 공식 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.

## 변경

- 하나의 TEST 실행 경로 `source/tools/lqc-testnet-preflight/unified_runner.py`에서 topology/mount 사전검증과 `LQC-INFRA-TEST-EVIDENCE-V1` R2·다중 노드 증거 검증을 결합했다.
- Cosmos chain ID, EVM chain ID, bech32 prefix, base denom을 Devnet 사전검증 manifest, 증거 번들 및 client Go-CLI export 사이에서 대조한다.
- `lqc-1` 같은 TEST/devnet 표기 없는 Cosmos ID와 Mainnet EVM ID `768167`, denom `alqc`, prefix `lqc`가 TEST 입력에 들어오던 허점을 고쳐 거부한다.
- 공개망, storage write, node start는 여전히 금지한다. R2와 다중 validator 실제 결과는 제출된 증거가 없으므로 미검증이다.

## 변경 기능 검증

- Testnet preflight/unified runner: 14 tests PASS.
- R2/infrastructure evidence validator: 8 tests PASS.
- Python compile: PASS.
- CLI static integration: `TESTNET_STATIC_PREFLIGHT_ONLY`; 3-node loopback topology는 정적 유효. R2 mount는 없음, `can_start_nodes=false`, `can_write_storage=false`, PQC compatibility `NOT_ESTABLISHED`.
- 불완전 evidence template: `REJECTED` (기대한 결과).
- Node 22 native asset/client integration: 1 test PASS. 기존 클라이언트 export의 Cosmos `lqc-devnet-test-1`, EVM 917001, denom `atest`가 기존 Devnet 설정과 일치한다.

## 보존된 전체 시험 기록의 정확한 판정

기존 전체 Go의 비격리 로그는 loopback listen 차단으로 실패했다. 격리 정책을 적용한 기존 remainder 회귀 로그는 exit 0이고 Core, PQC wallet 및 node 패키지를 통과했다: `verification-20261220/full-go-test-isolated-remainder.log`. 기존 `full-go-build.exit`와 `full-go-vet.exit`도 0이다. 이번에는 변경된 `genesis` 및 `cmd/lqcd` 패키지 회귀와 final CLI 빌드를 별도로 실행했으며 PASS 증거를 `source/verification-20261220-multivalidator/`에 기록했다. 전체 Go 회귀는 기존 완료 증거를 재사용했으며 반복하지 않았다.

기존 클라이언트 비격리 결과는 실행 cwd가 달라 상대경로 fixture 3개가 실패했다. 격리 실행 결과는 945/945 PASS: `verification-20261220/full-client-node-test-isolated.tap`. 이번에는 상대경로 fixture를 직접 참조하는 native asset 1개를 Node 22로 실행해 PASS했다. 기본 Node 18로 실행한 시도는 런타임이 낮아 실패했으며 성공 증거로 사용하지 않는다.

새 followup은 361개 소스 후보에 TEST fixture 소스 1개를 추가해 362개 source manifest로 구성했다. 기존 v6 후보 폴더와 산출물을 보존했다. GitHub 원격 변경 없음. 확인 시점 로컬 가용 공간은 453 GiB였다.

미완료/외부 조건: 실제 공개 Testnet 승인 설정과 endpoint, R2 장치 mount 및 write/readback/restore, multi-validator genesis/gentx 및 consensus, 실제 PQC chain profile. 현재 CLI는 단일 validator Devnet만 지원하므로 다중 노드 시험을 단일 노드로 대체하지 않는다.

고정 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.

## 2026-12-20 persistent TEST DB follow-up

A new persistent-storage TEST case adds one Go source file (362 → 363 source files). Four independent on-disk TEST DBs each executed synthetic Core InitChain, first FinalizeBlock and one commit. Their Genesis SHA, first-state/commit AppHash, version 1, height 1 and four-validator records matched. After close/reopen and closed-file backup/restore/reopen, each restored record remained identical. This is local TEST DB evidence only, not live node or consensus evidence.

Go 1.25.9 (the `source/go.mod` baseline) and Go 1.26.11 both passed the changed Genesis and PQC SDK integration tests. Independent Go 1.25.9 `go vet` passed for the changed packages. Logs, exit codes and toolchain versions are preserved in `source/verification-20261220-persistent-initchain/`. A test-harness AppStateBytes lifecycle defect found during execution was fixed as documented there. Official 10/15 BLOCKED, PQC-06 BLOCKED and MAINNET NO-GO remain unchanged.

## 2026-12-20 block/restore continuity follow-up

The preserved 363-source candidate now has a 364-source follow-up. Under Go 1.25.9, four independent disk-backed TEST DBs processed identical deterministic synthetic empty blocks at heights 2–4. Per-height input hashes, committed AppHashes, store versions and four-validator state matched. A DB closed at height 2 was copied and restored; original and restored copies replayed heights 3–4 with identical records. A separate Core/PQC SDK read-only fixture test confirmed height 3, commit version, AppHash, validator count and preview display remain the same after restoring a closed DB copy.

A TEST query harness used the mainnet `lqc` prefix instead of Devnet `lqctest`; the read-only SDK query rejected it. The harness now derives the prefix from the TEST Devnet config. Changed-package regression, `go build`, and independent `go vet` passed on Go 1.25.9. Evidence is in `source/verification-20261220-block-continuity/`. These local deterministic results are not multi-node consensus evidence. Official 10/15 BLOCKED, PQC-06 BLOCKED and MAINNET NO-GO remain unchanged.

## 2026-12-20 state-changing transaction follow-up

The preserved 364-source candidate now has a 365-source follow-up. One shared signed TEST-only PQC wallet registration transaction changed state at height 2 in four independent persistent DBs. Genesis commitment, raw transaction SHA-256, AppHash, transaction result, key digest/version/sequence and validator state matched. Each DB then rejected a duplicate replay at height 3 with the same nonzero result and AppHash. A height-2 closed DB copy was restored and produced the same height-3 rejection and actual SDK query result. `QueryWalletKey` read through the real Core `BaseApp.Query` router backed by each TEST DB, including the restored copy.

A first harness variant generated separate signature bytes per DB: state AppHashes matched while raw transaction SHA-256 values differed. The final test signs once and shares the exact transaction bytes, making replay input equality explicit. Changed integration regressions, Go 1.25.9 package build and independent vet all passed. Evidence is in `source/verification-20261220-transaction-db/`. These offline TEST results are not multi-node consensus PASS. Official 10/15 BLOCKED, PQC-06 BLOCKED and MAINNET NO-GO remain in force.

## 2026-12-20 PQC rotation and recovery-request follow-up

The preserved 365-source candidate now includes a cross-DB integration regression. Four isolated persistent Core TEST DBs processed the same signed registration and key-replacement transactions; actual PQC SDK queries through each Core `BaseApp.Query` route returned the same replacement key/version/sequence and validator state. At height 3, a DB was backed up and restored. The four DBs and restored copy all rejected the same stale rotation at height 4 with result code 32 and identical AppHash/state.

Separately, four isolated Core TEST request stores followed `DRAFT → SUBMITTED → IN_REVIEW`, closed and restored a receipt-verified backup, then advanced the restored copies to `CANCELLED`. SDK observations and commit hashes matched across DBs; the source DBs remained at IN_REVIEW. Existing terminal restore branches for close-without-action, cancellation and expiry passed. Request and wallet key identities remain intentionally unlinked by the pre-existing TEST protection boundary.

Go 1.25.9 changed-feature integration tests, builds and independent vet passed. Evidence is in `source/verification-20261220-pqc-rotation-recovery/`. No production protection logic or network policy was changed; no operational assets/nodes were used. These results are not distributed consensus evidence. Official 10/15 BLOCKED, PQC-06 BLOCKED and MAINNET NO-GO remain unchanged.

## 2026-12-20 Core TEST DB → SDK/CLI/클라이언트 후속

365개 소스 후보를 보존하고 별도 후속 후보를 구성했다. Core의 실제 영구 TEST DB 등록·키 교체 회귀 경로에서 기존 `QueryWalletKey` 결과를 클라이언트 안전 관찰 JSON으로 변환한다. 이 JSON에는 계정 주소와 키 바이트가 없고 저장 버전, 등록 여부, 키 버전, 등록 순번, 공개키 SHA-256만 있다. CLI `pqc-test-wallet-observation`은 이 고정 TEST 스키마를 검사한 뒤 그대로 출력한다. 클라이언트는 등록 및 미등록 상태를 표시하고 필드 누락·추가, 중복 키, 범위 이탈을 거부한다.

CLI `pqc-test-request-observation`은 SHA-256 receipt가 일치하는 닫힌 TEST 요청 DB 백업을 새 임시 복원본으로 열어 기존 PQC SDK 관찰 결과를 출력한다. 실제 `DRAFT → SUBMITTED → IN_REVIEW` Core 요청 DB와 SDK 관찰을 확인했다. 클라이언트는 요청 상태를 기존 독립 패널에서 읽으며 지갑 식별·권한 연결을 허용하지 않는다. 두 경로의 출력은 각각의 스키마와 저장소 경계로 유지된다.

Go 1.25.9 오프라인 검증: 네 DB 등록·교체·복원 후 중복 회귀, request DB 복원/전이 및 SDK 확인, CLI 두 명령, 변경 패키지 빌드와 독립 vet가 통과했다. Node 18.19.1 호환 `File` 테스트 shim을 사용해 변경 클라이언트 wallet/request 파일 테스트 2개가 통과했다. 통합 결과와 로그는 `source/verification-20261220-pqc-sdk-cli-client/`에 보존했다.

넓은 전체 회귀 호출에서 환경 의존 실패도 재확인됐다. Core 전체 패키지 호출 중 기존 Comet 인덱서 하위시험은 `127.0.0.1` loopback 소켓 권한 차단으로 실패했으며, 본 변경에 해당하는 실제 DB 회귀는 별도로 통과했다. 모든 클라이언트 테스트 파일을 한 번에 부른 Node 18 실행은 기존 일부 스크립트의 단독 실행 인수 가정으로 3개 파일에서 경로 인수가 비어 실패했다. 변경 wallet/request 테스트는 개별 파일 기준 통과했다. 네트워크 격리는 유지했다.

이 결과는 오프라인 TEST 연동 증거이며 실운영 키, 실제 복구, 공개망, 다중 노드 합의의 검증이 아니다. 공식 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.

## Node 22 client full-suite and CLI input-bound follow-up

The existing expanded client TEST runner completed the entire suite on Node v22.16.0: 946/946 pass, 0 fail, 0 skipped. It supplied the three runner-owned TEST fixture path variables, copied synthetic exports to a fresh restore directory, checked repeatable viewer generation and source/fixture hash stability, and applied the existing per-process seccomp network-deny fence to test processes. The unconfigured direct wildcard attempt failed three fixture-dependent files; those files passed under the documented full-suite runner.

CLI wallet observation file reads now stop at 4097 bytes before schema validation, preventing unbounded file reads from the local TEST JSON command. A regression rejects oversized input. This is a local input bound; no network or wallet/request protection boundary changed. The Go 1.25.9 targeted Core/SDK/CLI tests, build and vet are recorded in `source/verification-20261220-node22-client/`.

Source remains at 368 entries, the prior 368-source candidate is preserved, available disk space was 441 GB, and MAINNET NO-GO remains.

## 2026-12-20 Node 22 full client regression and bounded CLI input

On the preserved 368-source baseline, the existing expanded Node 22.16.0 runner completed 946/946 client tests with zero failures/skips. It supplied the runner-owned synthetic TEST fixtures, verified their restore continuity and source immutability, and kept the existing per-process seccomp network deny filter active. The plain wildcard invocation fails three tests because those files require fixture environment variables; the expanded runner supplies them and passes the entire suite.

A CLI defect found during this review was unbounded reading of local wallet-observation JSON. The CLI now reads at most 4097 bytes before the strict 4096-byte schema validation; oversized input is covered by a regression. Go 1.25.9 Core TEST DB, SDK recovery-state, CLI, build and independent vet checks passed. Evidence is in `source/verification-20261220-node22-client/`.

The existing source candidate remains preserved. Free space measured 441 GB. GitHub remote state was not touched. Existing isolation remains in place; MAINNET NO-GO remains.

## 2026-12-20 실제 Core DB→SDK→CLI→클라이언트 E2E

별도 후보에서 실제 Core TEST DB 등록·키 교체 시험이 직접 export한 SDK 관찰 파일을 CLI에 넣고, CLI 출력 파일을 Node 22 client parser에 다시 입력하는 E2E를 추가했다. 등록과 교체는 네 독립 TEST DB의 Core transaction/SDK query 결과이고 각 저장 버전 2/3, 키 버전 1/2, 순번 1/2, 공개키 지문을 비교했다. 복구 요청은 독립 TEST DB를 DRAFT→SUBMITTED→IN_REVIEW로 전이하고, 종료·receipt 백업 후 CLI가 별도 restore copy를 SDK query해 출력한 실제 JSON을 client로 넘겼다. 계정·권한 연결 필드는 없고 existing no-link contract가 확인됐다.

새 Core TEST DB JSON → `lqcd` 검증 출력 → client 표시까지 단일 흐름으로 확인했고, 복구 요청 상태도 같은 E2E에서 별도 경로로 확인했다. 잘못된 관찰 입력의 CLI/client 오류 처리도 유지됐다. Node 22 전체 확장 회귀는 e2e 추가 후 947/947 통과했다. Go 1.25.9 changed Core/SDK/CLI test, build 및 independent vet가 통과했다. 자료는 `source/verification-20261220-core-sdk-cli-client-e2e-run2/`에 보존했다.

첫 시도에서 per-process seccomp가 Node test runner worker 생성을 거부한 결과도 `source/verification-20261220-core-sdk-cli-client-e2e/`에 보존했다. 동일한 필터 아래 `--experimental-test-isolation=none`으로 실행해 전체 시험을 완료했다. 기존 격리 정책은 바꾸지 않았다.

## 2026-12-20 최신 키/복구 terminal 상태 UI 동기화

실제 Core TEST DB 등록 및 키 교체 SDK 출력은 기존 CLI와 client parser를 거쳐 UI용 상태로 전달된다. 등록(버전 2, 키 v1, 순번 1)에서 교체 후(버전 3, 키 v2, 순번 2)로 바뀐 값과 지문 변화를 대조했다. 복구 요청은 네 독립 TEST DB에서 IN_REVIEW, CLOSED_NO_ACTION, CANCELLED, EXPIRED로 각각 저장·종료했다. receipt-pinned restore 후 CLI/PQC SDK 조회 결과와 클라이언트 상태 라벨·revision·저장 버전이 일치했다. 키/계정 원문은 노출하지 않았고 지갑과 복구 요청 연결은 만들지 않았다.

Node 22 전체 client regression 947/947, Go 1.25.9 Core/SDK/CLI integration 및 oversized JSON error regression, 전체 변경 범위 build와 independent vet가 통과했다. 증거는 `source/verification-20261220-terminal-state-e2e/RESULTS.ko.md`에 있다. 격리 정책은 유지하고 MAINNET NO-GO 상태를 바꾸지 않았다.

화면 반영 시험은 parser 반환값에서 끝나지 않는다. 기존 wallet/request form binding에 실제 CLI 출력 JSON을 순서대로 넣어 등록 화면이 교체 후 버전으로 갱신되고, 요청 화면의 종료·취소·만료 label/revision/expiry가 해당 Core checkpoint 값으로 표시되는지 확인했다.
