// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

// Package app wires the pinned Cosmos EVM reference application for LQC.
// Genesis and node startup are intentionally outside Core 2/2-1.
package app

import (
	"fmt"
	"sync"

	"cosmossdk.io/log/v2"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client/flags"
	sdkserver "github.com/cosmos/cosmos-sdk/server"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/evm/crypto/hd"
	"github.com/cosmos/evm/evmd"
	evmflags "github.com/cosmos/evm/server/flags"
)

const (
	Name            = "lqc"
	Version         = "0.0.0-core2.1-dev"
	ReferenceCommit = "c3ae9067a7eadcdea55a5192226916deb44c71c4"
)

var (
	configureOnce sync.Once
	configureMu   sync.Mutex
	configured    *chainconfig.ChainConfig
)

type options map[string]interface{}

func (o options) Get(key string) interface{} { return o[key] }

// App owns the SDK BaseApp, module manager and keepers built by the exact
// v0.7.3 reference constructor. It has no Genesis or start CLI in this stage.
type App struct {
	SDK     *evmd.EVMD
	Profile chainconfig.RuntimeConfig
}

// New constructs and loads an empty application database, without InitChain,
// validator keys, listeners, transactions, or token metadata initialization.
// The caller supplies an isolated home and owns the database until success.
func New(logger log.Logger, db dbm.DB, home string) (result *App, err error) {
	return newWithOptions(logger, db, home, nil, nil)
}

// newWithOptions retains the original New defaults. Only the persistent
// constructor supplies its bounded proposal-wait option.
func newWithOptions(logger log.Logger, db dbm.DB, home string, extra options, beforeLoad func(*evmd.EVMD, options) error) (result *App, err error) {
	devnet := chainconfig.TestOnlyDevnetConfig()
	if err := devnet.Validate(); err != nil {
		return nil, err
	}
	profile := chainconfig.RuntimeConfig{Chain: devnet.Chain, MinimumGasPrice: devnet.MinimumGasPrice}
	return newWithRuntimeOptions(logger, db, home, profile, extra, beforeLoad)
}

// NewMainnetDraft constructs an uninitialized application for offline Genesis
// tools. It uses a memory database and has no production gas price or node home.
func NewMainnetDraft(logger log.Logger, db dbm.DB, home string) (*App, error) {
	if _, ok := db.(*dbm.MemDB); !ok {
		return nil, fmt.Errorf("Mainnet draft requires a memory database")
	}
	mainnet := chainconfig.MainnetChainConfig()
	if err := chainconfig.ValidateNetworkPair(chainconfig.TestOnlyDevnetConfig().Chain, mainnet); err != nil {
		return nil, err
	}
	return newWithRuntimeOptions(logger, db, home, chainconfig.RuntimeConfig{Chain: mainnet}, nil, nil)
}

func newWithRuntimeOptions(logger log.Logger, db dbm.DB, home string, profile chainconfig.RuntimeConfig, extra options, beforeLoad func(*evmd.EVMD, options) error) (result *App, err error) {
	if logger == nil || db == nil || home == "" {
		return nil, fmt.Errorf("logger, database and isolated home are required")
	}
	defer func() {
		if failure := recover(); failure != nil {
			result = nil
			err = fmt.Errorf("LQC application initialization failed: %v", failure)
		}
	}()
	// The SDK address configuration and EVM chain configuration are global.
	configureMu.Lock()
	defer configureMu.Unlock()
	if configured != nil && *configured != profile.Chain {
		return nil, fmt.Errorf("process already configured for a different network; use a fresh process")
	}
	configureAddressPrefixes(profile.Chain)
	if configured == nil {
		return nil, fmt.Errorf("SDK configuration unavailable; use a fresh process")
	}
	opts := options{
		flags.FlagHome:             home,
		evmflags.EVMChainID:        profile.Chain.EVMChainID,
		sdkserver.FlagMinGasPrices: profile.MinimumGasPrice,
	}
	for key, value := range extra {
		opts[key] = value
	}
	// Keep all upstream keeper dependencies, object stores, ante/post handlers,
	// and module execution ordering. Do not use upstream example Genesis data.
	application := evmd.NewExampleApp(logger, db, false, opts,
		baseapp.SetChainID(profile.Chain.CosmosChainID),
		baseapp.SetMinGasPrices(profile.MinimumGasPrice),
		func(b *baseapp.BaseApp) { b.SetName(Name) },
	)
	application.SetVersion(Version)
	if beforeLoad != nil {
		if err := beforeLoad(application, opts); err != nil {
			_ = application.Close()
			return nil, err
		}
	}
	if err := application.LoadLatestVersion(); err != nil {
		return nil, fmt.Errorf("load LQC application stores: %w", err)
	}
	return &App{SDK: application, Profile: profile}, nil
}

// configureAddressPrefixes requires configureMu to be held.
func configureAddressPrefixes(chain chainconfig.ChainConfig) {
	configureOnce.Do(func() {
		cfg := sdk.GetConfig()
		prefix := chain.Bech32Prefix
		cfg.SetBech32PrefixForAccount(prefix, prefix+sdk.PrefixPublic)
		cfg.SetBech32PrefixForValidator(prefix+sdk.PrefixValidator+sdk.PrefixOperator, prefix+sdk.PrefixValidator+sdk.PrefixOperator+sdk.PrefixPublic)
		cfg.SetBech32PrefixForConsensusNode(prefix+sdk.PrefixValidator+sdk.PrefixConsensus, prefix+sdk.PrefixValidator+sdk.PrefixConsensus+sdk.PrefixPublic)
		cfg.SetCoinType(hd.Bip44CoinType)
		cfg.Seal()
		configured = &chain
	})
}

func (a *App) Close() error { return a.SDK.Close() }
