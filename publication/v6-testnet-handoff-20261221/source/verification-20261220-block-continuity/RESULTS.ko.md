# Offline TEST block and restore continuity evidence

- Baseline: preserved 363-source topology/Genesis-bound candidate. This follow-up adds the Core block continuity test, updates the PQC SDK integration test and contains 364 source-manifest entries.
- Toolchain: Go 1.25.9 (`source/go.mod` baseline). Focused regression, package build and independent vet all exited 0. Full stdout/stderr and exit codes are adjacent.

## Four independent Core TEST DBs

Four separate Go subprocesses opened independent temporary on-disk TEST DBs initialized from the same synthetic four-validator TEST Genesis. Each applied the same deterministic empty-block inputs at heights 2, 3 and 4, then committed and read its validator state. Per-height input SHA-256, AppHash and storage version matched across all four DBs; each saved state retained four validators.

| Height | Synthetic input SHA-256 | Committed AppHash | Store version |
|---:|---|---|---:|
| 2 | `2a3a23d0a2029f1063923d9cd311caa7aea838494cd2dddebd2f329aa48e6201` | `afaa6f469127e1114ed13da0de03f29c559cc1bf04e6987d07b2618f9504db95` | 2 |
| 3 | `11b4bb909ca7dd563f81df0a9e978da2890730f0545870d8e90b4f1fa38634d3` | `0b6637167272fb38ab3c9d0727fbce83722c9609b4c17c741ffa19139963237b` | 3 |
| 4 | `34137bf009473378d5f5a4a5db8ce978d6ddaaaa823a321110be6878677e5a0f` | `aec37ccb1af16baae08f6bf12dc0539ece6ad360ecb0e503af050dfb1b84b010` | 4 |

One DB was closed at height 2 and copied. The source and copy DB tree SHA-256 both equalled `557283926a0c0cdc1f993c8665943af1dece0fb13831b579ade6daa230ae6ece`. The original and restored copy independently processed the same height 3 and 4 inputs; both outputs matched each other and the other three DBs.

## Core and PQC SDK observation after restore

A separate persistent TEST DB ran InitChain and committed through height 3. Core reopened the source and a closed-file copy independently; both exposed the same height 3, commit version 3, AppHash `e8472cf9a6853507efbda787b88a6e56d99acefd469d34ba5f71d3614c1c49c2`, and four validators. The read-only PQC SDK preview display was byte-identical before and after restore.

The PQC query uses an in-memory synthetic SDK fixture with a separate fixture commitment, not an RPC service or an authenticated chain identity. It checks Core-derived TEST chain configuration/height/version alongside the SDK fixture response. This does not establish PQC consensus or a live Core-to-PQC endpoint.

## Defect fixed

The first PQC integration attempt formatted the TEST account with hardcoded `lqc`, while `QueryWalletKey` correctly expects the synthetic Devnet prefix `lqctest`. The read-only query rejected the mismatch. The test now derives the prefix from `chainconfig.TestOnlyDevnetConfig()`, and both source-DB and restored-copy observations pass. No production security or network policy code changed.

This proves deterministic offline execution and DB restore continuity only. It is not a multi-node consensus PASS. No network nodes/listeners, production Genesis signatures, private keys or gentx were used. Official 10/15 BLOCKED, PQC-06 BLOCKED and MAINNET NO-GO remain in force.
