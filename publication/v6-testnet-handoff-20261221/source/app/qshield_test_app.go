package app

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/baseapp/txnrunner"
	"github.com/cosmos/cosmos-sdk/store/v2/rootmulti"
	"github.com/cosmos/cosmos-sdk/store/v2/snapshots"
	snaptypes "github.com/cosmos/cosmos-sdk/store/v2/snapshots/types"
	vmrunner "github.com/cosmos/evm/x/vm/runner"

	"cosmossdk.io/log/v2"
	abci "github.com/cometbft/cometbft/abci/types"
	dbm "github.com/cosmos/cosmos-db"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/evm/evmd"

	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

// NewQShieldTest opens the opt-in, isolated TEST application. The dedicated
// database must be initialized with the exact genesis and policy supplied here.
// New, OpenPersistent and NewMainnetDraft retain their existing routes.
func NewQShieldTest(logger log.Logger, db dbm.DB, home string, config qshield.TestConfig) (*App, error) {
	return newQShieldTest(logger, db, home, config, nil, nil)
}

// NewQShieldSnapshotTest enables SDK snapshot storage on the isolated TEST app.
func NewQShieldSnapshotTest(logger log.Logger, db dbm.DB, home string, config qshield.TestConfig, snapshots *snapshots.Store) (*App, error) {
	if snapshots == nil {
		return nil, fmt.Errorf("QShield snapshot TEST requires a snapshot store")
	}
	return newQShieldTest(logger, db, home, config, snapshots, nil)
}

func newQShieldTest(logger log.Logger, db dbm.DB, home string, config qshield.TestConfig, snapshotStore *snapshots.Store, configure func(*evmd.EVMD)) (*App, error) {
	claims := storetypes.NewKVStoreKey("qshield_test")
	var service *qshield.TestService
	application, err := newWithOptions(logger, db, home, persistentOptions(), func(a *evmd.EVMD, opts options) error {
		var err error
		service, err = qshield.NewTestService(config, a.BankKeeper, claims)
		if err != nil {
			return err
		}
		a.MountKVStores(map[string]*storetypes.KVStoreKey{claims.Name(): claims})
		if snapshotStore != nil {
			a.SetSnapshot(snapshotStore, snaptypes.NewSnapshotOptions(1000, 2))
		}
		if configure != nil {
			configure(a)
		}
		if err := configureQShieldTestRunner(a); err != nil {
			return err
		}
		if err := configurePersistentMempool(a, opts); err != nil {
			return err
		}
		qshield.RegisterInterfaces(a.InterfaceRegistry())
		qshield.RegisterMsgServer(a.MsgServiceRouter(), service)
		a.SetInitChainer(func(ctx sdk.Context, req *abci.RequestInitChain) (*abci.ResponseInitChain, error) {
			if err := service.ValidateGenesis(req); err != nil {
				return nil, err
			}
			result, err := a.InitChainer(ctx, req)
			if err != nil {
				return nil, err
			}
			service.Initialize(ctx)
			return result, nil
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if application.SDK.LastBlockHeight() != 0 {
		if err := service.CheckPolicy(application.SDK.CommitMultiStore().GetKVStore(claims)); err != nil {
			_ = application.Close()
			return nil, err
		}
	}
	if err := restorePersistentMempool(application); err != nil {
		_ = application.Close()
		return nil, err
	}
	return application, nil
}

// EVMD captures its transaction-runner store list before the app callback.
// Rebuild it with the mounted QShield store and retain EVMD's denomination,
// worker count, gas estimation and EVM response handling.
func configureQShieldTestRunner(a *evmd.EVMD) error {
	root, ok := a.CommitMultiStore().(*rootmulti.Store)
	if !ok {
		return fmt.Errorf("QShield TEST requires the EVMD root multistore")
	}
	keys := make([]storetypes.StoreKey, 0, len(root.StoreKeysByName()))
	for _, key := range root.StoreKeysByName() {
		switch key.(type) {
		case *storetypes.KVStoreKey, *storetypes.ObjectStoreKey:
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b storetypes.StoreKey) int {
		return strings.Compare(a.Name(), b.Name())
	})
	vmrunner.SetRunner(a.BaseApp, txnrunner.NewSTMRunner(
		a.GetTxConfig().TxDecoder(), keys, min(runtime.GOMAXPROCS(0), runtime.NumCPU()), true,
		func(ms storetypes.MultiStore) string {
			return a.EVMKeeper.GetParams(sdk.NewContext(ms, cmtproto.Header{}, false, log.NewNopLogger())).EvmDenom
		},
	))
	return nil
}
