//go:build pqc05cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

// TestDBWalletObservation is a sanitized, read-only view of a real Core TEST
// DB query. It deliberately omits account identifiers and public key bytes.
type TestDBWalletObservation struct {
	Scope                string `json:"scope"`
	RolloutStatus        string `json:"rolloutStatus"`
	StorageVersion       int64  `json:"storageVersion"`
	Registered           bool   `json:"registered"`
	KeyVersion           uint64 `json:"keyVersion"`
	RegistrationSequence uint64 `json:"registrationSequence"`
	PublicKeySHA256      string `json:"publicKeySha256"`
	Disposition          string `json:"disposition"`
}

// NewTestDBWalletObservation converts an existing SDK query result to a
// client-safe JSON record without exposing wallet identity or key material.
func NewTestDBWalletObservation(state WalletKeyState) (TestDBWalletObservation, error) {
	if state.Height < 1 {
		return TestDBWalletObservation{}, errors.New("committed TEST storage version required")
	}
	out := TestDBWalletObservation{Scope: "PQC06-CORE-TEST-DB-WALLET-OBSERVATION", RolloutStatus: "MAINNET_NO_GO", StorageVersion: state.Height, Disposition: "OBSERVATION_ONLY"}
	if state.Registered {
		if state.Version == 0 || state.RegistrationSequence == 0 || state.PublicKey == ([mldsa65.PublicKeySize]byte{}) {
			return TestDBWalletObservation{}, errors.New("invalid registered TEST wallet query result")
		}
		digest := sha256.Sum256(state.PublicKey[:])
		out.Registered, out.KeyVersion, out.RegistrationSequence = true, state.Version, state.RegistrationSequence
		out.PublicKeySHA256 = hex.EncodeToString(digest[:])
		return out, nil
	}
	if state.Version != 0 || state.RegistrationSequence != 0 || state.PublicKey != ([mldsa65.PublicKeySize]byte{}) {
		return TestDBWalletObservation{}, errors.New("unregistered TEST wallet query contains key state")
	}
	return out, nil
}

// ValidateTestDBWalletObservation accepts only the exact offline TEST schema.
func ValidateTestDBWalletObservation(raw []byte) (TestDBWalletObservation, error) {
	var out TestDBWalletObservation
	if len(raw) == 0 || len(raw) > 4096 || strings.Count(string(raw), ":") != 8 {
		return out, errors.New("invalid TEST wallet observation size or field count")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return TestDBWalletObservation{}, fmt.Errorf("invalid TEST wallet observation: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return TestDBWalletObservation{}, errors.New("trailing TEST wallet observation data")
	}
	if out.Scope != "PQC06-CORE-TEST-DB-WALLET-OBSERVATION" || out.RolloutStatus != "MAINNET_NO_GO" || out.StorageVersion < 1 || out.Disposition != "OBSERVATION_ONLY" {
		return TestDBWalletObservation{}, errors.New("unsupported TEST wallet observation scope")
	}
	if out.Registered {
		if out.KeyVersion == 0 || out.RegistrationSequence == 0 || len(out.PublicKeySHA256) != 64 {
			return TestDBWalletObservation{}, errors.New("incomplete registered TEST wallet observation")
		}
		if _, err := hex.DecodeString(out.PublicKeySHA256); err != nil || strings.ToLower(out.PublicKeySHA256) != out.PublicKeySHA256 {
			return TestDBWalletObservation{}, errors.New("invalid TEST public key fingerprint")
		}
	} else if out.KeyVersion != 0 || out.RegistrationSequence != 0 || out.PublicKeySHA256 != "" {
		return TestDBWalletObservation{}, errors.New("unregistered TEST wallet observation carries key state")
	}
	return out, nil
}
