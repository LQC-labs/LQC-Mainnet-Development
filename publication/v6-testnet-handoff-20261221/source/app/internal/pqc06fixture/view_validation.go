//go:build pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc06fixture

// ValidView verifies the fixed TEST metadata and the modeled state invariants.
// It does not establish a history, origin, authorization, or real DB state.
func ValidView(v View) bool {
	canonical, err := (State{status: v.Status, revision: v.Revision, tick: v.Tick, expiry: v.ExpiryTick}).View()
	return err == nil && canonical == v
}
