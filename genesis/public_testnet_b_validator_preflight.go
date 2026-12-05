// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	"encoding/hex"
	"fmt"

	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
)

// This evidence is attached only after the hash-bound Genesis and allocation
// have passed SDK, economic and signed gentx validation. The display fields of
// MainnetReport can be edited or decoded from JSON and are not evidence here.
type verifiedPublicTestnetBInputs struct {
	genesisSHA256 string
	allocation    *PublicTestnetBAllocation
}

// PublicTestnetBValidatorPreflight records a single public identity match.
type PublicTestnetBValidatorPreflight struct {
	Slot               string `json:"slot"`
	AccountAddress     string `json:"account_address"`
	ConsensusPublicKey string `json:"consensus_public_key"`
	GenesisSHA256      string `json:"genesis_sha256"`
	AllocationSHA256   string `json:"allocation_sha256"`
}

// CheckPublicTestnetBValidatorSlot consumes the in-memory result of
// ValidatePublicTestnetBWithAllocation and checks a local public identity.
// localConsensusPublicKey contains the raw 32-byte Ed25519 public key. This
// function does not read keys from disk, sign, open a database or start a node.
func CheckPublicTestnetBValidatorSlot(report *MainnetReport, slot, accountAddress string, localConsensusPublicKey cmted25519.PubKey) (*PublicTestnetBValidatorPreflight, error) {
	if report == nil || report.publicTestnetBPreflight == nil {
		return nil, fmt.Errorf("validated public Testnet B Genesis and allocation required")
	}
	switch slot {
	case "V1", "V2", "V3", "V4":
	default:
		return nil, fmt.Errorf("invalid public Testnet B validator slot %q", slot)
	}
	inputs := report.publicTestnetBPreflight
	for _, row := range inputs.allocation.rows {
		if row.slot != slot {
			continue
		}
		if row.address != accountAddress {
			return nil, fmt.Errorf("account address differs from approved allocation slot %s", slot)
		}
		if len(localConsensusPublicKey) != cmted25519.PubKeySize || hex.EncodeToString(localConsensusPublicKey) != row.consensusKey {
			return nil, fmt.Errorf("local consensus public key differs from approved allocation slot %s", slot)
		}
		return &PublicTestnetBValidatorPreflight{
			Slot: slot, AccountAddress: row.address, ConsensusPublicKey: row.consensusKey,
			GenesisSHA256: inputs.genesisSHA256, AllocationSHA256: inputs.allocation.digest,
		}, nil
	}
	return nil, fmt.Errorf("validator slot %s missing from approved allocation", slot)
}
