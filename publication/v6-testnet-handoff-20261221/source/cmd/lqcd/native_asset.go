// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"

	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/spf13/cobra"
)

type nativeAssetPreview struct {
	Scope         string                          `json:"scope"`
	Profile       string                          `json:"profile"`
	RolloutStatus string                          `json:"rolloutStatus"`
	CosmosChainID string                          `json:"cosmosChainId"`
	EVMChainID    uint64                          `json:"evmChainId"`
	Display       chainconfig.NativeAmountDisplay `json:"display"`
}

// Native asset preview is a pure local conversion. It does not construct an
// application, open a database, load a wallet, or query a network.
func nativeAssetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "native-asset <test|mainnet-draft> <base-denom> <base-units>",
		Short: "Display an exact native amount using a pinned offline development profile",
		Long:  "Format a nonnegative integer amount for display only. No balance query, transfer, token issuance, node start, or deployment approval is performed.",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			var chain chainconfig.ChainConfig
			switch args[0] {
			case "test":
				chain = chainconfig.TestOnlyDevnetConfig().Chain
			case "mainnet-draft":
				chain = chainconfig.MainnetChainConfig()
			default:
				return fmt.Errorf("choose test or mainnet-draft")
			}
			display, err := chainconfig.PresentNativeAmount(chain, args[1], args[2])
			if err != nil {
				return err
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(nativeAssetPreview{
				Scope: "OFFLINE_DISPLAY_ONLY", Profile: args[0],
				RolloutStatus: "MAINNET_NO_GO", CosmosChainID: chain.CosmosChainID,
				EVMChainID: chain.EVMChainID, Display: display,
			})
		},
	}
}
