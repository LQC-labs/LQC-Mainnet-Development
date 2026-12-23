# LQC — administrator control verification and redistribution follow-up (2026-12-23 KST)

This supplementary documentation is not a legal opinion, independent security certification, release authorization, or change in any development approval. **10/15 BLOCKED; PQC-06 BLOCKED; MN-001 NO-GO; MAINNET NO-GO.** No source, evidence, manifests, lockfiles, workflows, or existing review documents are edited.

## 1. Repository protection — verified after owner configuration

Authenticated owner screenshots confirm private vulnerability reporting enabled, dependency graph enabled, Dependabot alerts enabled, Secret Protection enabled, and Push Protection on for both repositories. These setting observations are from the owner UI, not independent access to the private alerts or their contents.

Read-only GitHub API verification after configuration:

| Repository | Ruleset | Enforcement | Targets | Rules | Bypass |
| --- | --- | --- | --- | --- | --- |
| LQC-Mainnet-Development | [30296550](https://github.com/LQC-labs/LQC-Mainnet-Development/rules/30296550) | active | ~DEFAULT_BRANCH and refs/heads/codex/lqc-v6-publication-20261223 | deletion, non_fast_forward | empty; current_user_can_bypass=never |
| LQC-Liquidity-chain | [30298088](https://github.com/LQC-labs/LQC-Liquidity-chain/rules/30298088) | active | ~DEFAULT_BRANCH | deletion, non_fast_forward | empty; current_user_can_bypass=never |

API branch records confirm protected=true for the Mainnet main (8396e93b1e6b8ea2a55634a6ed08371300ce3c1b), Mainnet publication (96980b84c7882675cde764e2bab88dc9f3a76945), and DEX main (3e8aff76d41e4ad4973c00743c3d64228bfde35b). Neither rule requires PR review or mandatory checks; normal fast-forward updates remain possible. The protection does not freeze all branches or itself enforce the development/release gates. No destructive push/delete test was performed. Do not change the existing rules or use bypasses. Private alert findings and automatic update status should be checked in the owner UI; no claim of zero alerts is made.

The public candidate commit and prior review commit e0fa4ad9f735431239f192ac3fec126b0f9c2173 have identical path/mode/blob SHA for all 943 files under publication/v6-testnet-handoff-20261221, as verified by complete non-truncated Git tree responses. Original publication manifest and historic evidence remain untouched. Both repositories' release lists returned empty; this does not establish absence of other private CI artifacts or off-platform distributions.

## 2. Ziren Go module — new provenance detail

Declared module: github.com/ProjectZKM/Ziren/crates/go-runtime/zkvm_runtime v0.0.0-20260116142910-60249400e523, exact upstream commit [60249400e523f0deb5b5c0c308a7327bba86d6d5](https://github.com/ProjectZKM/Ziren/tree/60249400e523f0deb5b5c0c308a7327bba86d6d5). Re-read all five source/module files and the complete upstream tree. No separate Go subtree license or explicit grant header was found. Root MIT and Apache-2.0 texts exist; the Rust workspace Cargo.toml declares dual licensing. Prior module ZIP h1 and five-file byte comparisons are documented in BINARY-RELEASE-AND-ADMIN-CONTROLS-20261223.md, not rerun here.

**New finding:** [serialize.go](https://github.com/ProjectZKM/Ziren/blob/60249400e523f0deb5b5c0c308a7327bba86d6d5/crates/go-runtime/zkvm_runtime/serialize.go) explicitly identifies a port from [blocto/solana-go-sdk v1.30.0 pkg/bincode/serialize.go](https://github.com/blocto/solana-go-sdk/blob/v1.30.0/pkg/bincode/serialize.go). Compared the two texts: after dropping blank lines, package declarations and the port attribution line, 97 ordered matching lines out of 106 Ziren and 107 upstream lines (longest common subsequence; not a legal finding). The exact upstream [MIT license](https://github.com/blocto/solana-go-sdk/blob/v1.30.0/LICENSE) states Copyright (c) 2023 blocto; its Git blob SHA is f56c0db6a25fe2d96cafdd9308e81af5e52ca4cc. Therefore retain the original Blocto MIT notice as well as the applicable Ziren notices if the covered code is distributed. The notice is collected below. Do not claim that LQC owns that code.

Go module scope remains pending the upstream rights holder's confirmation or other definitive module-specific grant. Port attribution and a root Rust workspace license do not settle all file-specific licensing; deserialize.go also lacks a file-specific notice, and further provenance checks may be necessary. No third-party permission was requested or obtained in this review. Prior candidate has no direct Ziren imports or vendored Ziren source; a declaration alone does not prove binary inclusion. Do not redistribute the module or linked release binaries pending resolution if they include the module.

## 3. DEX dependency verification and remaining source obligations

At exact DEX main SHA above, rechecked all five visible npm lockfiles against the existing 446-row exact version/license inventory:
- dex/package-lock.json: 49 entries, all matched.
- dex/research/futures-evaluation/{collection-consumption-fixture,funding-payout-fixture,stored-exit-history}/package-lock.json: 48 entries each, all matched.
- dex/test/fixtures/router2-proof-gateway/historical-package-lock.json: 48 entries, all matched.

Total 241 lock entries, 0 unmatched name/version pairs (not 241 distinct packages). memorystream 0.3.1 lacks an inline declaration in the current lock; prior exact archive integrity and MIT notice verification resolves that metadata gap; preserve notice when distributed. This is an inventory match, not an installed package or bundled artifact audit. Root DEX repository API reports no detected repository-wide license: do not apply a blanket license to the project, contracts or third-party dependencies without rights scope review. Prior RedStone BUSL-1.1 non-production review restriction remains; commercial or production grant/change-date applicability is not established. No dependency updates or deployment. Prior OSV advisory matches are not cleared merely by enabling alerts.

## 4. Binary distribution — NOT CLEARED

Three original binaries remain excluded in PUBLICATION-EXCLUSIONS.md: source/lqcd (320613e120926c874eb0ad59a8b8a104ed0442403c8ced15b717e2dcdaca342e), source/verification-20261220-multivalidator/lqcd-synthetic-test (2758acc19734ea5eb0bc2219b789ee8389abe2a7c3ae9056a5f31ceaea51906e), and lqcd-synthetic-test-final in the same directory (df4062ec1dae03fc9f4ffcf92ed7ac91e6c79e3a70bec04fb6f5bb9dcb3267a4). The present audit workspace does not have access to the owner's local originals, so actual binary hashes, build metadata and dynamic/static linkage were not re-measured. Do not upload or execute them.

Prior verified notice inventory: 11 MPL modules plus zondax/hid; Cosmos go-ethereum replacement library LGPL-3.0 and command code GPL-3.0. Assess actual included packages and system libraries, not all manifest entries as if linked:
- MIT/BSD and Apache-2.0: include applicable copyright/license/disclaimer and NOTICE materials, required modification notices and no-endorsement terms.
- MPL-2.0: make the covered source and modifications available under MPL, with notice and an appropriate source acquisition method.
- LGPL/GPL: determine actual linked work and version, provide applicable corresponding source and LGPL replacement/relink mechanism or an applicable alternative, preserve the recipients' rights; GPL command code only if included. Independently review before external distribution. A Go module declaration does not establish that all LQC source must use GPL.
- zondax/hid and CGO: identify built-in C source, libusb, platform/system dependencies, and applicable source/relink obligations. No pure-Go assumption.
- Include Ziren/Blocto notices if actually present and resolve remaining module-scope questions before distribution.
- Generate SBOM and notice bundle for the exact binary or image (including base image, system libraries and any bundled JS/compiler tools); do not publish a manifest-only inventory as an actual release SBOM.

Required local read-only evidence per original binary (never execute it): verify SHA-256 against the above; collect go version -m, file identification, and for ELF readelf -h/-d/-l; do not use ldd on untrusted binaries. Reconstruct go list -deps -json using the exact build configuration and locked offline cache on a separate copy, retain exit codes and reconcile module replacements and native libraries. Then collect relevant corresponding source, notices, patch/relink materials, independently review license and security findings, and obtain explicit authorization. No mainnet/testnet launch, release, merge, signing, or automatic gate advancement.

The previous private secret-scanner findings are not repeated publicly. No newly confirmed operational secret established in this supplemental review (no new scan run). Keep protections active and investigate private alerts. If an actual credential is identified, rotate/revoke before coordinated remediation. No history rewriting.

## 5. Reference notices (review collection, not a complete release notice bundle)

Exact upstream texts as retrieved from GitHub's file endpoint; these are not a new license for LQC, a grant for the entire Ziren Go subtree, or a release approval.

### Blocto — MIT, v1.30.0

```text
MIT License

Copyright (c) 2023 blocto

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### Ziren — MIT, exact upstream commit

```text
MIT License

Copyright (c) 2025 ZKM

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### Ziren — Apache-2.0, exact upstream commit

```text
                              Apache License
                        Version 2.0, January 2004
                     http://www.apache.org/licenses/

TERMS AND CONDITIONS FOR USE, REPRODUCTION, AND DISTRIBUTION

1. Definitions.

   "License" shall mean the terms and conditions for use, reproduction,
   and distribution as defined by Sections 1 through 9 of this document.

   "Licensor" shall mean the copyright owner or entity authorized by
   the copyright owner that is granting the License.

   "Legal Entity" shall mean the union of the acting entity and all
   other entities that control, are controlled by, or are under common
   control with that entity. For the purposes of this definition,
   "control" means (i) the power, direct or indirect, to cause the
   direction or management of such entity, whether by contract or
   otherwise, or (ii) ownership of fifty percent (50%) or more of the
   outstanding shares, or (iii) beneficial ownership of such entity.

   "You" (or "Your") shall mean an individual or Legal Entity
   exercising permissions granted by this License.

   "Source" form shall mean the preferred form for making modifications,
   including but not limited to software source code, documentation
   source, and configuration files.

   "Object" form shall mean any form resulting from mechanical
   transformation or translation of a Source form, including but
   not limited to compiled object code, generated documentation,
   and conversions to other media types.

   "Work" shall mean the work of authorship, whether in Source or
   Object form, made available under the License, as indicated by a
   copyright notice that is included in or attached to the work
   (an example is provided in the Appendix below).

   "Derivative Works" shall mean any work, whether in Source or Object
   form, that is based on (or derived from) the Work and for which the
   editorial revisions, annotations, elaborations, or other modifications
   represent, as a whole, an original work of authorship. For the purposes
   of this License, Derivative Works shall not include works that remain
   separable from, or merely link (or bind by name) to the interfaces of,
   the Work and Derivative Works thereof.

   "Contribution" shall mean any work of authorship, including
   the original version of the Work and any modifications or additions
   to that Work or Derivative Works thereof, that is intentionally
   submitted to Licensor for inclusion in the Work by the copyright owner
   or by an individual or Legal Entity authorized to submit on behalf of
   the copyright owner. For the purposes of this definition, "submitted"
   means any form of electronic, verbal, or written communication sent
   to the Licensor or its representatives, including but not limited to
   communication on electronic mailing lists, source code control systems,
   and issue tracking systems that are managed by, or on behalf of, the
   Licensor for the purpose of discussing and improving the Work, but
   excluding communication that is conspicuously marked or otherwise
   designated in writing by the copyright owner as "Not a Contribution."

   "Contributor" shall mean Licensor and any individual or Legal Entity
   on behalf of whom a Contribution has been received by Licensor and
   subsequently incorporated within the Work.

2. Grant of Copyright License. Subject to the terms and conditions of
   this License, each Contributor hereby grants to You a perpetual,
   worldwide, non-exclusive, no-charge, royalty-free, irrevocable
   copyright license to reproduce, prepare Derivative Works of,
   publicly display, publicly perform, sublicense, and distribute the
   Work and such Derivative Works in Source or Object form.

3. Grant of Patent License. Subject to the terms and conditions of
   this License, each Contributor hereby grants to You a perpetual,
   worldwide, non-exclusive, no-charge, royalty-free, irrevocable
   (except as stated in this section) patent license to make, have made,
   use, offer to sell, sell, import, and otherwise transfer the Work,
   where such license applies only to those patent claims licensable
   by such Contributor that are necessarily infringed by their
   Contribution(s) alone or by combination of their Contribution(s)
   with the Work to which such Contribution(s) was submitted. If You
   institute patent litigation against any entity (including a
   cross-claim or counterclaim in a lawsuit) alleging that the Work
   or a Contribution incorporated within the Work constitutes direct
   or contributory patent infringement, then any patent licenses
   granted to You under this License for that Work shall terminate
   as of the date such litigation is filed.

4. Redistribution. You may reproduce and distribute copies of the
   Work or Derivative Works thereof in any medium, with or without
   modifications, and in Source or Object form, provided that You
   meet the following conditions:

   (a) You must give any other recipients of the Work or
       Derivative Works a copy of this License; and

   (b) You must cause any modified files to carry prominent notices
       stating that You changed the files; and

   (c) You must retain, in the Source form of any Derivative Works
       that You distribute, all copyright, patent, trademark, and
       attribution notices from the Source form of the Work,
       excluding those notices that do not pertain to any part of
       the Derivative Works; and

   (d) If the Work includes a "NOTICE" text file as part of its
       distribution, then any Derivative Works that You distribute must
       include a readable copy of the attribution notices contained
       within such NOTICE file, excluding those notices that do not
       pertain to any part of the Derivative Works, in at least one
       of the following places: within a NOTICE text file distributed
       as part of the Derivative Works; within the Source form or
       documentation, if provided along with the Derivative Works; or,
       within a display generated by the Derivative Works, if and
       wherever such third-party notices normally appear. The contents
       of the NOTICE file are for informational purposes only and
       do not modify the License. You may add Your own attribution
       notices within Derivative Works that You distribute, alongside
       or as an addendum to the NOTICE text from the Work, provided
       that such additional attribution notices cannot be construed
       as modifying the License.

   You may add Your own copyright statement to Your modifications and
   may provide additional or different license terms and conditions
   for use, reproduction, or distribution of Your modifications, or
   for any such Derivative Works as a whole, provided Your use,
   reproduction, and distribution of the Work otherwise complies with
   the conditions stated in this License.

5. Submission of Contributions. Unless You explicitly state otherwise,
   any Contribution intentionally submitted for inclusion in the Work
   by You to the Licensor shall be under the terms and conditions of
   this License, without any additional terms or conditions.
   Notwithstanding the above, nothing herein shall supersede or modify
   the terms of any separate license agreement you may have executed
   with Licensor regarding such Contributions.

6. Trademarks. This License does not grant permission to use the trade
   names, trademarks, service marks, or product names of the Licensor,
   except as required for reasonable and customary use in describing the
   origin of the Work and reproducing the content of the NOTICE file.

7. Disclaimer of Warranty. Unless required by applicable law or
   agreed to in writing, Licensor provides the Work (and each
   Contributor provides its Contributions) on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
   implied, including, without limitation, any warranties or conditions
   of TITLE, NON-INFRINGEMENT, MERCHANTABILITY, or FITNESS FOR A
   PARTICULAR PURPOSE. You are solely responsible for determining the
   appropriateness of using or redistributing the Work and assume any
   risks associated with Your exercise of permissions under this License.

8. Limitation of Liability. In no event and under no legal theory,
   whether in tort (including negligence), contract, or otherwise,
   unless required by applicable law (such as deliberate and grossly
   negligent acts) or agreed to in writing, shall any Contributor be
   liable to You for damages, including any direct, indirect, special,
   incidental, or consequential damages of any character arising as a
   result of this License or out of the use or inability to use the
   Work (including but not limited to damages for loss of goodwill,
   work stoppage, computer failure or malfunction, or any and all
   other commercial damages or losses), even if such Contributor
   has been advised of the possibility of such damages.

9. Accepting Warranty or Additional Liability. While redistributing
   the Work or Derivative Works thereof, You may choose to offer,
   and charge a fee for, acceptance of support, warranty, indemnity,
   or other liability obligations and/or rights consistent with this
   License. However, in accepting such obligations, You may act only
   on Your own behalf and on Your sole responsibility, not on behalf
   of any other Contributor, and only if You agree to indemnify,
   defend, and hold each Contributor harmless for any liability
   incurred by, or claims asserted against, such Contributor by reason
   of your accepting any such warranty or additional liability.

END OF TERMS AND CONDITIONS

APPENDIX: How to apply the Apache License to your work.

   To apply the Apache License to your work, attach the following
   boilerplate notice, with the fields enclosed by brackets "[]"
   replaced with your own identifying information. (Don't include
   the brackets!)  The text should be enclosed in the appropriate
   comment syntax for the file format. We also recommend that a
   file or class name and description of purpose be included on the
   same "printed page" as the copyright notice for easier
   identification within third-party archives.

Copyright 2025 ZKM

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
```

References: https://docs.github.com/en/site-policy/github-terms/github-terms-of-service ; https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets ; https://www.apache.org/licenses/LICENSE-2.0.html ; https://www.mozilla.org/en-US/MPL/2.0/FAQ/ ; https://www.gnu.org/licenses/lgpl-3.0.en.html ; https://www.gnu.org/licenses/gpl-3.0.en.html .
