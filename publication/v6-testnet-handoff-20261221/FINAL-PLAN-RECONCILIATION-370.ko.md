# 370개 기준 후보 — Testnet 인계/재현 빌드/복구 준비 대조 (2026-12-21)

기준은 보존된 370개 소스 후보 `v6-plan-preflight-hardening-20261220`이며 이 후속 후보에 handoff 도구와 시험을 추가했다. 원문 및 15단계 완료조건은 `PLAN-15-TRACE.ko.md`와 `evidence/fixed-15-step-plan-audit-extract.txt`, 35개 고정 작업의 disposition은 `FINAL-PLAN-AUDIT.ko.md`와 `evidence/fixed-master-35-task-plan-extract.txt`에서 대조했다. 번호/상태는 변경하지 않았다.

## 서버 없이 가능한 기능과 시험

신규 `source/tools/lqc-testnet-preflight/handoff.py`는 source manifest의 안전한 상대경로와 파일 hash를 검증하고, Go 1.25.9·Node 22.16.0·Python 3.10+ toolchain, 4-validator TEST topology 및 합성 Genesis binding을 한 번에 보고한다. `--reproducible-build`는 외부 다운로드를 막고 Linux/amd64·CGO·`-trimpath`·`-buildvcs=false` profile로 서로 다른 두 cold GOCACHE에서 Core binary를 build한 뒤 결과 hash를 대조한다. 임시 output/cache는 사용 후 자동 정리된다.

2026-12-21 실측: source 372 항목 모두 검증, pinned toolchain 일치, 합성 Genesis binding PASS, 두 빌드 exit 0 및 SHA-256 동일(`aa1f3c75883d8438ba31b151aaa0ec10f237deefce85c09ffc5d325a5d660c84`). 상세 결과는 `evidence/testnet-handoff-20261221/reproducible-build.json`에 보존했다. 첫 시험에서 CGO를 끈 구성은 EVM secp256k1 dependency compile failure를 냈다. 기존 소스 의존성을 확인해 CGO를 켠 profile로 고쳐 성공했으며, 실패 기록도 `reproducible-build-cgo-disabled-discovery.json`으로 함께 보존했다.

기존 preflight와 bundle verifier에 연결된 복구 준비는 실제 관측 뒤 primary/recovery 장치 구분, 저장 write/readback/restore hash, validator restart/restore/sync checkpoint와 evidence file hash를 검사한다. 이번엔 synthetic fixture 외 실제 R2/validator evidence를 제출하지 않았다. 그래서 recovery evidence는 미제공이고 public/infrastructure pass로 승격하지 않았다.

변경 중심 Python 시험은 preflight/Genesis/handoff 23개, infrastructure evidence verifier 8개가 모두 통과했다. Go full-suite와 client 전체 시험은 소스 기능 변경이 없어 되풀이하지 않았다. 이번 별도 cold-cache Core 빌드는 재현성 기능 자체의 신규 시험이다.

## 고정 개발계획의 상태 연결

| 계획 범위 | 이번 후보 근거 | 상태/미완료 조건 |
|---|---|---|
| 01–02 소스/설정 경계 | 372-source manifest 검증, TEST config/Genesis bind, malformed/duplicate JSON rejection | 기존 disposition 유지; 공식 값/정책 승인 및 공식 증거 검토 미완료 |
| 03 Core build/실행 | 독립 캐시 이중 build hash 일치 | build 재현성만 확인; 노드 기동·Genesis 서명·운영 승인 미실행 |
| 04–09 Core/EVM/Flow/보안/안정성 | 이전 후보의 고정 증거 보존, 이번 preflight·recovery evidence input 검증 | 이전 미완료 항목을 승격하지 않음; 실제 EVM/Flow/필수 보안/운영 동기화 미완료 |
| 10 공개 Testnet | 정적 인계 도구 및 준비 순서 | **BLOCKED**: 실제 TEST 인프라·장치 관측·승인된 네트워크 시험 필요 |
| 11–15 공개 검증/릴리스/심사/출시/운영 | server handoff 문서와 전 단계 상태 | 공개망, 독립 심사, 사용자/운영 승인 및 출시 후 증거 미완료 |

고정 35개 ID 판정도 `FINAL-PLAN-AUDIT.ko.md`의 baseline 그대로다. 이번 개발은 02.02/02.03의 config/build preparation을 강화하지만 공식 PASS로 바꾸지 않는다. 05.07은 BLOCKED; 03.04/03.05, 05.08–05.10, 06.01–06.05, 07.01–07.03은 기존 NOT STARTED다. REVIEW/EVIDENCE REPORTED 상태도 그대로 유지한다.

