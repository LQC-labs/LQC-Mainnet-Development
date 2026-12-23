//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPQC06SDKBundleExportAllPairs(t *testing.T) {
	for _, row := range loadPQC06ClientBundles(t) {
		t.Run(row.LeftCase+"_"+row.RightCase, func(t *testing.T) {
			var fixture pqc06ComparisonBundle
			if err := json.Unmarshal([]byte(row.Bundle), &fixture); err != nil {
				t.Fatal(err)
			}
			left, right := []byte(fixture.LeftReportJSON), []byte(fixture.RightReportJSON)
			raw, err := EncodePQC06TestReportComparisonBundle(left, right)
			if err != nil {
				t.Fatal(err)
			}
			repeated, err := EncodePQC06TestReportComparisonBundle(left, right)
			if err != nil || !bytes.Equal(raw, repeated) {
				t.Fatal("nondeterministic export", err)
			}
			var exported pqc06ComparisonBundle
			if err := json.Unmarshal(raw, &exported); err != nil {
				t.Fatal(err)
			}
			if exported.LeftReportJSON != fixture.LeftReportJSON || exported.RightReportJSON != fixture.RightReportJSON {
				t.Fatal("source report text changed")
			}
			got, err := DecodePQC06TestReportComparisonBundle(raw)
			if err != nil || got != row.Expected {
				t.Fatalf("round trip: %+v %v", got, err)
			}
			got, err = ReadPQC06TestReportComparisonBundle(bytes.NewReader(raw))
			if err != nil || got != row.Expected {
				t.Fatalf("reader: %+v %v", got, err)
			}
			t.Logf("PQC06_BUNDLE_ENCODED=%s", raw)
		})
	}
}

func TestPQC06SDKBundleExportLimits(t *testing.T) {
	var b pqc06ComparisonBundle
	if err := json.Unmarshal([]byte(loadPQC06ClientBundles(t)[0].Bundle), &b); err != nil {
		t.Fatal(err)
	}
	left := b.LeftReportJSON + strings.Repeat("\n", pqc06ContinuityMaxBytes-len(b.LeftReportJSON))
	right := b.RightReportJSON + strings.Repeat("\t", pqc06ContinuityMaxBytes-len(b.RightReportJSON))
	raw, err := EncodePQC06TestReportComparisonBundle([]byte(left), []byte(right))
	if err != nil || len(raw) > pqc06BundleMaxBytes {
		t.Fatalf("exact limits: %d %v", len(raw), err)
	}
	var exported pqc06ComparisonBundle
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatal(err)
	}
	if exported.LeftReportJSON != left || exported.RightReportJSON != right {
		t.Fatal("whitespace not preserved")
	}
	if _, err := DecodePQC06TestReportComparisonBundle(raw); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, left, right string }{
		{"missing_left", "", right},
		{"missing_right", left, ""},
		{"non_object", "[]", right},
		{"unfinished", "{", right},
		{"left_size", left + " ", right},
		{"right_size", left, right + " "},
		{"encoding", string([]byte{0xff}), right},
	}
	for _, x := range cases {
		t.Run(x.name, func(t *testing.T) {
			got, err := EncodePQC06TestReportComparisonBundle([]byte(x.left), []byte(x.right))
			if got != nil || err == nil {
				t.Fatal("expected no partial output")
			}
		})
	}
}
