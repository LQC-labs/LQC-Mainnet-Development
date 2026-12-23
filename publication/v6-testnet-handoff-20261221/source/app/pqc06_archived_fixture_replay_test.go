//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	"google.golang.org/grpc/metadata"
)

// Reopen only a runner-owned copy of the archived inert TEST fixture.
// There is no state transition, transaction, block, signature or server.
func TestPQC06ArchivedFixtureReplay(t *testing.T) {
	phase, home := os.Getenv("LQC_ARCHIVE_PHASE"), os.Getenv("LQC_ARCHIVE_HOME")
	if phase == "" && home == "" {
		t.Skip("isolated archived fixture runner only")
	}
	versions := map[string]int64{"create": 1, "advance-two": 2, "advance-three": 3, "reopen-final": 3}
	version, ok := versions[phase]
	if !ok || !filepath.IsAbs(home) {
		t.Fatal("archived fixture phase/path")
	}
	info, err := os.Lstat(home)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("private fixture copy required")
	}
	marker, err := os.ReadFile(filepath.Join(home, "fixture-only.marker"))
	if err != nil || string(marker) != "LQC-PQC06-INERT-CONTINUITY-TEST\n" {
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
	if a.Profile.Chain != chainconfig.TestOnlyDevnetConfig().Chain ||
		a.SDK.GRPCQueryRouter().Route(fixtureRoute) == nil ||
		a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRegisterWalletKey{}) != nil ||
		a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRotateWalletKey{}) != nil {
		t.Fatal("read-only fixture routes")
	}
	store := a.SDK.CommitMultiStore()
	k := []byte("fixture-marker")
	before := store.LastCommitID()
	value := string(store.GetKVStore(key).Get(k))
	if before.Version != version || len(before.Hash) != 32 || value != fmt.Sprintf("checkpoint-%d", version) {
		t.Fatal("stored fixture checkpoint differs")
	}
	account, identity := app.PQC06LocalObservationIdentity()
	reader := &continuityReader{a: a, version: version}
	ctx := metadata.AppendToOutgoingContext(context.Background(), grpctypes.GRPCBlockHeightHeader, strconv.FormatInt(version, 10))
	for i := 0; i < 2; i++ {
		got, err := pqc05wallet.QueryWalletKey(ctx, reader, sdk.AccAddress(account[:]), identity)
		if err != nil || got != (pqc05wallet.WalletKeyState{Height: version}) {
			t.Fatalf("unregistered SDK replay: %v", err)
		}
	}
	after := store.LastCommitID()
	if reader.calls != 2 || before.Version != after.Version || !bytes.Equal(before.Hash, after.Hash) || string(store.GetKVStore(key).Get(k)) != value {
		t.Fatal("read changed logical fixture state")
	}
	raw, err := json.Marshal(struct {
		Scope                string `json:"scope"`
		RolloutStatus        string `json:"rolloutStatus"`
		StorageVersion       int64  `json:"storageVersion"`
		CommitHash           string `json:"commitHash"`
		Marker               string `json:"marker"`
		Registered           bool   `json:"registered"`
		Version              uint64 `json:"version"`
		RegistrationSequence uint64 `json:"registrationSequence"`
	}{"PQC06-INERT-PERSISTENT-CONTINUITY-TEST-NOT-A-CHAIN", "MAINNET_NO_GO", version, hex.EncodeToString(before.Hash), value, false, 0, 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("PQC06_ARCHIVE_REPLAY %s", raw)
}