후보 실행도구는 기본적으로 노드 시작 및 저장 쓰기 불가를 보고한다. 승인된 서버를 만들었다는 뜻이나 다중 노드 합의 PASS는 아니다. 여유 공간은 작업 시점에 432 GiB 확인했다. GitHub 원격 변경은 없으며 공식 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO를 유지한다.

## 최신 372개 후보 후속 — 로컬 복구 보고서 입력 경계

후보의 기존 PQC recovery report CLI는 일반 파일을 읽을 때 file type, size, read 중 metadata 변경을 검사했지만 `O_NOFOLLOW`를 쓰지 않아 입력 경로의 심볼릭 링크를 따라갔다. 이제 `source/clients/pqc06-preview/recovery-report-bundle-cli.mjs`는 `O_NOFOLLOW`를 요청한다. 링크 입력은 OS에서 거절되고 보고서 target은 읽기만 되며 내용 변경은 없다. 해당 CLI test module 실행은 Node 22.16.0에서 exit 0이다. 로그는 `evidence/local-pqc-recovery-ux-20261221/recovery-report-cli-node22.tap`에 있다.

이 수정은 로컬 PQC 복구 보고서 흐름의 파일 입력 경계를 강화한다. 보고서가 recovery authorization이나 실제 체인 상태를 증명하지 않는 기존 disposition, Core DB 접근 분리, network fence와 Mainnet gate는 유지한다. 이번 소규모 클라이언트 변경만 검증했으며 기존 Testnet/Go 전체 시험은 반복하지 않았다.

## 최신 후속 — 생성→검증→화면 결함 수정

receipt 화면이 비교 유형과 종료 상태를 내부 enum 그대로 보이던 부분을 한국어 설명(`기록 일치`, `같은 저장 버전·다른 상태`, `조치 없이 종료`, `만료됨` 등)으로 표시하도록 했다. 먼저 통합시험에서 기존 `preview.html`이 receipt view source를 반영하지 않은 stale artifact임을 발견했고 `build-viewer.mjs`로 HTML을 재생성했다. 그 결과 CLI 저장 동작으로 TEST 보고서 묶음과 SHA receipt 생성 → receipt file byte/hash 및 report comparison 검증 → 실제 생성 HTML의 receipt form에 입력 → 화면 상태/설명 표시까지 한 시험에서 확인한다.

Node 22.16.0의 receipt view 및 generated viewer 시험 79개 통과. 이는 서버 없는 기존 Core TEST 보고서 fixture를 이용한 로컬 클라이언트 흐름이며 실제 DB 조회/복구 권한을 주장하지 않는다. Testnet 재현 빌드와 Core Go 전체 회귀는 변경되지 않아 다시 실행하지 않았다. 실제 결과: `evidence/pqc-recovery-e2e-20261221/`.

## 최신 후속 — 영수증 오류 안내와 무결성 표시

모든 실패를 한 문장으로 처리하던 receipt 화면을 오류 원인별 안내로 바꿨다. 로컬 SHA-256 미지원, 보고서 파일 크기/UTF-8/JSON 오류, 보고서 묶음 스키마 오류, receipt 파일 오류, receipt 구조 오류, digest 계산 실패, report/receipt 불일치를 구분한다. 불일치 안내는 원본 receipt 짝과 파일 변경 여부를 확인하도록 하고 mismatch를 PASS로 처리하지 말라고 표시한다. 원시 예외나 파일 내용을 사용자 화면에 노출하지 않는다.

무결성 성공 화면은 파일 SHA-256·바이트 크기·비교 결과와 상태를 보여 준다. 내부 lifecycle enum은 초안/제출됨/검토 중/조치 없이 종료/취소됨/만료됨 및 상태 확인 불가로 표시한다. comparison kind도 기록 일치/같은 저장 버전·다른 상태/저장 버전 다름으로 번역한다. 인증, DB 원본성, 복구 권한, Mainnet 준비를 암시하지 않는 기존 scope 설명은 유지한다.

생성 CLI→별도 receipt 검증→실제 generated HTML 화면 표시, 상태 번역, WebCrypto 미지원, malformed receipt 및 tampered bundle 안내를 포함한 Node 22.16.0 통합 시험 80개가 통과했다. source는 `recovery-report-receipt-view.mjs`, generated `preview.html`, 관련 test이며 증거는 `evidence/pqc-report-guidance-20261221/`에 있다. Testnet/Go/full-client 회귀는 반복하지 않았다.
