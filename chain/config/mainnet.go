// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

const (
	MainnetDisplayDenom = "LQC"
	MainnetDecimals     = 18
)

// MainnetChainConfig returns the approved development identity. Deployment
// settings and public RPC endpoints are supplied separately.
func MainnetChainConfig() ChainConfig {
	return ChainConfig{
		NetworkKind:   NetworkMainnet,
		CosmosChainID: "lqc-1",
		EVMChainID:    768167,
		Bech32Prefix:  "lqc",
		NativeDenom:   "alqc",
	}
}

// NetworkPublicTestnetB identifies the offline B-profile format. The runtime
// ChainConfig.Validate deliberately continues to admit only Devnet and Mainnet.
const NetworkPublicTestnetB NetworkKind = "public-testnet-b"

// ApprovedPublicTestnetBNodeMinGasPrice is denominated in alqctest per gas.
const ApprovedPublicTestnetBNodeMinGasPrice int64 = 1_000_000_000

func PublicTestnetBChainConfig() ChainConfig {
	return ChainConfig{
		NetworkKind:   NetworkPublicTestnetB,
		CosmosChainID: "lqc-public-testnet-1",
		EVMChainID:    917010,
		Bech32Prefix:  "lqctn",
		NativeDenom:   "alqctest",
	}
}

// RuntimeConfig holds the application profile. Devnet's JSON shape is retained.
type RuntimeConfig struct {
	Chain           ChainConfig
	MinimumGasPrice string
}

func (r RuntimeConfig) AsTestDevnet() (DevnetConfig, error) {
	d := DevnetConfig{Chain: r.Chain, MinimumGasPrice: r.MinimumGasPrice}
	return d, d.Validate()
}

// ValidateMainnetGenesis checks the explicit offline profile without authorizing node startup.
func (r RuntimeConfig) ValidateMainnetGenesis() error {
	return r.ValidateSDKGenesis(NetworkMainnet)
}

// ValidateSDKGenesis binds an external profile to an explicitly selected
// offline network. It does not admit that network to node runtime validation.
func (r RuntimeConfig) ValidateSDKGenesis(network NetworkKind) error {
	switch network {
	case NetworkMainnet:
		if r.Chain != MainnetChainConfig() {
			return fmt.Errorf("fixed Mainnet chain profile required")
		}
	case NetworkPublicTestnetB:
		if r.Chain != PublicTestnetBChainConfig() {
			return fmt.Errorf("fixed public Testnet B chain profile required")
		}
	default:
		return fmt.Errorf("unsupported offline SDK Genesis network %q", network)
	}
	if r.MinimumGasPrice == "" || strings.TrimSpace(r.MinimumGasPrice) != r.MinimumGasPrice {
		return fmt.Errorf("explicit minimum gas price required")
	}
	price, err := sdk.ParseDecCoin(r.MinimumGasPrice)
	if err != nil || price.Denom != r.Chain.NativeDenom || price.IsNegative() {
		return fmt.Errorf("minimum gas price must be one nonnegative native-denomination decimal coin")
	}
	if network == NetworkPublicTestnetB && !price.Amount.Equal(math.LegacyNewDec(ApprovedPublicTestnetBNodeMinGasPrice)) {
		return fmt.Errorf("public Testnet B node MinimumGasPrice must be %dalqctest", ApprovedPublicTestnetBNodeMinGasPrice)
	}
	return nil
}
