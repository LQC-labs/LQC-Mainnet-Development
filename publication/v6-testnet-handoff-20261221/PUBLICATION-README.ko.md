# LQC v6 통합 후보 공개 검토본

기준 후보: `v6-testnet-cli-genesis-deterministic-handoff-20261221` (2026-12-21). 이 디렉터리는 Core·PQC SDK·CLI·클라이언트 및 Testnet 사전검증 소스와 동 후보의 시험·해시·계획 대조 자료를 공개 검토 브랜치에서 함께 보존합니다. 로컬 후보의 원본 manifest는 수정하지 않았습니다.

소스 manifest 원 항목 수는 372개, 후보 manifest 원 항목 수는 954개입니다. 업로드는 원 후보 파일 중 940개와 이 문서/제외 목록, 게시 파일 SHA-256 manifest로 구성됩니다. 제외된 로컬 빌드 바이너리 3개, 생성 Python bytecode 9개, 별도 재검토가 필요한 과거 source.tar 2개는 로컬 원본에 그대로 보존했습니다. 구체 경로·원 SHA-256 및 사유는 `PUBLICATION-EXCLUSIONS.md`에 기록했습니다.

루트 Apache-2.0 파일과 vendored CIRCL license를 포함했습니다. 제3자 코드는 각자 고지와 라이선스 조건에 따라야 하며, 이 게시 패키지가 별도 권리 부여를 만드는 것은 아닙니다. 기존 원격 이력은 이 브랜치의 조상으로 보존합니다.

검증 증거는 개발 후보에서 기록한 격리 환경의 결과입니다. 이 자료는 독립 보안 인증이나 실제 공개 다중 노드 합의의 PASS를 뜻하지 않습니다. 공식 개발 10/15 BLOCKED, PQC-06 BLOCKED, MN-001/MAINNET NO-GO를 유지합니다.

`PUBLICATION-SHA256SUMS`는 이 문서와 제외 목록을 포함해 이 디렉터리에 게시된 940개 원 후보 파일과 두 보조 문서의 SHA-256을 기록합니다. 이 manifest 자체의 SHA-256은 원격 Git blob 및 게시 manifest blob id와 로컬 검증 기록에서 대조합니다.
