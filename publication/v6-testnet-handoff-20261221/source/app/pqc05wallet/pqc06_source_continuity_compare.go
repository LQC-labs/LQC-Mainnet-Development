//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"errors"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

// PQC06TestReportComparisonSide is a supplied TEST checkpoint summary.
// It is not a live account, block observation or proof of origin.
type PQC06TestReportComparisonSide struct {
	Status     string `json:"status"`
	Version    int64  `json:"version"`
	Revision   uint32 `json:"revision"`
	Tick       uint32 `json:"tick"`
	ExpiryTick uint32 `json:"expiryTick"`
	Hash       string `json:"hash"`
}

// PQC06TestReportComparison reports differences between two individually valid
// local TEST reports. VersionOrder is numeric only; it does not prove a time
// ordering, common origin, authorization or valid history.
type PQC06TestReportComparison struct {
	Schema        string                        `json:"schema"`
	Scope         string                        `json:"scope"`
	Kind          string                        `json:"kind"`
	Left          PQC06TestReportComparisonSide `json:"left"`
	Right         PQC06TestReportComparisonSide `json:"right"`
	VersionOrder  string                        `json:"versionOrder"`
	HashEqual     bool                          `json:"hashEqual"`
	RequestEqual  bool                          `json:"requestEqual"`
	Authority     string                        `json:"authority"`
	RolloutStatus string                        `json:"rolloutStatus"`
}

func pqc06ReportComparisonSide(r PQC06TestSourceContinuityReport) PQC06TestReportComparisonSide {
	c := r.Restored.Core
	return PQC06TestReportComparisonSide{
		Status: string(c.Request.Status), Version: c.StorageVersion, Revision: c.Request.Revision,
		Tick: c.Request.Tick, ExpiryTick: c.Request.ExpiryTick, Hash: c.CommitHash,
	}
}

// ComparePQC06TestSourceContinuityReports compares only supplied observations.
// Both reports must pass full typed validation; invalid input returns a zero
// comparison, without exposing any one-sided data or touching a store.
func ComparePQC06TestSourceContinuityReports(left, right PQC06TestSourceContinuityReport) (PQC06TestReportComparison, error) {
	if !left.valid() || !right.valid() {
		return PQC06TestReportComparison{}, errors.New("two valid TEST continuity reports required")
	}
	a, b := left.Restored.Core, right.Restored.Core
	result := PQC06TestReportComparison{
		Schema: "PQC06-TEST-REPORT-COMPARISON-V1", Scope: "PQC06-SUPPLIED-LOCAL-TEST-COMPARISON-NOT-A-CHAIN",
		Left: pqc06ReportComparisonSide(left), Right: pqc06ReportComparisonSide(right),
		HashEqual: a.CommitHash == b.CommitHash, RequestEqual: a.Request == b.Request,
		Authority: pqc06fixture.Authority, RolloutStatus: pqc06fixture.RolloutStatus,
	}
	switch {
	case a.StorageVersion < b.StorageVersion:
		result.VersionOrder, result.Kind = "LEFT_LOWER", "different-version"
	case a.StorageVersion > b.StorageVersion:
		result.VersionOrder, result.Kind = "LEFT_HIGHER", "different-version"
	default:
		result.VersionOrder = "EQUAL"
		if result.HashEqual && result.RequestEqual {
			result.Kind = "matched"
		} else {
			result.Kind = "same-version-different"
		}
	}
	return result, nil
}

// DecodeAndComparePQC06TestSourceContinuityReports imports the two bounded JSON
// records with the strict SDK reader before comparison. It accepts no paths,
// network endpoints, keys, wallets or authorization parameters.
func DecodeAndComparePQC06TestSourceContinuityReports(leftJSON, rightJSON []byte) (PQC06TestReportComparison, error) {
	left, err := DecodePQC06TestSourceContinuityReport(leftJSON)
	if err != nil {
		return PQC06TestReportComparison{}, err
	}
	right, err := DecodePQC06TestSourceContinuityReport(rightJSON)
	if err != nil {
		return PQC06TestReportComparison{}, err
	}
	return ComparePQC06TestSourceContinuityReports(left, right)
}
