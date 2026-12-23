# R2 / 복구 / 다중 노드 / PQC 인프라 연동 준비 대조

기준: 직전 보존 후보(v6 R2/multinode 사전검증, 352 source files)에서 복제한 현재 후보. 기존 자료와 증거를 보존했고 GitHub 원격 변경은 없다.

## 개발로 준비한 기능

- `source/tools/lqc-infra-evidence/verify_bundle.py`: TEST evidence bundle의 완료 선언, distinct R2 device IDs, payload write/readback/restore SHA-256, restart checkpoint continuity, restored checkpoint parity, multi-node synced checkpoint parity, Core/SDK/client PQC profile parity, evidence file SHA-256을 검증한다. 오류·누락·경로 traversal·중첩 symlink면 거부한다.
- `README.ko.md`에 저장 복구 및 노드 재기동/동기화/복원 시험 절차를 정의했다. `evidence-template.json`은 실제 결과를 채우기 전 반드시 REJECTED여야 한다.
- 검증기는 네트워크/DB/디스크를 제어하지 않으며 실제 장치 시험 결과를 생성하지 않는다. PASS는 제출된 파일의 형식과 일관성만 의미하며, 서명 검증/장치 실체 인증/독립 관측자 인증을 대신하지 않는다.

## 현재 소스와 시험 범위 대조

| 항목 | 확인된 소스/설정 | 판정 |
|---|---|---|
| 기존 TEST chain config | `source/config/flow/lqc-devnet.json`: EVM 917001, Cosmos `lqc-devnet-test-1`, `atest`, `lqctest`, `127.0.0.1:8545`, `mainnetChainId: null` | 로컬 격리 Devnet 프로필. 공개 Testnet 설정/Genesis/실제 endpoint가 아님 |
| PQC client | `source/clients/pqc06-preview/local-wallet-state.mjs`는 빈 메모리 TEST 관찰, 지갑·DB·네트워크·chain 접근 없음. 관련 fixture도 synthetic / `NOT-A-CHAIN` | 로컬 기능과 격리 경계는 일치. 공개 Testnet과의 실연동 호환성 입증은 불가 |
| 실제 R2 시험 | 환경 점검에서 `/mnt/r2-primary`, `/mnt/r2-recovery` 미탑재. 직전 확인된 Windows drive mount는 read-only | 미실행/차단 |
| 실제 다중 노드 | 정적 loopback topology만 준비됨. TEST validator 프로세스, 합의 및 restart를 실행할 승인 runner/키/Genesis 없음 | 미실행/차단 |
| 실제 sync/restore checkpoint | 노드·저장장치 관측이 없으므로 수집 자료 없음 | 미검증 |

호환성 게이트가 `core_profile`, `sdk_profile`, `client_profile` 동일성을 요구하지만 현재 PQC client에는 chain-facing profile identifier가 없다. 실제 공개 Testnet 설정이 승인되어 생기면 Core·SDK·client가 같은 TEST protocol/config profile fingerprint, chain IDs, denom/prefix, RPC/TLS/origin 정책을 공유하는지 별도 정적 대조하고, 실연동은 격리 runner에서 검증해야 한다. 본 변경은 운영 보호 로직이나 네트워크 격리 설정을 바꾸지 않았다.

## infra handoff 완료 조건

1. 공개 Testnet 승인 설정과 TEST 전용 genesis/config를 읽기 전용으로 대조하고 명시적인 체인 ID/denom/prefix/RPC 목록을 고정한다.
2. R2 primary/recovery의 별도 물리 장치 식별, usable space, 읽기/쓰기 권한을 운영 기록으로 확인한다.
3. 승인 격리 runner에서 별도 TEST 데이터만으로 백업 → 프로세스 재시작 → restore → raw hash/state/commit 비교를 수행한다.
4. 두 개 이상의 노드에서 동일 checkpoint를 비교하고 노드별 restart 및 restore 이후 재동기화 결과를 수집한다.
5. raw observation 파일과 hash를 보존 후 `verify_bundle.py`로 일관성을 판정한다. 독립 보안 검토와 공식 단계 판정은 별도이며 이 결과로 해제하지 않는다.

공식 개발 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO 유지.
