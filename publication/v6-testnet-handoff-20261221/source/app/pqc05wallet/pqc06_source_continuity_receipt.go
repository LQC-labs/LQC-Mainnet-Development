//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

// PQC06TestBundleFileReceipt describes only the supplied local TEST file bytes.
// It is not a signature, provenance assertion, or authorization.
type PQC06TestBundleFileReceipt struct {
	Schema        string                    `json:"schema"`
	Scope         string                    `json:"scope"`
	SHA256        string                    `json:"sha256"`
	Bytes         uint64                    `json:"bytes"`
	Comparison    PQC06TestReportComparison `json:"comparison"`
	Authority     string                    `json:"authority"`
	RolloutStatus string                    `json:"rolloutStatus"`
}

func pqc06BundleReceiptShape() reportShape {
	return reportShape{"schema": "", "scope": "", "sha256": "", "bytes": json.Number(""), "comparison": pqc06ComparisonShape(), "authority": "", "rolloutStatus": ""}
}

// InspectPQC06TestReportBundle recalculates the comparison and hashes exactly the
// supplied bytes, without reading a path or changing a database.
func InspectPQC06TestReportBundle(raw []byte) (PQC06TestBundleFileReceipt, error) {
	comparison, err := DecodePQC06TestReportComparisonBundle(raw)
	if err != nil {
		return PQC06TestBundleFileReceipt{}, err
	}
	sum := sha256.Sum256(raw)
	return PQC06TestBundleFileReceipt{
		Schema:        "PQC06-TEST-BUNDLE-FILE-RECEIPT-V1",
		Scope:         "PQC06-LOCAL-TEST-FILE-RECHECK-NOT-A-CHAIN",
		SHA256:        hex.EncodeToString(sum[:]),
		Bytes:         uint64(len(raw)),
		Comparison:    comparison,
		Authority:     pqc06fixture.Authority,
		RolloutStatus: pqc06fixture.RolloutStatus,
	}, nil
}

// CheckPQC06TestReportBundleReceipt compares a separately supplied reference
// with the recalculated receipt. It returns only the fresh typed record on success.
func CheckPQC06TestReportBundleReceipt(raw, reference []byte) (PQC06TestBundleFileReceipt, error) {
	var supplied PQC06TestBundleFileReceipt
	if !pqc06DecodeExactObject(reference, pqc06ContinuityMaxBytes, pqc06BundleReceiptShape(), &supplied) {
		return PQC06TestBundleFileReceipt{}, errors.New("invalid TEST bundle receipt")
	}
	actual, err := InspectPQC06TestReportBundle(raw)
	if err != nil || actual != supplied {
		return PQC06TestBundleFileReceipt{}, errors.New("TEST bundle receipt does not correspond to supplied bytes")
	}
	return actual, nil
}
