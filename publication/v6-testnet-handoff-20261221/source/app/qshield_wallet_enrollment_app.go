//go:build pqc05cross

package app

import (
	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/evm/evmd"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

const walletEnrollmentTestClosesAt = 80

// NewQShieldWalletEnrollmentTest mounts wallet enrollment in the opt-in TEST app.
func NewQShieldWalletEnrollmentTest(logger log.Logger, db dbm.DB, home string, config qshield.TestConfig) (*App, *pqc05.TestEnrollmentService, error) {
	var service *pqc05.TestEnrollmentService
	a, err := newQShieldTest(logger, db, home, config, nil, func(a *evmd.EVMD) {
		service = pqc05.NewTestEnrollmentService(qshield.TestChainID, qshield.TestEVMChainID, config.GenesisCommitment, walletEnrollmentTestClosesAt, a.AccountKeeper)
		service.Mount(a.BaseApp, a.InterfaceRegistry())
	})
	if err != nil {
		return nil, nil, err
	}
	return a, service, nil
}
