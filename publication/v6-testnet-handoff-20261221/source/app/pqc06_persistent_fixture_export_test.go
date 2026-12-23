//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app

import (
	"cosmossdk.io/log/v2"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/evm/evmd"
	"path/filepath"
)

// OpenPQC06PersistentFixtureForTest is compiled only in the TEST binary.
// The caller owns a freshly created, marker-checked temporary test home.
// No production constructor or CLI mounts this route. No keys, Genesis,
// message routes, or node are created.
func OpenPQC06PersistentFixtureForTest(home string) (*App, error) {
	_, identity := PQC06LocalObservationIdentity()
	db, err := dbm.NewDB("pqc06-empty-test-fixture", dbm.GoLevelDBBackend, filepath.Join(home, "data"))
	if err != nil {
		return nil, err
	}
	a, err := newWithOptions(log.NewNopLogger(), db, home, nil, func(e *evmd.EVMD, _ options) error {
		s := pqc05.NewTestEnrollmentService(qshield.TestChainID, qshield.TestEVMChainID, identity, 0, nil)
		s.MountReadOnlyFixture(e.BaseApp)
		return nil
	})
	if err != nil {
		_ = db.Close()
	}
	return a, err
}
