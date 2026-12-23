//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

const pqc06BatchMaxPairs = 64
const pqc06BatchRecordMax = pqc06BatchMaxPairs*pqc06ContinuityMaxBytes + 4096

// PQC06TestBundlePair carries explicit caller-owned local TEST bytes only.
type PQC06TestBundlePair struct {
	Bundle    []byte
	Reference []byte
}

type PQC06TestBatchCounts struct {
	Matched              uint64 `json:"matched"`
	SameVersionDifferent uint64 `json:"same-version-different"`
	DifferentVersion     uint64 `json:"different-version"`
}

type PQC06TestBatchRow struct {
	Index   int                        `json:"index"`
	Receipt PQC06TestBundleFileReceipt `json:"receipt"`
}

// PQC06TestBundleBatch is an ordered correspondence summary, not chain history,
// provenance, a signature, or authority to change any state.
type PQC06TestBundleBatch struct {
	Schema        string               `json:"schema"`
	Scope         string               `json:"scope"`
	Pairs         int                  `json:"pairs"`
	TotalBytes    uint64               `json:"totalBytes"`
	Counts        PQC06TestBatchCounts `json:"counts"`
	Rows          []PQC06TestBatchRow  `json:"rows"`
	Authority     string               `json:"authority"`
	RolloutStatus string               `json:"rolloutStatus"`
}

// CheckPQC06TestBundleBatch validates 1..64 explicit pairs independently. It
// returns no partial summary if any pair fails, and does not read or write paths.
func CheckPQC06TestBundleBatch(pairs []PQC06TestBundlePair) (PQC06TestBundleBatch, error) {
	if len(pairs) < 1 || len(pairs) > pqc06BatchMaxPairs {
		return PQC06TestBundleBatch{}, errors.New("provide 1 to 64 TEST file pairs")
	}
	result := PQC06TestBundleBatch{Schema: "PQC06-TEST-BUNDLE-BATCH-V1", Scope: "PQC06-SUPPLIED-LOCAL-TEST-FILE-PAIRS-NOT-A-CHAIN", Pairs: len(pairs), Rows: make([]PQC06TestBatchRow, 0, len(pairs)), Authority: pqc06fixture.Authority, RolloutStatus: pqc06fixture.RolloutStatus}
	for i, pair := range pairs {
		receipt, err := CheckPQC06TestReportBundleReceipt(pair.Bundle, pair.Reference)
		if err != nil {
			return PQC06TestBundleBatch{}, err
		}
		switch receipt.Comparison.Kind {
		case "matched":
			result.Counts.Matched++
		case "same-version-different":
			result.Counts.SameVersionDifferent++
		case "different-version":
			result.Counts.DifferentVersion++
		default:
			return PQC06TestBundleBatch{}, errors.New("unsupported TEST comparison kind")
		}
		result.TotalBytes += receipt.Bytes
		result.Rows = append(result.Rows, PQC06TestBatchRow{Index: i + 1, Receipt: receipt})
	}
	return result, nil
}

// EncodePQC06TestBundleBatch creates the same canonical summary as the local
// client CLI. The caller is responsible for storage; no paths are accepted.
func EncodePQC06TestBundleBatch(pairs []PQC06TestBundlePair) ([]byte, error) {
	result, err := CheckPQC06TestBundleBatch(pairs)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	if len(raw) > pqc06BatchRecordMax {
		return nil, errors.New("TEST batch record too large")
	}
	return raw, nil
}

// CheckPQC06TestBundleBatchRecord recomputes all pairs before comparing the
// supplied exact canonical summary (or that summary with one final LF).
func CheckPQC06TestBundleBatchRecord(pairs []PQC06TestBundlePair, record []byte) (PQC06TestBundleBatch, error) {
	if len(record) < 1 || len(record) > pqc06BatchRecordMax {
		return PQC06TestBundleBatch{}, errors.New("invalid TEST batch record length")
	}
	result, err := CheckPQC06TestBundleBatch(pairs)
	if err != nil {
		return PQC06TestBundleBatch{}, err
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return PQC06TestBundleBatch{}, err
	}
	if !bytes.Equal(record, raw) && !(len(record) == len(raw)+1 && record[len(record)-1] == '\n' && bytes.Equal(record[:len(raw)], raw)) {
		return PQC06TestBundleBatch{}, errors.New("TEST batch record mismatch")
	}
	return result, nil
}
