# Supplemental third-party rights disposition — 2026-12-23 KST

Follow-up to ADMIN-CONTROLS-AND-REDISTRIBUTION-FOLLOWUP-20261223.md. This is a scoped evidence review, not legal clearance, a release approval, or a claim of infringement. **MAINNET NO-GO; MN-001 NO-GO; 10/15 BLOCKED; PQC-06 BLOCKED.** Preserve source, evidence, original branches and history.

## Ziren: stronger provenance, unresolved scope

The Go runtime was introduced by upstream [PR #254](https://github.com/ProjectZKM/Ziren/pull/254), merged 2025-09-21 at 2e0befea6a88d71c369e0ef4f1c9d98e05132d23. At that exact introduction commit the root LICENSE-MIT and Cargo workspace MIT OR Apache-2.0 declaration already existed. This reinforces the prior project-level license evidence for the pinned module at 60249400e523f0deb5b5c0c308a7327bba86d6d5, but the merged PR description does not specify Go-module license terms. The upstream module ZIP lacks a license text. Retain Ziren and Blocto original notices collected in the preceding review. No affirmative module-specific grant has been obtained and the module should not be separately redistributed or included in an external binary release without confirmed rights.

New linkage evidence: exact LQC replace target github.com/cosmos/go-ethereum v1.17.2-cosmos-0 declares an older Ziren pseudo-version (LQC pins the later specified version at its top level). The replacement source files [crypto/keccak_ziren.go](https://github.com/cosmos/go-ethereum/blob/v1.17.2-cosmos-0/crypto/keccak_ziren.go) and [cmd/keeper/getpayload_ziren.go](https://github.com/cosmos/go-ethereum/blob/v1.17.2-cosmos-0/cmd/keeper/getpayload_ziren.go) both import the Go runtime and have a `//go:build ziren` condition. The upstream runtime.go and syscall_mipsle.s use a mipsle architecture constraint. This is evidence of conditional linkage, not proof that all dependency paths are excluded. For each actual binary confirm build tags, architecture and embedded module entries before concluding that Ziren is absent. No build configuration has been changed to suppress or circumvent licensing obligations.

Official ZKM contact: https://www.zkm.io/contact (contact@zkm.io). Required written clarification: does the pinned five-file Go subtree fall under MIT OR Apache-2.0, including source and commercial object redistribution; which notices and third-party grants are required, particularly Blocto serialize.go? No inquiry has been sent and no response is claimed.

## RedStone: ten exact blob matches; commercial status not established

Reviewed DEX audit candidate codex/system-e2e-32-stage109-audit-candidate, tree 9c32ca2895acdd44c715c0015655be70d812ff80. Every file under audit/system-e2e-32/vendor/redstone matches the official upstream tree at [75f938c071bce81202eea5c5411c8ae36293ba7a](https://github.com/redstone-finance/redstone-oracles-monorepo/tree/75f938c071bce81202eea5c5411c8ae36293ba7a); both tree responses were non-truncated. Exact upstream commit committer timestamp 2026-12-22T17:33:32Z; this is not proof of the first public distribution date of a licensed version. Per-file SPDX verified from upstream source.

| File | Git blob SHA-1 | SPDX / notice |
|---|---|---|
| LICENSE | 55d024ba9c48f78281c6866e1922870b4d7f057c | BUSL-1.1 text |
| core/CalldataExtractor.sol | 3c95863c09fd0dac86b2c8dafbcbd20558f569c4 | BUSL-1.1 |
| core/RedstoneConstants.sol | ca48b499cacd2e278f16d491452e477c3566ab2d | BUSL-1.1 |
| core/RedstoneConsumerBase.sol | 93bf441d0c7c3dd585a29effe32a88b166437fd5 | BUSL-1.1 |
| core/RedstoneConsumerNumericBase.sol | 14eb83d3d73209807ee4479c0408db7b216edfcf | BUSL-1.1 |
| core/RedstoneDefaultsLib.sol | 62801690b6ef1e870977a56d0e01b9ee139bf216 | BUSL-1.1 |
| data-services/PrimaryProdDataServiceConsumerBase.sol | 314ed04da3e596e0f53da0b5d4f5f08f50e82c2b | BUSL-1.1 |
| libs/BitmapLib.sol | c33663ca5af5907fe77ea9b62e8bf74e51edee13 | MIT |
| libs/NumericArrayLib.sol | b839ef7ba0dbd8a4040d04790d2eb73a2be48989 | MIT |
| libs/SignatureLib.sol | b36e92c137e7c52cc5b73a04a328525ad2b3c98c | MIT |

The exact [package.json](https://github.com/redstone-finance/redstone-oracles-monorepo/blob/75f938c071bce81202eea5c5411c8ae36293ba7a/packages/evm-connector/package.json) declares MIT, but six Solidity files explicitly identify BUSL-1.1, and the exact [repository LICENSE](https://github.com/redstone-finance/redstone-oracles-monorepo/blob/75f938c071bce81202eea5c5411c8ae36293ba7a/LICENSE) and README identify BUSL-1.1 and Distributed Data Labs. LICENSE parameters show Licensor and Licensed Work, but no specified Additional Use Grant, Change Date or Change License. Do not override per-file restrictions based on package metadata. The BUSL text grants copying, modification, redistribution and non-production use subject to its terms and conspicuous license preservation. It does not establish production rights here; the four-year transition is version-specific and the effective Change License is not specified in this text. Neither the 2022 copyright year nor commit timestamp resolves this. Retain the audit candidate and notices, with non-production scope only; do not promote these six files or derivatives into production or permit production deployment by this review. The three MIT files retain distinct SPDX, but do not treat the combined bundle as MIT-only. No new license grant or production use is claimed.

Official maintainer contact is core@redstone.finance, in the exact upstream README. Request written clarification of the exact commit and six BUSL files, applicable Additional Use Grant / Change Date / Change License, whether commercially operated DeFi smart contracts and deployment/distribution are permitted, and whether separate commercial permission is required. No inquiry sent or reply obtained. Reference: https://mariadb.com/bsl11 and https://mariadb.com/bsl-faq-adopting .

## Three excluded binaries: actual inspection pending local access

The current execution environment has no /home/user/lqc-work mount and no matching original binaries were located under accessible scratch/shared/library-files paths. Library title search found no matching final handoff archive or exact binaries. Do not reconstruct the original binaries from mismatched build outputs, upload them, or assert actual hashes were rechecked. Preserve the originals locally. Recorded expected hashes from immutable PUBLICATION-EXCLUSIONS.md (not new measurements):

| Relative path | Recorded SHA-256 |
|---|---|
| source/lqcd | 320613e120926c874eb0ad59a8b8a104ed0442403c8ced15b717e2dcdaca342e |
| source/verification-20261220-multivalidator/lqcd-synthetic-test | 2758acc19734ea5eb0bc2219b789ee8389abe2a7c3ae9056a5f31ceaea51906e |
| source/verification-20261220-multivalidator/lqcd-synthetic-test-final | df4062ec1dae03fc9f4ffcf92ed7ac91e6c79e3a70bec04fb6f5bb9dcb3267a4 |

The immutable evidence/testnet-handoff-20261221/reproducible-build.json records two identical build hashes aa1f3c75883d8438ba31b151aaa0ec10f237deefce85c09ffc5d325a5d660c84, linux/amd64, CGO enabled and -trimpath/-buildvcs=false, binary_retained=false. This hash is different from all three excluded binary hashes, so do NOT transfer those build settings to the excluded files as proof.

Local owner must collect read-only evidence for each exact file: sha256sum, file, GOTOOLCHAIN=local go version -m, and readelf -h/-l/-d for ELF, with exit codes; do not execute the binaries, invoke ldd, or upload original binary contents. Preserve existing files even for hash mismatch. Store output in a new private evidence directory only. A hash match and Go metadata are necessary but do not by themselves settle static/native linkage or LGPL relink requirements. Obtain exact build package graph, native build/link input evidence and corresponding source/notice/relink materials for each distributed artifact. Review Ziren inclusion, LGPL/GPL effective go-ethereum fork scope, MPL-covered source, libusb/other CGO obligations and permissive notices as applicable. Keep external binary distribution BLOCKED until those proofs and independent license/security review are complete. Do not label any binary as release-ready based on the existing manifest alone.

Original Mainnet main 8396e93b1e6b8ea2a55634a6ed08371300ce3c1b and publication 96980b84c7882675cde764e2bab88dc9f3a76945, DEX main 3e8aff76d41e4ad4973c00743c3d64228bfde35b were reconfirmed protected and unchanged at inspection. Only append supplemental documentation on the existing review branch; no merge, release, code update, dependency update or history rewrite. GitHub Terms of Service applies: https://docs.github.com/en/site-policy/github-terms/github-terms-of-service .