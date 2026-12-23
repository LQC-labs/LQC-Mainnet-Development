# 고정 개발계획 최종 대조 — 2026-12-20 후보

대상은 보존된 348개 소스 통합 후보에서 복제한 `v6-r2-multinode-preflight-candidate-20261220`이다. 공식 번호/ID/상태는 변경하지 않았다. 마스터 계획의 검증 PASS 수는 0이며, `EVIDENCE REPORTED`도 현재 공식 PASS로 승격하지 않았다. 개발 번호 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO를 유지한다.

## 15단계 조건 대조

| 번호 | 공식 완료 조건 | 현재 대조 결과 |
|---|---|---|
| 01 | 실제 Core 통합 소스·빌드·관련 시험 | 기존 통합 후보 및 보존 증거 확인; 공식 계획 PASS는 아님 |
| 02 | 체인 설정·경계 검사 | 설정/CLI 기능과 기록된 시험 존재; 공식 증거 재대조 조건 남음 |
| 03 | 실행 파일·초기화·노드 기동 | 현 후보에서 새 실제 기동을 입증하지 못함 |
| 04 | 단일 validator 블록·서명·재시작 | 보고 증거는 보존되나 현 후보 기준 공식 PASS 불인정 |
| 05 | 실제 EVM 통합 | 오프라인 harness/일부 RPC 시험 있음; 전체 실제 통합 요건 미완료 |
| 06 | 다중 노드 합의·장애 복구 | 미완료; 이번에는 정적 loopback topology 사전검증만 추가 |
| 07 | 실제 Flow 기능 | 클라이언트/manifest 오프라인 기능 있음; 실체인 종단간 미완료 |
| 08 | 필수 보안 시험 | 독립 검토/필수 게이트 완료 증거 없음 |
| 09 | 장시간·동기화·장애·회귀 PASS | 일부 누적 DB/동시성 로컬 결과 보존; 전체 조건 충족 증거 아님 |
| 10 | 공개 Testnet 가동 | BLOCKED. 공개 인프라/노드와 환경 승인 시험 미완료 |
| 11 | 공개 Testnet 필수 시나리오 | 공개망 가동 전이므로 미완료 |
| 12 | 재현 가능한 release 후보 | 현 로컬 통합 후보는 release acceptance가 아님 |
| 13 | 독립 보안·운영 심사 GO | 대기/미완료; 개발 지속, GO로 간주하지 않음 |
| 14 | 사용자 승인 및 정식 출시 | 미완료; MAINNET NO-GO |
| 15 | 출시 후 안정성 확인 | 출시 전이므로 미완료 |

## 35개 고정 작업 대조

아래는 마스터 계획의 기존 상태를 바꾸지 않고 현재 후보 구현/증거를 대조한 판정이다. `보고/재대조`는 PASS가 아니다.

| 고정 ID | 현재 후보 대조 |
|---|---|
| 01.01 | REVIEW — 백서/Flow 요구사항 검토 필요 |
| 01.02 | REVIEW — 아키텍처/경계 검토 필요 |
| 01.03 | NOT STARTED — 공식 chain ID/denom/정책 승인 필요 |
| 01.04 | NOT STARTED — 분배/거버넌스/운영 정책 필요 |
| 02.01 | EVIDENCE REPORTED — 버전 고정 증거 재대조 필요 |
| 02.02 | EVIDENCE REPORTED — 설정 및 잘못된 입력 거부 재대조 필요 |
| 02.03 | EVIDENCE REPORTED — 앱/CLI 빌드·도움말 증거 보존 |
| 02.04 | REVIEW — Flow 호환 기준 검토 필요 |
| 03.01 | EVIDENCE REPORTED — 개발 Genesis 생성/검증 |
| 03.02 | EVIDENCE REPORTED — 단일 validator/gentx |
| 03.03 | EVIDENCE REPORTED — 10+ block/재시작/상태 |
| 03.04 | NOT STARTED — 공식 Genesis 및 해시 |
| 03.05 | NOT STARTED — 공식 validator 키/권한/voting power |
| 04.01 | EVIDENCE REPORTED — eth 조회 증거 재대조 필요 |
| 04.02 | REVIEW — 전송/배포/호출/receipt 전체 실제 통합 미확정 |
| 04.03 | EVIDENCE REPORTED — RPC 연속성/timeout 재대조 필요 |
| 04.04 | EVIDENCE REPORTED — Linux 회귀/vet 보고 존재; 공식 PASS 아님 |
| 05.01 | EVIDENCE REPORTED — MetaMask 연결/해제 재대조 |
| 05.02 | EVIDENCE REPORTED — 역사적 Vault 증거 보존 |
| 05.03 | EVIDENCE REPORTED — 917001 harness/오프라인 manifest |
| 05.04 | EVIDENCE REPORTED — Lending/Oracle ABI/artifact |
| 05.05 | EVIDENCE REPORTED — 역할/입력/오프라인 backend |
| 05.06 | EVIDENCE REPORTED — home 경로 안전성 |
| 05.07 | BLOCKED — 격리 bootstrap 및 실제 RPC 관측 필요 |
| 05.08 | NOT STARTED — 실제 Vault/Lending/Oracle 배포 증거 |
| 05.09 | NOT STARTED — 실제 ledger/Oracle 신선도/가치 확인 |
| 05.10 | NOT STARTED — 실제 Flow E2E 및 17 SKIP 해소 |
| 06.01 | NOT STARTED — 공식 Genesis 독립 재현 |
| 06.02 | NOT STARTED — 메인넷 네트워크/RPC/firewall/복구 |
| 06.03 | NOT STARTED — 보안/경제/운영 독립 검토 |
| 06.04 | NOT STARTED — release SHA/승인/GO-NO-GO |
| 06.05 | NOT STARTED — 첫 블록; 명시 GO 전 금지 |
| 07.01 | NOT STARTED — 출시 후 운영 관측 |
| 07.02 | NOT STARTED — 출시 후 Flow 활성화 |
| 07.03 | NOT STARTED — 출시 후 회귀/보안/운영 보고 |

## 이번 기능과 경계

서버 없이 가능한 공백에 정적 TEST 토폴로지 검사 및 R2 사전 mount/용량 게이트를 추가했다. 테스트는 loopback만 허용하고 키/Genesis를 만들거나 실제 노드를 시작하지 않는다. R2 쓰기·읽기·복원과 다중 노드 합의는 물리 장치/승인된 runner 없이는 미검증이다. 현재 환경은 약 491.8 GB 여유 공간으로 100 GB 목표를 넘는다.

실제 Chromium 공식 경로는 Playwright가 버전과 맞는 Chromium을 공식 CLI로 설치하는 방식이다: `npx playwright install chromium`; Linux 패키지 요구사항 확인/설치는 `npx playwright install-deps chromium` (관리자 권한 필요)로 안내된다. 바이너리는 `PLAYWRIGHT_BROWSERS_PATH`로 후보 전용 위치에 둘 수 있다. 공식 문서: [Playwright Browsers](https://playwright.dev/docs/browsers). 이번 환경에서 CDN DNS가 `EAI_AGAIN`으로 막혀 다운로드가 실패했다. 시스템 의존성은 설치/변경하지 않았으며 Windows Chrome을 격리 경계를 우회해 사용하지 않았다. 따라서 Chromium 실연동은 미실행이다.

공식 계획 원문 발췌는 `evidence/fixed-15-step-plan-audit-extract.txt`, 35개 원문은 `evidence/fixed-master-35-task-plan-extract.txt`에 보존돼 있다.
