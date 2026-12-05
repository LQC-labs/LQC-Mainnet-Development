// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app

import (
	"cosmossdk.io/core/address"
	"encoding/json"
	"fmt"

	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	signingtypes "github.com/cosmos/cosmos-sdk/types/tx/signing"
	"github.com/cosmos/cosmos-sdk/x/auth"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	"github.com/cosmos/cosmos-sdk/x/auth/vesting"
	authzmodule "github.com/cosmos/cosmos-sdk/x/authz/module"
	"github.com/cosmos/cosmos-sdk/x/bank"
	"github.com/cosmos/cosmos-sdk/x/consensus"
	distr "github.com/cosmos/cosmos-sdk/x/distribution"
	"github.com/cosmos/cosmos-sdk/x/evidence"
	feegrantmodule "github.com/cosmos/cosmos-sdk/x/feegrant/module"
	"github.com/cosmos/cosmos-sdk/x/genutil"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	"github.com/cosmos/cosmos-sdk/x/gov"
	"github.com/cosmos/cosmos-sdk/x/mint"
	"github.com/cosmos/cosmos-sdk/x/slashing"
	"github.com/cosmos/cosmos-sdk/x/staking"
	"github.com/cosmos/cosmos-sdk/x/tx/signing"
	"github.com/cosmos/cosmos-sdk/x/upgrade"
	evmaddress "github.com/cosmos/evm/encoding/address"
	enccodec "github.com/cosmos/evm/encoding/codec"
	"github.com/cosmos/evm/x/erc20"
	erc20types "github.com/cosmos/evm/x/erc20/types"
	"github.com/cosmos/evm/x/feemarket"
	"github.com/cosmos/evm/x/vm"
	evmtypes "github.com/cosmos/evm/x/vm/types"
	"github.com/cosmos/gogoproto/proto"
	transfer "github.com/cosmos/ibc-go/v11/modules/apps/transfer"
	ibc "github.com/cosmos/ibc-go/v11/modules/core"
	ibctm "github.com/cosmos/ibc-go/v11/modules/light-clients/07-tendermint"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// GenesisValidationContext has only stateless SDK codecs and Genesis basics.
// It is not an App: no BaseApp, keeper, DB, home, node, signer or block API.
// SDK module validators use sealed process-global Bech32 configuration, so a
// different profile requires a fresh process. The existing node startup policy is separate.
type GenesisValidationContext struct {
	self           *GenesisValidationContext
	profile        chainconfig.RuntimeConfig
	codec          codec.Codec
	tx             client.TxConfig
	basics         module.BasicManager
	evmSnapshot    string
	powerReduction string
}

// Same 20 basic modules and overrides as pinned evmd app.go:560-602.
// No full AppModule/keeper is instantiated. A provenance regression compares
// every module/default with the real pinned Devnet application in a subprocess.
func genesisValidationBasics() module.BasicManager {
	return module.NewBasicManager(
		genutil.NewAppModuleBasic(genutiltypes.DefaultMessageValidator),
		auth.AppModuleBasic{}, bank.AppModuleBasic{}, feegrantmodule.AppModuleBasic{},
		gov.NewAppModuleBasic(nil), mint.AppModuleBasic{}, slashing.AppModuleBasic{},
		distr.AppModuleBasic{}, staking.AppModuleBasic{}, upgrade.AppModuleBasic{},
		evidence.NewAppModuleBasic(), authzmodule.AppModuleBasic{}, consensus.AppModuleBasic{},
		vesting.AppModuleBasic{}, ibc.AppModuleBasic{}, ibctm.AppModuleBasic{},
		transfer.AppModuleBasic{}, vm.AppModuleBasic{}, feemarket.AppModuleBasic{}, erc20.AppModuleBasic{},
	)
}
func validationEVMGlobals() string {
	b, _ := json.Marshal(evmtypes.GetEthChainConfig())
	return string(b)
}

// NewGenesisValidationContext never invokes an application constructor. The
// existing process-wide one-time guard is shared, not reset or weakened. A
// validation-only Mainnet process cannot subsequently become a Devnet runtime.
func NewGenesisValidationContext(profile chainconfig.RuntimeConfig) (*GenesisValidationContext, error) {
	return NewSDKGenesisValidationContext(profile, chainconfig.NetworkMainnet)
}

// NewSDKGenesisValidationContext constructs only the stateless SDK verifier
// for the selected profile, with the same process-wide prefix guard.
func NewSDKGenesisValidationContext(profile chainconfig.RuntimeConfig, network chainconfig.NetworkKind) (result *GenesisValidationContext, err error) {
	if e := profile.ValidateSDKGenesis(network); e != nil {
		return nil, e
	}
	defer func() {
		if p := recover(); p != nil {
			result = nil
			err = fmt.Errorf("Genesis validation context: %v", p)
		}
	}()
	configureMu.Lock()
	defer configureMu.Unlock()
	if evmtypes.GetEthChainConfig() != nil {
		return nil, fmt.Errorf("Genesis validation requires a fresh process without an EVM runtime")
	}
	if configured != nil && *configured != profile.Chain {
		return nil, fmt.Errorf("process already configured for a different runtime profile")
	}
	configureAddressPrefixes(profile.Chain)
	if configured == nil || *configured != profile.Chain {
		return nil, fmt.Errorf("SDK configuration unavailable; use a fresh process")
	}
	prefix := profile.Chain.Bech32Prefix
	opts := signing.Options{AddressCodec: evmaddress.NewEvmCodec(prefix), ValidatorAddressCodec: evmaddress.NewEvmCodec(prefix + sdk.PrefixValidator + sdk.PrefixOperator), CustomGetSigners: map[protoreflect.FullName]signing.GetSignersFunc{
		evmtypes.MsgEthereumTxCustomGetSigner.MsgType:     evmtypes.MsgEthereumTxCustomGetSigner.Fn,
		erc20types.MsgConvertERC20CustomGetSigner.MsgType: erc20types.MsgConvertERC20CustomGetSigner.Fn,
	}}
	registry, e := codectypes.NewInterfaceRegistryWithOptions(codectypes.InterfaceRegistryOptions{ProtoFiles: proto.HybridResolver, SigningOptions: opts})
	if e != nil {
		return nil, e
	}
	cdc := codec.NewProtoCodec(registry)
	enccodec.RegisterInterfaces(registry)
	basics := genesisValidationBasics()
	basics.RegisterInterfaces(registry)
	tx, e := authtx.NewTxConfigWithOptions(cdc, authtx.ConfigOptions{EnabledSignModes: []signingtypes.SignMode{signingtypes.SignMode_SIGN_MODE_DIRECT}, SigningOptions: &opts, SigningContext: registry.SigningContext()})
	if e != nil {
		return nil, e
	}
	c := &GenesisValidationContext{profile: profile, codec: cdc, tx: tx, basics: basics, evmSnapshot: validationEVMGlobals(), powerReduction: sdk.DefaultPowerReduction.String()}
	c.self = c
	return c, nil
}

// Check rejects zero/copied contexts, profile changes and polluted globals.
func (c *GenesisValidationContext) Check(profile chainconfig.RuntimeConfig) error {
	if c == nil || c.self != c || c.codec == nil || c.tx == nil || len(c.basics) != 20 || c.profile != profile {
		return fmt.Errorf("trusted matching Genesis validation context required")
	}
	configureMu.Lock()
	defer configureMu.Unlock()
	cfg := sdk.GetConfig()
	p := profile.Chain.Bech32Prefix
	if configured == nil || *configured != profile.Chain || cfg.GetBech32AccountAddrPrefix() != p || cfg.GetBech32ValidatorAddrPrefix() != p+sdk.PrefixValidator+sdk.PrefixOperator || cfg.GetBech32ConsensusAddrPrefix() != p+sdk.PrefixValidator+sdk.PrefixConsensus || validationEVMGlobals() != c.evmSnapshot || sdk.DefaultPowerReduction.String() != c.powerReduction {
		return fmt.Errorf("Genesis validation process profile/global state changed")
	}
	return nil
}
func (c *GenesisValidationContext) Profile() chainconfig.RuntimeConfig {
	if c == nil {
		return chainconfig.RuntimeConfig{}
	}
	return c.profile
}
func (c *GenesisValidationContext) AppCodec() codec.Codec {
	if c == nil {
		return nil
	}
	return c.codec
}
func (c *GenesisValidationContext) GetTxConfig() client.TxConfig {
	if c == nil {
		return nil
	}
	return c.tx
}
func (c *GenesisValidationContext) ValidatorAddressCodec() address.Codec {
	return evmaddress.NewEvmCodec(c.profile.Chain.Bech32Prefix + sdk.PrefixValidator + sdk.PrefixOperator)
}
func (c *GenesisValidationContext) DefaultGenesis() (map[string]json.RawMessage, error) {
	if c == nil {
		return nil, fmt.Errorf("Genesis validation context required")
	}
	if e := c.Check(c.profile); e != nil {
		return nil, e
	}
	return c.basics.DefaultGenesis(c.codec), nil
}
func (c *GenesisValidationContext) ValidateGenesis(state map[string]json.RawMessage) error {
	if c == nil {
		return fmt.Errorf("Genesis validation context required")
	}
	if e := c.Check(c.profile); e != nil {
		return e
	}
	return c.basics.ValidateGenesis(c.codec, c.tx, state)
}
