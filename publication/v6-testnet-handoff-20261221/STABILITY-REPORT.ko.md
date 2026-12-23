# v6 누적 TEST 장시간 안정성 후보 결과

## 상태와 범위

- 후속 후보: `v6-longrun-stability-candidate-20261220` (v6 누적 TEST 후보의 새 복사본)
- 목적: 단일 Core TEST DB에 10,000건 누적, abrupt process 종료 후 복구, 3단계 상태 전이, 중복 요청 거부, 재시작, 백업/복원, SDK 장시간 조회를 검증.
- 네트워크 격리: 프로파일과 전체 Go 회귀시험에 기존 fence를 적용. TCP/UDP 및 Unix socket 연결은 차단 상태임을 기록.
- 상태표시: 공식 개발 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지. 이 데이터는 synthetic TEST queue로 체인·운영 자산·권한과 연결되지 않음.

## 무결성 및 최적화 비교

`evidence/optimization-integrity-equivalence.json`의 5개 이전/이후 체크포인트에서 count, status 분포, canonical bytes와 record SHA-256이 모두 같음. Full replay 검증 기능 자체는 유지했고, 성능 경로는 mutation 응답에서 중복 O(n) 검증을 제거함. 이에 따라 빠른 mutation API는 commit checkpoint를 반환하고, 별도 `VerifyPQC06TestRequestBatch` 또는 새 `*Verified` API가 전체 replay/hash 검증을 수행함. 테스트는 양쪽 API를 모두 사용.

- 100건 제출 완료 SHA-256: `4a7e3b5165e223b06149155402841b6e0062ea40db3f5ec94235c0e6047dc723`
- 1,000건 제출 완료: `928665f25789993c8d4e3ca3316951385f8926696dcd95489d4fb3849be33e80`
- 10,000건 제출 완료: `81f72e5c86b9f1724cc66a5ddc012b633ebb1d3672ca7cd91868774cda8f2eba`
- 10,000건 최종 CLOSED_NO_ACTION: `1551cfd2f0ec0b064e7a9f3460be93278d9e19041f24eda65620d6defd147034`

최적화 전후 비교는 기존 보존 프로파일의 동일 상태 체크포인트를 대상으로 하며, 최신 stress run은 추가 IN_REVIEW/종료/복원/soak 단계를 새로 검증함.

## 장시간 / 중단 / 중복 처리 결과

- 1,000건과 10,000건 append commit 직후 프로세스를 의도적으로 비정상 종료(exit 23)하고 새 프로세스에서 replay 및 hash 확인: 통과.
- 10,000건 전체 SUBMITTED → IN_REVIEW → CLOSED_NO_ACTION 전이 및 commit 후 중단/재시작: 통과. 버전 7 → 8 → 9.
- 이미 적용한 transition/중복 append 재시도 거부 후 version와 commit hash 불변 확인: 통과.
- terminal 10,000건 clean restart 10회, source digest/count/state 매회 동일: 통과.
- 독립 복원본 3회: 원본 digest/state/count와 일치. 각 복원본 별도 TEST 프로세스에서 열고 검증.
- 120초 soak: 90,000 typed SDK read, 19회 full scan, 최종 10,000건 모두 CLOSED_NO_ACTION, digest와 commit hash 유지. query 평균 1.254ms, P95 1.618ms, 최대 24.366ms. post-GC heap in-use 최고 70,483,968 bytes.
- 3회 백업 평균 256.8ms, 최대/P95 447.2ms. 복원 평균 1,373.5ms, 최대/P95 1,409.3ms. 표본이 3회이므로 P95는 사실상 최대 표본값.
- Node 클라이언트 전체 회귀: 189/189 통과.

## 빌드와 회귀

- Core 전체 `go build`: 통과.
- 독립 Core `go vet`: 통과.
- 누적 10,000건 장시간 TEST 프로파일: 통과 (148.1초, 그중 soak 120.5초).
- 전체 Go 모듈 회귀: 나머지 package 통과했으나 기존 격리로 인해 TCP listen이 필요한 3개 시험이 차단되어 exit 1. 실패는 `TestPQC05WalletSDKCometIndexedRotation`, `TestPQC05WalletSDKCometIndexedCompetingRotations` 내부 enrollment worker의 `listen tcp 127.0.0.1:0: operation not permitted`, `TestRPCTransportLimitsAndCancellation`의 동일 차단임. 격리 정책을 바꾸거나 우회하지 않음. 이 결과는 기능 실패 판정이 아니라 현재 환경에서 실행 불가인 환경 의존 시험으로 남김.

## 성능 관찰 및 다음 개발 항목

단일 DB 10k 전체 replay/verify는 약 0.35–0.45초(soak 마지막 verify 347.9ms)였고, 백업/복원은 약 0.26/1.37초였다. 이전 mutation에서 중복 전체 검증을 제거한 효과와 데이터 동일성을 함께 기록함. 반복 restart 중 최고 2.17초는 한 표본이며 결과 불일치는 없어 재현성 있는 결함으로 판정하지 않음.

이 checkout에 확정된 15단계 개발계획 원문이 없어서 나머지 계획 항목의 완료 판정은 보류. 이번 범위에서 계획 임의 변경은 하지 않았음. 서버 없는 추가 기능은 요청 중단/복구·중복 방지·백업/복원·Core/SDK 클라이언트 검증에 대해 구현하고 TEST로 확인함. 메인넷 기능 완료로 해석하지 않음. 환경 의존 시험은 외부/별도 승인 없이 격리를 유지한 채 BLOCKED로 기록함.

## 보존 증거

실행별 stdout와 exit code는 `evidence/recorded-stability-*.log` 및 `.exit`, 상세 수치는 JSON으로 보존. 이 보고서와 candidate 전체 SHA-256 manifest는 후보 root에 둠. GitHub 원격에는 접근하지 않음.
