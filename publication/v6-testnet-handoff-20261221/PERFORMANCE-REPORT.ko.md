# v6 성능 후속 통합 후보 (2026-12-20)

## 측정 범위

- TEST 전용 벤치마크를 추가했다. 격리 TEST 프로세스가 Core DB를 하나씩 생성해 SUBMIT/MARK_REVIEW 처리, Core commit, PQC SDK typed query, JSON envelope 생성, 종료 후 manifest+SHA-256 receipt 백업을 실행한다. 별도 TEST 프로세스에서 receipt를 검증해 복원하고 SDK checkpoint/hash 일치를 확인했다. 프로세스 전역 chain-config 초기화 제약 때문에 DB 생성과 복원은 프로세스를 나눴으며 전역 설정이나 격리 정책은 변경하지 않았다.
- 규모는 1·4·16개의 독립 요청 DB를 순차 처리하는 배치이며 한 DB 안의 행 수를 늘린 부하는 아니다. 각 규모에서 7개 배치를 실행했다. 평균/최대/P95는 7개 배치 샘플을 기준으로 nearest-rank 계산했으므로 P95가 최대 샘플과 같다. 배치 시간에는 하위 TEST 프로세스 시작 비용이 포함된다.
- 메모리는 Go TEST 프로세스별 GC 후 heap 통계와 반복 누적 할당을 기록했다. Client는 Go가 실제 생성한 606-byte SDK envelope를 기존 JavaScript request state parser에 전달해 1·100·1,000·10,000회 측정했다.

## Core + PQC SDK 결과 (ms)

| 독립 DB/배치 | 배치 평균 / 최대 / P95 | 요청 처리 평균 / 최대 / P95 | commit 평균 / 최대 / P95 | SDK 조회 평균 / 최대 / P95 | 백업 평균 / 최대 / P95 | 복원+SDK 평균 / 최대 / P95 |
|---:|---:|---:|---:|---:|---:|---:|
| 1 | 760.275 / 975.745 / 975.745 | 18.124 / 51.532 / 51.532 | 199.668 / 268.138 / 268.138 | 1.001 / 1.637 / 1.637 | 34.867 / 45.285 / 45.285 | 207.201 / 276.074 / 276.074 |
| 4 | 2822.939 / 3220.470 / 3220.470 | 11.862 / 24.872 / 24.872 | 210.738 / 322.746 / 322.746 | 0.812 / 0.927 / 0.927 | 27.157 / 33.853 / 33.853 | 179.464 / 199.381 / 199.381 |
| 16 | 8781.752 / 11708.610 / 11708.610 | 17.210 / 74.327 / 74.327 | 172.368 / 269.160 / 269.160 | 0.627 / 0.724 / 0.724 | 17.686 / 21.732 / 21.732 | 140.552 / 173.664 / 173.664 |

Core memory: 147 request DB instances; mean post-GC heap allocation 27.48 MiB
max post-GC heap in-use 41.77 MiB
aggregate allocated bytes 10,502,329,336 (summed across independent processes; not a single-process peak).

## Client parser 결과

| 반복 횟수 | 평균 ms | 최대 ms | P95 ms | 관측 RSS MiB |
|---:|---:|---:|---:|---:|
| 1 | 0.578460 | 0.578460 | 0.578460 | 44.94 |
| 100 | 0.046084 | 0.690610 | 0.074026 | 51.94 |
| 1,000 | 0.025202 | 0.541669 | 0.030684 | 52.94 |
| 10,000 | 0.022335 | 0.342131 | 0.028949 | 56.08 |

## 회귀·계획 대조

- PQC06 benchmark opt-in TEST 실행: 147 독립 요청 DB, 각 복원 별도 TEST 프로세스, checkpoint/hash 일치 확인 통과. Client parser 벤치마크 통과. Client 전체: Node v22.16.0, 185/185 PASS, 네트워크 펜스 하 실행. 전체 Go build 및 go vet 통과.
- 전체 Go `go test ./...`: `app/pqc05wallet`, app/internal fixtures, chain config, cmd/lqcd, genesis 등은 통과. 기존 OS loopback socket 생성이 필요한 app의 indexed rotation 2개와 node RPC transport test는 `socket: operation not permitted`로 실패했다. 세 건은 실패/환경 차단으로 그대로 표기한다. In-memory/no-socket 내부 검증은 직전 v6 후속 결과대로 통과했으나 OS socket 통합시험 성공으로 간주하지 않는다.
- 공식 개발 순서 10/15 BLOCKED와 PQC-06 BLOCKED 유지. 기존 계획 자료 기준 10단계는 공개 Testnet 가동 및 R2 전용 storage evidence가 필요해 서버/외부 승인 없이 완료할 수 없다. v6 기능과 TEST backup/restore 보호 조건에 추가로 서버리스 제품 미완료 기능은 확인되지 않았다. 독립 보안 검토 회신을 기다리며 개발을 멈추지 않았다.
- 실행 후 `/home/user/lqc-work` 실측 여유 공간은 501,637,390,336 bytes(약 467.1 GiB)로 100GB 목표를 넘는다. 기존 후보와 개발자료는 보존했다. GitHub 원격 변경은 없다. PQC-06 BLOCKED, MAINNET NO-GO 유지.
