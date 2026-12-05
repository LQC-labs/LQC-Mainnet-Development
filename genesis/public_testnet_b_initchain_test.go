//go:build linux

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"cosmossdk.io/math"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/genesis"
	abci "github.com/cometbft/cometbft/abci/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client/flags"
	sdkserver "github.com/cosmos/cosmos-sdk/server"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/cosmos/evm/evmd"
	evmflags "github.com/cosmos/evm/server/flags"
	feemarkettypes "github.com/cosmos/evm/x/feemarket/types"
	evmtypes "github.com/cosmos/evm/x/vm/types"
)

type publicBInitChainOptions map[string]any

func (o publicBInitChainOptions) Get(key string) any { return o[key] }

func TestPublicTestnetBInMemoryInitChain(t *testing.T) {
	const child = "LQC_TEST_PUBLIC_GENESIS_B_INIT_CHAIN"
	if os.Getenv(child) != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPublicTestnetBInMemoryInitChain$", "-test.v")
		cmd.Env = append(os.Environ(), child+"=1")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("isolated InitChain subprocess: %v\n%s", err, output)
		}
		t.Log(string(output))
		return
	}

	network := chainconfig.NetworkPublicTestnetB
	profile := chainconfig.RuntimeConfig{Chain: chainconfig.PublicTestnetBChainConfig(), MinimumGasPrice: "1000000000alqctest"}
	validation, err := app.NewSDKGenesisValidationContext(profile, network)
	if err != nil {
		t.Fatal(err)
	}
	doc := sdkGenesisFixture(t, validation, 18, profile.Chain.CosmosChainID, 1000, publicBGentxFixtureFee)
	raw, digest := mainnetBytes(t, doc)
	path := filepath.Join(t.TempDir(), "synthetic-genesis.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	input, err := genesis.LoadSDKGenesisFile(path, profile, digest, network)
	if err != nil {
		t.Fatal(err)
	}
	report, err := genesis.ValidateSDKGenesisWithContext(validation, input, network)
	if err != nil {
		t.Fatal(err)
	}

	// Match the production app constructor's inputs without adding a public
	// runtime entry point, opening a persistent DB, or starting CometBFT.
	options := publicBInitChainOptions{
		flags.FlagHome:             t.TempDir(),
		evmflags.EVMChainID:        profile.Chain.EVMChainID,
		sdkserver.FlagMinGasPrices: profile.MinimumGasPrice,
	}
	application := evmd.NewExampleApp(log.NewNopLogger(), dbm.NewMemDB(), false, options,
		baseapp.SetChainID(profile.Chain.CosmosChainID),
		baseapp.SetMinGasPrices(profile.MinimumGasPrice),
		func(b *baseapp.BaseApp) { b.SetName(app.Name) },
	)
	const blockGasLimit = 30_000_000
	application.SetEndBlocker(func(ctx sdk.Context) (sdk.EndBlock, error) {
		if ctx.BlockHeight() == 2 {
			// Feed synthetic usage into the real FeeMarket EndBlock path.
			ctx = ctx.WithBlockGasUsed(blockGasLimit)
		}
		return application.EndBlocker(ctx)
	})
	t.Cleanup(func() {
		if err := application.Close(); err != nil {
			t.Errorf("close in-memory app: %v", err)
		}
	})
	application.SetVersion(app.Version)
	if err := application.LoadLatestVersion(); err != nil {
		t.Fatal(err)
	}

	validators := make([]*cmttypes.Validator, 0, len(doc.Consensus.Validators))
	want := make(map[string]int64, len(doc.Consensus.Validators))
	for _, validator := range doc.Consensus.Validators {
		validators = append(validators, cmttypes.NewValidator(validator.PubKey, validator.Power))
		want[hex.EncodeToString(validator.PubKey.Bytes())] = validator.Power
	}
	validatorSet := cmttypes.NewValidatorSet(validators)
	params := doc.Consensus.Params.ToProto()
	response, err := application.InitChain(&abci.RequestInitChain{
		ChainId: doc.ChainID, Time: doc.GenesisTime, InitialHeight: doc.InitialHeight,
		ConsensusParams: &params, Validators: cmttypes.TM2PB.ValidatorUpdates(validatorSet), AppStateBytes: doc.AppState,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response == nil || len(response.Validators) != 4 {
		t.Fatalf("expected four initialized validator updates: %+v", response)
	}
	for _, validator := range response.Validators {
		key := hex.EncodeToString(validator.PubKey.GetEd25519())
		if expected, exists := want[key]; !exists || expected != validator.Power || validator.Power != 1000 {
			t.Fatalf("unexpected validator update: %+v", validator)
		}
		delete(want, key)
	}
	ctx := application.NewContext(false)
	info := application.EVMKeeper.GetEvmCoinInfo(ctx)
	unit := math.NewInt(1_000_000_000_000_000_000)
	supply := application.BankKeeper.GetSupply(ctx, "alqctest").Amount
	bonded := application.BankKeeper.GetBalance(ctx, authtypes.NewModuleAddress(stakingtypes.BondedPoolName), "alqctest").Amount
	if info.Denom != "alqctest" || info.Decimals != 18 || !supply.Equal(unit.MulRaw(10_000)) || !bonded.Equal(unit.MulRaw(4_000)) {
		t.Fatalf("unexpected initialized coin or supply: %+v supply=%s bonded=%s", info, supply, bonded)
	}
	feePaid := math.NewInt(publicBGentxFixtureFee)
	collected := application.BankKeeper.GetBalance(ctx, authtypes.NewModuleAddress(authtypes.FeeCollectorName), "alqctest").Amount
	if !collected.Equal(feePaid.MulRaw(4)) {
		t.Fatalf("unexpected collected gentx fees: %s", collected)
	}
	for _, validator := range report.Validators {
		address, err := sdk.AccAddressFromBech32(validator.AccountAddress)
		if err != nil {
			t.Fatal(err)
		}
		balance := application.BankKeeper.GetBalance(ctx, address, "alqctest").Amount
		if !balance.Equal(unit.Sub(feePaid)) {
			t.Fatalf("unexpected validator balance after self-delegation and fees: %s", balance)
		}
	}
	evmConfig := evmtypes.GetEthChainConfig()
	fees := application.FeeMarketKeeper.GetParams(ctx)
	const approvedBaseFee int64 = 1_000_000_000
	fee := math.LegacyNewDec(approvedBaseFee)
	if evmConfig == nil || evmConfig.ChainID.Uint64() != 917010 || !evmtypes.IsLondon(evmConfig, 1) ||
		fees.NoBaseFee || fees.EnableHeight != 1 || !fees.BaseFee.Equal(fee) || !fees.MinGasPrice.Equal(fee) {
		t.Fatalf("unexpected initialized EVM chain or fee settings: %+v %+v", evmConfig, fees)
	}
	t.Logf("InitChain initialized four validators at 1000 power; supply=%s bonded=%s, collected fees=%s; London and FeeMarket active at height one", supply, bonded, collected)
	// Fix the synthetic gas target at 15M and fee change denominator at 8.
	// A parent at 30M raises the fee by 1/8. The next empty parent would
	// reduce it to 984,375,000, so the configured floor applies.
	if params.Block.MaxGas != blockGasLimit || fees.ElasticityMultiplier != 2 || fees.BaseFeeChangeDenominator != 8 {
		t.Fatalf("unexpected synthetic fee adjustment parameters: max_gas=%d fees=%+v", params.Block.MaxGas, fees)
	}
	for index, expectedFee := range []int64{approvedBaseFee, approvedBaseFee, 1_125_000_000, approvedBaseFee} {
		height := int64(index + 1)
		expectedEventFee := math.LegacyNewDec(expectedFee).String()
		hash := sha256.Sum256([]byte{byte(height)})
		block, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
			Height: height, Time: doc.GenesisTime.Add(time.Duration(height-1) * time.Second), Hash: hash[:],
			NextValidatorsHash: validatorSet.Hash(), ProposerAddress: validatorSet.GetProposer().Address,
		})
		if err != nil {
			t.Fatalf("finalize height %d: %v", height, err)
		}
		if block == nil || len(block.AppHash) == 0 || len(block.TxResults) != 0 {
			t.Fatalf("expected an empty block with an application hash at height %d: %+v", height, block)
		}
		foundBaseFee := false
		for _, event := range block.Events {
			if event.Type != feemarkettypes.EventTypeFeeMarket {
				continue
			}
			for _, attr := range event.Attributes {
				if attr.Key == feemarkettypes.AttributeKeyBaseFee && attr.Value == expectedEventFee {
					foundBaseFee = true
				}
			}
		}
		if !foundBaseFee {
			t.Fatalf("missing expected FeeMarket base fee at height %d: %v", height, block.Events)
		}
		blockCtx := application.GetContextForFinalizeBlock(nil)
		actualFee := application.EVMKeeper.GetBaseFee(blockCtx)
		if actualFee == nil || actualFee.Cmp(math.NewInt(expectedFee).BigInt()) != 0 {
			t.Fatalf("unexpected EVM base fee at height %d: %v", height, actualFee)
		}
		var expectedGas uint64
		if height == 2 {
			expectedGas = blockGasLimit
		}
		if wanted := application.FeeMarketKeeper.GetBlockGasWanted(blockCtx); wanted != expectedGas {
			t.Fatalf("height %d recorded gas wanted %d, expected %d", height, wanted, expectedGas)
		}
		if _, err := application.Commit(); err != nil {
			t.Fatalf("commit height %d: %v", height, err)
		}
		if application.LastBlockHeight() != height {
			t.Fatalf("committed height %d, expected %d", application.LastBlockHeight(), height)
		}
		t.Logf("Committed in-memory block height=%d app_hash=%X evm_base_fee=%s recorded_gas=%d", height, block.AppHash, actualFee, expectedGas)
	}
}
