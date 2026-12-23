//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app

import (
	"cosmossdk.io/log/v2"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	dbm "github.com/cosmos/cosmos-db"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/evm/evmd"
	"path/filepath"
)

// Only the Go test binary includes this fixture. The extra store is exclusively
// for inert marker data, not wallets, balances, messages, or chain state.
func OpenPQC06ContinuityFixtureForTest(home string) (*App, *storetypes.KVStoreKey, error) {
	key := storetypes.NewKVStoreKey("pqc06_continuity_fixture_test")
	_, identity := PQC06LocalObservationIdentity()
	db, err := dbm.NewDB("pqc06-continuity-test-fixture", dbm.GoLevelDBBackend, filepath.Join(home, "data"))
	if err != nil {
		return nil, nil, err
	}
	a, err := newWithOptions(log.NewNopLogger(), db, home, nil, func(e *evmd.EVMD, _ options) error {
		e.MountKVStores(map[string]*storetypes.KVStoreKey{key.Name(): key})
		s := pqc05.NewTestEnrollmentService(qshield.TestChainID, qshield.TestEVMChainID, identity, 0, nil)
		s.MountReadOnlyFixture(e.BaseApp)
		return nil
	})
	if err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return a, key, nil
}
