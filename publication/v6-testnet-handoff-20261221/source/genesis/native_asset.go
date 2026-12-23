// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
)

// nativeBankMetadata projects the pinned LQC asset profile into the SDK
// bank metadata. Both draft creation and validation use this same definition.
func nativeBankMetadata(chain chainconfig.ChainConfig) (banktypes.Metadata, error) {
	p, err := chainconfig.NativeAssetForChain(chain)
	if err != nil {
		return banktypes.Metadata{}, err
	}
	return banktypes.Metadata{
		Description: p.Description, Base: p.BaseDenom, Display: p.DisplayDenom,
		Name: p.Name, Symbol: p.Symbol,
		DenomUnits: []*banktypes.DenomUnit{
			{Denom: p.BaseDenom, Exponent: 0},
			{Denom: p.DisplayDenom, Exponent: p.Decimals},
		},
	}, nil
}
