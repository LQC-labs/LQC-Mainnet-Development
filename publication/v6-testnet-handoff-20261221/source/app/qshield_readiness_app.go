//go:build pqc04cross

package app

import (
	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/store/v2/snapshots"
	"github.com/cosmos/evm/evmd"

	pqc04 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc04lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

// NewQShieldReadinessTest adds the readiness message and store to the opt-in
// TEST application before the parallel transaction runner captures its stores.
func NewQShieldReadinessTest(logger log.Logger, db dbm.DB, home string, config qshield.TestConfig, snapshots *snapshots.Store, registry *pqc04.TestRegistry) (*App, error) {
	return newQShieldTest(logger, db, home, config, snapshots, func(a *evmd.EVMD) {
		registry.Mount(a.BaseApp, a.InterfaceRegistry())
	})
}
