# 실제 Core TEST DB → SDK → CLI → 클라이언트 E2E

## 실행 흐름

1. `TestPQC05FourIndependentTransactionDBsAndRestoredReplay`가 네 독립 영구 Core TEST DB에서 실제 합성 PQC 키 등록·교체 transaction을 적용하고, 기존 typed PQC SDK query의 sanitized 관찰 결과 두 건을 새로운 JSON 파일로 내보냈다. 저장 버전은 2/3, key version은 1/2, 등록 순번은 1/2다. 주소와 키 원문은 내보내지 않는다.
2. 같은 SDK 결과 파일 두 개를 새 `lqcd pqc-test-wallet-observation` 실행 파일에 입력하고 CLI 출력 JSON 두 개를 만들었다.
3. 별도 Core TEST 요청 DB에 `DRAFT → SUBMITTED → IN_REVIEW` 상태를 반영하고 종료·receipt 백업 후 CLI를 별도 프로세스에서 실행했다. CLI는 복원 copy를 SDK로 읽어 `request-cli.json`을 생성했다.
4. Node 22 client e2e test가 세 CLI 출력 파일을 실제 parser에 넣었다. 등록/교체 상태·지문 변경, `IN_REVIEW` 표시, 잘못된 값 거부와 계정/권한 필드 부재를 검사했다.
5. 확장 클라이언트 runner가 이 e2e test까지 포함해 947/947 통과했다. Runner는 TEST fixture restore/source immutability와 existing seccomp network fence도 계속 검사했다.

## 결과

- Core four-DB SDK registration/rotation export: PASS.
- Receipt-pinned recovery backup → Core/PQC SDK read → CLI JSON: PASS.
- CLI observation JSON → client parse/state display: PASS.
- Client 전체 회귀: 947 pass, 0 fail, 0 skipped.
- Go 1.25.9 build 및 독립 `go vet`: PASS.
- Wallet와 request는 독립 기록으로 유지되며 `NO_ACCOUNT_OR_AUTHORIZATION_LINK` 계약을 보존했다.

`sdk` outputs, CLI outputs, stdout/stderr/exit records, test summary 및 Go build/vet 증거가 같은 디렉터리에 있다. 첫 실행은 per-process seccomp가 Node test worker spawn을 막아 실패했다. 이를 보존하고 두 번째 실행에서 전체 runner와 같은 `--experimental-test-isolation=none` 옵션을 사용해 성공했다. 네트워크 정책은 바꾸지 않았다.

모두 오프라인 synthetic TEST 증거다. 공개망/실운영/분산 합의 증거가 아니다. Official 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO.
