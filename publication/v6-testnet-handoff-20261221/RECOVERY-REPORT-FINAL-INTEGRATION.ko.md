# 복구 보고서 Core·PQC SDK·CLI·클라이언트 통합 결과

대상은 최신 로컬 통합 후보를 보존 복제한 `v6-core-sdk-cli-report-full-e2e-20261221`이다. 이전 후보는 수정하지 않았다. 변경은 합성 TEST 보고서의 교차 프로세스 인계 및 기존 multi-validator TEST의 chain-config 순서 충돌에 한정했다.

## 구현 및 검증

- Core TEST DB 상태별 연동 시험이 DRAFT, SUBMITTED, IN_REVIEW, CLOSED, CANCELLED, EXPIRED의 여섯 보고서를 생성한다. export는 TEST 환경변수가 지정될 때만 동작하며 새 파일을 `O_EXCL`로 만들고 파일 동기화를 수행한다.
- `lqcd pqc-test-source-continuity-report <report-json>` 명령을 추가해 입력 크기 제한과 기존 SDK 스키마 검증을 적용한 뒤 canonical JSON을 출력한다. 운영 authority나 Mainnet 실행 권한을 추가하지 않는다.
- Core export의 EXPIRED 보고서를 CLI가 검증하고 canonicalize한 뒤, Node 클라이언트가 receipt를 작성·검증하고 생성된 오프라인 viewer에 상태와 무결성 안내를 표시하는 cross-process 시험을 통과했다.
- multi-validator Genesis 시험에서 Go 프로세스 전역 chain-config가 순서 충돌을 냈다. TEST 시험 자체만 자식 프로세스에서 실행하도록 바꿨으며 운영 보호 코드는 변경하지 않았다. 독립 InitChain 4개 비교도 같은 Genesis SHA-256, InitChain AppHash, first-state AppHash와 validator 집합을 확인했다.

## 실제 결과

- 전체 Go 모듈: `go test -tags='pqc05cross pqc06cross' -skip='^(TestPQC05WalletSDKCometIndexedRotation|TestPQC05WalletSDKCometIndexedCompetingRotations|TestRPCTransportLimitsAndCancellation)$' ./...` 통과. 11개 패키지 결과는 `evidence/go-full-regression-final.log`에 보존했다. 기존 격리/환경 의존 3개 시험은 제외 목록을 그대로 유지했다.
- Core·PQC SDK·CLI 전체 Go build 및 독립 `go vet` 통과. 출력과 종료 코드는 `evidence/go-build-final.*`, `evidence/go-vet-final.*`에 보존했다.
- 클라이언트 정식 runner: 951개 중 950 통과, 1 skip, 0 fail. 기존 seccomp fence에서 AF_INET, AF_INET6, AF_UNIX 생성 거부를 재확인했다. 기록은 `evidence/client-full-regression-fenced-final.*`이다.
- 실제 cross-process 복구 보고서 경로: Core·SDK 상태 fixture → CLI → receipt/viewer 81/81 통과. Core 및 CLI 출력 로그와 여섯 상태 JSON은 `evidence/report-e2e-*.log`, `source/evidence/core-sdk-cli-report-full-e2e-20261221/run-002/`에 보존했다.
- 최초 direct Node 호출은 runner 전용 fixture 변수가 없어 3개 파일 초기화에 실패했다. 해당 시도도 `evidence/client-full-regression-final.log`에 남겼다. fixture와 네트워크 fence를 공급하는 정식 runner 최종 결과는 위와 같이 통과했다.

## 확정 계획 및 상태

현재 서버 없이 추가 가능한 제품 경로로 TEST 연속성 보고서 CLI 인계 기능을 구현했다. 15단계 번호와 35개 작업 상태는 바꾸지 않았고 이 TEST 결과를 공식 PASS로 승격하지 않는다. 공개 Testnet 운영, 승인된 저장장치 및 다중 노드 시험, 독립 보안 검토와 출시 승인은 남아 있다. 공식 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO를 유지한다. GitHub 원격에는 접근하지 않았다.
