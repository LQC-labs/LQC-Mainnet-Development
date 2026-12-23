//go:build pqc05cross && pqc06cross

package pqc05

import (
	"github.com/cosmos/cosmos-sdk/baseapp"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
)

// MountReadOnlyFixture mounts only the existing query service and empty store
// in the dedicated, memory-only observation fixture. No message routes.
func (s *TestEnrollmentService) MountReadOnlyFixture(a *baseapp.BaseApp) {
	a.MountKVStores(map[string]*storetypes.KVStoreKey{s.store.key.Name(): s.store.key})
	RegisterQueryServer(a.GRPCQueryRouter(), s)
}
