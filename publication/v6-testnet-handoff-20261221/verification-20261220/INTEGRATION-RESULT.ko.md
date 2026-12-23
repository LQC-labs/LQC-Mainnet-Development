# 2026-12-20 Native Restore Set 후보 통합 결과

## 입력 검증

- Windows Downloads 입력: `LQC-Core-PQC06-v6-Native-Restore-Set-Verification-Record-Candidate-20261220.zip`
- SHA-256: `79853f41669d646add4d573a75c2c4a513996114547c32f698eda6560c1e42dc`
- `(1)` 및 `(2)` 중복 ZIP도 같은 SHA-256이다. `.zip.sha256` 파일과 원본 ZIP 검증이 일치했다.
- ZIP 내부 `CANDIDATE-FILES-SHA256SUMS` 560개 항목을 모두 검증했다. `source/`에는 337개 파일이 있고 `BASE-SOURCE-SHA256SUMS`도 337개 항목이다.

## 소스 대조 및 통합

- 최신 로컬 통합 후보 기준 소스 274개, 수신 후보 337개.
- 수신 후보에만 있던 소스 74개를 새 후보에 추가했다. 복원 연속성 진단, 상태별 복원, restore-set CLI와 클라이언트 보고 기능이 포함된다.
- 로컬에만 있던 소스 11개를 보존했다. 누적/동시성 TEST, 성능 벤치마크, client batch/perf 스크립트와 in-memory RPC 시험을 포함한다.
- 공통 경로 SHA가 다른 파일은 10개였다. 수신 후보의 클라이언트 continuity 기능에 필요한 `client.mjs`, `preview.html`, `recovery-request-state.mjs`, `viewer.css`, `build-viewer.mjs`를 가져왔다. 나머지 Core 저장/배치 처리, 기존 SDK 회귀, CLI 보호 및 RPC 소스는 로컬 개선을 유지했다.
- 전체 상태 복원 시험이 worker 결과의 진단 필드를 요구하면서 worker 하네스에 해당 연결이 없던 통합 결함을 고쳤다. 이어 복원 오류의 단계가 `UNKNOWN`이던 결함을 고쳐 context/home/manifest/receipt/integrity/copy/reopen 단계를 기존 오류 원인 보존 방식으로 반환한다. 저장 버전/배치 생성 규칙과 보호 정책은 유지했다.
- 새 후보 소스 파일 수: 348개(수신 337개에 로컬 전용 11개 보존). 기존 후보 폴더는 수정하지 않았다.

## 실제 검증

- 수신 후보 manifest: 560/560 SHA-256 일치.
- 새 후보 소스 manifest: 348/348 SHA-256 일치.
- Node 22.16.0 복원 연속성·fresh restore TEST: 25/25 통과.
- Node 22.16.0 로컬 `batch-state.test.mjs`: 1/1 통과.
- Go `TestNativeRestoreCLI`: 통과. summary 값과 로컬 TEST 한정, 권한 없음, MAINNET NO-GO 표시를 확인했다.
- Go 복원 통합: `TestPQC06RestoredSDKAllStates`, 잘못된/불완전 백업 거부, 별도 복원본 상태 변경, 복구 진단 입력 테스트를 변경 중심으로 실행했고 통과했다.
- 최초 패키지 회귀는 worker 진단 결과 연결 누락과 단계 `UNKNOWN` 결함을 발견했다. 수정 후 위 변경 중심 회귀는 통과했다. 전체 Go 모듈 회귀는 이번 턴에 다시 수행하지 않았다.
- Chromium 실제 렌더링 시험은 수행하지 않았다. Node VM 시험 결과를 브라우저 검증으로 간주하지 않는다.

## 상태

- 공식 개발 번호 10/15: BLOCKED 유지.
- PQC-06: BLOCKED 유지.
- MAINNET: NO-GO 유지.
- GitHub 원격 변경: 없음.
