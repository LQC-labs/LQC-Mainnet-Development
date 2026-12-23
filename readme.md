<!--
Copyright 2026 MMXlabs & LQC LLC
SPDX-License-Identifier: Apache-2.0
-->

# LQC Mainnet Development

**Current status (23 December 2026): Independent mainnet development and public testnet preparation in progress.**

LQC FLOW (Liquidity Chain) is developing its independent Cosmos EVM-based blockchain. The development team has implemented and exercised core candidate functionality in isolated environments, including block production, node restart and recovery, four-validator consensus, EVM transactions and smart-contract calls. The team is preparing infrastructure and operational validation for a public testnet. The public testnet is not yet open, and production mainnet activation remains unapproved.

**한국어:** LQC FLOW는 Cosmos EVM 기반 자체 메인넷의 핵심 기능을 구현하고 격리된 환경에서 블록 생성, 다중 검증자 합의, 노드 복구 및 EVM 실행 시험을 진행했습니다. 현재 공개 테스트넷을 준비 중이며 양자내성암호(PQC)의 연구·개발 및 통합 검증도 진행하고 있습니다. 정식 메인넷 출시 또는 공개 테스트넷 개통을 의미하지 않습니다.

Official technical updates: [Mainnet development / public testnet preparation](https://lqc.network/mainnet/) · [한국어](https://lqc.network/ko/mainnet/) · [Post-quantum cryptography research](https://lqc.network/pqc/).

## Architecture and development

LQC Mainnet is an independent Cosmos EVM-based blockchain development initiative. Design, implementation, integration and release validation continue; the candidate tests described below are distinct from a live public network.

## Relationship with LQC Flow

The project aims to preserve compatibility with the existing BSC-based LQC Flow where technically feasible. Existing BSC code and tests must be preserved. BSC and LQC Mainnet configurations must remain distinct, including chain IDs, RPC endpoints, and contract addresses.

This compatibility goal does not mean that existing LQC Flow contracts or services have been integrated into LQC Mainnet.

## Implementation status

The default branch contains the published development baseline, example network configuration, and network quote adapter code and tests. Additional candidate development and isolated testing have been reported by the project team; they are not all merged or independently reproduced in this README. The default branch alone does not establish production readiness.

### Public testnet preparation

As recorded in draft [#7](https://github.com/LQC-labs/LQC-Mainnet-Development/pull/7) and [#10](https://github.com/LQC-labs/LQC-Mainnet-Development/pull/10), public testnet instrumentation and offline observation verification are under review. The official sequential verification gate remains **10/15 BLOCKED** pending infrastructure validation; operational candidate tests R1–R8 are not run. This is a verification stage, not a percentage of development completion. MN-001 / MAINNET NO-GO remains in effect.

### Post-quantum cryptography (PQC)

The team reports experimental key registration and rotation, signature validation, multi-node transition and SDK/application/indexer integration testing in isolated environments. PQC-06 remains pending further integration and infrastructure validation according to the 21 December 2026 team handoff. These are research and development activities, not evidence of certified quantum resistance or production deployment.

Router, Vault, Lending, Futures, and other protocol components must not be considered complete, deployed, or validated unless their implementation and verification are separately documented.

## Tests

In previous local testing, 25 network Adapter unit tests were reported as passing. These results have not been independently revalidated for this publication review and do not establish mainnet readiness.

Those adapter tests alone do not establish blockchain, validator, RPC, IBC, protocol-contract or production readiness. Other team-reported candidate tests are separately scoped and are not independent security audits.

## Unconfirmed development items

The following public or production configurations remain unconfirmed and must not be treated as available production services:

- Public testnet and production mainnet chain IDs
- RPC endpoints
- Public validator operation
- IBC configuration and operation
- Mainnet launch timing and readiness

## Licensing and project policies

Copyright ownership, contributor rights, and publication permissions for project materials remain subject to final verification. Third-party code retains its applicable license, copyright, and attribution requirements; this project does not claim ownership of third-party materials.

Use of GitHub must comply with its applicable Terms of Service and Acceptable Use Policies. Contributions and reuse are governed by the licenses and rights applicable to each component. Unverified ownership or publication permissions must not be represented as confirmed.

See the [GitHub usage and publication policy](docs/GITHUB_USAGE_POLICY.md). This policy does not change the existing development sequence, test evidence, or MAINNET NO-GO status.
