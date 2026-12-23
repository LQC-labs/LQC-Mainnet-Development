//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const fixtures = "../../clients/pqc06-preview/testdata/continuity-reports/"
const setPath = fixtures + "full-run-20261220-restore-set.json"
const refPath = fixtures + "full-run-20261220-batch.json"

func readTest(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func runTest(args ...string) (int, string, string) {
	var out, err bytes.Buffer
	code := run(args, &out, &err)
	return code, out.String(), err.String()
}

func TestNativeRestoreCLI(t *testing.T) {
	beforeSet, beforeRef := readTest(t, setPath), readTest(t, refPath)
	t.Run("actual_fixture", func(t *testing.T) {
		code, out, diagnostic := runTest("check", setPath, refPath)
		if code != 0 || diagnostic != "" {
			t.Fatal(code, diagnostic)
		}
		var summary struct {
			Reports       int    `json:"reports"`
			Pairs         int    `json:"pairs"`
			Bytes         int    `json:"bytes"`
			SHA256        string `json:"sha256"`
			BatchSHA256   string `json:"batchSHA256"`
			Authority     string `json:"authority"`
			RolloutStatus string `json:"rolloutStatus"`
		}
		if err := json.Unmarshal([]byte(out), &summary); err != nil ||
			summary.Reports != 6 || summary.Pairs != 36 || summary.Bytes != len(beforeSet) ||
			summary.SHA256 != "7c7c6754cc5e634b29d9924bfd210554e9e109fc6c7e98511f24a896b7261ee9" ||
			summary.BatchSHA256 != "a9d2daf6b0bb1325f4bcca1ce5b0389f86e0843319e0131c61e26743a48cd798" ||
			summary.Authority != "NO_AUTHORIZATION" || summary.RolloutStatus != "MAINNET_NO_GO" {
			t.Fatal("unexpected summary", err)
		}
		if code2, out2, _ := runTest("check", setPath, refPath); code2 != 0 || out2 != out {
			t.Fatal("repeat differs")
		}
		t.Logf("PQC06_NATIVE_RESTORE_CLI_SUMMARY=%s", strings.TrimSuffix(out, "\n"))
	})
	t.Run("usage_only", func(t *testing.T) {
		for _, args := range [][]string{nil, {"check"}, {"save", setPath, refPath}, {"start"}, {"check", setPath, refPath, "extra"}, {"check-summary", setPath, refPath}, {"check-summary", setPath, refPath, "summary", "extra"}} {
			code, out, err := runTest(args...)
			if code != 2 || out != "" || !strings.Contains(err, usage) {
				t.Fatal("invalid arguments accepted")
			}
		}
		code, out, err := runTest("--help")
		if code != 0 || out != usage+"\n" || err != "" {
			t.Fatal("invalid help")
		}
	})
	t.Run("missing_and_wrong_inputs", func(t *testing.T) {
		root := t.TempDir()
		bad := filepath.Join(root, "wrong.json")
		if err := os.WriteFile(bad, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{
			{"check", filepath.Join(root, "missing"), refPath},
			{"check", setPath, bad},
			{"check", bad, refPath},
			{"check", setPath, setPath},
			{"check", root, refPath},
		} {
			code, out, diagnostic := runTest(args...)
			if code != 1 || out != "" || diagnostic == "" || strings.Contains(diagnostic, root) {
				t.Fatal("unexpected result or path disclosure")
			}
		}
		if string(readTest(t, bad)) != "{}" {
			t.Fatal("input changed")
		}
	})
	t.Run("bounded_regular_input", func(t *testing.T) {
		root := t.TempDir()
		empty := filepath.Join(root, "empty")
		large := filepath.Join(root, "large")
		fifo := filepath.Join(root, "fifo")
		if err := os.WriteFile(empty, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(large, bytes.Repeat([]byte{'x'}, setMax+1), 0600); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(fifo, 0600); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{empty, large, fifo, root} {
			if data, err := readLocal(path, setMax); err == nil || data != nil {
				t.Fatal("unsupported input accepted")
			}
			code, out, _ := runTest("check", path, refPath)
			if code != 1 || out != "" {
				t.Fatal("unexpected partial result")
			}
		}
	})
	t.Run("inputs_preserved", func(t *testing.T) {
		if !bytes.Equal(beforeSet, readTest(t, setPath)) || !bytes.Equal(beforeRef, readTest(t, refPath)) {
			t.Fatal("fixture changed")
		}
	})
	t.Run("writer_failure", func(t *testing.T) {
		var diagnostic bytes.Buffer
		if code := run([]string{"check", setPath, refPath}, failedWriter{}, &diagnostic); code != 1 || !strings.Contains(diagnostic.String(), "discard incomplete output") {
			t.Fatal("output failure not reported")
		}
	})
}

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, errors.New("TEST writer unavailable") }

func TestNativeRestoreCLISummary(t *testing.T) {
	beforeSet, beforeRef := readTest(t, setPath), readTest(t, refPath)
	code, expected, diagnostic := runTest("check", setPath, refPath)
	if code != 0 || diagnostic != "" || !strings.HasSuffix(expected, "\n") {
		t.Fatal("canonical summary unavailable")
	}
	root := t.TempDir()
	path := filepath.Join(root, "summary.json")
	write := func(t *testing.T, raw []byte) {
		t.Helper()
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("canonical_and_stdout", func(t *testing.T) {
		for _, raw := range []string{strings.TrimSuffix(expected, "\n"), expected} {
			write(t, []byte(raw))
			code, out, err := runTest("check-summary", setPath, refPath, path)
			if code != 0 || out != expected || err != "" || string(readTest(t, path)) != raw {
				t.Fatal("valid saved summary not matched")
			}
		}
	})
	t.Run("mismatch_and_malformed", func(t *testing.T) {
		canonical := strings.TrimSuffix(expected, "\n")
		for _, raw := range [][]byte{
			[]byte("{}"), []byte(canonical + " "), []byte(expected + "\n"),
			append([]byte{0xef, 0xbb, 0xbf}, []byte(expected)...), {0xff},
			bytes.Repeat([]byte{'x'}, summaryMax+1),
			[]byte(strings.Replace(canonical, "MAINNET_NO_GO", "OTHER", 1)),
			[]byte(strings.Replace(canonical, "57056", "1", 1)),
			[]byte(strings.Replace(canonical, "\"schema\":", "\"schema\":\"other\",\"schema\":", 1)),
		} {
			write(t, raw)
			code, out, err := runTest("check-summary", setPath, refPath, path)
			if code != 1 || out != "" || err == "" || !bytes.Equal(raw, readTest(t, path)) {
				t.Fatal("mismatched record accepted or modified")
			}
		}
	})
	t.Run("all_three_files_required", func(t *testing.T) {
		write(t, []byte(expected))
		bad := filepath.Join(root, "bad.json")
		if err := os.WriteFile(bad, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		missing := filepath.Join(root, "missing")
		for _, args := range [][]string{
			{"check-summary", missing, refPath, path},
			{"check-summary", setPath, missing, path},
			{"check-summary", setPath, refPath, missing},
			{"check-summary", bad, refPath, path},
			{"check-summary", setPath, bad, path},
			{"check-summary", setPath, refPath, root},
		} {
			code, out, diagnostic := runTest(args...)
			if code != 1 || out != "" || diagnostic == "" || strings.Contains(diagnostic, root) {
				t.Fatal("missing or invalid input did not fail")
			}
		}
	})
	t.Run("inputs_preserved", func(t *testing.T) {
		if !bytes.Equal(beforeSet, readTest(t, setPath)) || !bytes.Equal(beforeRef, readTest(t, refPath)) || string(readTest(t, path)) != expected {
			t.Fatal("input file changed")
		}
	})
}
