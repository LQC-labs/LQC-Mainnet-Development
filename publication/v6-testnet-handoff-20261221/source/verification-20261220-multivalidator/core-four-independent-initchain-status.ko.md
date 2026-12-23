# Four-process Core TEST InitChain and AppHash result

- Go test `-vet=off`와 기존 Go 캐시로 Core/PQC 집중 시험이 실제 완료됐다. 각 validator용 독립 Go test OS process에서 disposable MemDB Core app을 만들었다. 이는 한 프로세스에서 재생성할 수 없는 전역 chain-config singleton을 시험 프로세스 경계로 격리한다.
- 네 앱 모두 같은 synthetic Genesis SHA-256 `a56e8c4435f1cd5550f42ed4f41668dc8b56a6d755c05e88eb9027029659bc57`, InitChain AppHash `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`(초기 LastCommit hash), validator update 4개(각 power 1), 첫 상태 `FinalizeBlock` AppHash `c87134fb78e24c7ce92d1a063b64f8c176da4024820c34886b76c73c2c5560cc`를 반환했다.
- 네 결과가 동일했고 height 0 및 commit unchanged를 확인했다. `FinalizeBlock`은 TEST MemDB에서 hash를 계산했으며 Commit/노드/네트워크는 호출하지 않았다.
- 전체 실제 출력 및 exit 0: `core-pqc-independent-initchain-regression.log`, `core-pqc-independent-initchain-regression.exit`. 각 child의 임시 결과 JSON은 부모 시험에서 비교하고 Go TempDir 정리와 함께 사라진다.
