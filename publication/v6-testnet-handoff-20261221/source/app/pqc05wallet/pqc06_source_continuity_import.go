//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"
)

// reportShape defines exact object member names and scalar types for the V1
// display format. A nested reportShape denotes an object, not an array.
type reportShape map[string]any

func pqc06ContinuityImportShape() reportShape {
	request := reportShape{
		"schema": "", "scope": "", "requestId": "", "status": "",
		"revision": json.Number(""), "tick": json.Number(""), "expiryTick": json.Number(""),
		"authority": "", "rolloutStatus": "",
	}
	core := reportShape{
		"scope": "", "storageVersion": json.Number(""), "commitHash": "",
		"request": request, "authority": "", "rolloutStatus": "",
	}
	view := reportShape{
		"core": core, "walletRegistered": false, "walletStorageVersion": json.Number(""),
		"relationship": "",
	}
	diagnostic := reportShape{
		"schema": "", "scope": "", "operation": "", "result": "", "stage": "",
		"storageVersion": json.Number(""), "commitHash": "", "authority": "", "rolloutStatus": "",
	}
	return reportShape{
		"schema": "", "scope": "", "sourceBefore": view, "restored": view,
		"reopened": view, "sourceAfter": view, "restoreDiagnostic": diagnostic,
		"reopenDiagnostic": diagnostic, "consistency": "", "authority": "", "rolloutStatus": "",
	}
}

// validatePQC06ReportObject checks presence, uniqueness and exact case before
// struct decoding, which would otherwise accept absent or null zero values.
// The caller bounds the total bytes and the schema bounds recursion depth.
func validatePQC06ReportObject(d *json.Decoder, shape reportShape) bool {
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool, len(shape))
	for d.More() {
		keyToken, err := d.Token()
		key, ok := keyToken.(string)
		expected, known := shape[key]
		if err != nil || !ok || !known || seen[key] {
			return false
		}
		seen[key] = true
		if child, nested := expected.(reportShape); nested {
			if !validatePQC06ReportObject(d, child) {
				return false
			}
			continue
		}
		v, err := d.Token()
		if err != nil {
			return false
		}
		switch expected.(type) {
		case string:
			if _, ok := v.(string); !ok {
				return false
			}
		case bool:
			if _, ok := v.(bool); !ok {
				return false
			}
		case json.Number:
			if _, ok := v.(json.Number); !ok {
				return false
			}
		default:
			return false
		}
	}
	end, err := d.Token()
	return err == nil && end == json.Delim('}') && len(seen) == len(shape)
}

// DecodePQC06TestSourceContinuityReport reads only the supplied V1 display
// bytes. It requires the exact schema and matching modeled TEST observations.
// Numbers must be representable by their Go integer fields. It does not verify
// provenance, read a database, or authorize any action.
func DecodePQC06TestSourceContinuityReport(raw []byte) (PQC06TestSourceContinuityReport, error) {
	invalid := errors.New("invalid TEST source continuity report input")
	if len(raw) == 0 || len(raw) > pqc06ContinuityMaxBytes || !utf8.Valid(raw) {
		return PQC06TestSourceContinuityReport{}, invalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if !validatePQC06ReportObject(decoder, pqc06ContinuityImportShape()) {
		return PQC06TestSourceContinuityReport{}, invalid
	}
	if _, err := decoder.Token(); err != io.EOF {
		return PQC06TestSourceContinuityReport{}, invalid
	}
	var report PQC06TestSourceContinuityReport
	if err := json.Unmarshal(raw, &report); err != nil || !report.valid() {
		return PQC06TestSourceContinuityReport{}, invalid
	}
	return report, nil
}

// ReadPQC06TestSourceContinuityReport reads at most the byte limit plus one
// byte, from a caller-owned reader. It opens no paths and returns no partial
// report when reading or validation fails.
func ReadPQC06TestSourceContinuityReport(reader io.Reader) (PQC06TestSourceContinuityReport, error) {
	if reader == nil {
		return PQC06TestSourceContinuityReport{}, errors.New("TEST report reader required")
	}
	raw, err := io.ReadAll(io.LimitReader(reader, pqc06ContinuityMaxBytes+1))
	if err != nil {
		return PQC06TestSourceContinuityReport{}, err
	}
	return DecodePQC06TestSourceContinuityReport(raw)
}
