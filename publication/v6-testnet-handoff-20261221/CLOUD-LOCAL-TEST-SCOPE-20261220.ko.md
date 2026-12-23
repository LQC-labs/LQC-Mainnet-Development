# Cloud 942 / local 185 test scope comparison

- The local v6 client run is directly tied to the preserved v6 source: `SOURCE-SHA256SUMS` has 263 entries; the runner snapshots the source manifest before running on a disposable copy and asserts the same manifest after viewer generation and all tests. Node is v22.16.0. It runs 17 `clients/pqc06-preview/*.test.mjs` files and reports 185 tests, 185 pass, 0 fail.
- The v6 source-manifest file SHA-256 is `9649ccff3cf85bf5f79101f11079ad6c058f7d9de7947a5b37085ff6e48895b9`; the candidate-manifest file SHA-256 is `8c69213520823e9f9614bf529d74b9818a1e7b236d733ec7728e3b2311c559de`.
- The reported cloud count of 942 has no associated source version/commit, manifest, test list, or run log in the local development records. It also was not found in accessible linked files for the LQC 10/15 tracking page or read-only repository code search. Therefore source equivalence and scope equivalence cannot be certified from the count alone.
- An older preserved wallet-client baseline (2026-12-18) is a different source: Node v24.24.0, 178 frozen source checks, 23 client tests plus 2 generated-viewer tests. That evidence is not the 942 run and predates v6.
- Local 185 is a JavaScript client suite. The independently run Go module suite is a separate scope: whole Core/PQC SDK compile and vet passed; whole-module test run had three known loopback socket-denied failures. Do not add these differently scoped counts and call them a single 942/185 comparison.

Conclusion: local client coverage was run on the latest preserved v6 files and is verified. The 942 cloud count remains unaligned pending its source manifest and test inventory; no cloud or GitHub write was made.
