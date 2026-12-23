//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

const pqc06RestoreSetMax = 2 * 1024 * 1024
const pqc06RestoreSetScope = "PQC06-SUPPLIED-LOCAL-TEST-RESTORE-SET-NOT-A-CHAIN"

var pqc06RestoreSetStates = [...]string{"DRAFT", "SUBMITTED", "IN_REVIEW", "CLOSED_NO_ACTION", "CANCELLED", "EXPIRED"}

type pqc06RestoreSetReport struct {
	Status     string `json:"status"`
	ReportJSON string `json:"reportJSON"`
}

type pqc06RestoreSet struct {
	Schema          string                  `json:"schema"`
	Scope           string                  `json:"scope"`
	Reports         []pqc06RestoreSetReport `json:"reports"`
	BatchRecordJSON string                  `json:"batchRecordJSON"`
	Authority       string                  `json:"authority"`
	RolloutStatus   string                  `json:"rolloutStatus"`
}

// PQC06TestRestoreSetCheck is the local correspondence of supplied TEST bytes
// to a separately supplied batch reference. It grants no authority.
type PQC06TestRestoreSetCheck struct {
	Schema        string               `json:"schema"`
	Scope         string               `json:"scope"`
	Reports       int                  `json:"reports"`
	Pairs         int                  `json:"pairs"`
	Counts        PQC06TestBatchCounts `json:"counts"`
	Bytes         int                  `json:"bytes"`
	SHA256        string               `json:"sha256"`
	BatchSHA256   string               `json:"batchSHA256"`
	Authority     string               `json:"authority"`
	RolloutStatus string               `json:"rolloutStatus"`
}

func pqc06RestoreSetHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func assemblePQC06TestRestoreSet(reports [][]byte, reference []byte) ([]byte, PQC06TestRestoreSetCheck, error) {
	fail := func() ([]byte, PQC06TestRestoreSetCheck, error) {
		return nil, PQC06TestRestoreSetCheck{}, errors.New("invalid or mismatched TEST restore set")
	}
	if len(reports) != len(pqc06RestoreSetStates) || len(reference) == 0 || len(reference) > pqc06BatchRecordMax || !utf8.Valid(reference) {
		return fail()
	}
	ordered := make([]pqc06RestoreSetReport, len(pqc06RestoreSetStates))
	for _, raw := range reports {
		report, err := DecodePQC06TestSourceContinuityReport(raw)
		if err != nil {
			return fail()
		}
		status := string(report.Restored.Core.Request.Status)
		idx := -1
		for i, expected := range pqc06RestoreSetStates {
			if status == expected {
				idx = i
				break
			}
		}
		if idx < 0 || ordered[idx].Status != "" {
			return fail()
		}
		ordered[idx] = pqc06RestoreSetReport{Status: status, ReportJSON: string(raw)}
	}
	// Decode the bounded external record solely to obtain its candidate
	// individual receipts. The actual native bundle APIs recalculate each
	// byte receipt, then enforce the complete exact canonical external record.
	var supplied PQC06TestBundleBatch
	if err := json.Unmarshal(reference, &supplied); err != nil || len(supplied.Rows) != 36 {
		return fail()
	}
	pairs := make([]PQC06TestBundlePair, 0, 36)
	for _, left := range ordered {
		for _, right := range ordered {
			bundle, err := EncodePQC06TestReportComparisonBundle([]byte(left.ReportJSON), []byte(right.ReportJSON))
			if err != nil {
				return fail()
			}
			receipt, err := json.Marshal(supplied.Rows[len(pairs)].Receipt)
			if err != nil {
				return fail()
			}
			pairs = append(pairs, PQC06TestBundlePair{Bundle: bundle, Reference: receipt})
		}
	}
	batch, err := CheckPQC06TestBundleBatchRecord(pairs, reference)
	if err != nil {
		return fail()
	}
	canonical, err := json.Marshal(batch)
	if err != nil {
		return fail()
	}
	raw, err := json.Marshal(pqc06RestoreSet{
		Schema: "PQC06-TEST-RESTORE-SET-V1", Scope: pqc06RestoreSetScope,
		Reports: ordered, BatchRecordJSON: string(canonical),
		Authority: pqc06fixture.Authority, RolloutStatus: pqc06fixture.RolloutStatus,
	})
	if err != nil || len(raw) > pqc06RestoreSetMax {
		return fail()
	}
	check := PQC06TestRestoreSetCheck{
		Schema: "PQC06-TEST-RESTORE-SET-CHECK-V1", Scope: pqc06RestoreSetScope,
		Reports: len(ordered), Pairs: batch.Pairs, Counts: batch.Counts, Bytes: len(raw),
		SHA256: pqc06RestoreSetHash(raw), BatchSHA256: pqc06RestoreSetHash(canonical),
		Authority: pqc06fixture.Authority, RolloutStatus: pqc06fixture.RolloutStatus,
	}
	return raw, check, nil
}

// EncodePQC06TestRestoreSet creates a deterministic six-state TEST handoff
// only if its native recomputation matches the separate caller reference.
// File storage and any reference provenance are the caller's responsibility.
func EncodePQC06TestRestoreSet(reports [][]byte, reference []byte) ([]byte, error) {
	raw, _, err := assemblePQC06TestRestoreSet(reports, reference)
	return raw, err
}

// CheckPQC06TestRestoreSet validates exactly canonical supplied bytes against
// the separate reference. No file path, wallet, DB or node operation occurs.
func CheckPQC06TestRestoreSet(raw, reference []byte) (PQC06TestRestoreSetCheck, error) {
	invalid := errors.New("invalid or mismatched TEST restore set")
	if len(raw) == 0 || len(raw) > pqc06RestoreSetMax || !utf8.Valid(raw) {
		return PQC06TestRestoreSetCheck{}, invalid
	}
	var parsed pqc06RestoreSet
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Reports) != len(pqc06RestoreSetStates) {
		return PQC06TestRestoreSetCheck{}, invalid
	}
	reports := make([][]byte, len(parsed.Reports))
	for i, report := range parsed.Reports {
		reports[i] = []byte(report.ReportJSON)
	}
	canonical, result, err := assemblePQC06TestRestoreSet(reports, reference)
	if err != nil || !bytes.Equal(raw, canonical) {
		return PQC06TestRestoreSetCheck{}, invalid
	}
	return result, nil
}

// ReadPQC06TestRestoreSet checks bounded streams; it never opens paths.
func ReadPQC06TestRestoreSet(set, reference io.Reader) (PQC06TestRestoreSetCheck, error) {
	invalid := errors.New("invalid TEST restore set readers")
	if set == nil || reference == nil {
		return PQC06TestRestoreSetCheck{}, invalid
	}
	raw, err := io.ReadAll(io.LimitReader(set, pqc06RestoreSetMax+1))
	if err != nil || len(raw) > pqc06RestoreSetMax {
		return PQC06TestRestoreSetCheck{}, invalid
	}
	ref, err := io.ReadAll(io.LimitReader(reference, pqc06BatchRecordMax+1))
	if err != nil || len(ref) > pqc06BatchRecordMax {
		return PQC06TestRestoreSetCheck{}, invalid
	}
	return CheckPQC06TestRestoreSet(raw, ref)
}
