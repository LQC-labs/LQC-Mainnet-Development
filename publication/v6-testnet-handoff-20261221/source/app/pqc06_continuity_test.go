//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app_test

import (
	"bytes"
	"context"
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
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	ggrpc "google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type continuityReader struct {
	a       *app.App
	version int64
	calls   int
}

func (c *continuityReader) Invoke(ctx context.Context, method string, input, output interface{}, _ ...ggrpc.CallOption) error {
	req, ok := input.(*pqc05.QueryWalletKeyRequest)
	dst, outOK := output.(*pqc05.QueryWalletKeyResponse)
	if ctx == nil || c == nil || c.a == nil || !ok || req == nil || !outOK || dst == nil || method != fixtureRoute {
		return errors.New("fixture query required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	account, _ := app.PQC06LocalObservationIdentity()
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, sdk.AccAddress(account[:]))
	if err != nil || req.Account != address || c.a.Profile.Chain != chainconfig.TestOnlyDevnetConfig().Chain {
		return errors.New("not fixed TEST observation")
	}
	md, _ := metadata.FromOutgoingContext(ctx)
	heights := md.Get(grpctypes.GRPCBlockHeightHeader)
	if len(heights) != 1 || heights[0] != strconv.FormatInt(c.version, 10) || c.version < 1 || c.version > 3 {
		return errors.New("fixture storage version required")
	}
	raw, err := req.Marshal()
	if err != nil {
		return err
	}
	c.calls++
	r, err := c.a.SDK.Query(ctx, &abci.RequestQuery{Path: fixtureRoute, Data: raw, Height: c.version})
	if err != nil {
		return err
	}
	if r == nil || r.Code != 0 || r.Height != c.version {
		return errors.New("read unavailable")
	}
	return dst.Unmarshal(r.Value)
}
func (c *continuityReader) NewStream(context.Context, *ggrpc.StreamDesc, string, ...ggrpc.CallOption) (ggrpc.ClientStream, error) {
	return nil, errors.New("no streaming in fixture")
}

func TestPQC06StateContinuity(t *testing.T) {
	phase, home := os.Getenv("LQC_CONTINUITY_PHASE"), os.Getenv("LQC_CONTINUITY_HOME")
	if phase == "" && home == "" {
		t.Skip("isolated runner only")
	}
	phases := map[string][2]int64{"create": {0, 1}, "advance-two": {1, 2}, "advance-three": {2, 3}, "reopen-final": {3, 3}}
	limits, ok := phases[phase]
	if !ok || !filepath.IsAbs(home) {
		t.Fatal("fixture phase/path")
	}
	info, err := os.Lstat(home)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("private fixture home required")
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
	current := store.LastCommitID()
	if current.Version != limits[0] {
		t.Fatalf("starting storage version: got %d want %d", current.Version, limits[0])
	}
	account, identity := app.PQC06LocalObservationIdentity()
	observe := func(version int64) {
		t.Helper()
		before := store.LastCommitID()
		value := string(store.GetKVStore(key).Get(k))
		if before.Version != version || len(before.Hash) != 32 || value != fmt.Sprintf("checkpoint-%d", version) {
			t.Fatal("marker/commit mismatch")
		}
		reader := &continuityReader{a: a, version: version}
		ctx := metadata.AppendToOutgoingContext(context.Background(), grpctypes.GRPCBlockHeightHeader, strconv.FormatInt(version, 10))
		for i := 0; i < 2; i++ {
			got, err := pqc05wallet.QueryWalletKey(ctx, reader, sdk.AccAddress(account[:]), identity)
			if err != nil || got != (pqc05wallet.WalletKeyState{Height: version}) {
				t.Fatalf("unregistered SDK observation: %v", err)
			}
		}
		after := store.LastCommitID()
		if reader.calls != 2 || before.Version != after.Version || !bytes.Equal(before.Hash, after.Hash) || string(store.GetKVStore(key).Get(k)) != value {
			t.Fatal("read modified fixture")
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
		t.Logf("PQC06_CONTINUITY_OBSERVATION %s", raw)
	}
	if limits[0] > 0 {
		observe(limits[0])
	} else if store.GetKVStore(key).Get(k) != nil {
		t.Fatal("fresh fixture not empty")
	}
	if limits[1] > limits[0] {
		before := store.LastCommitID()
		store.GetKVStore(key).Set(k, []byte(fmt.Sprintf("checkpoint-%d", limits[1])))
		id := store.Commit()
		if id.Version != limits[1] || bytes.Equal(id.Hash, before.Hash) {
			t.Fatal("fixture commit not advanced")
		}
		observe(limits[1])
	}
}
