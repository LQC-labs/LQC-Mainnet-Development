# 372개 기준 후보 — 서버 없는 개발 및 Testnet 인계 완료 대조

기준 후보는 `v6-core-sdk-cli-report-full-e2e-20261221` (source manifest 372개)이며, 이번 후보는 이를 복제한 `v6-testnet-cli-genesis-deterministic-handoff-20261221`이다. 기준 후보와 이전 개발자료는 수정하지 않았다.

## 실제 미완료 기능 및 수정

확정 계획/인계 문서에는 offline multi-validator CLI의 미지원 설명이 남아 있었지만 현재 소스에는 이미 `lqcd genesis multi-validator-test create/validate`가 있었다. 실제 gap은 이 CLI가 `genesis.New`의 현재 시각을 그대로 보존해 두 번 생성한 TEST Genesis의 bytes/hash가 달라질 수 있다는 점이었다. 기존 테스트는 TEST에서만 시간을 정규화하여 이 제품 경로의 결함을 가리고 있었다.

수정 사항:

- 2–16 synthetic validator TEST Genesis에 고정된 genesis time을 적용해 생성 결과를 재현 가능하게 했다.
- CLI의 신규 output file 생성 시 `O_EXCL` 정책을 유지하고 `fsync` 후 닫도록 보강했다.
- genesis test에서 같은 app으로 독립 생성한 두 결과의 byte 일치를 검사한다.
- CLI TEST에서 생성한 4-validator 파일이 `sample-manifest.json`이 참조하는 synthetic Genesis와 byte 단위로 같은지 확인한다.
- 서버 인계 문서가 실제 구현과 맞게 CLI create → validate → unified preflight binding 절차를 설명하도록 갱신했다. 다중 프로세스 합의 orchestration은 별도 서버/runner 시험으로 남겼다.

## 실제 검증 결과

- Go 1.25.9 변경 기능 시험: `TestSyntheticMultiValidatorTestGenesis`, `TestSyntheticMultiValidatorGenesisIndependentInitChain`, `TestSyntheticMultiValidatorGenesisCLI` 통과.
- 수정된 source 372개 기준으로 `handoff.py --reproducible-build`을 수행했다. Go 1.25.9, Linux/amd64, CGO=1, 오프라인, 별도 cold `GOCACHE` 두 개의 CLI 빌드가 모두 exit 0이고 SHA-256 `796df4350525ca1c0002fdd43946c3692f74a1c3afd22db9cc3fa81931c81db9`로 일치했다.
- 실제 built `lqcd`가 TEST Genesis를 생성하고 CLI가 재검증했다. 생성 파일 SHA-256은 `a56e8c4435f1cd5550f42ed4f41668dc8b56a6d755c05e88eb9027029659bc57`이며 고정 preflight fixture와 일치한다.
- 기존 `unified_runner.py --genesis <CLI output>` 통과: `TESTNET_GENESIS_BOUND_STATIC`, validator 4개, consensus key 4개, topology/Genesis hash binding PASS. report는 `can_start_nodes=false`, `can_write_storage=false`, `evidence_status=NOT_SUPPLIED`를 유지한다.
- 실행 로그와 CLI 산출물은 `evidence/testnet-cli-genesis-handoff-20261221/`에 보존했다.

## 고정 계획 조건 대조

| 범위 | 서버 없이 확인한 완료 조건 | 남은 조건 |
|---|---|---|
| 01–02 | source hash/toolchain, 고정 TEST profile, CLI 입력 경계, 재현 Genesis bytes | 공식 chain/token/policy 승인은 미완료 |
| 03 | offline CLI build와 결정적 TEST Genesis 생성·검증, 두 독립 cold-cache 빌드 재현성 | 승인 runner에서 재현 및 독립 build evidence 필요 |
| 04–09 | Core/PQC/CLI report 경로, static node topology, recovery/checkpoint verifier, offline multi-validator Genesis binding | 실제 RPC/장치 write-read/restore, 네트워크·합의·Flow/보안 시험은 미수행 또는 별도 환경 의존 |
| 10 | 생성→검증→4-validator static preflight handoff 완성 | 공개 Testnet 인프라와 승인된 다중 노드 시험 필요; **BLOCKED** |
| 11–15 | serverless 후보·증거 인계 준비만 완료 | 공개 검증, 독립 심사, 릴리스 승인·운영 조건 미완료 |

35개 고정 작업 ID와 baseline status는 변경하지 않았다. 로컬 개발/시험은 formal PASS 승격 근거가 아니다. 서버 없는 후보 기능 개발과 인계 준비는 현재 구현 범위에서 완료했지만, 이를 10/15 또는 공개 Testnet 완료로 해석하지 않는다. PQC-06 BLOCKED, 공식 10/15 BLOCKED, MAINNET NO-GO를 유지한다.
