# Testnet 서버 준비 직후 실행 핸드오프

이 문서는 실제 서버/스토리지/네트워크를 만들지 않는다. 공개 Testnet 승인과 TEST 인프라가 준비된 즉시 아래 순서로 격리 검증을 수행한다. 공개 endpoint, 키/seed, RPC 자격 증명은 로컬 manifest나 증거 번들에 넣지 않는다.

## 배포 전제 및 설정 묶음

1. 승인된 격리 TEST runner에서 Core `lqcd`, Go 모듈 캐시, Node 런타임, Python 3.10+를 고정한다. 소스 revision과 도구 버전을 기록하고 outbound 방화벽 기본 거부를 확인한다.
2. TEST-only Genesis/validator identity를 만들고 운영/복구 장치 primary와 recovery를 별도로 mount한다. 공개 메인넷 계정/키는 사용하지 않는다.
3. `source/config/flow/lqc-devnet.json`은 로컬 기준만 제공한다: Cosmos `lqc-devnet-test-1`, EVM 917001, `lqctest`, `atest`, loopback RPC, `mainnetChainId: null`. 실제 public Testnet ID/주소가 승인되면 이 파일을 자동으로 덮어쓰지 말고 별도 manifest를 만들고 `sample-manifest.json`에서 network block을 복사해 실제 승인 값을 넣는다.
4. 각 node에 고유 40-hex TEST node ID, 고유 P2P/RPC loopback 포트 및 별도 상대 data path를 배정한다. R2 실제 source 식별자는 operator 검증 후 기록하고 `expected_source` null을 남기지 않는다.

## 실행 순서

```sh
# 1. source, toolchain, synthetic Genesis binding, no-start topology 확인
python3 source/tools/lqc-testnet-preflight/handoff.py \
  --root "$PWD" \
  --manifest source/tools/lqc-testnet-preflight/sample-manifest.json \
  --genesis source/tools/lqc-testnet-preflight/testdata/synthetic-four-validator-test-genesis.json \
  --source-sums SOURCE-SHA256SUMS \
  --go /usr/local/go/bin/go --node /opt/node-v22.16.0/bin/node

# 2. 승인된 runner에서 Core 바이너리를 두 독립 cache로 오프라인 재빌드하고 digest 대조
python3 source/tools/lqc-testnet-preflight/handoff.py \
  --root "$PWD" --manifest source/tools/lqc-testnet-preflight/sample-manifest.json \
  --genesis source/tools/lqc-testnet-preflight/testdata/synthetic-four-validator-test-genesis.json \
  --source-sums SOURCE-SHA256SUMS --go /usr/local/go/bin/go \
  --node /opt/node-v22.16.0/bin/node --reproducible-build

# 3. no-start / no-write mount 상태 확인
python3 source/tools/lqc-testnet-preflight/unified_runner.py /secure-test-config/manifest.json

# 4. 고정된 TEST 설정으로 offline Core CLI를 빌드하고, 새 4-validator TEST Genesis를 생성·검증.
cd source
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=1 \
  GOCACHE=/tmp/lqc-testnet-go-cache \
  go build -trimpath -buildvcs=false -o /secure/test-runner/bin/lqcd ./cmd/lqcd
/secure/test-runner/bin/lqcd version
/secure/test-runner/bin/lqcd genesis multi-validator-test create \
  --output /secure/test-evidence/genesis-4-validator.json --validators 4
/secure/test-runner/bin/lqcd genesis multi-validator-test validate \
  /secure/test-evidence/genesis-4-validator.json
python3 tools/lqc-testnet-preflight/unified_runner.py \
  tools/lqc-testnet-preflight/sample-manifest.json \
  --genesis /secure/test-evidence/genesis-4-validator.json
cd ..

# 단일 validator offline Devnet 점검이 별도로 필요할 때 사용하는 경로.
/secure/test-runner/bin/lqcd devnet init --home /secure/test-runner/TEST-node-a
/secure/test-runner/bin/lqcd genesis validate /secure/test-runner/TEST-node-a/config/genesis.json
/secure/test-runner/bin/lqcd start --home /secure/test-runner/TEST-node-a --test-devnet --evm-rpc
# Ctrl-C로 정상 종료하고 종료 코드/stdout/stderr를 보존.

# 5. TEST 저장 write/readback → 종료/재시작 → 별도 recovery target restore → hash/state/commit 대조
#    2개 이상의 노드에서 동일 checkpoint, 노드 재시작 후, 복원 후 sync checkpoint 수집

# 6. 완료된 observation을 manifest가 가리키는 evidence bundle로 만들고 검증
python3 source/tools/lqc-testnet-preflight/unified_runner.py \
  /secure-test-config/manifest.json --evidence /secure-test-evidence/run-001.json

# 7. Core/PQC/CLI/클라이언트 시험은 고정한 source revision에서 실행하고 원본 stdout/stderr 및 종료 코드를 별도 보존
```

