// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"fmt"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/genesis"
	"github.com/spf13/cobra"
)

// Separate from validate-input: this command verifies SDK module/state/gentx
// semantics. It never constructs an App, opens a DB or authorizes a network.
func mainnetSDKGenesisCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "validate-sdk", Short: "Offline SDK Mainnet or public Testnet B Genesis validation; no runtime or launch approval", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			selector, _ := cmd.Flags().GetString("network")
			network := chainconfig.NetworkKind(selector)
			configPath, _ := cmd.Flags().GetString("config")
			path, _ := cmd.Flags().GetString("genesis")
			digest, _ := cmd.Flags().GetString("expected-genesis-sha256")
			if network != chainconfig.NetworkMainnet && network != chainconfig.NetworkPublicTestnetB {
				return fmt.Errorf("explicit --network mainnet or public-testnet-b required")
			}
			if configPath == "" || path == "" || digest == "" {
				return fmt.Errorf("explicit --network %s, --config, --genesis and --expected-genesis-sha256 required", network)
			}
			allocationPath, _ := cmd.Flags().GetString("approved-allocation-tsv")
			allocationDigest, _ := cmd.Flags().GetString("expected-allocation-sha256")
			var allocation *genesis.PublicTestnetBAllocation
			if network == chainconfig.NetworkPublicTestnetB {
				if allocationPath == "" || allocationDigest == "" {
					return fmt.Errorf("explicit --approved-allocation-tsv and --expected-allocation-sha256 required for public-testnet-b")
				}
				var err error
				allocation, err = genesis.LoadPublicTestnetBAllocation(allocationPath, allocationDigest)
				if err != nil {
					return err
				}
			} else if cmd.Flags().Changed("approved-allocation-tsv") || cmd.Flags().Changed("expected-allocation-sha256") {
				return fmt.Errorf("allocation flags require --network public-testnet-b")
			}
			raw, e := genesis.ReadMainnetInputFile(configPath, genesis.MaxMainnetConfigBytes)
			if e != nil {
				return e
			}
			cfg, e := genesis.DecodeSDKGenesisConfig(raw, network)
			if e != nil {
				return e
			}
			loaded, e := genesis.LoadSDKGenesisFile(path, cfg, digest, network)
			if e != nil {
				return e
			}
			validation, e := app.NewSDKGenesisValidationContext(cfg, network)
			if e != nil {
				return e
			}
			var report *genesis.MainnetReport
			if allocation != nil {
				report, e = genesis.ValidatePublicTestnetBWithAllocation(validation, loaded, allocation)
			} else {
				report, e = genesis.ValidateMainnetWithContext(validation, loaded)
			}
			if e != nil {
				return e
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(report)
		}}
	cmd.Flags().String("network", "", "Explicit profile selector: mainnet or public-testnet-b")
	cmd.Flags().String("config", "", "Absolute path to the external runtime profile")
	cmd.Flags().String("genesis", "", "Absolute path to the original Genesis file")
	cmd.Flags().String("expected-genesis-sha256", "", "Independently supplied lowercase SHA-256 of the original Genesis bytes")
	cmd.Flags().String("approved-allocation-tsv", "", "Absolute path to the approved public Testnet B allocation TSV")
	cmd.Flags().String("expected-allocation-sha256", "", "Independently supplied lowercase SHA-256 of the original allocation TSV bytes")
	return cmd
}
