//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func loadBatchFixture(t testing.TB) (map[string][]PQC06TestBundlePair, map[string]string) {
	t.Helper()
	_, inputs := loadReceiptFixtures(t)
	const dir = "../../clients/pqc06-preview/testdata/continuity-reports/"
	raw, err := os.ReadFile(dir + "sdk-generated-file-receipts.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Test    string          `json:"test"`
		Receipt json.RawMessage `json:"receipt"`
	}
	if err = json.Unmarshal(raw, &rows); err != nil || len(rows) != 72 {
		t.Fatal(err, len(rows))
	}
	all := make([]PQC06TestBundlePair, 0, 72)
	groups := map[string][]PQC06TestBundlePair{}
	for _, r := range rows {
		_, key, ok := strings.Cut(r.Test, "/")
		if !ok {
			t.Fatal("test label")
		}
		kind, _, ok := strings.Cut(key, "/")
		if !ok {
			t.Fatal("dataset")
		}
		bundle, ok := inputs[key]
		if !ok {
			t.Fatal("missing bundle", key)
		}
		pair := PQC06TestBundlePair{Bundle: []byte(bundle), Reference: r.Receipt}
		groups[kind] = append(groups[kind], pair)
		all = append(all, pair)
	}
	groups["one"] = all[:1]
	groups["max"] = all[:64]
	raw, err = os.ReadFile(dir + "sdk-generated-batch-records.json")
	if err != nil {
		t.Fatal(err)
	}
	var records map[string]string
	if err = json.Unmarshal(raw, &records); err != nil || len(records) != 4 {
		t.Fatal(err, len(records))
	}
	return groups, records
}
func TestPQC06SDKBatchCrossLanguage(t *testing.T) {
	groups, records := loadBatchFixture(t)
	for _, name := range []string{"client", "go", "one", "max"} {
		t.Run(name, func(t *testing.T) {
			pairs := groups[name]
			encoded, err := EncodePQC06TestBundleBatch(pairs)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(encoded, []byte(records[name])) {
				t.Fatal("canonical record differs from prior CLI")
			}
			checked, err := CheckPQC06TestBundleBatchRecord(pairs, encoded)
			if err != nil {
				t.Fatal(err)
			}
			if checked.Pairs != len(pairs) || len(checked.Rows) != len(pairs) || checked.Counts.Matched+checked.Counts.SameVersionDifferent+checked.Counts.DifferentVersion != uint64(len(pairs)) {
				t.Fatal("batch counts")
			}
			for i, row := range checked.Rows {
				if row.Index != i+1 || row.Receipt.Bytes != uint64(len(pairs[i].Bundle)) {
					t.Fatal("row mismatch")
				}
			}
			lf, err := CheckPQC06TestBundleBatchRecord(pairs, append(append([]byte{}, encoded...), '\n'))
			if err != nil || !reflect.DeepEqual(lf, checked) {
				t.Fatal("LF mismatch", err)
			}
			t.Logf("PQC06_SDK_BATCH=%s", encoded)
		})
	}
}
func TestPQC06SDKBatchRejection(t *testing.T) {
	groups, records := loadBatchFixture(t)
	pairs := groups["max"]
	bad := append([]PQC06TestBundlePair{}, pairs...)
	bad[len(bad)-1].Reference = []byte("{}")
	over := append(append([]PQC06TestBundlePair{}, pairs...), pairs[0])
	for name, p := range map[string][]PQC06TestBundlePair{"empty": nil, "over": over, "late_invalid": bad} {
		t.Run(name, func(t *testing.T) {
			if got, err := CheckPQC06TestBundleBatch(p); err == nil || !reflect.DeepEqual(got, PQC06TestBundleBatch{}) {
				t.Fatal("partial or invalid result")
			}
			if raw, err := EncodePQC06TestBundleBatch(p); err == nil || raw != nil {
				t.Fatal("partial encoding")
			}
		})
	}
	reordered := append([]PQC06TestBundlePair{}, pairs...)
	reordered[0], reordered[1] = reordered[1], reordered[0]
	record := []byte(records["max"])
	for _, check := range []struct {
		name string
		p    []PQC06TestBundlePair
		r    []byte
	}{
		{"wrong_count", pairs[:1], record}, {"reordered", reordered, record}, {"late_invalid", bad, record}, {"empty", pairs, nil}, {"extra_whitespace", pairs, append(append([]byte{}, record...), ' ')}, {"wrong_record", pairs, []byte("{}")}, {"oversize", pairs, make([]byte, pqc06BatchRecordMax+1)},
	} {
		t.Run(check.name, func(t *testing.T) {
			if got, err := CheckPQC06TestBundleBatchRecord(check.p, check.r); err == nil || !reflect.DeepEqual(got, PQC06TestBundleBatch{}) {
				t.Fatal("invalid record accepted")
			}
		})
	}
}

// BenchmarkPQC06SDKBatchRecord measures only local TEST fixture encoding and
// saved-record verification. No live database, process or network operations.
func BenchmarkPQC06SDKBatchRecord(b *testing.B) {
	groups, records := loadBatchFixture(b)
	for _, name := range []string{"one", "client", "max"} {
		pairs, reference := groups[name], []byte(records[name])
		b.Run(name+"/encode", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				raw, err := EncodePQC06TestBundleBatch(pairs)
				if err != nil || !bytes.Equal(raw, reference) {
					b.Fatal("canonical batch mismatch", err)
				}
			}
		})
		b.Run(name+"/recheck", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r, err := CheckPQC06TestBundleBatchRecord(pairs, reference)
				if err != nil || r.Pairs != len(pairs) {
					b.Fatal("batch recheck mismatch", err)
				}
			}
		})
	}
}
