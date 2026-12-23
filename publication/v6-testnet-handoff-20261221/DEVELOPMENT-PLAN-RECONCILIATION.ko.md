# 고정 15단계 및 35개 작업표 대조

기준 문서는 보존된 `evidence/fixed-15-step-plan-audit-extract.txt` (01–15 계획)와 `evidence/fixed-master-35-task-plan-extract.txt` (고정 35개 작업 관리판)입니다. 두 번호 체계는 별도이며 이번 대조로 상태/번호를 수정하지 않았습니다. 35개 표의 기존 상태는 재검토용 baseline입니다. 관리판 규칙상 후보 빌드나 로컬 시험만으로 PASS 인정하지 않습니다.

## 15단계

15개 단계의 원문 완료조건 및 로컬 증거/차단 사유는 sibling `PLAN-15-TRACE.ko.md`에 보존되어 있습니다. 이번 후보는 02의 CLI help와 04의 RPC 내부 lifecycle 시험, 09의 TEST 안정성 증거를 보강합니다. 10 공개 Testnet은 운영 서버가 필요해 **BLOCKED**이며 10/15 판정은 유지합니다. 11–15의 공개·출시·운영 조건은 이 TEST 후보가 충족하지 않습니다.

## 35개 고정 작업

| 고정 ID | 마스터판 상태 | 이번 후보와 대조한 결과 |
|---|---|---|
| 01.01 | REVIEW | 백서/Flow 기준 승인 자료 없음; 미완료 |
| 01.02 | REVIEW | 정식 아키텍처/모듈 경계 승인 없음; 미완료 |
| 01.03 | NOT STARTED | 정식 chain ID/denom/token 승인 없음; 미완료 |
| 01.04 | NOT STARTED | 배분/거버넌스/운영 정책; 코드 TEST로 대체 불가 |
| 02.01 | EVIDENCE REPORTED | 고정 dependency와 전체 build 재확인; 공식 증거 재대조/승인 미완료 |
| 02.02 | EVIDENCE REPORTED | config 경계 시험은 소스에 존재; 공식 설정/경계 증거 대조 필요 |
| 02.03 | EVIDENCE REPORTED | 전체 build와 새 root/Genesis/Mainnet draft CLI help 시험 통과; formal PASS 아님 |
| 02.04 | REVIEW | Flow 체인/주소/단위 호환 기준 문서 승인 없음 |
| 03.01 | EVIDENCE REPORTED | 기존 Genesis TEST 증거 유지; 현 source hash 계보 재연결 필요 |
| 03.02 | EVIDENCE REPORTED | 기존 단일 validator/gentx 자료 유지; 최신 source 통합 승인 미완료 |
| 03.03 | EVIDENCE REPORTED | 과거 블록/재시작 자료 유지; current candidate node 실행 증거와 연결 필요 |
| 03.04 | NOT STARTED | 정식 Mainnet Genesis/hash 없음 |
| 03.05 | NOT STARTED | 정식 validator key/권한/voting power 없음 |
| 04.01 | EVIDENCE REPORTED | RPC 조회 adapter 존재; 실제 Devnet end-to-end 요구는 미완료 |
| 04.02 | REVIEW | 전송/배포/호출/영수증 실제 EVM 증거 불충분 |
| 04.03 | EVIDENCE REPORTED | `evmrpc.go`는 cloud/local 동일 SHA; 새 in-memory body/batch/cancel 시험 통과. 실제 listener 시험은 격리 차단 |
| 04.04 | EVIDENCE REPORTED | 전체 build/vet 통과; full suite에서 loopback 3시험 차단, Linux CI 증거 별도 필요 |
| 05.01 | EVIDENCE REPORTED | MetaMask/Flow 과거 기록 유지; 현 후보 E2E 범위 아님 |
| 05.02 | EVIDENCE REPORTED | 과거 Vault 배포 자료 보존; 재대조 필요 |
| 05.03 | EVIDENCE REPORTED | 오프라인 harness 자료 보존; 실제 deploy 상태 아님 |
| 05.04 | EVIDENCE REPORTED | ABI/artifact 과거 검증 자료 보존; 현재 체인 배포가 아님 |
| 05.05 | EVIDENCE REPORTED | offline role/backend 자료 보존; source/승인 재대조 필요 |
| 05.06 | EVIDENCE REPORTED | home 경로 안전 TEST 자료 보존; source/승인 재대조 필요 |
| 05.07 | BLOCKED | isolated bootstrap/RPC 실관측 차단; 격리 해제하지 않음 |
| 05.08 | NOT STARTED | Vault/Lending/Oracle 실제 배포 필요 |
| 05.09 | NOT STARTED | 실제 ledger/Oracle freshness/value 필요 |
| 05.10 | NOT STARTED | 실제 Flow E2E/17 SKIP 해소 필요 |
| 06.01 | NOT STARTED | 정식 Genesis 독립 재현 필요 |
| 06.02 | NOT STARTED | 운영 network/RPC/firewall/backup plan 필요 |
| 06.03 | NOT STARTED | 독립 보안·경제·운영 심사 필요 |
| 06.04 | NOT STARTED | 릴리스 artifact/hash/approval/GO 필요 |
| 06.05 | NOT STARTED | 명시적 GO 전 first block 금지 |
| 07.01 | NOT STARTED | 출시 후 운영/관측 단계 |
| 07.02 | NOT STARTED | 출시 후 Flow 단계 활성화 |
| 07.03 | NOT STARTED | 출시 후 회귀/보안/운영 보고 |

## 서버 없이 적용한 변경

35개 표 중 현재 코드만으로 보강할 수 있었던 02.03 CLI help 누락을 TEST로 구현했습니다. 실제 `lqcd` 명령 구조 기준으로 root help에 지원 명령을, Genesis help에 validate/Mainnet draft, Mainnet draft help에 create/validate를 확인하고 `keys` 명령이 노출되지 않음을 검사합니다. 04.03 no-socket RPC transport와 PQC proposal helper 시험은 최신 local candidate에 이미 존재했고 이번 후보에서 fence 하에 재확인했습니다.

Cloud source는 local보다 오래된 PQC06 service checkpoint revision만 검사하고, local은 batch generation까지 storage version 일관성에 포함합니다. 따라서 cloud 버전으로 되돌리지 않았습니다. local-only batch performance, cumulative DB, SDK wrappers 및 189-case client suite도 보존했습니다. 공개 server/Devnet/Flow 배포가 필요한 나머지 미완료 항목은 격리 유지 조건 아래 구현/완료할 수 없으며 BLOCKED/미완료로 유지합니다.
