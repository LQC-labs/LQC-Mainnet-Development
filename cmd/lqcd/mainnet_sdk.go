// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/genesis"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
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
			slot, _ := cmd.Flags().GetString("validator-slot")
			account, _ := cmd.Flags().GetString("validator-account")
			publicKeyHex, _ := cmd.Flags().GetString("validator-consensus-public-key")
			checkValidator := cmd.Flags().Changed("validator-slot") ||
				cmd.Flags().Changed("validator-account") ||
				cmd.Flags().Changed("validator-consensus-public-key")
			var publicKey cmted25519.PubKey
			if checkValidator {
				if network != chainconfig.NetworkPublicTestnetB {
					return fmt.Errorf("validator identity flags require --network public-testnet-b")
				}
				if slot == "" || account == "" || publicKeyHex == "" {
					return fmt.Errorf("explicit --validator-slot, --validator-account and --validator-consensus-public-key required together")
				}
				key, err := hex.DecodeString(publicKeyHex)
				if err != nil || len(key) != cmted25519.PubKeySize || hex.EncodeToString(key) != publicKeyHex {
					return fmt.Errorf("validator consensus public key must be 32 bytes encoded as lowercase hex")
				}
				publicKey = cmted25519.PubKey(key)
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
			out := json.NewEncoder(cmd.OutOrStdout())
			if checkValidator {
				preflight, err := genesis.CheckPublicTestnetBValidatorSlot(report, slot, account, publicKey)
				if err != nil {
					return err
				}
				return out.Encode(preflight)
			}
			return out.Encode(report)
		}}
	cmd.Flags().String("network", "", "Explicit profile selector: mainnet or public-testnet-b")
	cmd.Flags().String("config", "", "Absolute path to the external runtime profile")
	cmd.Flags().String("genesis", "", "Absolute path to the original Genesis file")
	cmd.Flags().String("expected-genesis-sha256", "", "Independently supplied lowercase SHA-256 of the original Genesis bytes")
	cmd.Flags().String("approved-allocation-tsv", "", "Absolute path to the approved public Testnet B allocation TSV")
	cmd.Flags().String("expected-allocation-sha256", "", "Independently supplied lowercase SHA-256 of the original allocation TSV bytes")
	cmd.Flags().String("validator-slot", "", "Public Testnet B offline identity check: validator slot V1 through V4")
	cmd.Flags().String("validator-account", "", "Public Testnet B validator operation account address")
	cmd.Flags().String("validator-consensus-public-key", "", "Public Testnet B raw Ed25519 public key encoded as lowercase hex")
	return cmd
}
