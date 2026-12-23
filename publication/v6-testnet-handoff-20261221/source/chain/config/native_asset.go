// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"
)

const (
	TestDevnetDisplayDenom = "test"
	TestDevnetSymbol       = "TEST"
	TestDevnetDecimals     = 18
	// The pinned SDK Int/Uint implementation supports 256-bit magnitudes.
	maxNativeBaseUnits = "115792089237316195423570985008687907853269984665640564039457584007913129639935"
)

// NativeAssetProfile is the canonical development metadata shared by genesis
// drafts and read-only quantity presentation. It does not register a token or
// approve a network for deployment.
type NativeAssetProfile struct {
	BaseDenom    string
	DisplayDenom string
	Decimals     uint32
	Symbol       string
	Name         string
	Description  string
}

// NativeAssetForChain returns a value copy for one of the two exact pinned
// LQC profiles. A different or incomplete configuration is not guessed.
func NativeAssetForChain(chain ChainConfig) (NativeAssetProfile, error) {
	switch chain {
	case TestOnlyDevnetConfig().Chain:
		return NativeAssetProfile{
			BaseDenom: chain.NativeDenom, DisplayDenom: TestDevnetDisplayDenom,
			Decimals: TestDevnetDecimals, Symbol: TestDevnetSymbol,
			Name: "LQC Devnet Test", Description: "LQC isolated test Devnet native token",
		}, nil
	case MainnetChainConfig():
		return NativeAssetProfile{
			BaseDenom: chain.NativeDenom, DisplayDenom: MainnetDisplayDenom,
			Decimals: MainnetDecimals, Symbol: MainnetDisplayDenom,
			Name: "LQC", Description: "LQC native token",
		}, nil
	default:
		return NativeAssetProfile{}, fmt.Errorf("unknown LQC native asset profile")
	}
}

// NativeAmountDisplay is a presentation DTO; it is not a balance query,
// transfer amount, denomination conversion for a different asset, or proof
// of a balance. All amount values remain exact decimal strings.
type NativeAmountDisplay struct {
	BaseUnits string `json:"baseUnits"`
	BaseDenom string `json:"baseDenom"`
	Amount    string `json:"amount"`
	Symbol    string `json:"symbol"`
	Decimals  uint32 `json:"decimals"`
}

// PresentNativeAmount formats a nonnegative, canonical base-unit integer
// without floating point, rounding, state updates, or network access.
func PresentNativeAmount(chain ChainConfig, denom, baseUnits string) (NativeAmountDisplay, error) {
	asset, err := NativeAssetForChain(chain)
	if err != nil {
		return NativeAmountDisplay{}, err
	}
	if denom != asset.BaseDenom {
		return NativeAmountDisplay{}, fmt.Errorf("native denomination does not match the LQC profile")
	}
	if !validNativeBaseUnits(baseUnits) {
		return NativeAmountDisplay{}, fmt.Errorf("invalid native base-unit integer")
	}
	scale := int(asset.Decimals)
	padded := baseUnits
	if len(padded) <= scale {
		padded = strings.Repeat("0", scale+1-len(padded)) + padded
	}
	split := len(padded) - scale
	whole := padded[:split]
	fraction := strings.TrimRight(padded[split:], "0")
	display := whole
	if fraction != "" {
		display += "." + fraction
	}
	return NativeAmountDisplay{BaseUnits: baseUnits, BaseDenom: asset.BaseDenom,
		Amount: display, Symbol: asset.Symbol, Decimals: asset.Decimals}, nil
}

func validNativeBaseUnits(s string) bool {
	if len(s) == 0 || len(s) > len(maxNativeBaseUnits) ||
		(len(s) > 1 && s[0] == '0') ||
		(len(s) == len(maxNativeBaseUnits) && s > maxNativeBaseUnits) {
		return false
	}
	for i := range s {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
