//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
// This standalone TEST-only tool is not a node, DB client, or signing tool.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
)

const usage = "Usage: pqc06-restore-set check SET.json BATCH-REFERENCE.json | check-summary SET.json BATCH-REFERENCE.json SUMMARY.json"
const setMax = 2 * 1024 * 1024
const referenceMax = 64*16384 + 4096
const summaryMax = 4096

// A bounded local regular file read. Nonblocking open avoids waiting on
// unsupported special files. The caller cannot provide an output path.
func readLocal(path string, limit int64) ([]byte, error) {
	invalid := errors.New("invalid local TEST input")
	if path == "" || limit < 1 {
		return nil, invalid
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > limit {
		return nil, invalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) != before.Size() || int64(len(raw)) > limit {
		return nil, invalid
	}
	after, err := f.Stat()
	if err != nil || !after.Mode().IsRegular() || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return nil, invalid
	}
	return raw, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		if _, err := fmt.Fprintln(stdout, usage); err != nil {
			return 1
		}
		return 0
	}
	checkOnly := len(args) == 3 && args[0] == "check"
	checkSummary := len(args) == 4 && args[0] == "check-summary"
	if !checkOnly && !checkSummary {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	fail := func() int {
		fmt.Fprintln(stderr, "TEST restore set verification incomplete; no verified result.")
		return 1
	}
	raw, err := readLocal(args[1], setMax)
	if err != nil {
		return fail()
	}
	ref, err := readLocal(args[2], referenceMax)
	if err != nil {
		return fail()
	}
	checked, err := pqc05wallet.CheckPQC06TestRestoreSet(raw, ref)
	if err != nil {
		return fail()
	}
	result, err := json.Marshal(checked)
	if err != nil {
		return fail()
	}
	// Produce only one completed canonical summary, never a partial list of
	// comparisons. No output paths, files, or state changes are supported.
	result = append(result, '\n')
	// The stored record cannot substitute for the freshly checked set and
	// separate batch reference. Compare exact canonical bytes, optionally LF.
	if checkSummary {
		stored, err := readLocal(args[3], summaryMax)
		if err != nil || (!bytes.Equal(stored, result) && !bytes.Equal(stored, result[:len(result)-1])) {
			return fail()
		}
	}
	if written, err := io.Copy(stdout, bytes.NewReader(result)); err != nil || written != int64(len(result)) {
		fmt.Fprintln(stderr, "TEST summary output failed; discard incomplete output.")
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
