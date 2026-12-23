//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app

import "errors"

// PQC06TestRecoveryStage describes only the local synthetic TEST restore
// checkpoint. It does not grant permissions or identify an operational home.
type PQC06TestRecoveryStage string

const (
	PQC06RecoveryContext   PQC06TestRecoveryStage = "CONTEXT"
	PQC06RecoveryHome      PQC06TestRecoveryStage = "TEST_HOME"
	PQC06RecoveryManifest  PQC06TestRecoveryStage = "MANIFEST"
	PQC06RecoveryReceipt   PQC06TestRecoveryStage = "RECEIPT"
	PQC06RecoveryIntegrity PQC06TestRecoveryStage = "INTEGRITY"
	PQC06RecoveryCopy      PQC06TestRecoveryStage = "COPY"
	PQC06RecoveryReopen    PQC06TestRecoveryStage = "REOPEN"
)

type pqc06RecoveryError struct {
	stage PQC06TestRecoveryStage
	cause error
}

func (e *pqc06RecoveryError) Error() string { return e.cause.Error() }
func (e *pqc06RecoveryError) Unwrap() error { return e.cause }

func pqc06RecoveryFailure(stage PQC06TestRecoveryStage, err error) error {
	if err == nil {
		return nil
	}
	return &pqc06RecoveryError{stage: stage, cause: err}
}

// PQC06TestRecoveryFailureStage returns the outer recovery checkpoint on a
// failure. The original error and errors.Is behavior remain available to the
// caller; no string matching is needed for a diagnostic.
func PQC06TestRecoveryFailureStage(err error) (PQC06TestRecoveryStage, bool) {
	var e *pqc06RecoveryError
	if errors.As(err, &e) && e != nil {
		return e.stage, true
	}
	return "", false
}
