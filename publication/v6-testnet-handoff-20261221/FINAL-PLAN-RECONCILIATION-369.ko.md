# 369개 기준 통합 후보 최종 대조 — 2026-12-20

대상은 보존된 `v6-terminal-state-screen-sync-20261220`에서 복제한 별도 후속 후보다. 기존 후보와 이전 검증자료는 유지했다. 이 문서는 확정된 15단계 번호와 고정 35개 작업 ID를 합치거나 상태를 승격하지 않는다. 공식 개발 번호 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO를 유지한다.

## 계획 대조

확정 계획 원문은 [`PLAN-15-TRACE.ko.md`](PLAN-15-TRACE.ko.md)와 `evidence/fixed-15-step-plan-audit-extract.txt`; 35개 원문/판정 baseline은 [`FINAL-PLAN-AUDIT.ko.md`](FINAL-PLAN-AUDIT.ko.md)와 `evidence/fixed-master-35-task-plan-extract.txt`다. 공식 완료 조건의 후보별 연결은 다음과 같다.

| 계획 범위 | 후보 소스·증거 | 남은 완료 조건 |
|---|---|---|
| 01–02 Core 통합 및 체인 설정 경계 | `source/` Core/SDK/CLI, 기존 Go·CLI 회귀 증거, 이번 정적 Testnet 설정 검증 | 공식 값/정책 승인과 계획서가 요구하는 source-to-evidence 공식 검토는 미완료 |
| 03–04 실행·단일 validator·블록/RPC | 보존된 Core InitChain, 저장/복원, CLI 및 TEST DB 검증 | 실제 validator 기동·서명·listener 기반 검증은 미실행 |
| 05–07 EVM·Flow·다중 노드 | 오프라인 EVM/Flow 자료, 4-validator 합성 Genesis와 loopback topology 정적 결속 | 실제 EVM/Flow 종단 시험 및 다중 노드 합의·장애복구는 미완료 |
| 08–09 보안·안정성 | 기존 TEST 회귀·상태 전이·백업 복원 자료와 이번 malformed input 거부 시험 | 독립 보안 검토와 체인 운영 수준 장시간/동기화 조건은 미완료 |
| 10 공개 Testnet | 서버 인계 절차 및 사전검증 도구만 준비 | **BLOCKED**: 실제 격리 환경, 인프라, 승인된 노드 실행/합의 시험 필요 |
| 11–15 공개 시험·릴리스·심사·출시·운영 | 관련 절차와 artifact는 보존 | 공개망, 독립 GO, 승인 및 출시 후 관측이 필요; 미완료 |

35개 고정 작업의 현재 disposition은 baseline 표와 동일하다. 01.01–01.02 REVIEW, 01.03–01.04 NOT STARTED, 02.01–02.03 EVIDENCE REPORTED(공식 PASS 아님), 02.04 REVIEW; 03.01–03.03 및 04.01/04.03/04.04 EVIDENCE REPORTED, 03.04–03.05 NOT STARTED, 04.02 REVIEW; 05.01–05.06 EVIDENCE REPORTED, 05.07 BLOCKED, 05.08–05.10 NOT STARTED; 06.01–06.05 및 07.01–07.03 NOT STARTED. 이번 정적 입력 검증 추가는 어떤 공식 작업도 PASS로 바꾸지 않는다.

## 이번 서버 없는 기능 개선

Testnet preflight가 malformed IPv6 URL에서 던지던 파서 예외를 `INVALID_CONFIG` 오류로 바꿨다. 새 `strict_json.py`는 manifest와 통합 입력의 중복 object key를 모든 깊이에서 거부한다. Genesis 검사기는 nested profile/key/description/power/topology 자료형을 검증한 뒤 상태 코드를 반환하며, 유효하지 않은 값으로 예기치 않은 `AttributeError`, `TypeError` 또는 `ValueError`가 나오지 않게 했다. 합성 Genesis는 계속 TEST 전용이다.

변경 파일은 `source/tools/lqc-testnet-preflight/{strict_json.py,preflight.py,unified_runner.py,test_preflight.py,test_unified_runner.py}`다. 변경 중심 회귀는 preflight 11개와 unified runner 10개, 총 21개 통과; 기존 infra evidence verifier 8개도 통과했다. 합성 4-validator CLI 실행은 `TESTNET_GENESIS_BOUND_STATIC`을 반환했다. 출력은 노드를 시작하거나 저장소에 쓰지 않으며 `can_start_nodes=false`, `can_write_storage=false`, `can_claim_public_testnet_pass=false`를 유지한다. 결과는 `evidence/final-plan-preflight/`에 보존했다.

## Testnet 인계 준비와 실행 경계

[`TESTNET-SERVER-HANDOFF.ko.md`](TESTNET-SERVER-HANDOFF.ko.md)와 `source/tools/lqc-testnet-preflight/README.ko.md`의 기존 단계형 인계 절차를 유지한다. 후보는 4-validator TEST profile, Genesis hash·validator id/operator·consensus key hash·voting power·last power 일치, loopback 주소 및 포트 충돌, R2 mount identity/여유 공간 정적 게이트를 확인한다. 서버 구축 후에도 별도 승인된 환경에서 장치 식별, R2 write/readback/restore, 노드 기동, 동기화·합의·장애 시험을 수행해야 한다. 이번 변경은 기존 네트워크 격리를 풀거나 운영 Genesis/키/노드를 만들지 않았다.

2026-12-20 측정 시 workspace 여유는 `df` 기준 439 GiB였다(100 GB 목표 초과). GitHub remote 작업은 수행하지 않았다.
