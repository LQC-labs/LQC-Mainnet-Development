//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"context"
	"errors"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
	"github.com/cosmos/cosmos-sdk/types"
)

type PQC06TestBatchSDKView struct {
	Core                 app.PQC06TestBatchObservation `json:"core"`
	WalletRegistered     bool                          `json:"walletRegistered"`
	WalletStorageVersion int64                         `json:"walletStorageVersion"`
	Relationship         string                        `json:"relationship"`
}

func AppendPQC06TestRequestBatch(ctx context.Context, store *app.PQC06TestRequestStore, expectedCount, amount uint32) (app.PQC06TestBatchMutation, error) {
	if store == nil {
		return app.PQC06TestBatchMutation{}, errors.New("TEST request store required")
	}
	return store.AppendPQC06TestRequestBatch(ctx, expectedCount, amount)
}
func AppendPQC06TestRequestBatchVerified(ctx context.Context, store *app.PQC06TestRequestStore, expectedCount, amount uint32) (app.PQC06TestBatchIntegrity, error) {
	if store == nil {
		return app.PQC06TestBatchIntegrity{}, errors.New("TEST request store required")
	}
	return store.AppendPQC06TestRequestBatchVerified(ctx, expectedCount, amount)
}
func AdvancePQC06TestRequestBatch(ctx context.Context, store *app.PQC06TestRequestStore, event app.PQC06TestRequestEvent, tick uint32) (app.PQC06TestBatchMutation, error) {
	if store == nil {
		return app.PQC06TestBatchMutation{}, errors.New("TEST request store required")
	}
	return store.AdvancePQC06TestRequestBatch(ctx, event, tick)
}
func AdvancePQC06TestRequestBatchRange(ctx context.Context, store *app.PQC06TestRequestStore, start, count uint32, event app.PQC06TestRequestEvent, tick uint32) (app.PQC06TestBatchMutation, error) {
	if store == nil {
		return app.PQC06TestBatchMutation{}, errors.New("TEST request store required")
	}
	return store.AdvancePQC06TestRequestBatchRange(ctx, start, count, event, tick)
}
func AdvancePQC06TestRequestBatchRangeVerified(ctx context.Context, store *app.PQC06TestRequestStore, start, count uint32, event app.PQC06TestRequestEvent, tick uint32) (app.PQC06TestBatchIntegrity, error) {
	if store == nil {
		return app.PQC06TestBatchIntegrity{}, errors.New("TEST request store required")
	}
	return store.AdvancePQC06TestRequestBatchRangeVerified(ctx, start, count, event, tick)
}
func VerifyPQC06TestRequestBatch(ctx context.Context, store *app.PQC06TestRequestStore) (app.PQC06TestBatchIntegrity, error) {
	if store == nil {
		return app.PQC06TestBatchIntegrity{}, errors.New("TEST request store required")
	}
	return store.VerifyPQC06TestRequestBatch(ctx)
}

// ObservePQC06TestBatchRequest combines one indexed Core record with the
// existing read-only typed SDK wallet query at exactly the same storage height.
func ObservePQC06TestBatchRequest(ctx context.Context, store *app.PQC06TestRequestStore, recordID string) (PQC06TestBatchSDKView, error) {
	var empty PQC06TestBatchSDKView
	if ctx == nil || store == nil {
		return empty, errors.New("TEST request context and store required")
	}
	core, err := store.ObservePQC06TestBatchRequest(ctx, recordID)
	if err != nil {
		return empty, err
	}
	if core.Scope != "PQC06-LOCAL-REQUEST-PROCESSOR-NOT-A-CHAIN" || core.Authority != pqc06fixture.Authority || core.RolloutStatus != pqc06fixture.RolloutStatus || core.StorageVersion < 1 || core.Request.Schema != pqc06fixture.Schema {
		return empty, errors.New("invalid Core TEST batch observation")
	}
	account, identity := app.PQC06LocalObservationIdentity()
	state, err := QueryWalletKey(queryContextAtHeight(ctx, core.StorageVersion), testRequestReader{store, core.StorageVersion}, types.AccAddress(account[:]), identity)
	if err != nil {
		return empty, err
	}
	if state != (WalletKeyState{Height: core.StorageVersion}) {
		return empty, errors.New("unexpected TEST batch wallet state")
	}
	return PQC06TestBatchSDKView{Core: core, WalletRegistered: false, WalletStorageVersion: core.StorageVersion, Relationship: "SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK"}, nil
}
