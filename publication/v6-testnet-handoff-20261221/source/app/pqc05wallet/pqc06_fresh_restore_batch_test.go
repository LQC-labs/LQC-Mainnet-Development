//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The fixture contains the exact original JSON strings from six passing
// isolated Go restore tests. The expected batch was produced independently
// by the local client. This test executes the actual native SDK APIs.
func TestPQC06SDKFreshRestoreBatchParity(t *testing.T) {
	const dir = "../../clients/pqc06-preview/testdata/continuity-reports/"
	raw, err := os.ReadFile(dir + "full-run-20261220-reports.json")
	if err != nil {
		t.Fatal(err)
	}
	var reports []struct {
		Case       string `json:"case"`
		ReportJSON string `json:"reportJSON"`
	}
	if err := json.Unmarshal(raw, &reports); err != nil {
		t.Fatal(err)
	}
	expectedCases := []string{"draft", "submitted", "review", "closed", "cancelled", "expired"}
	expectedStatuses := []string{"DRAFT", "SUBMITTED", "IN_REVIEW", "CLOSED_NO_ACTION", "CANCELLED", "EXPIRED"}
	expectedVersions := []int64{1, 2, 3, 4, 4, 4}
	if len(reports) != len(expectedCases) {
		t.Fatal("unexpected source count")
	}
	typed := make([]PQC06TestSourceContinuityReport, len(reports))
	for i, report := range reports {
		t.Run("source/"+expectedCases[i], func(t *testing.T) {
			if report.Case != expectedCases[i] {
				t.Fatal("unexpected source order")
			}
			view, err := DecodePQC06TestSourceContinuityReport([]byte(report.ReportJSON))
			if err != nil {
				t.Fatal(err)
			}
			if string(view.Restored.Core.Request.Status) != expectedStatuses[i] || view.Restored.Core.StorageVersion != expectedVersions[i] {
				t.Fatal("observation mismatch")
			}
			if !reflect.DeepEqual(view.SourceBefore, view.Restored) || !reflect.DeepEqual(view.Reopened, view.Restored) || !reflect.DeepEqual(view.SourceAfter, view.Restored) {
				t.Fatal("restore continuity mismatch")
			}
			typed[i] = view
		})
	}
	if t.Failed() {
		return
	}
	record, err := os.ReadFile(dir + "full-run-20261220-batch.json")
	if err != nil {
		t.Fatal(err)
	}
	var reference PQC06TestBundleBatch
	if err := json.Unmarshal(record, &reference); err != nil {
		t.Fatal(err)
	}
	if len(reference.Rows) != 36 {
		t.Fatal("unexpected reference count")
	}
	pairs := make([]PQC06TestBundlePair, 0, 36)
	for i, left := range reports {
		for j, right := range reports {
			idx := i*len(reports) + j
			t.Run("pair/"+left.Case+"_"+right.Case, func(t *testing.T) {
				bundle, err := EncodePQC06TestReportComparisonBundle([]byte(left.ReportJSON), []byte(right.ReportJSON))
				if err != nil {
					t.Fatal(err)
				}
				comparison, err := ComparePQC06TestSourceContinuityReports(typed[i], typed[j])
				if err != nil {
					t.Fatal(err)
				}
				receipt, err := InspectPQC06TestReportBundle(bundle)
				if err != nil {
					t.Fatal(err)
				}
				sum := sha256.Sum256(bundle)
				if receipt.SHA256 != hex.EncodeToString(sum[:]) || receipt.Bytes != uint64(len(bundle)) {
					t.Fatal("native byte receipt mismatch")
				}
				if !reflect.DeepEqual(receipt.Comparison, comparison) || !reflect.DeepEqual(receipt, reference.Rows[idx].Receipt) {
					t.Fatal("native receipt differs from independent client result")
				}
				receiptJSON, err := json.Marshal(reference.Rows[idx].Receipt)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := CheckPQC06TestReportBundleReceipt(bundle, receiptJSON); err != nil {
					t.Fatal(err)
				}
				pairs = append(pairs, PQC06TestBundlePair{Bundle: bundle, Reference: receiptJSON})
			})
		}
	}
	if t.Failed() {
		return
	}
	t.Run("canonical_batch", func(t *testing.T) {
		got, err := EncodePQC06TestBundleBatch(pairs)
		if err != nil || !bytes.Equal(got, record) {
			t.Fatal("native canonical batch differs from client", err)
		}
		checked, err := CheckPQC06TestBundleBatchRecord(pairs, record)
		if err != nil || checked.Pairs != 36 || checked.Counts != (PQC06TestBatchCounts{Matched: 6, SameVersionDifferent: 6, DifferentVersion: 24}) || !reflect.DeepEqual(checked, reference) {
			t.Fatal("native batch recheck mismatch", err)
		}
		t.Logf("PQC06_FRESH_NATIVE_BATCH_SHA256=%x", sha256.Sum256(got))
	})
	t.Run("last_pair_mismatch", func(t *testing.T) {
		wrong := append([]PQC06TestBundlePair(nil), pairs...)
		wrong[35].Reference = pairs[0].Reference
		got, err := CheckPQC06TestBundleBatch(wrong)
		if err == nil || !reflect.DeepEqual(got, PQC06TestBundleBatch{}) {
			t.Fatal("expected complete rejection and empty result")
		}
		if encoded, err := EncodePQC06TestBundleBatch(wrong); err == nil || encoded != nil {
			t.Fatal("partial encoding returned")
		}
	})
}
