# Node 22 전체 클라이언트 회귀 결과

- Node v22.16.0 (`/opt/node-v22.16.0/bin/node`).
- `validation/run-expanded-client-suite.py` 실행 결과 946 tests, 946 pass, 0 fail, 0 skipped.
- 기존 runner-owned synthetic TEST 입력 및 임시 복원본을 사용했다. runner가 반복 viewer build, 원본 소스 해시 불변, 입력/복원 fixture 해시 일치를 검사했다.
- 기존 `/home/user/lqc-work/pqc06-request-service-test-20261219/network-fence-reference.py`의 per-process seccomp deny 필터를 시험 프로세스에 적용했다. AF_INET, AF_INET6, AF_UNIX socket 생성 거부를 확인했다.
- 단순 `node --test clients/pqc06-preview/*.test.mjs` 호출에서는 fixture environment가 필요한 `archived-replay`, `continuity`, `sdk-snapshot-replay` 3개가 입력 미설정으로 실패했다. 정식 runner가 필요한 synthetic TEST 입력과 복원본을 공급해 946개 전체 시험을 통과시켰다. `full-client-tests.tap`은 이 초기 direct-run 실패 증거다.

Go 1.25.9 targeted integration tests also passed for four Core TEST DB registration/rotation, PQC SDK recovery/request store transitions and backup/restore, and both CLI observation commands. Offline build and independent vet passed. Their command outputs and exit files are in this directory.
