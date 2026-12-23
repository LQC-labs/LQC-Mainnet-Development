# LQC v6 publication — supplemental security and license review (2026-12-23)

Reviewed immutable commit: [96980b84c7882675cde764e2bab88dc9f3a76945](https://github.com/LQC-labs/LQC-Mainnet-Development/commit/96980b84c7882675cde764e2bab88dc9f3a76945). This is a publication compliance review, not a production readiness or independent security certification. This document does not change any existing source, test results, manifest, branch, or release gate. Official 10/15 BLOCKED, PQC-06 BLOCKED, MN-001 NO-GO and MAINNET NO-GO remain unchanged.

## Dedicated secret scans

- Gitleaks 8.30.1, official release asset checked against the published SHA-256 checksum; default rules, no project baseline or project allow comments, redacted results, decode/archive depth 2. Scanned the 943-file published snapshot and 229 locally mirrored reachable commits (all mirrored branch/PR refs, including the four publication commits). 28 snapshot candidates and 48 historical candidates, all generic-api-key rule. Reviewed candidate fields and contexts: synthetic ED25519 public keys, event type, validation comparisons, SHA-256 labels/hashes, Go module checksums, and historical contract source hashes. No actual operational credential confirmed.
- detect-secrets 1.5.0, official PyPI wheel checksum checked, all-files scan of the published snapshot with online credential verification disabled. 698 heuristic candidates in 129 files: 437 hex entropy, 253 base64 entropy, 5 keyword, 3 IBM Cloud IAM patterns. Context/hash matching classified them as commit and fixture hashes, public test keys/addresses, module/cache checksums and filenames, test method names, public readiness/domain constants, CSP hashes, or key size/comparison expressions. The three IAM patterns are Go test names in test output. No actual credential confirmed. No credentials were transmitted for validation.
- Raw results remain private. The absence of confirmed matches is not a guarantee against every secret format, inaccessible historic logs, or future disclosures. Do not weaken scanner rules or push protection to silence heuristic candidates. Rotate/revoke any confirmed real credential before coordinating history remediation.

## Dependency license follow-up

The candidate's production go.mod declares 356 versioned module entries; five versioned replacements and one local CIRCL replacement were considered. 355 effective entries match the preceding [dependency inventory](DEPENDENCY_LICENSE_INVENTORY_20261223.tsv), and the remaining entry is CIRCL v1.6.5. The separate pqc05-cross.mod also contains a local test-only CometBFT replacement, ../test-deps/cometbft; that external directory is not included in the published candidate. Do not represent the missing local test dependency as included or independently reproduced.

The six previously flagged exact modules were downloaded from the Go module proxy; all six module ZIP content digests (Go h1) match the published candidate go.sum. License evidence:

| Module | Exact version | Evidence and status |
| --- | --- | --- |
| cosmossdk.io/client/v2 | v2.0.0-beta.10.0.20260227212600-39d4711b8970 | Module ZIP contains Apache-2.0 LICENSE (SHA-256 4792d3e59df05487004c7f2f42e3b067f565c9029c3aa4cd389f6dfbc7128f26); preserve applicable file-specific notices. |
| github.com/cosmos/evm/evmd | v0.0.0-20260903174530-c3ae9067a7ea | Module ZIP contains Apache-2.0 LICENSE (33e5cc3f5bcb921350678f10efae4bba5d3d91dbdc3c772f210d90438f1e3f12). |
| google.golang.org/genproto/googleapis/api | v0.0.0-20260414002931-afd174a4e478 | Module ZIP contains Apache-2.0 LICENSE (cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30). |
| google.golang.org/genproto/googleapis/rpc | v0.0.0-20260414002931-afd174a4e478 | Module ZIP contains Apache-2.0 LICENSE (same digest as api). |
| github.com/holiman/bloomfilter/v2 | v2.0.3 | Exact upstream tag contains [MIT-LICENSE.txt](https://github.com/holiman/bloomfilter/blob/v2.0.3/MIT-LICENSE.txt) (f9e93a3c8d61e448bffac8f9c1d45b6418494ab2b683b13425158b9826dab048); source headers expressly identify MIT. Module ZIP omits the separate notice, so retain it for any redistribution of that module. |
| github.com/ProjectZKM/Ziren/crates/go-runtime/zkvm_runtime | v0.0.0-20260116142910-60249400e523 | Exact upstream commit contains [MIT](https://github.com/ProjectZKM/Ziren/blob/60249400e523/LICENSE-MIT) (d5770e1614c411f2d82a0c8b09706cd519351035e07576a90d34aa8611210368) and [Apache-2.0](https://github.com/ProjectZKM/Ziren/blob/60249400e523/LICENSE-APACHE) (0547562430f0761efe110256cf23dc0db03ae267f43a5184b8f290ac9b082c3a); root [Cargo.toml](https://github.com/ProjectZKM/Ziren/blob/60249400e523/Cargo.toml) declares MIT OR Apache-2.0. Go submodule ZIP has no separate notice; root evidence established, Go-specific scope remains to be confirmed before redistributing the module or linked binaries. |

CIRCL v1.6.5: compared all 41 vendored files against the official module ZIP; 39 exact matches (including all 38 source/assembly files and LICENSE), two changed dependency files go.mod/go.sum. BSD-style (3-clause) license retained. This is a selected source subset, not a claim that LQC owns CIRCL. No Cloudflare endorsement is implied.

The six external modules above are dependency references rather than included dependency archives; the published candidate excludes compiled binaries. Do not treat the findings as clearance for future binary releases. The actual linked build, license notices and source provision obligations (including the Cosmos EVM fork LGPL/GPL scope and MPL dependencies) still require distribution-specific review. Previously identified advisory version matches remain subject to exposure/remediation review; no dependency version or code was altered. The original owner authorization covers project-owned source, not third-party rights.

## Source/evidence preservation and remaining controls

The original publication had 943 files; publication manifest 942/942, source manifest 370/372 present and matching (two intentionally excluded historic archives), current evidence manifest 417/417. Fourteen excluded files remain absent. Prior historical manifests represent different snapshots and are retained unchanged. Main and original publication branch must retain original commits. This supplemental documentation is kept outside the immutable publication directory on a separate review branch.

Repository setting activation (GitHub Secret Protection/Push Protection, alert state, branch/ruleset protections) is not verified by local scanners. Owner must check repository settings. Private local originals, inaccessible old CI logs and independently unverified rights evidence are outside this review. Do not publish private raw findings, secrets or binary artifacts; do not perform a release, merge, node startup or approval-gate promotion.

References: https://github.com/gitleaks/gitleaks/releases/tag/v8.30.1 ; https://pypi.org/project/detect-secrets/1.5.0/ ; https://docs.github.com/en/code-security/concepts/secret-security/push-protection ; https://docs.github.com/en/site-policy/github-terms/github-terms-of-service ; https://proxy.golang.org/github.com/cloudflare/circl/@v/v1.6.5.zip .
