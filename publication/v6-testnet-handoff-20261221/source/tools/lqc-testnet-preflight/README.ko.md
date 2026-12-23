# 로컬 Testnet / R2 / 다중 노드 사전검증

이 도구는 공개망 또는 노드를 만들지 않고 TEST 설정과 준비 상태를 검사한다. 설정 JSON을 stdout으로 요약하며 저장장치에는 쓰지 않는다. `can_start_nodes`와 `can_write_storage`는 항상 `false`; 결과의 `READ_ONLY_PROBE_PASS`는 장치 읽기/쓰기 복구시험이나 R2 실물 인증을 의미하지 않는다.

```sh
python3 source/tools/lqc-testnet-preflight/preflight.py source/tools/lqc-testnet-preflight/sample-manifest.json
python3 -m unittest discover -s source/tools/lqc-testnet-preflight -p 'test_*.py' -v
python3 source/tools/lqc-testnet-preflight/unified_runner.py source/tools/lqc-testnet-preflight/sample-manifest.json
python3 source/tools/lqc-testnet-preflight/unified_runner.py source/tools/lqc-testnet-preflight/sample-manifest.json --genesis source/tools/lqc-testnet-preflight/testdata/synthetic-four-validator-test-genesis.json
```

`unified_runner.py` joins the four-validator plan to an offline synthetic Genesis using the exact Genesis-file SHA-256. Each node entry maps its distinct P2P node ID to a unique validator index, description ID, operator address, consensus public-key SHA-256 and voting power; the Genesis chain profile, bonded/last-power state, count and common Genesis hash must match. Optional infrastructure evidence must cover exactly the same planned node IDs and matching chain profile. A static binding is reported as `TESTNET_GENESIS_BOUND_STATIC`, never as an operational PASS.

샘플은 합성 TEST Genesis와 4개 validator의 완전한 loopback 피어 메시를 예시할 뿐, 노드 ID·포트·체인 설정을 실제 네트워크에 적용하지 않는다. P2P node ID는 consensus public key와 별도 식별자이며 두 역할을 혼동하지 않도록 각각 검증한다. `expected_source: null`은 R2를 찾았다는 뜻이 아니며 실제 장치 identity를 운영자가 독립적으로 확인하고 기록하기 전까지 저장 검증은 차단된다. 두 저장점은 별도 mount여야 한다. 심볼릭 링크 mount path, 경로 traversal, 공개 인터페이스 주소, 중복 ID/포트/데이터 경로는 거부한다.

## R2 쓰기·복원 시험 전제

1. 승인된 TEST 전용 장치와 정확한 커널 source/device 식별을 확인한다. 이 환경에는 R2 장치가 노출되지 않았고 Windows D:/E: mount는 read-only다.
2. primary와 recovery mount를 서로 다른 장치로 연결하고 각각의 사용 가능 공간을 확인한다. 계획 용량과 백업 크기를 더해 목표 여유 공간 100 GB를 넘겨야 한다.
3. 별도 승인된 임시 TEST 데이터로 고유 probe 생성 → fsync → 읽기/해시 대조 → 종료 → 복원 → 상태/저장 버전/커밋 확인 절차를 실행한다. 원본 개발 DB나 키는 사용하지 않는다.
4. 종료·장치 분리·용량 부족·손상 백업의 거부와 복구 절차를 증거로 남긴다. 본 사전검증기는 이 쓰기시험을 실행하지 않는다.

## 다중 노드 시험 전제

승인된 격리 runner, TEST 전용 키/Genesis, loopback 또는 명시적으로 허용된 TEST 네트워크, 고정 포트 표, 시간 동기화 및 별도 데이터 디렉터리가 필요하다. 실제 기동/합의/validator 중단·재연결은 후속 환경 시험이며 이 도구는 이를 PASS 처리하지 않는다. 기존 네트워크 격리 정책은 그대로 둔다.

## 서버 인계·재현 빌드 준비

`handoff.py`는 source checksum, 합성 TEST Genesis/4-validator binding, toolchain pin 및 static topology를 하나의 handoff report로 확인한다. 기본 실행은 읽기 전용이며 노드 기동·storage write를 수행하지 않는다.

```sh
candidate=/secure/candidate
python3 "$candidate/source/tools/lqc-testnet-preflight/handoff.py" \
  --root "$candidate" \
  --manifest "$candidate/source/tools/lqc-testnet-preflight/sample-manifest.json" \
  --genesis "$candidate/source/tools/lqc-testnet-preflight/testdata/synthetic-four-validator-test-genesis.json" \
  --source-sums "$candidate/SOURCE-SHA256SUMS" \
  --go /usr/local/go/bin/go --node /opt/node-v22.16.0/bin/node

# 별도 Go cache 두 개로 Core 바이너리를 오프라인 재빌드하고 SHA-256 일치 확인
python3 "$candidate/source/tools/lqc-testnet-preflight/handoff.py" \
  --root "$candidate" \
  --manifest "$candidate/source/tools/lqc-testnet-preflight/sample-manifest.json" \
  --genesis "$candidate/source/tools/lqc-testnet-preflight/testdata/synthetic-four-validator-test-genesis.json" \
  --source-sums "$candidate/SOURCE-SHA256SUMS" \
  --go /usr/local/go/bin/go --node /opt/node-v22.16.0/bin/node --reproducible-build
```

재현 빌드 모드는 `GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off`, Go 1.25.9, Linux/amd64, `CGO_ENABLED=1`, `-trimpath`, `-buildvcs=false`로 두 번 빌드한다. 기존 EVM secp256k1 경로가 CGO 구현을 요구하므로 C 컴파일러를 사용한다. 두 결과 바이너리의 SHA-256을 비교하며 출력/독립 Go cache는 임시 디렉터리에만 둔다. 모듈 캐시가 부족하면 다운로드하지 않고 실패한다. 이 검사는 빌드 재현성 확인일 뿐 서명/공식 release build 또는 validator 실행 승인이 아니다.

복구 evidence가 준비되면 기존 `--evidence` 인자로 `LQC-INFRA-TEST-EVIDENCE-V1` bundle을 검증한다. bundle은 두 저장장치 identity, write/readback/restore hash, 각 노드의 restart/restore checkpoint, 공통 sync checkpoint 및 관측 파일 해시가 모두 일치할 때만 내부 `PASS`를 낸다. 합성 evidence는 운영 결과로 제출하지 않는다.
