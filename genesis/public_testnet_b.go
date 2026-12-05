// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	"encoding/json"
	"fmt"

	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	feemarkettypes "github.com/cosmos/evm/x/feemarket/types"
)

const (
	publicTestnetBDenom                        = "alqctest"
	publicTestnetBUnit                         = 1_000_000_000_000_000_000
	publicTestnetBValidatorBalance             = 1001
	publicTestnetBTestBalance                  = 1000
	publicTestnetBReserveBalance               = 1996
	approvedPublicTestnetBFeeMarketMinGasPrice = 1_000_000_000
)

// These values are from the approved public Testnet B economic table. A
// validator slot is identified by its verified gentx signer. The other five
// slots are distinguished by the approved balance classes; their actual
// addresses and operational identities are approved separately.
func validatePublicTestnetBEconomics(meta banktypes.Metadata, decimals uint32, total sdk.Coins, accounts map[string]*authtypes.BaseAccount, balances map[string]sdk.Coins, validators []MainnetValidator) error {
	const (
		denom            = publicTestnetBDenom
		display          = "LQCTEST"
		validatorCount   = 4
		testAccountCount = 4
		votingPower      = 1000
	)
	if meta.Display != display || meta.Symbol != display || decimals != 18 {
		return fmt.Errorf("public Testnet B requires LQCTEST display and symbol with 18 decimals")
	}
	unit := math.NewInt(publicTestnetBUnit)
	if !total.AmountOf(denom).Equal(unit.MulRaw(10_000)) {
		return fmt.Errorf("public Testnet B initial supply must be 10000 LQCTEST")
	}
	if len(validators) != validatorCount {
		return fmt.Errorf("public Testnet B requires four signed validator gentxs")
	}
	if len(accounts) != validatorCount+testAccountCount+1 || len(balances) != len(accounts) {
		return fmt.Errorf("public Testnet B requires exactly nine funded accounts")
	}

	validatorAddresses := make(map[string]bool, validatorCount)
	bond := sdk.NewCoin(denom, unit.MulRaw(1000))
	for _, validator := range validators {
		address := validator.AccountAddress
		if validator.SelfDelegation != bond.String() || validator.VotingPower != votingPower {
			return fmt.Errorf("public Testnet B requires 1000 LQCTEST self-delegation and 1000 initial voting power per validator")
		}
		if !balances[address].AmountOf(denom).Equal(unit.MulRaw(publicTestnetBValidatorBalance)) {
			return fmt.Errorf("public Testnet B validator account must have 1001 LQCTEST including its self-delegation")
		}
		validatorAddresses[address] = true
	}

	testBalance, reserveBalance := unit.MulRaw(publicTestnetBTestBalance), unit.MulRaw(publicTestnetBReserveBalance)
	var testCount, reserveCount int
	for address, coins := range balances {
		if validatorAddresses[address] {
			continue
		}
		amount := coins.AmountOf(denom)
		switch {
		case amount.Equal(testBalance):
			testCount++
		case amount.Equal(reserveBalance):
			reserveCount++
		default:
			return fmt.Errorf("public Testnet B unrecognized test or reserve allocation")
		}
	}
	if testCount != testAccountCount || reserveCount != 1 {
		return fmt.Errorf("public Testnet B requires four 1000 LQCTEST test accounts and one 1996 LQCTEST reserve")
	}
	return nil
}

// The two on-chain prices are independent of the node's local minimum even
// though all three currently have the same approved numeric value.
func validatePublicTestnetBFeeMarket(cdc codec.Codec, raw json.RawMessage) error {
	const approvedInitialBaseFee = 1_000_000_000

	var market feemarkettypes.GenesisState
	if err := cdc.UnmarshalJSON(raw, &market); err != nil {
		return fmt.Errorf("public Testnet B FeeMarket Genesis: %w", err)
	}
	// The protobuf bool defaults to false, so require the explicit JSON
	// field as well as the decoded value.
	var fields struct {
		Params map[string]json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("public Testnet B FeeMarket activation: %w", err)
	}
	if market.Params.NoBaseFee || string(fields.Params["no_base_fee"]) != "false" {
		return fmt.Errorf("public Testnet B feemarket.params.no_base_fee must be explicitly false")
	}
	if market.Params.EnableHeight != 1 {
		return fmt.Errorf("public Testnet B feemarket.params.enable_height must be 1")
	}
	if market.Params.MinGasPrice.IsNil() || !market.Params.MinGasPrice.Equal(math.LegacyNewDec(approvedPublicTestnetBFeeMarketMinGasPrice)) {
		return fmt.Errorf("public Testnet B feemarket.params.min_gas_price must be %d alqctest/gas", approvedPublicTestnetBFeeMarketMinGasPrice)
	}
	if market.Params.BaseFee.IsNil() || !market.Params.BaseFee.Equal(math.LegacyNewDec(approvedInitialBaseFee)) {
		return fmt.Errorf("public Testnet B feemarket.params.base_fee must be %d alqctest/gas", approvedInitialBaseFee)
	}
	return nil
}
