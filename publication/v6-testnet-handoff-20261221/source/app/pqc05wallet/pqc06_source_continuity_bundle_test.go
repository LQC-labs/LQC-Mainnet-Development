//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

type pqc06ClientBundleFixture struct {
	LeftCase  string                    `json:"leftCase"`
	RightCase string                    `json:"rightCase"`
	Bundle    string                    `json:"bundle"`
	Expected  PQC06TestReportComparison `json:"expected"`
}

func loadPQC06ClientBundles(t testing.TB) []pqc06ClientBundleFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/pqc06-client-comparison-bundles.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []pqc06ClientBundleFixture
	if err = json.Unmarshal(raw, &rows); err != nil || len(rows) != 36 {
		t.Fatalf("bundle fixtures: %d, %v", len(rows), err)
	}
	return rows
}

func TestPQC06ClientBundleAllPairs(t *testing.T) {
	for _, row := range loadPQC06ClientBundles(t) {
		t.Run(row.LeftCase+"_"+row.RightCase, func(t *testing.T) {
			actual, err := DecodePQC06TestReportComparisonBundle([]byte(row.Bundle))
			if err != nil || actual != row.Expected {
				t.Fatalf("decode: %+v %v", actual, err)
			}
			again, err := ReadPQC06TestReportComparisonBundle(strings.NewReader(row.Bundle))
			if err != nil || again != actual {
				t.Fatalf("reader: %+v %v", again, err)
			}
			data, err := json.Marshal(actual)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("PQC06_BUNDLE_COMPARED=%s", data)
		})
	}
}

func TestPQC06ClientBundleInvalid(t *testing.T) {
	rows := loadPQC06ClientBundles(t)
	raw := []byte(rows[1].Bundle)
	var b pqc06ComparisonBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	makeBundle := func(mutate func(*pqc06ComparisonBundle)) []byte {
		t.Helper()
		other := b
		mutate(&other)
		v, err := json.Marshal(other)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := map[string][]byte{
		"schema":           makeBundle(func(x *pqc06ComparisonBundle) { x.Schema = "OTHER" }),
		"scope":            makeBundle(func(x *pqc06ComparisonBundle) { x.Scope = "OTHER" }),
		"authority":        makeBundle(func(x *pqc06ComparisonBundle) { x.Authority = "OTHER" }),
		"rollout":          makeBundle(func(x *pqc06ComparisonBundle) { x.RolloutStatus = "OTHER" }),
		"missing_outer":    bytes.Replace(raw, []byte(`"authority":"NO_AUTHORIZATION",`), nil, 1),
		"duplicate_outer":  bytes.Replace(raw, []byte(`"schema":`), []byte(`"schema":"OTHER","schema":`), 1),
		"unknown_outer":    bytes.Replace(raw, []byte(`"schema":`), []byte(`"extra":true,"schema":`), 1),
		"wrong_outer_type": bytes.Replace(raw, []byte(`"authority":"NO_AUTHORIZATION"`), []byte(`"authority":false`), 1),
		"malformed":        []byte("{"), "null": []byte("null"), "array": []byte("[]"), "empty": nil,
		"trailing": append(append([]byte{}, raw...), []byte("{}")...),
		"bom":      append([]byte{0xef, 0xbb, 0xbf}, raw...), "utf8": append([]byte{0xff}, raw...),
		"oversize":       append(append([]byte{}, raw...), bytes.Repeat([]byte(" "), pqc06BundleMaxBytes)...),
		"missing_left":   makeBundle(func(x *pqc06ComparisonBundle) { x.LeftReportJSON = "" }),
		"wrong_right":    makeBundle(func(x *pqc06ComparisonBundle) { x.RightReportJSON = x.LeftReportJSON }),
		"oversize_inner": makeBundle(func(x *pqc06ComparisonBundle) { x.LeftReportJSON += strings.Repeat(" ", pqc06ContinuityMaxBytes) }),
		"inner_duplicate": makeBundle(func(x *pqc06ComparisonBundle) {
			x.LeftReportJSON = strings.Replace(x.LeftReportJSON, `"revision":0`, `"revision":0,"revision":0`, 1)
		}),
		"inner_fractional": makeBundle(func(x *pqc06ComparisonBundle) {
			x.LeftReportJSON = strings.Replace(x.LeftReportJSON, `"revision":0`, `"revision":0.0`, 1)
		}),
		"claim_fractional": makeBundle(func(x *pqc06ComparisonBundle) {
			x.ComparisonJSON = strings.Replace(x.ComparisonJSON, `"revision":0`, `"revision":0.0`, 1)
		}),
		"claim_exponent": makeBundle(func(x *pqc06ComparisonBundle) {
			x.ComparisonJSON = strings.Replace(x.ComparisonJSON, `"revision":0`, `"revision":0e0`, 1)
		}),
		"claim_negative_zero": makeBundle(func(x *pqc06ComparisonBundle) {
			x.ComparisonJSON = strings.Replace(x.ComparisonJSON, `"revision":0`, `"revision":-0`, 1)
		}),
		"claim_duplicate": makeBundle(func(x *pqc06ComparisonBundle) {
			x.ComparisonJSON = strings.Replace(x.ComparisonJSON, `"revision":0`, `"revision":0,"revision":0`, 1)
		}),
		"claim_null": makeBundle(func(x *pqc06ComparisonBundle) {
			x.ComparisonJSON = strings.Replace(x.ComparisonJSON, `"revision":0`, `"revision":null`, 1)
		}),
		"claim_unknown": makeBundle(func(x *pqc06ComparisonBundle) {
			x.ComparisonJSON = strings.Replace(x.ComparisonJSON, `"revision":0`, `"revision":0,"extra":false`, 1)
		}),
		"claim_disagreement": makeBundle(func(x *pqc06ComparisonBundle) {
			x.ComparisonJSON = strings.Replace(x.ComparisonJSON, `"hashEqual":false`, `"hashEqual":true`, 1)
		}),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if bytes.Equal(input, raw) {
				t.Fatal("fixture mutation unchanged")
			}
			got, err := DecodePQC06TestReportComparisonBundle(input)
			if err == nil || got != (PQC06TestReportComparison{}) {
				t.Fatalf("expected no partial result: %+v %v", got, err)
			}
		})
	}
}

type pqc06BundleErrorReader struct{}

func (pqc06BundleErrorReader) Read([]byte) (int, error) { return 0, errors.New("fixture reader error") }

func TestPQC06ClientBundleReaderBounds(t *testing.T) {
	row := loadPQC06ClientBundles(t)[0]
	text := row.Bundle + strings.Repeat(" ", pqc06BundleMaxBytes-len(row.Bundle))
	got, err := ReadPQC06TestReportComparisonBundle(strings.NewReader(text))
	if err != nil || got != row.Expected {
		t.Fatalf("exact bound: %+v %v", got, err)
	}
	source := strings.NewReader(text + strings.Repeat(" ", 10))
	got, err = ReadPQC06TestReportComparisonBundle(source)
	if err == nil || got != (PQC06TestReportComparison{}) || source.Len() != 9 {
		t.Fatalf("bounded read: %d %+v %v", source.Len(), got, err)
	}
	for _, reader := range []io.Reader{nil, pqc06BundleErrorReader{}} {
		got, err = ReadPQC06TestReportComparisonBundle(reader)
		if err == nil || got != (PQC06TestReportComparison{}) {
			t.Fatalf("reader error: %+v %v", got, err)
		}
	}
}
