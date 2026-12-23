# v6 후속 집중 검증 기록 (2026-12-20)

## 기준 후보·소스 차이

v6 ZIP와 이전 후보는 그대로 보존했다. 테스트는 v6 복원 소스에 대해 263개 소스 매니페스트를 실행 전후 확인했다. 새 후속 복사본은 265개 파일이며 차이는 다음뿐이다.

- `node/evmrpc.go`: 생산용 loopback `net.Listen` 검증·호출은 그대로 두고, RPC handler 구성과 이미 만들어진 listener에 HTTP lifecycle을 붙이는 내부 함수를 분리했다. 실제 실행 경로는 그대로 helper를 사용한다.
- `app/qshield_wallet_comet_index_unit_test.go`: 두 차단 Comet 시험의 공통 proposal 삽입 로직을 socket 없이 직접 검증한다.
- `node/evmrpc_inmemory_test.go`: OS socket 없이 `net.Pipe` listener로 동일 HTTP handler의 1 MiB body 제한, 16-call batch 제한, parent cancel 이후 HTTP Serve 종료를 검증한다.

`SOURCE-DIFF.json`와 `FOLLOWUP-SOURCE-SHA256SUMS`가 이전 v6 소스와 정확히 대조한다. `openEVMRPC`는 numeric IPv4 loopback 검증 뒤 기존 방식으로 bind하며 격리 정책은 바뀌지 않았다.

## 결과

- v6 client: Node 22.16.0, 17개 test 파일에서 **185/185 PASS**. test source copy의 사전/사후 SHA 목록이 같았다.
- 추가 internal no-socket 시험: proposal rotation 삽입 **PASS**, RPC 제한·cancel 종료 **PASS**. 두 test를 기존 `network-fence-reference.py`로 재실행해 socket/socketpair/connect/listen이 EPERM 차단된 상태에서도 통과함을 확인했다.
- Core·PQC SDK 전체 `go build`: **PASS**.
- Core·PQC SDK 전체 `go vet`: **PASS**.
- 전체 Go 통합 회귀: 실행 완료. `app/pqc05wallet`, 내부 pqc05/pqc06 fixture, chain config, cmd/lqcd, genesis는 통과. app의 두 Comet indexed rotation 시험과 node의 RPC transport 시험만 기존 loopback `EPERM`으로 실패. 전체 regression exit 1이며 세 시험을 PASS로 처리하지 않는다.
- SDK·Core 요청 backup/restore, terminal 상태, 복원본 독립 진행, 손상·누락 backup 거부, typed observation pair 10개 test family를 `-count=3`으로 반복: **105 test run events, 0 failures**, package 53.835초. 저장장치/network 변경 없이 temp TEST DB에서 실행했다.

해당 반복 시간은 TEST 회귀 소요시간이지 throughput 성능 기준은 아니다. 소스에는 별도 Benchmark 함수가 없어 TPS·운영 성능을 주장하지 않는다.

## Cloud 942 비교

942건 cloud run의 source version, source manifest, test inventory/log는 로컬 자료와 연결된 LQC tracking page 첨부에서 찾지 못했다. 185건 local client suite는 v6 기준임을 확인했다. 과거 보존된 Node 24 client baseline은 25건/178 frozen-source checks로, 942 결과가 아니다. 자세한 차이는 `CLOUD-LOCAL-TEST-SCOPE-20261220.ko.md` 참조한다. count만으로 소스 일치를 단정하거나 185건을 942건과 동등 범위로 취급하지 않았다.

## 개발계획 및 보호 상태

공식 개발 번호 **10/15**를 유지한다. 10단계 완료는 실제 공개 Testnet 가동을 요구하며, R2의 전용 저장장치·공급자 증거·승인된 write trial 차단은 서버 없는 소스 변경으로 대신 완료할 수 없다. v6에 이미 포함된 serverless Core·PQC-06·client 기능을 재검증하고, loopback 경계 테스트를 in-memory 방식으로 추가했다. 그 외 단계 순서를 건너뛸 신규 제품 기능은 발견되지 않았다.

독립 보안 검토 회신을 기다리며 중단하지 않았고 로컬 개발·검증을 진행했다. GitHub 원격 변경 없음. 100GB 목표 유지: 마지막 여유 `502,201,171,968` bytes. PQC-06 **BLOCKED**, MAINNET **NO-GO**.
