// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/genesis"
	"github.com/spf13/cobra"
)

func syntheticMultiValidatorTestCommand() *cobra.Command {
	command := &cobra.Command{Use: "multi-validator-test", Short: "Synthetic public-key-only TEST Genesis; never signs or starts a node"}
	var output string
	var count int
	create := &cobra.Command{
		Use:   "create",
		Short: "Create a NEW synthetic multi-validator TEST Genesis without signing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !filepath.IsAbs(output) || count < 2 || count > 16 {
				return fmt.Errorf("absolute --output and 2-16 synthetic validators required")
			}
			var data []byte
			if err := withGenesisApp(func(a *app.App) error {
				var err error
				data, err = genesis.CreateSyntheticMultiValidatorTestGenesis(a, count)
				return err
			}); err != nil {
				return err
			}
			file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			written, writeErr := file.Write(data)
			syncErr := file.Sync()
			closeErr := file.Close()
			if writeErr != nil {
				return writeErr
			}
			if written != len(data) {
				return fmt.Errorf("short write while creating synthetic TEST Genesis")
			}
			if syncErr != nil {
				return syncErr
			}
			if closeErr != nil {
				return closeErr
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), output)
			return err
		},
	}
	create.Flags().StringVar(&output, "output", "", "Absolute NEW output file; existing files are never overwritten")
	create.Flags().IntVar(&count, "validators", 4, "Synthetic public-only TEST validators (2-16)")
	validate := &cobra.Command{
		Use:   "validate <genesis.json>",
		Short: "Validate synthetic TEST validators, voting power, initial state and chain config in memory",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			return withGenesisApp(func(a *app.App) error {
				if err := genesis.ValidateSyntheticMultiValidatorTestGenesis(a, data); err != nil {
					return err
				}
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "Synthetic multi-validator TEST Genesis PASS: 2-16 public-only validators, power/state/profile consistent; no gentx/signature/node/commit")
				return err
			})
		},
	}
	command.AddCommand(create, validate)
	return command
}
