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
	"strings"
	"testing"
)

type receiptFixture struct {
	Dataset string `json:"dataset"`
	Pair    string `json:"pair"`
	Receipt string `json:"receipt"`
}

func loadReceiptFixtures(t testing.TB) ([]receiptFixture, map[string]string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/pqc06-js-bundle-receipts.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []receiptFixture
	if err = json.Unmarshal(raw, &rows); err != nil || len(rows) != 72 {
		t.Fatalf("receipt fixtures %d %v", len(rows), err)
	}
	inputs := map[string]string{}
	for _, r := range loadPQC06ClientBundles(t) {
		inputs["client/"+r.LeftCase+"_"+r.RightCase] = r.Bundle
	}
	raw, err = os.ReadFile("../../clients/pqc06-preview/testdata/continuity-reports/sdk-generated-comparison-bundles.json")
	if err != nil {
		t.Fatal(err)
	}
	var goRows []struct {
		Test   string `json:"test"`
		Bundle string `json:"bundle"`
	}
	if err = json.Unmarshal(raw, &goRows); err != nil || len(goRows) != 36 {
		t.Fatalf("Go bundle fixtures %d %v", len(goRows), err)
	}
	for _, r := range goRows {
		inputs["go/"+r.Test[strings.LastIndex(r.Test, "/")+1:]] = r.Bundle
	}
	if len(inputs) != 72 {
		t.Fatal("input count")
	}
	return rows, inputs
}
func TestPQC06SDKReceiptCrossLanguage(t *testing.T) {
	rows, inputs := loadReceiptFixtures(t)
	for _, row := range rows {
		name := row.Dataset + "/" + row.Pair
		t.Run(name, func(t *testing.T) {
			raw, ok := inputs[name]
			if !ok {
				t.Fatal("missing input")
			}
			delete(inputs, name)
			checked, err := CheckPQC06TestReportBundleReceipt([]byte(raw), []byte(row.Receipt))
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256([]byte(raw))
			if checked.SHA256 != hex.EncodeToString(sum[:]) || checked.Bytes != uint64(len(raw)) {
				t.Fatal("file fingerprint mismatch")
			}
			actual, err := InspectPQC06TestReportBundle([]byte(raw))
			if err != nil || actual != checked {
				t.Fatal("inspect differs", err)
			}
			data, err := json.Marshal(actual)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("PQC06_SDK_RECEIPT=%s", data)
			changed := []byte(raw + "\n")
			recomputed, err := InspectPQC06TestReportBundle(changed)
			if err != nil || recomputed.Comparison != checked.Comparison || recomputed.SHA256 == checked.SHA256 {
				t.Fatal("whitespace comparison", err)
			}
			if r, err := CheckPQC06TestReportBundleReceipt(changed, []byte(row.Receipt)); err == nil || r != (PQC06TestBundleFileReceipt{}) {
				t.Fatal("changed bytes accepted")
			}
		})
	}
	if len(inputs) != 0 {
		t.Fatal("uncovered inputs")
	}
}
func TestPQC06SDKReceiptBounds(t *testing.T) {
	rows, inputs := loadReceiptFixtures(t)
	row := rows[0]
	raw := []byte(inputs[row.Dataset+"/"+row.Pair])
	ref := []byte(row.Receipt)
	exact := append(append([]byte{}, ref...), bytes.Repeat([]byte(" "), pqc06ContinuityMaxBytes-len(ref))...)
	if _, err := CheckPQC06TestReportBundleReceipt(raw, exact); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][]byte{
		"empty": nil, "trailing": append(append([]byte{}, ref...), []byte("{}")...),
		"oversize": append(exact, ' '), "invalid_utf8": append([]byte{0xff}, ref...),
		"duplicate":  bytes.Replace(ref, []byte(`"schema":`), []byte(`"schema":"OTHER","schema":`), 1),
		"extra":      bytes.Replace(ref, []byte(`"schema":`), []byte(`"other":false,"schema":`), 1),
		"authority":  bytes.ReplaceAll(ref, []byte("NO_AUTHORIZATION"), []byte("OTHER")),
		"rollout":    bytes.ReplaceAll(ref, []byte("MAINNET_NO_GO"), []byte("OTHER")),
		"fractional": bytes.Replace(ref, []byte(`"revision":0`), []byte(`"revision":0.0`), 1),
		"bom":        append([]byte{0xef, 0xbb, 0xbf}, ref...),
		"digest":     bytes.Replace(ref, []byte(`"sha256":"`), []byte(`"sha256":"0`), 1),
	} {
		t.Run(name, func(t *testing.T) {
			if bytes.Equal(ref, bad) {
				t.Fatal("unchanged test")
			}
			if got, err := CheckPQC06TestReportBundleReceipt(raw, bad); err == nil || got != (PQC06TestBundleFileReceipt{}) {
				t.Fatalf("invalid reference accepted: %v %v", got, err)
			}
		})
	}
	if got, err := InspectPQC06TestReportBundle([]byte("{}")); err == nil || got != (PQC06TestBundleFileReceipt{}) {
		t.Fatal("invalid report receipt")
	}
}
