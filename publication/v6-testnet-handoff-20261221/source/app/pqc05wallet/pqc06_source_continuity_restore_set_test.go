//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"testing/iotest"
)

func TestPQC06SDKPortableRestoreSet(t *testing.T) {
	const dir = "../../clients/pqc06-preview/testdata/continuity-reports/"
	read := func(name string) []byte {
		t.Helper()
		raw, err := os.ReadFile(dir + name)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	set := read("full-run-20261220-restore-set.json")
	ref := read("full-run-20261220-batch.json")
	var fixture pqc06RestoreSet
	if err := json.Unmarshal(set, &fixture); err != nil || len(fixture.Reports) != 6 {
		t.Fatal("invalid stored TEST fixture", err)
	}
	reports := make([][]byte, 6)
	for i, r := range fixture.Reports {
		reports[i] = []byte(r.ReportJSON)
	}
	expected := PQC06TestRestoreSetCheck{
		Schema: "PQC06-TEST-RESTORE-SET-CHECK-V1", Scope: pqc06RestoreSetScope,
		Reports: 6, Pairs: 36, Counts: PQC06TestBatchCounts{Matched: 6, SameVersionDifferent: 6, DifferentVersion: 24},
		Bytes: 57056, SHA256: "7c7c6754cc5e634b29d9924bfd210554e9e109fc6c7e98511f24a896b7261ee9",
		BatchSHA256: "a9d2daf6b0bb1325f4bcca1ce5b0389f86e0843319e0131c61e26743a48cd798",
		Authority:   "NO_AUTHORIZATION", RolloutStatus: "MAINNET_NO_GO",
	}
	failed := func(t *testing.T, got PQC06TestRestoreSetCheck, err error) {
		t.Helper()
		if err == nil || got != (PQC06TestRestoreSetCheck{}) {
			t.Fatal("expected complete rejection without partial result", err)
		}
	}
	t.Run("encode_exact_client_bytes", func(t *testing.T) {
		output, err := EncodePQC06TestRestoreSet(reports, ref)
		if err != nil || !bytes.Equal(output, set) {
			t.Fatal("native portable set differs from client", err)
		}
	})
	t.Run("check_exact_client_summary", func(t *testing.T) {
		got, err := CheckPQC06TestRestoreSet(set, ref)
		if err != nil || got != expected {
			t.Fatal("native summary differs from prior CLI and viewer", err)
		}
		summary, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("PQC06_NATIVE_RESTORE_SET_SUMMARY=%s", summary)
	})
	t.Run("fixed_order", func(t *testing.T) {
		reverse := make([][]byte, len(reports))
		for i := range reports {
			reverse[i] = reports[len(reports)-i-1]
		}
		raw, err := EncodePQC06TestRestoreSet(reverse, ref)
		if err != nil || !bytes.Equal(raw, set) {
			t.Fatal("canonical order not preserved", err)
		}
	})
	t.Run("reference_LF", func(t *testing.T) {
		raw, err := EncodePQC06TestRestoreSet(reports, append(bytes.Clone(ref), '\n'))
		if err != nil || !bytes.Equal(raw, set) {
			t.Fatal("LF compatibility", err)
		}
		got, err := CheckPQC06TestRestoreSet(set, append(bytes.Clone(ref), '\n'))
		if err != nil || got != expected {
			t.Fatal("LF check mismatch", err)
		}
	})
	t.Run("missing_or_duplicate_state", func(t *testing.T) {
		duplicate := append(append([][]byte(nil), reports[:5]...), reports[0])
		for _, items := range [][][]byte{nil, reports[:5], append(append([][]byte(nil), reports...), reports[0]), duplicate} {
			if raw, err := EncodePQC06TestRestoreSet(items, ref); err == nil || raw != nil {
				t.Fatal("incomplete source set accepted")
			}
		}
	})
	t.Run("independent_reference_required", func(t *testing.T) {
		for _, bad := range [][]byte{nil, []byte("{}"), append(bytes.Clone(ref), ' '), bytes.Replace(ref, []byte("\"pairs\":36"), []byte("\"pairs\":35"), 1)} {
			if raw, err := EncodePQC06TestRestoreSet(reports, bad); err == nil || raw != nil {
				t.Fatal("wrong reference accepted")
			}
			got, err := CheckPQC06TestRestoreSet(set, bad)
			failed(t, got, err)
		}
	})
	t.Run("invalid_stored_set", func(t *testing.T) {
		for _, raw := range [][]byte{
			append(bytes.Clone(set), '\n'),
			bytes.Replace(set, []byte("\"schema\":"), []byte("\"schema\":\"other\",\"schema\":"), 1),
			bytes.Replace(set, []byte("\"status\":\"DRAFT\""), []byte("\"status\":\"EXPIRED\""), 1),
			bytes.Replace(set, []byte("\"batchRecordJSON\":\""), []byte("\"batchRecordJSON\":\" "), 1),
			[]byte("{}"), {0xff}, bytes.Repeat([]byte{'x'}, pqc06RestoreSetMax+1),
		} {
			got, err := CheckPQC06TestRestoreSet(raw, ref)
			failed(t, got, err)
		}
	})
	t.Run("bounded_readers", func(t *testing.T) {
		got, err := ReadPQC06TestRestoreSet(bytes.NewReader(set), bytes.NewReader(ref))
		if err != nil || got != expected {
			t.Fatal("reader differs", err)
		}
		got, err = ReadPQC06TestRestoreSet(nil, bytes.NewReader(ref))
		failed(t, got, err)
		got, err = ReadPQC06TestRestoreSet(bytes.NewReader(set), iotest.ErrReader(errors.New("fixture read failure")))
		failed(t, got, err)
		got, err = ReadPQC06TestRestoreSet(bytes.NewReader(bytes.Repeat([]byte{'x'}, pqc06RestoreSetMax+100)), bytes.NewReader(ref))
		failed(t, got, err)
		got, err = ReadPQC06TestRestoreSet(bytes.NewReader(set), bytes.NewReader(bytes.Repeat([]byte{'x'}, pqc06BatchRecordMax+100)))
		failed(t, got, err)
	})
	t.Run("original_fixture_unchanged", func(t *testing.T) {
		// Encoded output must be distinct caller-owned bytes, never a view of
		// existing source buffers or a modified reference.
		raw, err := EncodePQC06TestRestoreSet(reports, ref)
		if err != nil {
			t.Fatal(err)
		}
		raw[0] = 'X'
		if !bytes.Equal(set, read("full-run-20261220-restore-set.json")) || !bytes.Equal(ref, read("full-run-20261220-batch.json")) {
			t.Fatal("input changed")
		}
		for i, report := range reports {
			if string(report) != fixture.Reports[i].ReportJSON {
				t.Fatal("source report changed")
			}
		}
	})
}
