//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

const pqc06BundleMaxBytes = 73728

type pqc06ComparisonBundle struct {
	Schema          string `json:"schema"`
	Scope           string `json:"scope"`
	LeftReportJSON  string `json:"leftReportJSON"`
	RightReportJSON string `json:"rightReportJSON"`
	ComparisonJSON  string `json:"comparisonJSON"`
	Authority       string `json:"authority"`
	RolloutStatus   string `json:"rolloutStatus"`
}

func pqc06BundleShape() reportShape {
	return reportShape{"schema": "", "scope": "", "leftReportJSON": "", "rightReportJSON": "", "comparisonJSON": "", "authority": "", "rolloutStatus": ""}
}

func pqc06ComparisonShape() reportShape {
	side := reportShape{"status": "", "version": json.Number(""), "revision": json.Number(""), "tick": json.Number(""), "expiryTick": json.Number(""), "hash": ""}
	return reportShape{"schema": "", "scope": "", "kind": "", "left": side, "right": side, "versionOrder": "", "hashEqual": false, "requestEqual": false, "authority": "", "rolloutStatus": ""}
}

func pqc06DecodeExactObject(raw []byte, max int, shape reportShape, out any) bool {
	if len(raw) == 0 || len(raw) > max || !utf8.Valid(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if !validatePQC06ReportObject(d, shape) {
		return false
	}
	if _, err := d.Token(); err != io.EOF {
		return false
	}
	return json.Unmarshal(raw, out) == nil
}

// DecodePQC06TestReportComparisonBundle reads the client's bounded V1 TEST
// bundle and returns only a freshly calculated comparison if the stored
// comparison corresponds exactly to both validated input reports. It reads
// no paths or stores and proves neither provenance nor authorization.
func DecodePQC06TestReportComparisonBundle(raw []byte) (PQC06TestReportComparison, error) {
	invalid := errors.New("invalid or inconsistent TEST report comparison bundle")
	var b pqc06ComparisonBundle
	if !pqc06DecodeExactObject(raw, pqc06BundleMaxBytes, pqc06BundleShape(), &b) ||
		b.Schema != "PQC06-TEST-REPORT-COMPARISON-BUNDLE-V1" ||
		b.Scope != "PQC06-SUPPLIED-LOCAL-TEST-BUNDLE-NOT-A-CHAIN" ||
		b.Authority != pqc06fixture.Authority || b.RolloutStatus != pqc06fixture.RolloutStatus {
		return PQC06TestReportComparison{}, invalid
	}
	actual, err := DecodeAndComparePQC06TestSourceContinuityReports([]byte(b.LeftReportJSON), []byte(b.RightReportJSON))
	if err != nil {
		return PQC06TestReportComparison{}, invalid
	}
	var supplied PQC06TestReportComparison
	if !pqc06DecodeExactObject([]byte(b.ComparisonJSON), pqc06ContinuityMaxBytes, pqc06ComparisonShape(), &supplied) || actual != supplied {
		return PQC06TestReportComparison{}, invalid
	}
	return actual, nil
}

// ReadPQC06TestReportComparisonBundle reads at most 73729 bytes from a
// caller-owned reader. It does not close the reader or provide partial results.
func ReadPQC06TestReportComparisonBundle(reader io.Reader) (PQC06TestReportComparison, error) {
	if reader == nil {
		return PQC06TestReportComparison{}, errors.New("TEST bundle reader required")
	}
	raw, err := io.ReadAll(io.LimitReader(reader, pqc06BundleMaxBytes+1))
	if err != nil {
		return PQC06TestReportComparison{}, err
	}
	return DecodePQC06TestReportComparisonBundle(raw)
}

// EncodePQC06TestReportComparisonBundle validates both supplied TEST reports,
// calculates their comparison, and serializes the report text and result.
// It does not establish provenance or grant authority to modify any state.
func EncodePQC06TestReportComparisonBundle(leftJSON, rightJSON []byte) ([]byte, error) {
	actual, err := DecodeAndComparePQC06TestSourceContinuityReports(leftJSON, rightJSON)
	if err != nil {
		return nil, err
	}
	comparison, err := json.Marshal(actual)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(pqc06ComparisonBundle{
		Schema:          "PQC06-TEST-REPORT-COMPARISON-BUNDLE-V1",
		Scope:           "PQC06-SUPPLIED-LOCAL-TEST-BUNDLE-NOT-A-CHAIN",
		LeftReportJSON:  string(leftJSON),
		RightReportJSON: string(rightJSON),
		ComparisonJSON:  string(comparison),
		Authority:       pqc06fixture.Authority,
		RolloutStatus:   pqc06fixture.RolloutStatus,
	})
	if err != nil {
		return nil, err
	}
	if len(raw) > pqc06BundleMaxBytes {
		return nil, errors.New("TEST report comparison bundle exceeds size limit")
	}
	return raw, nil
}
