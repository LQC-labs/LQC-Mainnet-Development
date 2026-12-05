// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package genesis

import (
	"cosmossdk.io/core/address"
	"encoding/json"
	"fmt"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	feemarkettypes "github.com/cosmos/evm/x/feemarket/types"
)

// Private view, assembled only from a checked runtime or sealed concrete context.
// No caller-supplied validation provider can replace the SDK module validators.
type mainnetSDKView struct {
	codec          codec.Codec
	tx             client.TxConfig
	validatorCodec address.Codec
	defaults       func() (map[string]json.RawMessage, error)
	validate       func(map[string]json.RawMessage) error
}

// ValidateMainnetWithContext performs real SDK stateless module and signed gentx
// validation without constructing an App, database, node or execution runtime.
func ValidateMainnetWithContext(c *app.GenesisValidationContext, g *LoadedMainnet) (*MainnetReport, error) {
	return ValidateSDKGenesisWithContext(c, g, chainconfig.NetworkMainnet)
}

func ValidateSDKGenesisWithContext(c *app.GenesisValidationContext, g *LoadedMainnet, network chainconfig.NetworkKind) (*MainnetReport, error) {
	return validateSDKGenesisWithContext(c, g, network, nil)
}

// ValidatePublicTestnetBWithAllocation verifies both hash-bound inputs. The
// SDK-only function remains available for economic checks without the table.
func ValidatePublicTestnetBWithAllocation(c *app.GenesisValidationContext, g *LoadedMainnet, allocation *PublicTestnetBAllocation) (*MainnetReport, error) {
	if allocation == nil || len(allocation.rows) != len(publicTestnetBAllocationSlots) {
		return nil, fmt.Errorf("hash-bound public Testnet B allocation required")
	}
	return validateSDKGenesisWithContext(c, g, chainconfig.NetworkPublicTestnetB, allocation)
}

func validateSDKGenesisWithContext(c *app.GenesisValidationContext, g *LoadedMainnet, network chainconfig.NetworkKind, allocation *PublicTestnetBAllocation) (report *MainnetReport, err error) {
	if _, e := validateSDKGenesisInput(g, network); e != nil {
		return nil, fmt.Errorf("%s semantic input boundary: %w", network, e)
	}
	if e := validateMainnetModuleEnvelopeJSON(g.document.AppState); e != nil {
		return nil, e
	}
	if e := validateSDKBankSupply(g); e != nil {
		return nil, fmt.Errorf("%s bank supply boundary: %w", network, e)
	}
	if e := c.Check(g.document.Profile); e != nil {
		return nil, e
	}
	defer func() {
		if p := recover(); p != nil {
			report = nil
			err = fmt.Errorf("invalid %s Genesis: %v", network, p)
		}
		if e := c.Check(g.document.Profile); e != nil {
			report = nil
			err = e
		}
	}()
	return validateMainnetSDK(mainnetSDKView{codec: c.AppCodec(), tx: c.GetTxConfig(), validatorCodec: c.ValidatorAddressCodec(), defaults: c.DefaultGenesis, validate: c.ValidateGenesis}, g, allocation)
}
func validateMainnetSDK(v mainnetSDKView, g *LoadedMainnet, allocation *PublicTestnetBAllocation) (*MainnetReport, error) {
	doc := &g.document
	var state map[string]json.RawMessage
	if err := decodeMainnetJSON(doc.AppState, &state); err != nil {
		return nil, err
	}
	expected, err := v.defaults()
	if err != nil {
		return nil, err
	}
	for name, raw := range expected {
		if len(raw) == 0 {
			delete(expected, name)
		}
	}
	if err := validateMainnetModuleSet(state, expected); err != nil {
		return nil, err
	}
	if doc.Profile.Chain.NetworkKind == chainconfig.NetworkPublicTestnetB {
		if err := validatePublicTestnetBFeeMarket(v.codec, state[feemarkettypes.ModuleName]); err != nil {
			return nil, err
		}
	}
	if err := v.validate(state); err != nil {
		return nil, fmt.Errorf("module Genesis: %w", err)
	}
	return validateMainnetState(v, doc, state, g.digest, allocation)
}
