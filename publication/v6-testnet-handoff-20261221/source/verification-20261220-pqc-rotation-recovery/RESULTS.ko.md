# Four-DB PQC rotation and recovery-request evidence

- Baseline: preserved 365-source candidate. This follow-up changes tests/evidence only; source-manifest entry count remains 365.
- Toolchain: Go 1.25.9, the version in `source/go.mod`. Changed-feature integrated regression, package build and independent vet all exited 0. Logs and exit codes are beside this report.
- All work was offline and used synthetic TEST-only Genesis, deterministic test keys and isolated temporary LevelDBs. No operational wallet, asset, network endpoint, node, signing key file, or production Genesis was used.

## PQC registration and key replacement in four Core TEST DBs

One synthetic registration transaction and one signed key-replacement transaction were generated once and passed byte-for-byte to four independent persistent Core TEST DBs. Each DB committed registration at height 2 and key replacement at height 3. The actual read-only `pqc05wallet.QueryWalletKey` query used each DB's in-process Core `BaseApp.Query` route. All DBs returned the same registered replacement key, key version 2, registration sequence 2, AppHashes and bonded validator record (one validator, power 1).

The height-3 DB was closed and copied. The four source DBs and restored copy each reprocessed the same stale rotation transaction at height 4. All five blocks rejected it with result code 32, retained the replacement key/version/sequence, and produced the same height-4 AppHash.

| Checkpoint | Result |
|---|---|
| Registration, height 2 AppHash | `cd4660e6d698ace250071c82177041105aa8d0f2a95ada325374abb7a151e13a` |
| Rotation, height 3 AppHash | `d72a5361ce59e67cf28fb098570c1773ae23496edfe5aef5de98d473fc8c38fb` |
| Shared rotation transaction SHA-256 | `dee5d05b406dad3ce360065e694b83b7fec87fa8000e73407bd81cd8f17a04d6` |
| Rotated TEST key SHA-256 | `b925909fe7e9beefbae4c2a3a516f20e736eaa2ead8b5ef4346db69ac4c1a65d` |
| Rotated key version / registration sequence | `2 / 2` |
| Stale height-4 replay AppHash / result | `7a7d15a84943ce413edbc94cb34a279a8e202277f612a1b5cc165f4f30fd3a94` / code `32` |
| Closed height-3 DB tree SHA-256 | `6928491ce948e6a112cc79d92d9f302bae3c09366552d98f02e95650ba1ea574` |

## Four independent persistent recovery-request DBs

Each of four isolated request TEST Core DBs advanced `DRAFT → SUBMITTED → IN_REVIEW`, closed, backed up with the existing receipt-checked mechanism, restored into a separate home, and advanced the restored copy to `CANCELLED`. The originals remained `IN_REVIEW`. Every step was queried through the existing PQC SDK read-only path and matched across all four DBs.

| Request state | Storage version | Commit hash |
|---|---:|---|
| SUBMITTED | 2 | `7867d05762782adc46ae9c6fa78d15c10d40e35fec22c8f45b7394696f2b18fb` |
| IN_REVIEW (backup/restore checkpoint) | 3 | `24399a6511c10c1456b96d542f8f6c99576524abb748465c6a05b9454bef706d` |
| CANCELLED (restored copy) | 4 | `dae0890dc97cb2a9edc6a140f495fc491d82f8e6c02dd38d87caa98eb69fa66a` |

The established request-store boundary remains explicit: wallet observation is unregistered and has no account or authorization link to the request record. Key rotation and recovery-request histories are separately isolated TEST DB domains; these tests do not join them into one identity or authorize a recovery.

Existing terminal request backup/restore regressions for close-without-action, cancel and expiry also passed. No production protection logic needed a change; this follow-up adds cross-DB and rotation-after-restore coverage using the existing restricted TEST APIs.

This proves local TEST processing and persistence only, not multi-node consensus or PQC-06 readiness. Official 10/15 BLOCKED, PQC-06 BLOCKED and MAINNET NO-GO remain unchanged.
