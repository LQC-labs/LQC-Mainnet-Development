//go:build pqc05cross && pqc06cross

package app

import (
	"cosmossdk.io/log/v2"
	"crypto/sha256"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/evm/evmd"
)

// PQC06LocalObservationIdentity identifies an isolated storage fixture, not
// a real Genesis commitment or a registered wallet.
func PQC06LocalObservationIdentity() ([20]byte, [32]byte) {
	return [20]byte{0x06, 0x02}, sha256.Sum256([]byte("PQC06-LOCAL-EMPTY-STORE-NOT-A-CHAIN"))
}

// NewPQC06LocalObservationApp creates a fresh memory-only TEST application.
// Only the read-only PQC query route is mounted; ordinary constructors are
// unchanged. This fixture is not initialized as a chain or started as a node.
func NewPQC06LocalObservationApp(logger log.Logger, home string) (*App, error) {
	_, identity := PQC06LocalObservationIdentity()
	db := dbm.NewMemDB()
	a, err := newWithOptions(logger, db, home, nil, func(e *evmd.EVMD, _ options) error {
		s := pqc05.NewTestEnrollmentService(qshield.TestChainID, qshield.TestEVMChainID, identity, 0, nil)
		s.MountReadOnlyFixture(e.BaseApp)
		return nil
	})
	if err != nil {
		_ = db.Close()
	}
	return a, err
}
