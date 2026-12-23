# Historical repository compliance review — 2026-12-23

Status: scoped assessment, not a legal clearance, production approval, or assurance of absence of secrets. Existing development and verification evidence are retained.

- Read-only non-shallow Git mirror of 16 branch refs and 18 pull-request refs, no tag refs advertised. 223 distinct commits, 580 distinct file blobs, 592 trees. git fsck --full completed without reported errors. Baseline main: cfb5107af62b29c633c5cc59dd5d1ee8e5ba902d.
- Pattern-based scan of all local commit objects and blobs, including four tar archive payloads. Two credential-like URLs were identified in test assertions using reserved example/test addresses; no confirmed LQC operating credential was identified in this scope. No credential was submitted to a live service. Deleted/unadvertised remote objects, external copies, private settings, past CI logs/artifacts and non-pattern or encoded secrets remain outside the assurance scope.
- All 16 branch tips have a root LICENSE; Apache-2.0 is the existing mainnet license. Preserve existing copyright notices, NOTICE files and the explicit mainnet/FLOW scope. This does not grant rights to FLOW material or third-party dependencies.
- Historical Go module declarations and two npm lockfile versions were located. The Go module/license graph must be verified against the exact versions and actual Go distribution/build inputs (including Cosmos SDK, CometBFT, EVM and transitive modules); do not infer all dependency licenses from the repository root license. Historical npm lock metadata declares MIT/0BSD. Code provenance, contributor title and distribution obligations remain subject to evidence verification.
- Preserve independent review gates, source and evidence hashes, and the pinned integration baseline. No merge, sign, launch or mainnet activation is authorized by this review. MAINNET NO-GO remains unchanged.

## Required controls

1. No history rewriting or force pushes solely to tidy records. If a confirmed operating secret is found, first revoke/rotate it and assess exposure; evaluate history cleanup only with coordinated approval and preservation of evidence.
2. Owner: verify GitHub Secret Protection and push protection under repository Settings > Advanced Security; restrict token access. This review did not verify or alter private security settings.
3. Before distribution, produce a version-specific dependency license inventory and preserve applicable notices; confirm rights for any external code or assets. Keep mainnet and FLOW license scope separate; do not relicense existing materials by implication.
4. Follow [GitHub usage policy](GITHUB_USAGE_POLICY.md); do not use the repository for hosting a live node or selling tokens. Public claims must distinguish local test evidence, public testnet and mainnet launch.

References: https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/removing-sensitive-data-from-a-repository ; https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/licensing-a-repository ; https://docs.github.com/en/code-security/how-tos/secure-your-secrets/prevent-future-leaks/enable-push-protection
