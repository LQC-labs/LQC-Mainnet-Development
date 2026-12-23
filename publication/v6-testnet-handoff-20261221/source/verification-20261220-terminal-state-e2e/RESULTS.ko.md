# 키 교체 및 복구 요청 terminal 상태 화면 반영 E2E

## 실제 Core TEST DB 데이터 흐름

- 네 독립 Core TEST DB에서 등록·키 교체 tx를 처리하고 SDK가 읽은 별도 관찰 JSON을 출력했다. 등록 상태는 저장 버전 2 / 키 버전 1 / 순번 1, 교체 후는 저장 버전 3 / 키 버전 2 / 순번 2다. 지문이 바뀐 것도 확인했다.
- 각 wallet JSON을 `lqcd pqc-test-wallet-observation`에 입력해 CLI 출력으로 만들고 client parser에서 화면 상태로 변환했다. 계정 주소와 키 바이트를 포함하지 않았다.
- 별도 request TEST DB 네 개에서 `IN_REVIEW`, `CLOSED_NO_ACTION`, `CANCELLED`, `EXPIRED` 상태를 각각 실제로 저장했다. DB를 닫고 receipt-pinned backup을 만든 다음, 별도 CLI process가 backup copy를 복원하고 Core/PQC SDK query 결과를 출력했다.
- client parser와 기존 화면 binding은 네 CLI 결과 모두를 수락하고 각 상태 라벨, revision, storage version을 대조했다. 등록 화면을 키 교체 JSON으로 갱신한 뒤 버전 3/key version 2가 보이는지, 요청 화면에 종료·취소·만료 상태 및 revision/expiry가 각각 반영되는지 실제 DOM fixture로 확인했다. terminal 상태는 revision 3 / 저장 버전 4, IN_REVIEW는 revision 2 / 저장 버전 3으로 맞았다. 불일치한 walletRegistered 및 invalid wallet key version 입력은 거부했다.
- 기존 request parser의 terminal-state display labels가 실제 CLI/SDK 결과와 맞는 것을 검증했다. wallet과 request는 `NO_ACCOUNT_OR_AUTHORIZATION_LINK` 계약대로 분리했다.

## 회귀 및 증거

- Node v22.16.0 expanded client suite: 947/947 PASS, 0 FAIL, 0 SKIP. 기존 runner의 TEST fixture copy/restore, source immutability 확인과 seccomp network-deny filter를 유지했다.
- Go 1.25.9 Core/SDK/CLI TEST integration과 CLI oversized-input error test PASS.
- Core, PQC SDK, CLI build PASS; independent `go vet` PASS.
- 실제 sanitized SDK JSON, CLI JSON, stdout/stderr/exit, suite TAP, flow record SHA-256이 이 디렉터리에 보존돼 있다.
- 첫 Node E2E 시도는 seccomp 아래 `node --test` worker spawn이 거부됐다. 실패 자료를 보존하고 전체 runner와 동일하게 `--experimental-test-isolation=none`을 사용해 통과했다. filter나 network policy를 바꾸지 않았다.

모두 오프라인 합성 TEST 자료다. 실운영 키/복구, 공개망 또는 분산 합의 검증이 아니다. 공식 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO.
