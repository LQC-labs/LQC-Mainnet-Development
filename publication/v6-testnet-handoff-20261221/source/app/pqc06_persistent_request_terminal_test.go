//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	"google.golang.org/grpc/metadata"
)

type terminalStep struct {
	event  pqc06fixture.Event
	status pqc06fixture.Status
	tick   uint32
}

// Only fixed, inert TEST paths. The synthetic tick is not a blockchain
// height, wall clock, wallet expiry, or recovery authorization.
func terminalSteps(branch string) []terminalStep {
	switch branch {
	case "cancel":
		return []terminalStep{{pqc06fixture.Submit, pqc06fixture.Submitted, 1}, {pqc06fixture.Cancel, pqc06fixture.Cancelled, 2}}
	case "expire":
		return []terminalStep{{pqc06fixture.Submit, pqc06fixture.Submitted, 1}, {pqc06fixture.MarkReview, pqc06fixture.InReview, 2}, {pqc06fixture.Expire, pqc06fixture.Expired, 5}}
	default:
		return nil
	}
}

func terminalHistory(t *testing.T, branch string, version int64, raw []byte) (pqc06fixture.History, pqc06fixture.View) {
	t.Helper()
	steps := terminalSteps(branch)
	if version < 1 || version > int64(len(steps)) {
		t.Fatal("fixture checkpoint")
	}
	history, err := pqc06fixture.DecodeSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	view, err := history.View()
	if err != nil {
		t.Fatal(err)
	}
	step := steps[version-1]
	if view.Status != step.status || view.Tick != step.tick || view.Revision != uint32(version) || view.ExpiryTick != 5 ||
		view.Authority != "NO_AUTHORIZATION" || view.RolloutStatus != "MAINNET_NO_GO" {
		t.Fatal("unexpected fixture history")
	}
	return history, view
}

