# TEST R2 / 다중 노드 증거 수집 및 판정

`verify_bundle.py`는 외부 시험에서 수집한 JSON과 참조 파일 해시를 검증한다. 노드/저장장치를 제어하지 않고, 포트를 열거나 네트워크에 접속하지 않는다. 완전한 입력만 `PASS`가 되며 이것도 evidence bundle의 형식·해시·내부 일관성 판정이다. 장치/관측자의 진위 또는 운영 완료를 독립적으로 인증하지 않는다. `network_binding`에서 Cosmos chain ID, EVM chain ID, bech32 prefix, base denom을 기록한다. 불완전 예시는 `evidence-template.json`에 있으며 정상적으로 `REJECTED`가 나와야 한다.

```sh
python3 -m unittest discover -s source/tools/lqc-infra-evidence -p 'test_*.py' -v
python3 source/tools/lqc-infra-evidence/verify_bundle.py path/to/collected-test-evidence.json
```

## 허용된 격리 TEST 실행 순서

1. 공개망과 분리된 승인 TEST runner, TEST 전용 Genesis/키, 서로 다른 R2 primary와 recovery 장치, 충분한 공간을 준비한다. 이 도구나 샘플에서 키/Genesis를 만들지 않는다.
2. mount 및 장치 identity를 두 사람이 또는 별도 관리 기록으로 확인한다. 각자 source/device serial 및 mountpoint를 관찰 기록에 남기고 비밀 키는 기록하지 않는다.
3. 저장 복구 시험은 무작위 TEST payload를 만들고 payload SHA-256을 기록한다. 새 복구 DB에만 백업을 생성한다. 재기동 후 원본 TEST DB와 복구본을 각각 읽어 payload/state/commit 및 해시를 대조한다. 원본은 수정하지 않는다.
4. 적어도 두 개 TEST 노드를 실행한다. 공통 checkpoint height를 고정하고 `height`, `app_hash`, `commit_hash`를 각 노드에서 읽는다. 노드 하나를 재시작하고 동일 checkpoint를 다시 읽는다. 동일 입력 기준으로 복구본도 검사하고, 복구 후 노드 간 checkpoint를 다시 비교한다. 로컬 개발 설정의 단일 프로세스 시험은 다중 노드 합의 증거가 아니다.
5. 각 raw observation을 bundle 폴더에 저장하고 SHA-256을 계산한다. `evidence_files`에 상대 파일명과 digest를 기록한다. 공개 서비스 주소, private key, seed, 인증정보는 번들에 넣지 않는다.
6. 번들을 검증한다. 실패하면 원인을 고쳐 새 시험을 실행하고 원본 증거를 보존한다. 이미 측정한 통과 시험을 무의미하게 반복하지 않는다.

## PQC 설정 대조 범위

Core, PQC SDK, 클라이언트가 동일한 비밀 없는 protocol profile identifier를 보고하고, `config_check_passed`와 `mainnet_authority: false`를 명시해야 한다. 이는 설정 상호 호환성의 TEST 선별 조건이다. 구현된 PQC 암호 강도, 독립 보안 감사, 공개 Testnet 연결, PQC-06 완료를 증명하지 않는다. 불일치가 발견되면 설정 fingerprint/버전/기능 협상 근거를 조사하되 운영 보호 로직이나 격리 경계를 바꾸지 않는다.

공식 계획은 계속 10/15 BLOCKED다. R2와 다중 노드 실제 실행 결과를 수집하려면 위 승인 인프라가 필요하며, 이 도구의 단위시험은 그 결과를 대체하지 않는다.
