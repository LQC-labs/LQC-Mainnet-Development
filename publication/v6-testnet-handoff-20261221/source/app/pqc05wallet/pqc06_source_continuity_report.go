//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

const (
	pqc06ContinuitySchema   = "PQC06-TEST-SOURCE-CONTINUITY-REPORT-V1"
	pqc06ContinuityScope    = "PQC06-SUPPLIED-LOCAL-TEST-OBSERVATIONS-NOT-A-CHAIN"
	pqc06ContinuityResult   = "MATCHING_SUPPLIED_TEST_RECORDS"
	pqc06ContinuityMaxBytes = 16384
)

// PQC06TestSourceContinuityReport groups four supplied TEST SDK observations
// and two recovery diagnostics. It is not proof of origin, a receipt, an
// approval, or an authorization. It has no file path, signer or key fields.
type PQC06TestSourceContinuityReport struct {
	Schema            string                      `json:"schema"`
	Scope             string                      `json:"scope"`
	SourceBefore      PQC06TestRequestSDKView     `json:"sourceBefore"`
	Restored          PQC06TestRequestSDKView     `json:"restored"`
	Reopened          PQC06TestRequestSDKView     `json:"reopened"`
	SourceAfter       PQC06TestRequestSDKView     `json:"sourceAfter"`
	RestoreDiagnostic PQC06TestRecoveryDiagnostic `json:"restoreDiagnostic"`
	ReopenDiagnostic  PQC06TestRecoveryDiagnostic `json:"reopenDiagnostic"`
	Consistency       string                      `json:"consistency"`
	Authority         string                      `json:"authority"`
	RolloutStatus     string                      `json:"rolloutStatus"`
}

func validPQC06ContinuityView(v PQC06TestRequestSDKView) bool {
	core := v.Core
	decoded, err := hex.DecodeString(core.CommitHash)
	return core.Scope == "PQC06-LOCAL-REQUEST-PROCESSOR-NOT-A-CHAIN" &&
		core.Authority == pqc06fixture.Authority && core.RolloutStatus == pqc06fixture.RolloutStatus &&
		pqc06fixture.ValidView(core.Request) && core.StorageVersion == int64(core.Request.Revision)+1 &&
		err == nil && len(decoded) == 32 && core.CommitHash == strings.ToLower(core.CommitHash) &&
		!v.WalletRegistered && v.WalletStorageVersion == core.StorageVersion &&
		v.Relationship == "SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK"
}

func validPQC06ContinuityDiagnostic(d PQC06TestRecoveryDiagnostic, operation string, v PQC06TestRequestSDKView) bool {
	return d.Schema == "PQC06-TEST-RECOVERY-DIAGNOSTIC-V1" && d.Scope == "PQC06-LOCAL-RECOVERY-DIAGNOSTIC-NOT-A-CHAIN" &&
		d.Operation == operation && d.Result == "COMPLETE" && d.Stage == "COMPLETE" &&
		d.Authority == pqc06fixture.Authority && d.RolloutStatus == pqc06fixture.RolloutStatus &&
		d.StorageVersion == v.Core.StorageVersion && d.CommitHash == v.Core.CommitHash
}

func (r PQC06TestSourceContinuityReport) valid() bool {
	return r.Schema == pqc06ContinuitySchema && r.Scope == pqc06ContinuityScope &&
		r.Consistency == pqc06ContinuityResult && r.Authority == pqc06fixture.Authority && r.RolloutStatus == pqc06fixture.RolloutStatus &&
		validPQC06ContinuityView(r.Restored) && r.SourceBefore == r.Restored && r.Reopened == r.Restored && r.SourceAfter == r.Restored &&
		validPQC06ContinuityDiagnostic(r.RestoreDiagnostic, "RESTORE", r.Restored) && validPQC06ContinuityDiagnostic(r.ReopenDiagnostic, "REOPEN", r.Restored)
}

// NewPQC06TestSourceContinuityReport accepts only matching, modeled TEST
// observations. It neither reads nor modifies any store, and cannot authorize.
func NewPQC06TestSourceContinuityReport(before, restored, reopened, after PQC06TestRequestSDKView, restoreDiagnostic, reopenDiagnostic PQC06TestRecoveryDiagnostic) (PQC06TestSourceContinuityReport, error) {
	r := PQC06TestSourceContinuityReport{Schema: pqc06ContinuitySchema, Scope: pqc06ContinuityScope, SourceBefore: before, Restored: restored, Reopened: reopened, SourceAfter: after, RestoreDiagnostic: restoreDiagnostic, ReopenDiagnostic: reopenDiagnostic, Consistency: pqc06ContinuityResult, Authority: pqc06fixture.Authority, RolloutStatus: pqc06fixture.RolloutStatus}
	if !r.valid() {
		return PQC06TestSourceContinuityReport{}, errors.New("matching TEST observations required")
	}
	return r, nil
}

// MarshalDisplayJSON revalidates every supplied observation before export.
func (r PQC06TestSourceContinuityReport) MarshalDisplayJSON() ([]byte, error) {
	if !r.valid() {
		return nil, errors.New("invalid TEST source continuity report")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if len(b)+1 > pqc06ContinuityMaxBytes {
		return nil, errors.New("TEST report exceeds display size")
	}
	return b, nil
}

// WriteDisplayJSON writes one newline-terminated report to a caller-owned
// writer. Invalid reports emit no bytes. No path is opened or stored here.
func (r PQC06TestSourceContinuityReport) WriteDisplayJSON(w io.Writer) error {
	if w == nil {
		return errors.New("TEST report writer required")
	}
	b, err := r.MarshalDisplayJSON()
	if err != nil {
		return err
	}
	b = append(b, '\n')
	n, err := w.Write(b)
	if err != nil {
		return err
	}
	if n != len(b) {
		return io.ErrShortWrite
	}
	return nil
}