첫 명령은 topology/source/free-space를 읽기 전용으로 검사한다. `TESTNET_STATIC_PREFLIGHT_ONLY`는 노드 시험 승인 또는 PASS가 아니다. 저장장치 probe가 차단이면 쓰기시험을 시작하지 않는다. 마지막 명령의 `TEST_EVIDENCE_CONSISTENT`도 내부 증거 일관성일 뿐 독립 감사, public Testnet 승인, 공개망 완료를 뜻하지 않는다.

`lqcd genesis multi-validator-test create/validate`는 결정적 시각, 2–16개 합성 공개키, 동일 voting power 및 no-gentx 상태의 새 TEST Genesis를 생성·검증한다. 현재 인계 후보에서 4-validator CLI 산출물의 SHA-256이 고정 TEST preflight Genesis 및 노드별 consensus key/voting power binding과 일치하는 것까지 오프라인으로 확인했다. 이 CLI는 운영키·서명·gentx를 만들지 않고 노드를 시작하지 않는다. `lqcd devnet init/start` 경로는 단일 validator Devnet용이며 다중 프로세스 합의 orchestration은 아직 제공하지 않는다. 위 정적 binding을 다중 노드 합의 PASS로 보고하면 안 된다. 승인 runner와 인프라가 준비되면 별도 시험으로 실행한다.

`handoff.py --reproducible-build`는 Go 1.25.9/Linux amd64에서 서로 다른 빈 `GOCACHE` 두 개와 임시 output path를 사용하고 다운로드를 끈 상태로 `CGO_ENABLED=1` Core 바이너리를 빌드한다. EVM secp256k1의 CGO 경로를 유지하며 C compiler 버전도 결과에 기록한다. digest가 다르거나 필요한 모듈이 local cache에 없으면 실패 상태로 남긴다. 이는 release signing, 독립 build host, 운영 노드 기동을 대신하지 않는다.

## 재시작·복원·동기화 기록 필드

각 노드에 대해 공통 checkpoint `height`, `app_hash`, `commit_hash`를 저장하고, 재시작 전·후와 restore 후 값을 모두 기록한다. 모든 노드 값이 같아야 하며, recovery device는 primary와 물리적으로 달라야 한다. payload write/readback/restore SHA-256은 같아야 한다. 테스트 중 DB 손상·불완전 archive·커밋 mismatch가 있으면 실패 bundle을 보존하고 복원본을 폐기하기 전 승인된 절차를 따른다.

실행 evidence는 `--evidence /secure-test-evidence/run.json`으로 재검증한다. `verify_bundle.py`가 hash mismatch, 중복/누락 node, checkpoint drift, 같은 저장 device identity, 비 TEST scope를 거부한다. 실패 evidence를 고치거나 성공으로 바꾸지 말고 원본 관측과 함께 보존한다.

인프라 미제공/수행 전 상태는 실패 증거를 만들기보다 `evidence-template.json` 상태로 남긴다. 템플릿을 실측 결과로 채우지 않는다.
