//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"context"
	"errors"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

// PQC06TestRecoveryDiagnostic is a local TEST observation, not a receipt,
// authentication claim, production health status, or recovery authorization.
// It intentionally contains no filesystem paths, raw error text, or key data.
type PQC06TestRecoveryDiagnostic struct {
	Schema         string `json:"schema"`
	Scope          string `json:"scope"`
	Operation      string `json:"operation"`
	Result         string `json:"result"`
	Stage          string `json:"stage"`
	StorageVersion int64  `json:"storageVersion"`
	CommitHash     string `json:"commitHash"`
	Authority      string `json:"authority"`
	RolloutStatus  string `json:"rolloutStatus"`
}

// RestoreAndDiagnosePQC06TestRequest requires the existing receipt-pinned
// restore path, then reads the same SDK checkpoint as normal observations.
// Nothing is returned as an available checkpoint unless observation succeeds.
func RestoreAndDiagnosePQC06TestRequest(ctx context.Context, backupHome, receipt string) (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
	return runPQC06TestRecoveryDiagnostic(ctx, "RESTORE", func(ctx context.Context) (*app.PQC06TestRequestStore, error) {
		return app.RestorePQC06TestRequestBackupWithReceipt(ctx, backupHome, receipt)
	}, func(s *app.PQC06TestRequestStore) error { return s.Dispose() })
}

// ReopenAndDiagnosePQC06TestRequest opens an existing private TEST home and
// obtains a typed SDK observation. A failed observation closes only the
// handle; the existing directory is not owned for deletion.
func ReopenAndDiagnosePQC06TestRequest(ctx context.Context, home string) (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
	return runPQC06TestRecoveryDiagnostic(ctx, "REOPEN", func(ctx context.Context) (*app.PQC06TestRequestStore, error) {
		return app.OpenExistingPQC06TestRequestStore(ctx, home)
	}, func(s *app.PQC06TestRequestStore) error { return s.Close() })
}

func runPQC06TestRecoveryDiagnostic(ctx context.Context, operation string, open func(context.Context) (*app.PQC06TestRequestStore, error), cleanup func(*app.PQC06TestRequestStore) error) (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
	var empty PQC06TestRequestSDKView
	diagnostic := PQC06TestRecoveryDiagnostic{
		Schema: "PQC06-TEST-RECOVERY-DIAGNOSTIC-V1", Scope: "PQC06-LOCAL-RECOVERY-DIAGNOSTIC-NOT-A-CHAIN",
		Operation: operation, Result: "FAILED", Stage: "CONTEXT", Authority: pqc06fixture.Authority, RolloutStatus: pqc06fixture.RolloutStatus,
	}
	if ctx == nil {
		return nil, empty, diagnostic, errors.New("TEST request context required")
	}
	store, err := open(ctx)
	if err != nil {
		diagnostic.Stage = "UNKNOWN"
		if stage, ok := app.PQC06TestRecoveryFailureStage(err); ok {
			diagnostic.Stage = string(stage)
		}
		return nil, empty, diagnostic, err
	}
	view, err := ObservePQC06TestRequest(ctx, store)
	if err != nil {
		diagnostic.Stage = "SDK_OBSERVATION"
		if cleanupErr := cleanup(store); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
		return nil, empty, diagnostic, err
	}
	diagnostic.Result = "COMPLETE"
	diagnostic.Stage = "COMPLETE"
	diagnostic.StorageVersion = view.Core.StorageVersion
	diagnostic.CommitHash = view.Core.CommitHash
	return store, view, diagnostic, nil
}
