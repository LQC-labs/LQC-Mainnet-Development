// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"cosmossdk.io/math"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

var publicTestnetBAllocationHeader = []string{
	"slot", "role", "public_account_address", "address_status", "address_evidence",
	"initial_balance_alqctest", "self_delegation_alqctest_included",
	"fee_budget_alqctest_included", "transfer_liquidity_alqctest_included",
	"initial_voting_power", "validator_consensus_public_key", "consensus_public_key_status", "amount_source",
}

var publicTestnetBAllocationSlots = map[string]int64{
	"V1": publicTestnetBValidatorBalance, "V2": publicTestnetBValidatorBalance,
	"V3": publicTestnetBValidatorBalance, "V4": publicTestnetBValidatorBalance,
	"T1": publicTestnetBTestBalance, "T2": publicTestnetBTestBalance,
	"T3": publicTestnetBTestBalance, "T4": publicTestnetBTestBalance,
	"준비금 1": publicTestnetBReserveBalance,
}

type publicTestnetBAllocationRow struct {
	slot, address, consensusKey string
	balance, selfDelegation     math.Int
	power                       int64
}

// PublicTestnetBAllocation is an immutable snapshot of a verified TSV input.
// Approval provenance is supplied by the caller through the independent digest.
type PublicTestnetBAllocation struct {
	digest string
	rows   []publicTestnetBAllocationRow
}

func LoadPublicTestnetBAllocation(path, expectedSHA256 string) (*PublicTestnetBAllocation, error) {
	expected, err := hex.DecodeString(expectedSHA256)
	if err != nil || len(expected) != sha256.Size || hex.EncodeToString(expected) != expectedSHA256 {
		return nil, fmt.Errorf("explicit lowercase allocation SHA-256 required")
	}
	raw, err := ReadMainnetInputFile(path, 64<<10)
	if err != nil {
		return nil, fmt.Errorf("read public Testnet B allocation: %w", err)
	}
	digest := sha256.Sum256(raw)
	if !bytes.Equal(digest[:], expected) {
		return nil, fmt.Errorf("allocation TSV SHA-256 mismatch")
	}
	tsv := csv.NewReader(bytes.NewReader(raw))
	tsv.Comma = '\t'
	tsv.FieldsPerRecord = len(publicTestnetBAllocationHeader)
	records, err := tsv.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("invalid public Testnet B allocation TSV: %w", err)
	}
	if len(records) == 0 || !slices.Equal(records[0], publicTestnetBAllocationHeader) {
		return nil, fmt.Errorf("invalid public Testnet B allocation TSV header")
	}
	if len(records) != len(publicTestnetBAllocationSlots)+1 {
		return nil, fmt.Errorf("public Testnet B allocation TSV requires exactly nine account rows")
	}

	allocation := &PublicTestnetBAllocation{digest: expectedSHA256}
	seenSlots, seenAddresses, seenKeys := map[string]bool{}, map[string]bool{}, map[string]bool{}
	codec := addresscodec.NewBech32Codec(chainconfig.PublicTestnetBChainConfig().Bech32Prefix)
	for _, record := range records[1:] {
		const (
			slotCol           = 0
			addressCol        = 2
			balanceCol        = 5
			selfDelegationCol = 6
			powerCol          = 9
			consensusKeyCol   = 10
		)
		slot, address := record[slotCol], record[addressCol]
		amount, known := publicTestnetBAllocationSlots[slot]
		if !known || seenSlots[slot] {
			return nil, fmt.Errorf("unknown or duplicate allocation slot %q", slot)
		}
		rawAddr, err := codec.StringToBytes(address)
		if err != nil {
			return nil, fmt.Errorf("allocation slot %s requires a valid public Testnet B account address", slot)
		}
		canonical, err := codec.BytesToString(rawAddr)
		if err != nil || canonical != address || seenAddresses[address] {
			return nil, fmt.Errorf("allocation slot %s has a noncanonical or duplicate account address", slot)
		}
		balance := math.NewInt(publicTestnetBUnit).MulRaw(amount)
		if record[balanceCol] != balance.String() {
			return nil, fmt.Errorf("allocation slot %s has incorrect approved balance", slot)
		}

		row := publicTestnetBAllocationRow{slot: slot, address: address, balance: balance}
		if strings.HasPrefix(slot, "V") {
			key := record[consensusKeyCol]
			rawKey, err := hex.DecodeString(key)
			if err != nil || len(rawKey) != 32 || hex.EncodeToString(rawKey) != key || seenKeys[key] {
				return nil, fmt.Errorf("allocation slot %s requires a unique lowercase Ed25519 public key", slot)
			}
			row.selfDelegation, known = math.NewIntFromString(record[selfDelegationCol])
			row.power, err = strconv.ParseInt(record[powerCol], 10, 64)
			if !known || !row.selfDelegation.IsPositive() || row.selfDelegation.String() != record[selfDelegationCol] ||
				err != nil || row.power <= 0 || strconv.FormatInt(row.power, 10) != record[powerCol] {
				return nil, fmt.Errorf("allocation slot %s requires explicit positive self-delegation and voting power", slot)
			}
			row.consensusKey = key
			seenKeys[key] = true
		} else if record[consensusKeyCol] != "" || record[powerCol] != "" || record[selfDelegationCol] != "0" {
			return nil, fmt.Errorf("non-validator allocation slot %s contains validator fields", slot)
		}
		seenSlots[slot], seenAddresses[address] = true, true
		allocation.rows = append(allocation.rows, row)
	}
	return allocation, nil
}

// The SDK validator has already proved that the nine funded addresses are
// exactly the auth accounts, and that the four gentx-derived validators have
// unique owners. These comparisons bind those validated values to the TSV.
func (a *PublicTestnetBAllocation) compare(balances map[string]sdk.Coins, validators []MainnetValidator) error {
	if len(balances) != len(a.rows) {
		return fmt.Errorf("Genesis and approved allocation account counts differ")
	}
	byAccount := make(map[string]MainnetValidator, len(validators))
	for _, validator := range validators {
		byAccount[validator.AccountAddress] = validator
	}
	for _, row := range a.rows {
		balance, exists := balances[row.address]
		if !exists {
			return fmt.Errorf("approved allocation slot %s address missing from Genesis", row.slot)
		}
		if !balance.AmountOf(publicTestnetBDenom).Equal(row.balance) {
			return fmt.Errorf("Genesis balance differs from approved allocation slot %s", row.slot)
		}
		if row.consensusKey == "" {
			continue
		}
		validator, exists := byAccount[row.address]
		if !exists || validator.ConsensusPublicKey != row.consensusKey {
			return fmt.Errorf("Genesis validator account or consensus public key differs from approved allocation slot %s", row.slot)
		}
		if validator.SelfDelegation != sdk.NewCoin(publicTestnetBDenom, row.selfDelegation).String() || validator.VotingPower != row.power {
			return fmt.Errorf("Genesis validator self-delegation or voting power differs from approved allocation slot %s", row.slot)
		}
	}
	return nil
}
