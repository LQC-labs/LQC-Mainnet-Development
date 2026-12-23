# 단일 TEST DB 누적 요청 통합 후보 (2026-12-20)

## 실제 실행 범위

최신 v6 성능 후보를 별도 복사한 뒤, 한 개의 신규 Core TEST LevelDB에 합성 복구 요청을 100 → 1,000 → 10,000건 누적했다. 1,000건 및 10,000건 append commit 직후 worker를 `os.Exit(23)`으로 종료해 프로세스를 갑자기 중단했다. 매번 새 프로세스가 같은 DB를 다시 열어 count·상태·전 레코드 canonical replay·SHA-256 digest를 확인하고 계속 처리했다.

범위 상태 전이는 한 번의 Core commit으로 기록한다. 각 단계에서 서로 다른 30개 record ID를 Core 데이터와 typed PQC SDK wallet query로 읽어 storage version, commit hash, status 및 빈 wallet 관찰의 일치를 확인했다. 최종 백업·receipt 검증 복원 후 10,000개 record digest는 원본과 일치했다. 이미 처리한 append와 상태 전이를 재요청하면 거부되고 DB commit version/hash는 바뀌지 않았다.

일반 전체 Go 회귀에서 이 부하 시험이 돌지 않도록 별도 `LQC_PQC06_BATCH_RUN=1` opt-in 플래그를 추가했다. 명시적으로 실행할 때만 TEST DB와 성능 출력 파일을 만든다.

## 저장·처리·조회 결과

| 누적 요청 수 | 상태 전이 후 DB 파일 크기 | 초기 대비 증가 | 새 요청 append | 범위 상태 전이 | 전체 검증 | SDK 조회 평균 / 최대 / P95 (30회) |
|---:|---:|---:|---:|---:|---:|---:|
| 100 | 238,499 B | 233,329 B | 6.31 ms | 6.33 ms | 1.34 ms | 0.340 / 0.522 / 0.415 ms |
| 1,000 | 1,281,795 B | 1,276,626 B | 21.58 ms (900건) | 37.39 ms (900건) | 11.61 ms | 0.485 / 1.510 / 1.142 ms |
| 10,000 | 5,918,720 B | 5,913,551 B | 186.78 ms (9,000건) | 338.08 ms (9,000건) | 98.45 ms | 0.351 / 0.712 / 0.396 ms |

초기 빈 TEST DB는 5,169 B였다. 10,000건의 해당 checkpoint 크기는 시작 대비 약 **591.4 B/record** 증가다. LevelDB가 재시작 때 파일을 정리·compact해 파일 크기 합계는 단조 증가하지 않았다. 예를 들어 10,000건 append 직후 3,783,210 B에서 restart 검증 후 2,503,445 B로 바뀌었지만 전체 count·status·record digest는 유지됐다. 최종 상태 전이 직후 크기와 종료 후 backup 작업이 다시 연 DB의 파일 크기는 구분해 기록했다.

Backup은 70.15 ms, backup 사본은 3,997,108 B, 별도 restore 프로세스 전체는 432.84 ms였다. 복원 후 full record SHA-256과 원본이 일치했다.

10,000건 상태 전이 worker의 GC 후 Go heap 값은 `HeapAlloc` 72,009,920 B, `HeapInuse` 110,141,440 B였다. 이 값은 Go heap 통계이며 OS 전체 RSS가 아니다. 전체 scan과 30회 SDK query 결과는 [최종 profile](/home/user/lqc-work/active-mainnet-pqc-integration-20261220/v6-cumulative-test-candidate-20261220/evidence/recorded-final2-cumulative-profile.json)에 있다.

### Client 파서

Core/PQC SDK가 실제 출력한 복원 envelope를 offline client parser에 입력했다.

| 반복 수 | 평균 / 최대 / P95 | RSS |
|---:|---:|---:|
| 1 | 0.490 / 0.490 / 0.490 ms | 44.82 MiB |
| 100 | 0.015 / 0.112 / 0.033 ms | 45.19 MiB |
| 1,000 | 0.012 / 0.817 / 0.014 ms | 52.19 MiB |
| 10,000 | 0.0088 / 0.375 / 0.0111 ms | 54.04 MiB |

client 전체 회귀는 Node v22.16.0에서 **189/189 PASS**였다. 새 parser 시험은 상한, checkpoint/status 불일치, 중복 JSON key, 과대 입력을 확인했다.

## 결함 분석과 개선

기존 mutation 경로는 commit 뒤 전체 batch를 다시 decode하고 hash scan했다. 시험이 restart 후 전체 검증을 추가하므로 10,000건에서 full O(n) scan을 반복했다. mutation 결과를 commit checkpoint/count/generation으로 바꾸고, 전체 record replay/hash를 `VerifyPQC06TestRequestBatch`에 분리했다. 변경 시에는 입력 전체를 먼저 검증하고 single commit으로 기록하는 동작을 유지했다.

기존 비교 profile에서는 10,000건 append와 restart 검증 합계가 448.03 ms였고, 현재는 354.82 ms로 **20.8% 감소**했다. 9,000건 상태 전이와 명시적 full verification 합계는 636.16 ms에서 436.53 ms로 **31.4% 감소**했다. 이는 같은 로컬 장비에서 측정한 두 실행의 차이이며 반복 신뢰구간을 뜻하지 않는다. [비교 전 profile](/home/user/lqc-work/active-mainnet-pqc-integration-20261220/v6-cumulative-test-candidate-20261220/evidence/cumulative-profile-rerun.json)과 최종 profile에 각 수치가 있다.

## 통합 회귀와 보호 상태

- 전체 Go `build` 및 `vet`: **PASS**.
- 전체 Go 회귀: 신규 `app/pqc06batchtest` 및 다른 실행 가능한 Go 패키지 통과. 기존 app indexed Comet rotation 두 경로와 node RPC transport 시험은 loopback socket `operation not permitted`로 실패했다. 세 환경 차단 시험은 통과로 처리하지 않았다.
- Full Go, 10k TEST profile, client 회귀는 네트워크 denial harness 아래 실행했다. AF_INET·AF_INET6·AF_UNIX socket 거부를 확인했고 하위 프로세스가 격리를 상속했다.
- 공식 개발 번호 **10/15 BLOCKED**, PQC-06 **BLOCKED**, MAINNET **NO-GO** 유지. Public Testnet 및 승인된 전용 storage evidence는 서버 없는 시험으로 대체하지 않는다. GitHub 원격 변경은 없다.
- 실행 후 `/home/user/lqc-work` 여유 공간은 500,454,236,160 B(약 466 GiB)로 100GB 목표를 넘는다. 기존 후보와 개발자료는 보존했다.

## 검증 자료

- `evidence/recorded-final2-cumulative-profile.json`: stage별 DB 파일 크기, 상태·digest, process restart, 메모리, 지연시간.
- `evidence/recorded-final2-cumulative-client-profile.json`: 실제 SDK 봉투의 Node parser 측정.
- `evidence/recorded-final-go-test-full.log`, `recorded-final-client-full.log`, `recorded-final-go-build.log`, `recorded-final-go-vet.log`, `recorded-final-batch-profile.log`: 원시 실행 로그와 대응 `.exit` 코드.
- `SOURCE-DIFF.json`, `SOURCE-SHA256SUMS`, `evidence/EVIDENCE-SHA256SUMS`, `CANDIDATE-SHA256SUMS`: 소스 대조와 SHA-256 검증.
