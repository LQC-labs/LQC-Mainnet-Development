//go:build pqc05cross && pqc06cross

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
	"github.com/spf13/cobra"
)

func addLocalObservationCommand(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use: "pqc-local-observation", Short: "Read a fresh empty TEST application storage fixture (offline only)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := pqc05wallet.RunPQC06LocalObservation(cmd.Context())
			if err != nil {
				return err
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "pqc-test-wallet-observation <json-file>", Short: "Validate and print a sanitized read-only Core TEST DB wallet observation", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			file, err := os.Open(args[0])
			if err != nil {
				return err
			}
			raw, readErr := io.ReadAll(io.LimitReader(file, 4097))
			closeErr := file.Close()
			if readErr != nil {
				return readErr
			}
			if closeErr != nil {
				return closeErr
			}
			result, err := pqc05wallet.ValidateTestDBWalletObservation(raw)
			if err != nil {
				return err
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "pqc-test-request-observation <verified-backup-dir> <manifest-sha256>", Short: "Restore an isolated TEST recovery-request copy and read its Core/PQC SDK state", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, view, err := pqc05wallet.RestoreAndObservePQC06TestRequestWithReceipt(cmd.Context(), args[0], args[1])
			if err != nil {
				return err
			}
			defer store.Dispose()
			return json.NewEncoder(cmd.OutOrStdout()).Encode(view)
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "pqc-test-source-continuity-report <report-json>", Short: "Validate and print a sanitized Core/PQC SDK TEST recovery continuity report", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			file, err := os.Open(args[0])
			if err != nil {
				return err
			}
			raw, readErr := io.ReadAll(io.LimitReader(file, 16385))
			closeErr := file.Close()
			if readErr != nil {
				return readErr
			}
			if closeErr != nil {
				return closeErr
			}
			if len(raw) > 16384 {
				return errors.New("TEST continuity report exceeds 16384 bytes")
			}
			report, err := pqc05wallet.ReadPQC06TestSourceContinuityReport(bytes.NewReader(raw))
			if err != nil {
				return err
			}
			return report.WriteDisplayJSON(cmd.OutOrStdout())
		},
	})
}
