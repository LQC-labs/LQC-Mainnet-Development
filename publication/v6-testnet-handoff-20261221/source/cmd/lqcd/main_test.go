// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIScope(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"version"}} {
		root := newRootCommand()
		var output bytes.Buffer
		root.SetOut(&output)
		root.SetArgs(args)
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output.String(), "lqcd") {
			t.Fatal("missing application identity")
		}
	}
	root := newRootCommand()
	root.SetArgs([]string{"keys"})
	if err := root.Execute(); err == nil {
		t.Error("out-of-scope keys command must not be available")
	}
	for _, args := range [][]string{{"init"}, {"init", "--home", t.TempDir(), "--chain-id", "wrong"}, {"genesis", "validate"}, {"genesis", "multi-validator-test", "create", "--output", filepath.Join(t.TempDir(), "bad.json"), "--validators", "1"}} {
		root := newRootCommand()
		root.SetArgs(args)
		if err := root.Execute(); err == nil {
			t.Errorf("invalid arguments accepted: %v", args)
		}
	}
}

func TestCLIHelpListsImplementedOfflineCommands(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{name: "root", args: []string{"--help"}, want: []string{"genesis", "single-validator", "native-asset", "devnet", "pqc-local-observation"}},
		{name: "genesis", args: []string{"genesis", "--help"}, want: []string{"validate", "mainnet-draft", "multi-validator-test"}},
		{name: "multi-validator-test", args: []string{"genesis", "multi-validator-test", "--help"}, want: []string{"create", "validate", "never signs or starts a node"}},
		{name: "mainnet draft", args: []string{"genesis", "mainnet-draft", "--help"}, want: []string{"create", "validate"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newRootCommand()
			var output bytes.Buffer
			root.SetOut(&output)
			root.SetErr(&output)
			root.SetArgs(tc.args)
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			for _, command := range tc.want {
				if !strings.Contains(output.String(), command) {
					t.Errorf("help output missing %q: %s", command, output.String())
				}
			}
			if tc.name == "root" && strings.Contains(output.String(), "\n  keys ") {
				t.Errorf("out-of-scope keys command appeared in root help: %s", output.String())
			}
		})
	}
}

func TestSyntheticMultiValidatorGenesisCLI(t *testing.T) {
	mode := os.Getenv("LQC_SYNTHETIC_MULTI_CLI_CASE")
	outputPath := os.Getenv("LQC_SYNTHETIC_MULTI_CLI_OUTPUT")
	if mode == "" {
		outputPath = filepath.Join(t.TempDir(), "synthetic-four-validator-genesis.json")
		for _, childMode := range []string{"create", "validate", "overwrite"} {
			command := exec.Command(os.Args[0], "-test.run=^TestSyntheticMultiValidatorGenesisCLI$")
			command.Env = append(os.Environ(), "LQC_SYNTHETIC_MULTI_CLI_CASE="+childMode, "LQC_SYNTHETIC_MULTI_CLI_OUTPUT="+outputPath)
			result, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("CLI %s subprocess failed: %v\n%s", childMode, err, result)
			}
		}
		return
	}
	if outputPath == "" || (mode != "create" && mode != "validate" && mode != "overwrite") {
		t.Fatal("missing synthetic multi-validator CLI test mode/path")
	}
	if mode == "validate" {
		var output bytes.Buffer
		root := newRootCommand()
		root.SetOut(&output)
		root.SetErr(&output)
		root.SetArgs([]string{"genesis", "multi-validator-test", "validate", outputPath})
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output.String(), "no gentx/signature/node/commit") {
			t.Fatal("CLI did not report public-only, no-signature validation")
		}
		return
	}
	if mode == "overwrite" {
		before, err := os.ReadFile(outputPath)
		if err != nil {
			t.Fatal(err)
		}
		root := newRootCommand()
		root.SetArgs([]string{"genesis", "multi-validator-test", "create", "--output", outputPath, "--validators", "4"})
		if err := root.Execute(); err == nil {
			t.Fatal("CLI must refuse to overwrite an existing TEST Genesis")
		}
		after, err := os.ReadFile(outputPath)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("existing synthetic TEST Genesis changed during refused overwrite")
		}
		return
	}

	root := newRootCommand()
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"genesis", "multi-validator-test", "create", "--output", outputPath, "--validators", "4"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	preflightGenesisPath := filepath.Join("..", "..", "tools", "lqc-testnet-preflight", "testdata", "synthetic-four-validator-test-genesis.json")
	preflightGenesis, err := os.ReadFile(preflightGenesisPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, preflightGenesis) {
		t.Fatal("CLI-generated 4-validator TEST Genesis does not match the pinned preflight input")
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if document["lqc_test_scope"] != "LQC-SYNTHETIC-MULTIVALIDATOR-TEST-NOT-A-CHAIN" {
		t.Fatal("CLI output must be a synthetic TEST artifact with no gentx")
	}
	appState, ok := document["app_state"].(map[string]any)
	if !ok {
		t.Fatal("missing app state")
	}
	genutil, ok := appState["genutil"].(map[string]any)
	if !ok {
		t.Fatal("missing genutil state")
	}
	gentxs, ok := genutil["gen_txs"].([]any)
	if !ok || len(gentxs) != 0 {
		t.Fatalf("expected no gentx signatures, got %v", genutil["gen_txs"])
	}
}
