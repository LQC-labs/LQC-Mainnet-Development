# v6 Cloud / Local source reconciliation

## Source comparison

Compared the preserved `v6-followup-20261220` source (265 files) with latest local concurrency candidate (274 files), then checked this integrated candidate. SHA-256 inventory and per-file differences are in `CLOUD-LOCAL-SOURCE-DIFF.json`.

- No cloud-only files remained unreflected by the latest local candidate. The Comet no-listener proposal test and in-memory RPC transport test were already present in local source; both are rerun under the network fence and pass.
- `node/evmrpc.go` SHA-256 matches byte-for-byte (`7f791e1a0bd48ad0af399b59cafe9c687a3645d9f283815d458db0f43914a2b4`). No production RPC change was needed.
- Local includes batch storage/performance APIs, 100/1k/10k longrun harness, SDK wrappers, batch state/perf client fixtures/tests and an expanded 189-test client suite. Cloud is older for these files.
- `app/pqc06_test_request_service.go` differs: cloud only checks request revision; local also validates batch generation against storage version. The newer local invariant was retained.
- This turn adds only CLI help regression assertions to the local source (`cmd/lqcd/main_test.go`); no verified Core/PQC/SDK/client feature was replaced.

## Changed-area validation

- no-listener Comet proposal hook: pass
- in-memory RPC body limit, batch limit and parent cancellation: pass
- CLI root, Genesis and Mainnet draft help; unavailable `keys`: focused test pass
- whole Core/PQC Go build and `go vet`: final run logged in `evidence/final-*`
- full Go module regression: final result logged; existing socket-dependent tests remain blocked under the required network fence
- previous local 189/189 client run and race/10k/backup restore evidence retained. Client source was unchanged, so client suite and 120-second soak were not repeated.

## Candidate and plan status

15-step and 35-fixed-task trace: `DEVELOPMENT-PLAN-RECONCILIATION.ko.md`. The serverless gap found was CLI-help coverage for already supported offline commands, now tested. Actual Devnet/Public Testnet/Flow deployments, independent review and release/operations cannot be completed inside the requested network-isolated TEST scope. Official 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO remain.
