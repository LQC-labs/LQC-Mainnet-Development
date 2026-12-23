//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"context"
	"errors"
	"strconv"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	ggrpc "google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// PQC06TestRequestEvent and constants are the restricted SDK review-queue surface.
type PQC06TestRequestEvent = app.PQC06TestRequestEvent

const (
	PQC06TestSubmit             = app.PQC06TestSubmit
	PQC06TestMarkReview         = app.PQC06TestMarkReview
	PQC06TestCancel             = app.PQC06TestCancel
	PQC06TestExpire             = app.PQC06TestExpire
	PQC06TestCloseWithoutAction = app.PQC06TestCloseWithoutAction
)

// PQC06TestRequestSDKView is request metadata and a contemporaneous empty
// TEST wallet query. It is explicitly not an account binding or authorization.
type PQC06TestRequestSDKView struct {
	Core                 app.PQC06TestRequestObservation `json:"core"`
	WalletRegistered     bool                            `json:"walletRegistered"`
	WalletStorageVersion int64                           `json:"walletStorageVersion"`
	Relationship         string                          `json:"relationship"`
}
type testRequestReader struct {
	store   *app.PQC06TestRequestStore
	version int64
}

func (r testRequestReader) Invoke(ctx context.Context, method string, in, out interface{}, _ ...ggrpc.CallOption) error {
	req, ok := in.(*pqc05.QueryWalletKeyRequest)
	dst, ok2 := out.(*pqc05.QueryWalletKeyResponse)
	if ctx == nil || r.store == nil || !ok || req == nil || !ok2 || dst == nil || method != observationRoute {
		return errors.New("fixed TEST wallet request required")
	}
	account, _ := app.PQC06LocalObservationIdentity()
	addr, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, sdk.AccAddress(account[:]))
	if err != nil || req.Account != addr {
		return errors.New("fixed TEST identity required")
	}
	md, _ := metadata.FromOutgoingContext(ctx)
	h := md.Get(grpctypes.GRPCBlockHeightHeader)
	if len(h) != 1 || h[0] != strconv.FormatInt(r.version, 10) {
		return errors.New("fixed TEST storage version required")
	}
	raw, err := r.store.ReadFixtureWalletKey(ctx, r.version)
	if err != nil {
		return err
	}
	return dst.Unmarshal(raw)
}
func (r testRequestReader) NewStream(context.Context, *ggrpc.StreamDesc, string, ...ggrpc.CallOption) (ggrpc.ClientStream, error) {
	return nil, errors.New("no TEST request streaming")
}

// AdvancePQC06TestRequest commits only non-authorizing, local request events.
// The returned Core checkpoint is independent of any later SDK observation.
func AdvancePQC06TestRequest(ctx context.Context, store *app.PQC06TestRequestStore, expectedRevision uint32, event app.PQC06TestRequestEvent, tick uint32) (app.PQC06TestRequestObservation, error) {
	if store == nil {
		return app.PQC06TestRequestObservation{}, errors.New("TEST request store required")
	}
	return store.Advance(ctx, expectedRevision, event, tick)
}

// RestoreAndObservePQC06TestRequest restores a verified TEST backup, then
// checks the copied Core checkpoint through the same typed SDK query used by
// normal observations. On mismatch it closes and removes only the fresh copy
// created by RestorePQC06TestRequestBackup. The backup remains read-only input.
func RestoreAndObservePQC06TestRequest(ctx context.Context, backupHome string) (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, error) {
	return restoreAndObservePQC06TestRequest(ctx, func(ctx context.Context) (*app.PQC06TestRequestStore, error) {
		return app.RestorePQC06TestRequestBackup(ctx, backupHome)
	})
}

// RestoreAndObservePQC06TestRequestWithReceipt additionally pins the backup's
// manifest to a separately retained checksum before Core restore and SDK read.
func RestoreAndObservePQC06TestRequestWithReceipt(ctx context.Context, backupHome, manifestSHA256 string) (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, error) {
	return restoreAndObservePQC06TestRequest(ctx, func(ctx context.Context) (*app.PQC06TestRequestStore, error) {
		return app.RestorePQC06TestRequestBackupWithReceipt(ctx, backupHome, manifestSHA256)
	})
}

func restoreAndObservePQC06TestRequest(ctx context.Context, restore func(context.Context) (*app.PQC06TestRequestStore, error)) (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, error) {
	var empty PQC06TestRequestSDKView
	if ctx == nil {
		return nil, empty, errors.New("TEST request context required")
	}
	store, err := restore(ctx)
	if err != nil {
		return nil, empty, err
	}
	view, err := ObservePQC06TestRequest(ctx, store)
	if err != nil {
		cleanupErr := store.Dispose()
		if cleanupErr != nil {
			return nil, empty, errors.Join(err, cleanupErr)
		}
		return nil, empty, err
	}
	return store, view, nil
}

// ObservePQC06TestRequest uses the existing typed SDK wallet query against the
// same read-only Core store checkpoint. A concurrent change causes rejection,
// not an implied wallet/request identity link.
func ObservePQC06TestRequest(ctx context.Context, store *app.PQC06TestRequestStore) (PQC06TestRequestSDKView, error) {
	var empty PQC06TestRequestSDKView
	if ctx == nil || store == nil {
		return empty, errors.New("TEST request context and store required")
	}
	before, err := store.Observe(ctx)
	if err != nil {
		return empty, err
	}
	if before.Authority != pqc06fixture.Authority || before.RolloutStatus != pqc06fixture.RolloutStatus {
		return empty, errors.New("unexpected TEST request authority")
	}
	account, identity := app.PQC06LocalObservationIdentity()
	state, err := QueryWalletKey(queryContextAtHeight(ctx, before.StorageVersion), testRequestReader{store, before.StorageVersion}, sdk.AccAddress(account[:]), identity)
	if err != nil {
		return empty, err
	}
	if state != (WalletKeyState{Height: before.StorageVersion}) {
		return empty, errors.New("unexpected TEST wallet state")
	}
	after, err := store.Observe(ctx)
	if err != nil {
		return empty, err
	}
	if before != after {
		return empty, errors.New("TEST request checkpoint changed")
	}
	return PQC06TestRequestSDKView{Core: after, WalletRegistered: false, WalletStorageVersion: state.Height, Relationship: "SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK"}, nil
}
