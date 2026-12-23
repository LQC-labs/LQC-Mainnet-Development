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
	"os"
	"path/filepath"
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

const fixtureRoute = "/lqc.pqc05.v1.Query/WalletKey"

type persistentFixtureReader struct {
	a     *app.App
	calls int
}

// In-process read-only bridge restricted to the empty TEST store's fixed
// identity and single storage version. No transport, server or message routes.
func (c *persistentFixtureReader) Invoke(ctx context.Context, method string, input, output interface{}, _ ...ggrpc.CallOption) error {
	req, ok := input.(*pqc05.QueryWalletKeyRequest)
	dst, outOK := output.(*pqc05.QueryWalletKeyResponse)
	if ctx == nil || c == nil || c.a == nil || !ok || req == nil || !outOK || dst == nil || method != fixtureRoute {
		return errors.New("unsupported fixture query")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.a.Profile.Chain != chainconfig.TestOnlyDevnetConfig().Chain {
		return errors.New("not TEST fixture")
	}
	account, _ := app.PQC06LocalObservationIdentity()
	address, err := sdk.Bech32ifyAddressBytes(c.a.Profile.Chain.Bech32Prefix, sdk.AccAddress(account[:]))
	if err != nil || req.Account != address {
		return errors.New("not fixed fixture account")
	}
	md, _ := metadata.FromOutgoingContext(ctx)
	heights := md.Get(grpctypes.GRPCBlockHeightHeader)
	if len(heights) != 1 || heights[0] != "1" {
		return errors.New("not fixture storage version")
	}
	raw, err := req.Marshal()
	if err != nil {
		return err
	}
	c.calls++
	response, err := c.a.SDK.Query(ctx, &abci.RequestQuery{Path: fixtureRoute, Data: raw, Height: 1})
	if err != nil {
		return err
	}
	if response == nil || response.Code != 0 || response.Height != 1 {
		return errors.New("fixture read unavailable")
	}
	return dst.Unmarshal(response.Value)
}
func (c *persistentFixtureReader) NewStream(context.Context, *ggrpc.StreamDesc, string, ...ggrpc.CallOption) (ggrpc.ClientStream, error) {
	return nil, errors.New("no streaming in fixture")
}

func TestPQC06PersistentSDKObservation(t *testing.T) {
	phase := os.Getenv("LQC_PQC06_PERSIST_TEST_PHASE")
	home := os.Getenv("LQC_PQC06_PERSIST_TEST_HOME")
	// This test deliberately requires the runner-owned, marked temp fixture.
	if phase == "" && home == "" {
		t.Skip("requires isolated fixture runner")
	}
	if (phase != "create" && phase != "reopen") || !filepath.IsAbs(home) {
		t.Fatal("invalid fixture phase/path")
	}
	marker, err := os.ReadFile(filepath.Join(home, "fixture-only.marker"))
	if err != nil || string(marker) != "LQC-PQC06-EMPTY-PERSISTENCE-TEST\n" {
		t.Fatal("not test fixture")
	}
	si, err := os.Lstat(home)
	if err != nil || !si.IsDir() || si.Mode().Perm() != 0700 {
		t.Fatal("fixture home not private")
	}
	for _, p := range []string{"config/genesis.json", "config/node_key.json", "config/priv_validator_key.json"} {
		if _, err := os.Lstat(filepath.Join(home, p)); !os.IsNotExist(err) {
			t.Fatal("unexpected chain artifact")
		}
	}
	a, err := app.OpenPQC06PersistentFixtureForTest(home)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	}()
	if a.SDK.ChainID() != chainconfig.TestOnlyDevnetConfig().Chain.CosmosChainID ||
		a.SDK.GRPCQueryRouter().Route(fixtureRoute) == nil ||
		a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRegisterWalletKey{}) != nil ||
		a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRotateWalletKey{}) != nil {
		t.Fatal("fixture route boundary")
	}
	account, identity := app.PQC06LocalObservationIdentity()
	c := &persistentFixtureReader{a: a}
	ctx := metadata.AppendToOutgoingContext(context.Background(), grpctypes.GRPCBlockHeightHeader, "1")
	if phase == "create" {
		if a.SDK.LastBlockHeight() != 0 {
			t.Fatal("fixture not empty")
		}
		if _, err := pqc05wallet.QueryWalletKey(ctx, c, sdk.AccAddress(account[:]), identity); err == nil {
			t.Fatal("uncommitted fixture returned state")
		}
		if id := a.SDK.CommitMultiStore().Commit(); id.Version != 1 {
			t.Fatal("empty storage checkpoint version")
		}
		t.Log("empty storage checkpoint created; no block/transaction initialized")
	}
	before := a.SDK.LastCommitID()
	if before.Version != 1 || len(before.Hash) == 0 {
		t.Fatal("fixture storage checkpoint absent")
	}
	first, err := pqc05wallet.QueryWalletKey(ctx, c, sdk.AccAddress(account[:]), identity)
	if err != nil {
		t.Fatal(err)
	}
	second, err := pqc05wallet.QueryWalletKey(ctx, c, sdk.AccAddress(account[:]), identity)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || first != (pqc05wallet.WalletKeyState{Height: 1}) {
		t.Fatal("empty SDK observation differs")
	}
	after := a.SDK.LastCommitID()
	if before.Version != after.Version || !bytes.Equal(before.Hash, after.Hash) {
		t.Fatal("read changed commit")
	}
	wantCalls := 2
	if phase == "create" {
		wantCalls = 3
	}
	if c.calls != wantCalls {
		t.Fatal("unexpected query count")
	}
	result := struct {
		Scope                string `json:"scope"`
		RolloutStatus        string `json:"rolloutStatus"`
		StorageVersion       int64  `json:"storageVersion"`
		CommitHash           string `json:"commitHash"`
		Registered           bool   `json:"registered"`
		Version              uint64 `json:"version"`
		RegistrationSequence uint64 `json:"registrationSequence"`
	}{"PQC06-EMPTY-PERSISTENT-TEST-FIXTURE-NOT-A-CHAIN", "MAINNET_NO_GO", before.Version, hex.EncodeToString(before.Hash), first.Registered, first.Version, first.RegistrationSequence}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("PQC06_PERSISTENT_OBSERVATION %s", raw)
}