// This test is intentionally compiled only in the Linux dual TEST binary.
// It does not add any production write or approval path.
func TestPQC06PersistentRequestTerminalBranches(t *testing.T) {
	branch, phase, home := os.Getenv("LQC_TERMINAL_BRANCH"), os.Getenv("LQC_TERMINAL_PHASE"), os.Getenv("LQC_TERMINAL_HOME")
	if branch == "" && phase == "" && home == "" {
		t.Skip("isolated runner only")
	}
	steps := terminalSteps(branch)
	if len(steps) == 0 || !filepath.IsAbs(home) {
		t.Fatal("fixture branch/path")
	}
	last := int64(len(steps))
	limits, ok := map[string][2]int64{"create": {0, 1}, "terminate": {1, last}, "restart": {last, last}, "restore": {last, last}}[phase]
	if !ok {
		t.Fatal("fixture phase")
	}
	info, err := os.Lstat(home)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("private fixture")
	}
	m, err := os.ReadFile(filepath.Join(home, "fixture-only.marker"))
	if err != nil || string(m) != "LQC-PQC06-INERT-TERMINAL-"+branch+"-TEST\n" {
		t.Fatal("fixture marker")
	}
	for _, p := range []string{"config/genesis.json", "config/node_key.json", "config/priv_validator_key.json"} {
		if _, err := os.Lstat(filepath.Join(home, p)); !os.IsNotExist(err) {
			t.Fatal("unexpected chain artifact")
		}
	}
	a, key, err := app.OpenPQC06ContinuityFixtureForTest(home)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	}()
	if a.Profile.Chain != chainconfig.TestOnlyDevnetConfig().Chain || a.SDK.GRPCQueryRouter().Route(fixtureRoute) == nil ||
		a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRegisterWalletKey{}) != nil || a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRotateWalletKey{}) != nil {
		t.Fatal("fixture message boundary")
	}
	store := a.SDK.CommitMultiStore()
	kv := store.GetKVStore(key)
	recordKey := []byte("terminal-test-history-" + branch)
	branchKey := []byte("terminal-test-marker")
	if store.LastCommitID().Version != limits[0] {
		t.Fatal("fixture version")
	}
	account, identity := app.PQC06LocalObservationIdentity()
	observe := func(version int64) pqc06fixture.History {
		t.Helper()
		before := store.LastCommitID()
		raw := append([]byte(nil), kv.Get(recordKey)...)
		marker := string(kv.Get(branchKey))
		if before.Version != version || len(before.Hash) != 32 || marker != fmt.Sprintf("%s-checkpoint-%d", branch, version) {
			t.Fatal("fixture commit")
		}
		history, view := terminalHistory(t, branch, version, raw)
		reader := &continuityReader{a: a, version: version}
		ctx := metadata.AppendToOutgoingContext(context.Background(), grpctypes.GRPCBlockHeightHeader, strconv.FormatInt(version, 10))
		for i := 0; i < 2; i++ {
			got, err := pqc05wallet.QueryWalletKey(ctx, reader, sdk.AccAddress(account[:]), identity)
			if err != nil || got != (pqc05wallet.WalletKeyState{Height: version}) {
				t.Fatal("empty fixture SDK query")
			}
		}
		// A different synthetic query identity must remain outside this fixture.
		other := account
		other[0] ^= 1
		if _, err := pqc05wallet.QueryWalletKey(ctx, reader, sdk.AccAddress(other[:]), identity); err == nil {
			t.Fatal("other fixture identity accepted")
		}
		denied := 0
		if version == last {
			for _, event := range []pqc06fixture.Event{pqc06fixture.Submit, pqc06fixture.MarkReview, pqc06fixture.Cancel, pqc06fixture.Expire, pqc06fixture.CloseWithoutAction} {
				rejected, err := history.Append(event, view.Tick+1)
				if err == nil {
					t.Fatal("terminal event accepted")
				}
				got, err := rejected.Bytes()
				if err != nil || !bytes.Equal(raw, got) {
					t.Fatal("terminal rejection changed history")
				}
				denied++
			}
		}
		after := store.LastCommitID()
		if reader.calls != 2 || before.Version != after.Version || !bytes.Equal(before.Hash, after.Hash) ||
			!bytes.Equal(raw, kv.Get(recordKey)) || marker != string(kv.Get(branchKey)) {
			t.Fatal("read or rejection changed store")
		}
		digest := sha256.Sum256(raw)
		result := map[string]interface{}{
			"scope": "PQC06-INERT-PERSISTENT-TERMINAL-TEST-NOT-A-CHAIN", "rolloutStatus": "MAINNET_NO_GO", "authority": "NO_AUTHORIZATION", "relationship": "NO_ACCOUNT_OR_AUTHORIZATION_LINK",
			"branch": branch, "storageVersion": version, "commitHash": hex.EncodeToString(before.Hash), "marker": marker,
			"requestRecord": view, "requestSnapshotSHA256": hex.EncodeToString(digest[:]), "requestSnapshotBytes": raw,
			"walletRegistered": false, "walletKeyVersion": 0, "walletRegistrationSequence": 0, "otherFixtureIdentityRejected": true, "terminalRejectedEvents": denied,
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("PQC06_TERMINAL_RECORD %s", data)
		return history
	}
	var history pqc06fixture.History
	if limits[0] == 0 {
		if kv.Get(recordKey) != nil || kv.Get(branchKey) != nil {
			t.Fatal("fixture not empty")
		}
		history, err = pqc06fixture.NewHistory(5)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		history = observe(limits[0])
	}
	for version := limits[0] + 1; version <= limits[1]; version++ {
		step := steps[version-1]
		history, err = history.Append(step.event, step.tick)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := history.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		terminalHistory(t, branch, version, raw)
		before := store.LastCommitID()
		kv.Set(recordKey, raw)
		kv.Set(branchKey, []byte(fmt.Sprintf("%s-checkpoint-%d", branch, version)))
		id := store.Commit()
		if id.Version != version || bytes.Equal(id.Hash, before.Hash) {
			t.Fatal("fixture checkpoint did not advance")
		}
		observe(version)
	}
}
