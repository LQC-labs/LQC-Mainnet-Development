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
	"errors"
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

// This test-only key belongs to the inert continuity fixture store, not a
// wallet service, account, authorization, message, or production state.
const requestFixtureKey = "synthetic-request-history-v1"

func readFixtureRequest(raw []byte, version int64) (pqc06fixture.History, pqc06fixture.View, error) {
	var empty pqc06fixture.View
	if version < 1 || version > 3 {
		return pqc06fixture.History{}, empty, errors.New("fixture version out of range")
	}
	history, err := pqc06fixture.DecodeSnapshot(raw)
	if err != nil {
		return pqc06fixture.History{}, empty, err
	}
	view, err := history.View()
	if err != nil {
		return pqc06fixture.History{}, empty, err
	}
	statuses := []pqc06fixture.Status{pqc06fixture.Submitted, pqc06fixture.InReview, pqc06fixture.ClosedNoAction}
	if view.Revision != uint32(version) || view.Tick != uint32(version) || view.ExpiryTick != 5 ||
		view.Status != statuses[version-1] || view.Authority != "NO_AUTHORIZATION" || view.RolloutStatus != "MAINNET_NO_GO" {
		return pqc06fixture.History{}, empty, errors.New("synthetic fixture history differs from checkpoint")
	}
	return history, view, nil
}

func TestPQC06PersistentRequestSnapshotContract(t *testing.T) {
	history, err := pqc06fixture.NewHistory(5)
	if err != nil {
		t.Fatal(err)
	}
	for i, event := range []pqc06fixture.Event{pqc06fixture.Submit, pqc06fixture.MarkReview, pqc06fixture.CloseWithoutAction} {
		version := int64(i + 1)
		history, err = history.Append(event, uint32(version))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := history.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		t.Run(fmt.Sprintf("checkpoint-%d", version), func(t *testing.T) {
			if _, _, err := readFixtureRequest(raw, version); err != nil {
				t.Fatal(err)
			}
			for _, other := range []int64{0, 1, 2, 3, 4} {
				if other == version {
					continue
				}
				if _, _, err := readFixtureRequest(raw, other); err == nil {
					t.Fatal("wrong checkpoint accepted")
				}
			}
			if _, _, err := readFixtureRequest(append(append([]byte{}, raw...), ' '), version); err == nil {
				t.Fatal("noncanonical snapshot accepted")
			}
			if _, _, err := readFixtureRequest(nil, version); err == nil {
				t.Fatal("missing snapshot accepted")
			}
		})
	}
}

// TestPQC06PersistentRequestContinuity stores only synthetic request records
// and inert markers under the dedicated test-only key. The actual SDK query
// observes a separate fixed empty identity, never a request/account link.
func TestPQC06PersistentRequestContinuity(t *testing.T) {
	phase, home := os.Getenv("LQC_REQUEST_STORE_PHASE"), os.Getenv("LQC_REQUEST_STORE_HOME")
	if phase == "" && home == "" {
		t.Skip("isolated runner only")
	}
	phases := map[string][2]int64{"create": {0, 1}, "restart-one": {1, 1}, "advance-two": {1, 2}, "advance-three": {2, 3}, "restart-final": {3, 3}, "restore-final": {3, 3}}
	limits, ok := phases[phase]
	if !ok || !filepath.IsAbs(home) {
		t.Fatal("fixture phase/path")
	}
	info, err := os.Lstat(home)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("private fixture home")
	}
	marker, err := os.ReadFile(filepath.Join(home, "fixture-only.marker"))
	if err != nil || string(marker) != "LQC-PQC06-INERT-REQUEST-STORE-TEST\n" {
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
		t.Fatal("fixture query boundary")
	}
	store := a.SDK.CommitMultiStore()
	kv := store.GetKVStore(key)
	k := []byte(requestFixtureKey)
	markerKey := []byte("fixture-marker")
	if store.LastCommitID().Version != limits[0] {
		t.Fatal("unexpected start version")
	}
	account, identity := app.PQC06LocalObservationIdentity()
	observe := func(version int64) pqc06fixture.History {
		t.Helper()
		before := store.LastCommitID()
		raw := append([]byte(nil), kv.Get(k)...)
		value := string(kv.Get(markerKey))
		if before.Version != version || len(before.Hash) != 32 || value != fmt.Sprintf("checkpoint-%d", version) {
			t.Fatal("commit marker mismatch")
		}
		history, view, err := readFixtureRequest(raw, version)
		if err != nil {
			t.Fatal(err)
		}
		reader := &continuityReader{a: a, version: version}
		ctx := metadata.AppendToOutgoingContext(context.Background(), grpctypes.GRPCBlockHeightHeader, strconv.FormatInt(version, 10))
		for i := 0; i < 2; i++ {
			got, err := pqc05wallet.QueryWalletKey(ctx, reader, sdk.AccAddress(account[:]), identity)
			if err != nil || got != (pqc05wallet.WalletKeyState{Height: version}) {
				t.Fatalf("empty SDK observation: %v", err)
			}
		}
		after := store.LastCommitID()
		if reader.calls != 2 || before.Version != after.Version || !bytes.Equal(before.Hash, after.Hash) || !bytes.Equal(raw, kv.Get(k)) || value != string(kv.Get(markerKey)) {
			t.Fatal("read changed fixture")
		}
		commit := hex.EncodeToString(before.Hash)
		digest := sha256.Sum256(raw)
		result := map[string]interface{}{
			"scope": "PQC06-INERT-PERSISTENT-REQUEST-TEST-NOT-A-CHAIN", "rolloutStatus": "MAINNET_NO_GO", "relationship": "NO_ACCOUNT_OR_AUTHORIZATION_LINK", "authority": "NO_AUTHORIZATION",
			"requestRecord": view, "requestSnapshotSHA256": hex.EncodeToString(digest[:]), "requestSnapshotBytes": raw,
			"coreObservation": map[string]interface{}{"scope": "PQC06-INERT-PERSISTENT-CONTINUITY-TEST-NOT-A-CHAIN", "rolloutStatus": "MAINNET_NO_GO", "storageVersion": version, "commitHash": commit, "marker": value, "registered": false, "version": 0, "registrationSequence": 0},
		}
		record, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("PQC06_REQUEST_STORE_RECORD %s", record)
		return history
	}
	var history pqc06fixture.History
	if limits[0] > 0 {
		history = observe(limits[0])
	} else {
		if kv.Get(k) != nil || kv.Get(markerKey) != nil {
			t.Fatal("fresh fixture not empty")
		}
		history, err = pqc06fixture.NewHistory(5)
		if err != nil {
			t.Fatal(err)
		}
	}
	if limits[1] > limits[0] {
		version := limits[1]
		events := []pqc06fixture.Event{pqc06fixture.Submit, pqc06fixture.MarkReview, pqc06fixture.CloseWithoutAction}
		history, err = history.Append(events[version-1], uint32(version))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := history.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = readFixtureRequest(raw, version); err != nil {
			t.Fatal(err)
		}
		before := store.LastCommitID()
		kv.Set(k, raw)
		kv.Set(markerKey, []byte(fmt.Sprintf("checkpoint-%d", version)))
		id := store.Commit()
		if id.Version != version || bytes.Equal(id.Hash, before.Hash) {
			t.Fatal("fixture checkpoint did not advance")
		}
		observe(version)
	}
}
