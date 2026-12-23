# Four-DB state-changing TEST transaction evidence

- Baseline: preserved 364-source block/restore candidate. This follow-up adds one TEST integration source file (365 source-manifest entries).
- Toolchain: Go 1.25.9, matching `source/go.mod`. Focused integrated tests, package build and independent vet all exited 0; adjacent files retain outputs and exit codes.
- Execution was offline and TEST-only. A shared synthetic TEST Genesis, synthetic test signing key material and one signed registration transaction were used. No real assets, operational endpoint, listener, production Genesis signature, production key or node process was used.

## State-changing registration and duplicate replay

The test generated one valid signed PQC wallet registration transaction from existing TEST-only fixtures and supplied the exact same transaction bytes to four independent persistent Core TEST DBs. Each committed the state-changing transaction at height 2. All four DBs matched on Genesis commitment, transaction SHA-256, block AppHash, success result, registered public-key digest, key version 1, registration sequence 1, and one bonded validator at voting power 1.

| Observation | Value |
|---|---|
| Shared signed transaction SHA-256 | `c8629b29f84e9965ec69942ee5fa8fe27515d20a5433c5f718168da4db19b301` |
| Height 2 registration AppHash | `cd4660e6d698ace250071c82177041105aa8d0f2a95ada325374abb7a151e13a` |
| Registered PQC public-key SHA-256 | `df6d825a6d270a6fe395f28050f455737e13a67ec1dbab1c8b8af2d611531ede` |
| Height 3 duplicate replay AppHash | `6f7951fb64d8bdf740bac81b0e0e584b2aee38bd10c33a917a0f662f83df367a` |
| Duplicate transaction result | code `32` (nonzero/rejected), same in four DBs and restored copy |
| Height 2 closed DB tree SHA-256 | `7adfea8a3b5e7afb750d8f184797e866de53a2904c19b35d2bc6bd0390679ac0` |

After the height 2 registration commit, DB 0 was closed and copied. The original and restored DB each replayed the exact height 3 transaction bytes. Both rejected the stale duplicate and retained the same registered key digest/version/sequence. The same replay result matched the three peer DBs.

## PQC SDK reads the real TEST DB

`pqc05wallet.QueryWalletKey` was connected through the existing in-process `localCometWalletQuery` adapter to the same Core `BaseApp.Query` router used by the TEST DB. It returned the committed registration from the actual DB at height 2, then the unchanged registration at height 3 after duplicate rejection. This was repeated on all four DBs and the restored copy. No fake wallet response or synthetic memory-only connection was used in this transaction test. The returned TEST-only registration remains synthetic and unauthenticated outside this isolated test.

## Determinism correction

An exploratory version signed the same logical registration independently for each DB. The app states produced the same height 2 AppHash, but transaction SHA-256 differed because signature bytes need not be identical across signing attempts. To make byte-for-byte transaction processing comparison meaningful, the final harness signs once and gives that same raw TEST transaction to all four DBs and the restore replay. This is a test-vector control, not a change to signing or validation behavior.

These results establish deterministic local Core execution, duplicate rejection, persisted state query and copy/restore continuity. They are not multi-node consensus evidence. Official 10/15 BLOCKED, PQC-06 BLOCKED and MAINNET NO-GO remain unchanged.
