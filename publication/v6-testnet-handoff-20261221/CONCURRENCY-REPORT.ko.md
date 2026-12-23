# v6 동시성·커밋 일관성 후속 후보 결과

## 범위

기준은 `v6-longrun-stability-candidate-20261220`입니다. 전체 이전 source와 기존 증거를 보존했고, source 추가는 `app/pqc06batchtest/concurrency_test.go` 한 파일뿐입니다. 운영/API 구현, 격리 규칙, 체인 설정은 바꾸지 않았습니다. 테스트에서는 기존 TEST API만 호출합니다.

## 동시 조회·저장·상태 전이 및 재시작

- race detector 하에서 8개 reader가 64회씩 SDK 관측을 수행하는 동안 단일 writer가 1,024건 append. 각 응답의 count는 원자적인 128 또는 1,152, wallet/Core storage version은 일치, commit hash는 32-byte이며 독립된 중간 checkpoint는 관측되지 않음.
- 8개 동시 `SUBMIT` 경쟁과 같은 시간대의 reader 8개(각 64회 조회)에서 정확히 1개만 commit. reader는 각 record의 완전한 DRAFT 또는 SUBMITTED checkpoint만 관측. 나머지 stale/invalid 재시도는 상태를 바꾸지 않음. 전체 replay 후 1,152건 모두 SUBMITTED, storage version은 정확히 1 증가.
- Core/PQC SDK의 lifecycle·terminal·경계·복원본 독립 변경·불완전/변경 백업 거부 선택 시험을 race detector로 통과.
- 동시 작업 프로세스가 DB를 닫은 뒤 별도 TEST 프로세스에서 다시 열어 record count, 상태, version, commit hash와 records SHA-256 일치 확인.
- race 빌드/실행은 기존 네트워크 fence 아래 진행. 별도 loopback을 열지 않음.

처음 추가한 시험은 한 Go 프로세스에서 DB를 reopen하려 했고 Core의 전역 chain-config 1회 설정 규칙에 걸렸습니다. 이를 데이터 서비스 결함으로 보지 않고, 이전 후보와 동일하게 단계별 별도 프로세스 방식으로 시험 harness를 고쳐 race 재실행에서 통과시켰습니다. 기존 보호 규칙에 맞는 프로세스 경계임을 재확인했습니다.

## 전체 통합 결과

- 전체 Go build: exit 0
- 독립 전체 `go vet`: exit 0
- 새 경합/재시작 시험 (`go test -race`): pass
- PQC SDK 선택 lifecycle·terminal·경계·restore 시험 (`go test -race`): pass
- 클라이언트 전체 회귀: 189/189 pass
- 전체 Go 모듈 회귀: 격리로 loopback TCP listen이 막힌 기존 3개 시나리오 때문에 exit 1. `TestPQC05WalletSDKCometIndexedRotation`, `TestPQC05WalletSDKCometIndexedCompetingRotations` 및 `TestRPCTransportLimitsAndCancellation`가 `operation not permitted`로 listen 불가. 나머지 package는 pass. 격리 해제/우회는 하지 않았음.

## 15단계 계획과 다음 조건

확정 15단계 계획 추출·고정 번호 대조는 `PLAN-15-TRACE.ko.md`에 있습니다. 이 변경은 09번 안정성/장애 복구의 synthetic TEST 범위에만 증거를 보탭니다. 체인 장시간 sync/validator 안정성 PASS, 공개 Testnet 10번 가동, 11–15번 조건을 대체하지 않습니다. 서버 없이 추가할 후보 기능은 이번 대조에서 확인되지 않아 테스트 harness의 동시성·process-restart 검증을 보강했습니다. 다음 서버 없는 우선 작업은 01–09의 기존 소스와 역사적 Core/Devnet/Flow 증거를 source/hash별 연결해 현재 후보에서 재사용 적합성을 판정하는 것입니다.

공식 개발 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 그대로 유지.
