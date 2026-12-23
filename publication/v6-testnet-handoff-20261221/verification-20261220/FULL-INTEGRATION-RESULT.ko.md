# 348개 소스 후속 통합 검증 결과 — 2026-12-20

## 후보·환경

- 기준 후보: `v6-native-restore-set-integrated-candidate-20261220`의 348개 소스 복제본. 종전 폴더/ZIP은 수정하지 않았다.
- Go: `go1.25.9`; `GOPROXY=off`, `GOTOOLCHAIN=local`, 로컬 TEST build tags `pqc05cross,pqc06cross`; 보존 후보에 Git 메타데이터가 없어 `-buildvcs=false` 적용.
- Client: Node `v22.16.0`. 전체 suite는 runner-owned fixture와 기존 per-process seccomp network deny runner로 실행했다.

## 빌드·전체 회귀

- `go build -buildvcs=false -tags='pqc05cross,pqc06cross' ./...`: PASS.
- `go vet -buildvcs=false -tags='pqc05cross,pqc06cross' ./...`: PASS.
- 전체 Go suite: 모든 패키지를 실행했으며 실패는 격리된 TCP listener가 필요한 세 root 시험뿐이었다. `listen 127.0.0.1:0: socket: operation not permitted`로 차단됐다.
- 동일 전체 Go suite에서 아래 세 시험만 이름으로 제외한 재실행: PASS, 나머지 전체 패키지 회귀 통과.
  - `TestPQC05WalletSDKCometIndexedRotation`
  - `TestPQC05WalletSDKCometIndexedCompetingRotations`
  - `TestRPCTransportLimitsAndCancellation`
- 전체 client suite: 945/945 PASS, 0 fail, 0 skipped. View 생성 두 번이 동일한지와 후보 소스 변경 없음도 검사했다.
- 기존 concurrency suite는 전체 Go 회귀에 포함되어 통과했다. 10,000건 cumulative profile은 별도 opt-in 실행했다.

## 기존 성능·동시성 + 확장 client 연동

- 하나의 격리 TEST DB에 100·1,000·10,000건을 누적하고, 상태 전이·비정상 종료 후 재개·검증된 백업/복원·10회 재시작·60초 SDK 조회 soak를 수행했다.
- 10,000건 `CLOSED_NO_ACTION` 상태, 복원본 digest와 원본 digest 일치, process restart 검증 PASS.
- DB: 5,170 bytes에서 6,764,353 bytes로 증가. 백업본은 6,765,645 bytes.
- SDK 조회 30회: 평균 0.372 ms, 최대 0.726 ms, P95 0.480 ms.
- 백업 3회: 평균 79.55 ms, 최대/P95 83.76 ms. 복원 3회: 평균 457.42 ms, 최대/P95 475.21 ms.
- 60초 soak: SDK 조회 160,003회, 전체 무결성 scan 33회, P95 0.513 ms, 최대 7.403 ms, 최대 heap-in-use 70,475,776 bytes.
- 실제 Core TEST SDK envelope를 확장 client `batch-perf.mjs`에 전달했다. Node parser 10,000회 평균 0.00860 ms, P95 0.00962 ms, 최대 0.319 ms.
- 결과는 로컬 synthetic TEST 데이터에 한정되며 chain/authorization 증거가 아니다.

## 실제 Chromium 시도

- Playwright 1.66.1 JS package는 로컬 npm cache에서 `/tmp`에 격리 설치했다. Playwright 공식 Chromium CDN 시도는 `cdn.playwright.dev` DNS `EAI_AGAIN`으로 실패했다.
- 이 환경에 Linux Chromium 바이너리가 없어 실제 브라우저 시험은 미실행이다. Windows Chrome은 WSL 격리 경계를 우회할 수 있어 실행하지 않았다. Node VM 시험은 실제 브라우저 시험으로 취급하지 않는다.
- OS 패키지/격리 정책은 변경하지 않았다.

## 개발계획·상태

- 고정 15단계/35작업 대조 자료를 확인했다. 이번 후보에 적용 가능한 서버 없는 복원·SDK·client·성능/동시성 기능은 구현 및 위 시험으로 확인했다. 남은 공개망/Devnet/EVM 운영·독립 검토·정식 genesis/release 조건은 로컬 TEST로 대체하지 않으며 개발 번호를 변경하지 않았다.
- 로컬 여유 공간 약 459 GB.
- GitHub 원격 변경 없음.
- 공식 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.
