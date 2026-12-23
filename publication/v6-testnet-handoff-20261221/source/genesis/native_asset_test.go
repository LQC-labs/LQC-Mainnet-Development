// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"cosmossdk.io/log/v2"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	dbm "github.com/cosmos/cosmos-db"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
)

// Separate processes are required for the two profiles because the SDK
// seals its configuration globally. Neither branch calls InitChain or starts
// a node; both construct and inspect an unfunded in-memory draft only.
func TestNativeAssetOfflineDraftIntegration(t *testing.T) {
	// SDK address and EVM chain configuration are process-global and immutable.
	// Run each profile in a fresh copy of this test binary so package test order
	// cannot leak a prior Devnet/Mainnet Draft configuration into this fixture.
	if os.Getenv("LQC_NATIVE_ASSET_DRAFT_TEST_CHILD") != "1" {
		for _, mode := range []string{"devnet", "mainnet-draft"} {
			mode := mode
			t.Run(mode, func(t *testing.T) {
				cmd := exec.Command(os.Args[0], "-test.run=^TestNativeAssetOfflineDraftIntegration$", "-test.v")
				cmd.Env = append(os.Environ(),
					"LQC_NATIVE_ASSET_DRAFT_TEST_CHILD=1",
					"LQC_NATIVE_ASSET_DRAFT_MODE="+mode,
				)
				out, err := cmd.CombinedOutput()
				t.Log(string(out))
				if err != nil {
					t.Fatalf("%s draft test process failed: %v", mode, err)
				}
			})
		}
		return
	}
	mode := os.Getenv("LQC_NATIVE_ASSET_DRAFT_MODE")
	if mode != "devnet" && mode != "mainnet-draft" {
		t.Fatalf("unsupported or missing isolated draft mode %q", mode)
	}
	home := t.TempDir()
	db := dbm.NewMemDB()
	var a *app.App
	var err error
	chain := chainconfig.TestOnlyDevnetConfig().Chain
	var base, display, symbol, name, description string
	base, display, symbol, name, description = "atest", "test", "TEST", "LQC Devnet Test", "LQC isolated test Devnet native token"
	switch mode {
	case "devnet":
		a, err = app.New(log.NewNopLogger(), db, home)
	case "mainnet-draft":
		a, err = app.NewMainnetDraft(log.NewNopLogger(), db, home)
		chain = chainconfig.MainnetChainConfig()
		base, display, symbol, name, description = "alqc", "LQC", "LQC", "LQC", "LQC native token"
	default:
		_ = db.Close()
		t.Fatal("unsupported fixture mode")
	}
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	before := a.SDK.LastCommitID()
	var raw, stateRaw []byte
	if mode == "devnet" {
		raw, err = New(a)
		if err != nil {
			t.Fatal(err)
		}
		if err = Validate(a, raw); err != nil {
			t.Fatal(err)
		}
		var doc Document
		if err = json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		stateRaw = doc.AppState
	} else {
		raw, err = NewMainnetDraft(a)
		if err != nil {
			t.Fatal(err)
		}
		if err = ValidateMainnetDraft(a, raw); err != nil {
			t.Fatal(err)
		}
		var doc MainnetDraft
		if err = json.Unmarshal(raw, &doc); err != nil || !doc.Draft {
			t.Fatal("unfunded draft marker missing")
		}
		stateRaw = doc.AppState
	}
	var state map[string]json.RawMessage
	if err = json.Unmarshal(stateRaw, &state); err != nil {
		t.Fatal(err)
	}
	var bank banktypes.GenesisState
	if err = a.SDK.AppCodec().UnmarshalJSON(state[banktypes.ModuleName], &bank); err != nil {
		t.Fatal(err)
	}
	if len(bank.Balances) != 0 || len(bank.Supply) != 0 || len(bank.DenomMetadata) != 1 {
		t.Fatal("expected unfunded native metadata only")
	}
	m := bank.DenomMetadata[0]
	if m.Base != base || m.Display != display || m.Symbol != symbol || m.Name != name ||
		m.Description != description || len(m.DenomUnits) != 2 ||
		m.DenomUnits[0].Denom != base || m.DenomUnits[0].Exponent != 0 ||
		m.DenomUnits[1].Denom != display || m.DenomUnits[1].Exponent != 18 {
		t.Fatalf("unexpected generated native metadata: %+v", m)
	}
	got, err := chainconfig.PresentNativeAmount(chain, m.Base, "1234567890123456789")
	if err != nil || got.Amount != "1.234567890123456789" || got.Symbol != m.Symbol || got.Decimals != m.DenomUnits[1].Exponent {
		t.Fatal("presentation and actual draft metadata differ")
	}
	after := a.SDK.LastCommitID()
	if a.SDK.LastBlockHeight() != 0 || before.Version != after.Version || !bytes.Equal(before.Hash, after.Hash) {
		t.Fatal("offline draft changed committed state")
	}
	for _, rel := range []string{"config/genesis.json", "config/priv_validator_key.json", "config/node_key.json"} {
		if _, err = os.Stat(filepath.Join(home, rel)); !os.IsNotExist(err) {
			t.Fatalf("unexpected artifact: %s", rel)
		}
	}
	t.Logf("NATIVE_DRAFT_METADATA mode=%s base=%s display=%s symbol=%s decimals=%d height=%d", mode, m.Base, m.Display, m.Symbol, m.DenomUnits[1].Exponent, a.SDK.LastBlockHeight())
}
