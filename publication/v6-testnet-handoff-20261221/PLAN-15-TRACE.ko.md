# 확정 15단계 원문 대조

## 기준 원문과 번호 체계

확정 원문은 `evidence/official-15-step-master-plan-extract.md` 및 `evidence/fixed-15-step-plan-audit-extract.txt`에 보존했습니다. 추출물에는 2026-11-21 `LQC MAINNET MASTER DEVELOPMENT PLAN v1.0`, CURRENT NUMBER 01/15, 15개 단계/완료조건과 순서 불변 규칙이 포함됩니다. 보존된 `plan-original-inputs.sha256`와 `plan-original-inputs-check.log`는 당시 원본 PDF/XLSX/ZIP의 SHA-256 확인 기록입니다. 기존 35개 고정 작업 마스터판은 별도 `evidence/fixed-master-35-task-plan-extract.txt`로 보존했습니다. 35개 ID 체계와 순서가 고정된 15단계를 하나의 번호표로 합치거나 재번호화하지 않았습니다.

## 현재 후보 소스·증거에 대한 판정

아래 상태는 이 로컬 후보의 증거 적합성만 나타냅니다. 확정 계획의 PASS/승인 상태를 변경하지 않으며, `EVIDENCE REPORTED`나 옛 증거는 현재 후보 PASS로 승격하지 않았습니다.

| 번호 | 공식 완료 조건 | 이 후보에서 대조한 범위 | 현재 판정 / 남은 조건 |
|---|---|---|---|
| 01 | Cosmos EVM 및 Core 1/1·2/2 코드/증거 연결, 실제 소스·빌드·관련 시험 | 최신 후보 source, 전체 build, Go 회귀, client 회귀 로그 | 후보 소스·빌드는 있음. 계획이 요구한 Core 1/1·2/2 원본/증거 계보 및 공식 통합 승인 전체를 이 후보에서 재현하지 않아 공식 PASS 불인정 |
| 02 | Chain ID, Genesis, denom, 네트워크 경계 검사 PASS | source 설정/경계 시험, 격리 fence | 로컬 검사 증거는 있으나 정식 값의 승인과 전체 경계 PASS를 별도 입증해야 함 |
| 03 | `lqcd` 빌드·초기화·노드 기동 | 전체 모듈 build 및 `cmd/lqcd` 시험 | build만으로 노드 기동을 대체할 수 없음. 현 네트워크/실행 환경에서 기동 증거 없음 |
| 04 | 단일 검증자 Devnet 블록·서명·재시작 PASS | 보존된 과거 Devnet 증거와 현재 소스 구분 | 과거 증거 재사용성은 있지만 현재 후보 source/hash와 연결한 재검증 필요 |
| 05 | 실제 EVM RPC·거래·컨트랙트·가스·로그 통합 PASS | 로컬 EVM 관련 회귀 | 전체 Go 중 loopback RPC 시험은 격리로 실행 불가. 실제 devnet 종단 통합 완료 아님 |
| 06 | 다중 노드 합의 및 장애 복구 | 보존된 과거 다중 validator 자료 | 별도 역사 자료가 있으나 현 후보와 연결된 독립 재현/합의 증거를 만들지 않음 |
| 07 | Router/Factory/Pair/Wrapper/스왑 실제 체인 기능 | 소스와 과거 Flow 자료 | 실제 체인 종단 Flow 기능 증거가 현 후보에 없어 미완료 |
| 08 | P2P/RPC/키/권한 보안 강화 및 필수 보안 시험 | 격리 상태, PQC-06 TEST harness | 독립 보안 판정 및 필수 보안 시험 미완료. PQC-06 BLOCKED 유지 |
| 09 | 장시간 가동·동기화·장애·회귀 안정성 | 10k synthetic TEST DB, race API 경합, 중단/재시작, 백업/복원 | TEST 서비스 범위의 유용한 부분 증거. 체인 장시간 동기화/validator 기준은 미검증이므로 공식 단계 PASS 아님 |
| 10 | 공개 Testnet Genesis·validator·RPC·모니터링 운영 | 서버/공개 네트워크 운영은 하지 않음 | **BLOCKED**, 공식 10/15 유지. 공개 testnet 가동 조건 미충족 |
| 11 | 공개 Testnet 거래·장애·보안 문제 검증 | 현재 네트워크 격리 상태 | 미실행; 단계 10 구축/가동 후 필요 |
| 12 | Mainnet 후보 재현 빌드·버전·구성 고정 | 로컬 integration candidate build | 개발 후보 빌드는 있음; 공식 릴리스 후보, 재현빌드/구성 승인 증거 미완료 |
| 13 | 독립 보안 심사, 운영/복구 필수 게이트 GO | 기존 review 자료 보존 | 독립 검토/필수 GO 미완료; 개발은 지속하되 출시 조건은 차단 |
| 14 | 승인된 Genesis 및 validator 활성화, 사용자 승인 | 실행하지 않음 | 미완료; 운영/사용자 승인 필요 |
| 15 | 출시 후 validator/RPC/블록 감시와 사고 대응 | 실행하지 않음 | 출시 전이므로 미완료 |

## 지금 서버 없이 할 수 있는 후속 작업

현 10번은 공개 Testnet 인프라가 필요한 blocked 단계이므로 TEST synthetic DB 완료를 진척도로 대체하지 않습니다. 서버 없이 계속할 수 있는 이번 실작업은 09번의 DB/SDK 동시성, atomic state transition, commit recovery 시험입니다. 이를 candidate 전용 TEST harness로 추가했고 race 시험에서 read/write overlap, 경쟁 transition 하나만 commit되는지, 별도 프로세스 restart 후 hash 일치까지 검증했습니다. 남은 01–09 항목 중 현재 소스와 과거 Devnet/Flow 증거의 source/hash 계보를 각각 연결하는 작업은 후속으로 수행 가능하며, 공개 Testnet·독립 심사·출시 운영 항목은 그에 필요한 외부 조건 전까지 BLOCKED/미완료입니다.
