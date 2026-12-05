//go:build linux

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"cosmossdk.io/math"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/genesis"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtjson "github.com/cometbft/cometbft/libs/json"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client/flags"
	cryptocodec "github.com/cosmos/cosmos-sdk/crypto/codec"
	sdkserver "github.com/cosmos/cosmos-sdk/server"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/cosmos/evm/evmd"
	evmflags "github.com/cosmos/evm/server/flags"
	feemarkettypes "github.com/cosmos/evm/x/feemarket/types"
	evmtypes "github.com/cosmos/evm/x/vm/types"
	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
)

type publicBInitChainOptions map[string]any

func (o publicBInitChainOptions) Get(key string) any { return o[key] }

type publicBCommit struct {
	Height  int64  `json:"height"`
	AppHash string `json:"app_hash"`
}

func TestPublicTestnetBInMemoryInitChain(t *testing.T) {
	const child = "LQC_TEST_PUBLIC_GENESIS_B_INIT_CHAIN"
	const commitFile = "LQC_TEST_PUBLIC_GENESIS_B_COMMITS"
	const persistentDir = "LQC_TEST_PUBLIC_GENESIS_B_PERSISTENT_DIR"
	const blockCount = 9
	mode := os.Getenv(child)
	if mode == "" {
		var reference []publicBCommit
		for _, mode := range []string{"declared", "gentx-only"} {
			t.Run(mode, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "commits.json")
				cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPublicTestnetBInMemoryInitChain$", "-test.v")
				cmd.Env = append(os.Environ(), child+"="+mode, commitFile+"="+path)
				output, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("isolated InitChain subprocess: %v\n%s", err, output)
				}
				t.Log(string(output))
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var actual []publicBCommit
				if err := json.Unmarshal(raw, &actual); err != nil || len(actual) != blockCount {
					t.Fatalf("invalid application commitments for %s: %+v, %v", mode, actual, err)
				}
				for i, commit := range actual {
					if commit.Height != int64(i+1) || len(commit.AppHash) != sha256.Size*2 {
						t.Fatalf("missing or malformed app hash for %s at height %d: %+v", mode, i+1, commit)
					}
				}
				if mode == "declared" {
					reference = actual
				} else if !slices.Equal(reference, actual) {
					t.Fatalf("app commitments differ between Genesis forms:\n declared=%+v\n gentx-only=%+v", reference, actual)
				}
			})
		}
		if !t.Failed() {
			t.Logf("Both Genesis forms produced identical committed app hashes at heights 1 through %d", blockCount)
		}
		t.Run("persistent-store", func(t *testing.T) {
			dir := t.TempDir()
			for _, mode := range []string{"persist-create", "persist-reopen"} {
				cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPublicTestnetBInMemoryInitChain$", "-test.v")
				cmd.Env = append(os.Environ(), child+"="+mode, persistentDir+"="+dir)
				output, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("isolated %s subprocess: %v\n%s", mode, err, output)
				}
				t.Log(string(output))
			}
		})
		return
	}
	if mode != "declared" && mode != "gentx-only" && mode != "persist-create" && mode != "persist-reopen" {
		t.Fatalf("unknown InitChain fixture mode %q", mode)
	}

	network := chainconfig.NetworkPublicTestnetB
	profile := chainconfig.RuntimeConfig{Chain: chainconfig.PublicTestnetBChainConfig(), MinimumGasPrice: "1000000000alqctest"}
	validation, err := app.NewSDKGenesisValidationContext(profile, network)
	if err != nil {
		t.Fatal(err)
	}
	if mode == "persist-reopen" {
		reopenPublicBStore(t, profile, os.Getenv(persistentDir))
		return
	}
	doc := sdkGenesisFixture(t, validation, 18, profile.Chain.CosmosChainID, 1000, publicBGentxFixtureFee)
	fixtureValidators := doc.Consensus.Validators
	if mode == "gentx-only" {
		doc.Consensus.Validators = nil
	}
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

	cometDoc, err := doc.AppGenesis.ToGenesisDoc()
	if err != nil {
		t.Fatal(err)
	}
	serializedCometDoc, err := cmtjson.Marshal(cometDoc)
	if err != nil {
		t.Fatal(err)
	}
	cometDoc, err = cmttypes.GenesisDocFromJSON(serializedCometDoc)
	if err != nil {
		t.Fatalf("converted %s Genesis rejected by CometBFT: %v", mode, err)
	}
	var originalState, cometState bytes.Buffer
	if err := json.Compact(&originalState, doc.AppState); err != nil {
		t.Fatal(err)
	}
	if err := json.Compact(&cometState, cometDoc.AppState); err != nil {
		t.Fatal(err)
	}
	if cometDoc.ChainID != doc.ChainID || cometDoc.InitialHeight != doc.InitialHeight ||
		!cometDoc.GenesisTime.Equal(doc.GenesisTime) || !bytes.Equal(cometDoc.AppHash, doc.AppHash) ||
		!bytes.Equal(cometState.Bytes(), originalState.Bytes()) ||
		!reflect.DeepEqual(cometDoc.ConsensusParams, doc.Consensus.Params) ||
		!slices.EqualFunc(cometDoc.Validators, doc.Consensus.Validators, func(got, want cmttypes.GenesisValidator) bool {
			return bytes.Equal(got.Address, want.Address) && got.PubKey.Equals(want.PubKey) &&
				got.Power == want.Power && got.Name == want.Name
		}) {
		t.Fatalf("CometBFT Genesis changed validated %s inputs", mode)
	}
	t.Logf("CometBFT Genesis fixture=%s chain_id=%s initial_height=%d declared_validators=%d",
		mode, cometDoc.ChainID, cometDoc.InitialHeight, len(cometDoc.Validators))

	// Persistent mode writes only to a fresh TEST directory owned by the
	// parent test. Neither mode starts CometBFT or an RPC service.
	var store dbm.DB
	if mode == "persist-create" {
		dir := os.Getenv(persistentDir)
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("empty TEST database directory required: %v", err)
		}
		store = openPublicBTestDB(t, dir)
	} else {
		store = dbm.NewMemDB()
	}
	application := newPublicBTestApp(t, profile, store)
	const blockGasLimit = 30_000_000
	application.SetEndBlocker(func(ctx sdk.Context) (sdk.EndBlock, error) {
		if ctx.BlockHeight() == 2 {
			// Feed synthetic usage into the real FeeMarket EndBlock path.
			ctx = ctx.WithBlockGasUsed(blockGasLimit)
		}
		return application.EndBlocker(ctx)
	})
	if err := application.LoadLatestVersion(); err != nil {
		t.Fatal(err)
	}

	commits := make([]publicBCommit, 0, blockCount)
	recordCommit := func(height int64, appHash []byte) {
		t.Helper()
		committed := application.LastCommitID()
		if committed.Version != height || !bytes.Equal(committed.Hash, appHash) {
			t.Fatalf("height %d finalized app hash %X differs from committed state: %v", height, appHash, committed)
		}
		commits = append(commits, publicBCommit{Height: height, AppHash: hex.EncodeToString(committed.Hash)})
	}

	validators := make([]*cmttypes.Validator, 0, len(fixtureValidators))
	want := make(map[string]int64, len(fixtureValidators))
	for _, validator := range fixtureValidators {
		validators = append(validators, cmttypes.NewValidator(validator.PubKey, validator.Power))
		want[hex.EncodeToString(validator.PubKey.Bytes())] = validator.Power
	}
	offlinePower := make(map[string]int64, len(report.Validators))
	for _, validator := range report.Validators {
		offlinePower[validator.ConsensusPublicKey] = validator.VotingPower
	}
	if len(report.Validators) != len(want) || !maps.Equal(offlinePower, want) {
		t.Fatalf("unexpected offline validator set: %+v", report.Validators)
	}
	validatorSet := cmttypes.NewValidatorSet(validators)
	requestSet := make([]*cmttypes.Validator, 0, len(cometDoc.Validators))
	for _, validator := range cometDoc.Validators {
		requestSet = append(requestSet, cmttypes.NewValidator(validator.PubKey, validator.Power))
	}
	requestValidators := cmttypes.TM2PB.ValidatorUpdates(cmttypes.NewValidatorSet(requestSet))
	params := cometDoc.ConsensusParams.ToProto()
	response, err := application.InitChain(&abci.RequestInitChain{
		ChainId: cometDoc.ChainID, Time: cometDoc.GenesisTime, InitialHeight: cometDoc.InitialHeight,
		ConsensusParams: &params, Validators: requestValidators, AppStateBytes: cometDoc.AppState,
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
	supply := checkPublicBNativeSupply(t, application, ctx, profile.Chain.NativeDenom)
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
	t.Logf("InitChain fixture=%s initialized four validators at 1000 power; supply=%s bonded=%s, collected fees=%s; London and FeeMarket active at height one", mode, supply, bonded, collected)
	// Fix the synthetic gas target at 15M and fee change denominator at 8.
	// A parent at 30M raises the fee by 1/8. The next parent uses only
	// 21,000 gas, so the calculated reduction is bounded by the floor.
	if params.Block.MaxGas != blockGasLimit || fees.ElasticityMultiplier != 2 || fees.BaseFeeChangeDenominator != 8 {
		t.Fatalf("unexpected synthetic fee adjustment parameters: max_gas=%d fees=%+v", params.Block.MaxGas, fees)
	}
	// Use the first funded fixture account and the first TEST allocation.
	key := publicBFixtureSenderKey(t)
	sender := ethcrypto.PubkeyToAddress(key.PublicKey)
	recipient := common.BytesToAddress(bytes.Repeat([]byte{90}, common.AddressLength))
	denom := profile.Chain.NativeDenom
	const raisedFeeHeight int64 = 3
	const priorityFeeHeight int64 = 5
	const cappedPriorityFeeHeight int64 = 6
	const priorityFee int64 = 100_000_000
	const feeCapHeadroom int64 = 500_000_000
	const cappedFeeHeadroom int64 = 50_000_000
	foreignChainIDs := []uint64{
		chainconfig.MainnetChainConfig().EVMChainID,
		chainconfig.TestOnlyDevnetConfig().Chain.EVMChainID,
	}
	var senderBefore, recipientBefore math.Int
	var nonceBefore uint64
	for index, expectedFee := range []int64{approvedBaseFee, approvedBaseFee, 1_125_000_000, approvedBaseFee, approvedBaseFee, approvedBaseFee} {
		height := int64(index + 1)
		expectedEventFee := math.LegacyNewDec(expectedFee).String()
		hasTransfer := height == raisedFeeHeight || height == priorityFeeHeight || height == cappedPriorityFeeHeight
		var tipCap, headroom int64
		switch height {
		case priorityFeeHeight:
			tipCap, headroom = priorityFee, feeCapHeadroom
		case cappedPriorityFeeHeight:
			tipCap, headroom = priorityFee, cappedFeeHeadroom
		}
		hash := sha256.Sum256([]byte{byte(height)})
		var txs [][]byte
		if hasTransfer {
			query, err := application.CreateQueryContext(height-1, false)
			if err != nil {
				t.Fatal(err)
			}
			senderBefore = application.BankKeeper.GetBalance(query, sdk.AccAddress(sender.Bytes()), denom).Amount
			recipientBefore = application.BankKeeper.GetBalance(query, sdk.AccAddress(recipient.Bytes()), denom).Amount
			nonceBefore = application.EVMKeeper.GetNonce(query, sender)
			publicChainID := profile.Chain.EVMChainID
			type transfer struct {
				chainID uint64
				feeCap  int64
			}
			transfers := []transfer{{publicChainID, expectedFee + headroom}}
			if height == raisedFeeHeight {
				// Keep the first cap above the global floor so the current
				// block's raised base fee is the constraint being tested.
				transfers = []transfer{{publicChainID, expectedFee - 1}, {publicChainID, expectedFee}}
			} else if height == priorityFeeHeight {
				transfers = []transfer{
					{foreignChainIDs[0], expectedFee + headroom},
					{foreignChainIDs[1], expectedFee + headroom},
					{publicChainID, expectedFee + headroom},
				}
			}
			for _, transfer := range transfers {
				data := &ethtypes.DynamicFeeTx{
					ChainID: new(big.Int).SetUint64(transfer.chainID), Nonce: nonceBefore, To: &recipient, Value: big.NewInt(1),
					Gas: 21_000, GasFeeCap: big.NewInt(transfer.feeCap), GasTipCap: big.NewInt(tipCap),
				}
				_, rawTx := encodePublicBEVMTransaction(t, application, key, denom, data)
				txs = append(txs, rawTx)
			}
		}
		block, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
			Height: height, Time: doc.GenesisTime.Add(time.Duration(height-1) * time.Second), Hash: hash[:], Txs: txs,
			NextValidatorsHash: validatorSet.Hash(), ProposerAddress: validatorSet.GetProposer().Address,
		})
		if err != nil {
			t.Fatalf("finalize height %d: %v", height, err)
		}
		if block == nil || len(block.AppHash) == 0 || len(block.TxResults) != len(txs) {
			t.Fatalf("unexpected finalize response at height %d: %+v", height, block)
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
		if hasTransfer {
			if height == raisedFeeHeight {
				rejected := block.TxResults[0]
				if rejected.Code == 0 || !strings.Contains(rejected.Log, "max fee per gas less than block base fee") {
					t.Fatalf("expected below-base-fee rejection at height %d: code=%d log=%s", height, rejected.Code, rejected.Log)
				}
				t.Logf("Rejected EVM transfer at height=%d fee_cap=%d base_fee=%d code=%d", height, expectedFee-1, expectedFee, rejected.Code)
			}
			if height == priorityFeeHeight {
				for i, chainID := range foreignChainIDs {
					rejected := block.TxResults[i]
					if rejected.Code == 0 || !strings.Contains(strings.ToLower(rejected.Log), "invalid chain id") {
						t.Fatalf("expected transaction chain ID %d to be rejected: code=%d log=%s", chainID, rejected.Code, rejected.Log)
					}
					t.Logf("Rejected EVM transfer at height=%d signed_chain_id=%d code=%d", height, chainID, rejected.Code)
				}
			}
			result := block.TxResults[len(txs)-1]
			if result.Code != 0 || result.GasUsed != 21_000 {
				t.Fatalf("signed EVM transfer failed or used unexpected gas: code=%d gas=%d log=%s", result.Code, result.GasUsed, result.Log)
			}
			evm, err := evmtypes.DecodeTxResponse(result.Data)
			if err != nil || evm.VmError != "" || evm.GasUsed != 21_000 {
				t.Fatalf("unexpected EVM transfer result: %+v, %v", evm, err)
			}
			expectedGas = 21_000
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
		recordCommit(height, block.AppHash)
		if height == cometDoc.InitialHeight {
			checkPublicBCommitVotingPower(t, validatorSet, cometDoc.ChainID, height, hash[:], cometDoc.GenesisTime)
		}
		t.Logf("Committed in-memory block height=%d app_hash=%X evm_base_fee=%s recorded_gas=%d", height, block.AppHash, actualFee, expectedGas)
		query, err := application.CreateQueryContext(height, false)
		if err != nil {
			t.Fatal(err)
		}
		minted, burned := publicBNativeSupplyEvents(t, block, denom)
		nextSupply := checkPublicBNativeSupply(t, application, query, denom)
		if expected := supply.Add(minted).Sub(burned); !nextSupply.Equal(expected) {
			t.Fatalf("height %d supply delta mismatch: before=%s minted=%s burned=%s after=%s", height, supply, minted, burned, nextSupply)
		}
		t.Logf("supply-delta height=%d before=%s minted=%s burned=%s after=%s", height, supply, minted, burned, nextSupply)
		supply = nextSupply
		if hasTransfer {
			senderAfter := application.BankKeeper.GetBalance(query, sdk.AccAddress(sender.Bytes()), denom).Amount
			recipientAfter := application.BankKeeper.GetBalance(query, sdk.AccAddress(recipient.Bytes()), denom).Amount
			nonceAfter := application.EVMKeeper.GetNonce(query, sender)
			effectiveGasPrice := expectedFee + tipCap
			if height == cappedPriorityFeeHeight {
				effectiveGasPrice = 1_050_000_000
			}
			wantFee := math.NewInt(effectiveGasPrice).MulRaw(21_000)
			wantDebit := wantFee.AddRaw(1)
			if debit := senderBefore.Sub(senderAfter); !debit.Equal(wantDebit) ||
				!recipientAfter.Sub(recipientBefore).Equal(math.OneInt()) || nonceAfter != nonceBefore+1 {
				t.Fatalf("unexpected EVM transfer state: sender debit=%s recipient credit=%s nonce=%d to %d",
					debit, recipientAfter.Sub(recipientBefore), nonceBefore, nonceAfter)
			}
			t.Logf("EVM transfer committed at height=%d gas=21000 effective_gas_price=%d fee=%s nonce=%d to %d",
				height, effectiveGasPrice, wantFee, nonceBefore, nonceAfter)
		}
	}
	contract, replay := checkPublicBContractLog(t, application, key, profile, validatorSet, doc.GenesisTime, recordCommit)
	if len(commits) != blockCount {
		t.Fatalf("collected %d application commitments, expected %d", len(commits), blockCount)
	}
	if mode == "persist-create" {
		state := readPublicBStoreState(t, application, profile.Chain.NativeDenom, sender, contract)
		data, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		dir := os.Getenv(persistentDir)
		if err := os.WriteFile(filepath.Join(dir, "state.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "replay.tx"), replay, 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	results, err := json.Marshal(commits)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv(commitFile), results, 0600); err != nil {
		t.Fatal(err)
	}
}

func checkPublicBCommitVotingPower(t *testing.T, validators *cmttypes.ValidatorSet, chainID string, height int64, blockHash []byte, timestamp time.Time) {
	t.Helper()
	// Public RFC 8032 seeds corresponding to the Genesis fixture vectors.
	// These sign only synthetic precommits in memory.
	seeds := []string{
		"9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60",
		"4ccd089b28ff96da9db6c346ec114e0f5b8a319f35aba624da8cf6ed4fb8a6fb",
		"c5aa8df43f9f837bedb7442f31dcb7b166d38535076f094b85ce3a2e0b4458f7",
		"f5e5767cf153319517630f226876b86c8160cc583bc013744c6bf255f5cc0ee5",
	}
	keys := make(map[string]ed25519.PrivateKey, len(seeds))
	for _, raw := range seeds {
		seed, err := hex.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		key := ed25519.NewKeyFromSeed(seed)
		keys[hex.EncodeToString(key.Public().(ed25519.PublicKey))] = key
	}
	if validators.Size() != len(keys) || validators.TotalVotingPower() != 4_000 {
		t.Fatalf("unexpected fixture validator set of size %d and power %d", validators.Size(), validators.TotalVotingPower())
	}
	partHash := sha256.Sum256([]byte("public B synthetic block part"))
	blockID := cmttypes.BlockID{Hash: blockHash, PartSetHeader: cmttypes.PartSetHeader{Total: 1, Hash: partHash[:]}}
	commit := &cmttypes.Commit{Height: height, Round: 0, BlockID: blockID, Signatures: make([]cmttypes.CommitSig, validators.Size())}
	for i, validator := range validators.Validators {
		key := keys[hex.EncodeToString(validator.PubKey.Bytes())]
		if key == nil || validator.VotingPower != 1_000 {
			t.Fatalf("unexpected fixture validator %v", validator)
		}
		if i >= 3 {
			commit.Signatures[i] = cmttypes.NewCommitSigAbsent()
			continue
		}
		commit.Signatures[i] = cmttypes.CommitSig{
			BlockIDFlag: cmttypes.BlockIDFlagCommit, ValidatorAddress: validator.Address, Timestamp: timestamp,
		}
		commit.Signatures[i].Signature = ed25519.Sign(key, commit.VoteSignBytes(chainID, int32(i)))
	}
	if err := validators.VerifyCommit(chainID, blockID, height, commit); err != nil {
		t.Fatalf("commit with 3000 of 4000 voting power rejected: %v", err)
	}
	reduced := commit.Clone()
	reduced.Signatures[2] = cmttypes.NewCommitSigAbsent()
	var insufficient cmttypes.ErrNotEnoughVotingPowerSigned
	if err := validators.VerifyCommit(chainID, blockID, height, reduced); !errors.As(err, &insufficient) ||
		insufficient.Got != 2_000 || insufficient.Needed != 2_666 {
		t.Fatalf("expected insufficient voting power for two signatures: %v", err)
	}
	t.Logf("CometBFT synthetic commit height=%d: 3000/4000 accepted, 2000/4000 rejected", height)
}

func publicBFixtureSenderKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	testScalar := make([]byte, 32)
	testScalar[31] = 1
	key, err := ethcrypto.ToECDSA(testScalar)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func encodePublicBEVMTransaction(t *testing.T, application *evmd.EVMD, key *ecdsa.PrivateKey, denom string, data *ethtypes.DynamicFeeTx) (common.Hash, []byte) {
	t.Helper()
	signer := ethtypes.LatestSignerForChainID(data.ChainID)
	signed, err := ethtypes.SignNewTx(key, signer, data)
	if err != nil {
		t.Fatal(err)
	}
	var msg evmtypes.MsgEthereumTx
	if err := msg.FromSignedEthereumTx(signed, signer); err != nil {
		t.Fatal(err)
	}
	txConfig := application.GetTxConfig()
	tx, err := msg.BuildTx(txConfig.NewTxBuilder(), denom)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := txConfig.TxEncoder()(tx)
	if err != nil {
		t.Fatal(err)
	}
	return signed.Hash(), raw
}

func checkPublicBContractLog(t *testing.T, application *evmd.EVMD, key *ecdsa.PrivateKey, profile chainconfig.RuntimeConfig, validators *cmttypes.ValidatorSet, genesisTime time.Time, recordCommit func(int64, []byte)) (common.Address, []byte) {
	t.Helper()
	// Store 42 plus calldata size, emit one log, then revert if calldata is
	// nonempty. This exercises rollback after both a write and a log.
	runtimeCode := common.FromHex("36602a01600055602a600052600160206000a13615601d5760006000fd5b00")
	initCode := append(common.FromHex("601f600c600039601f6000f3"), runtimeCode...)
	sender := ethcrypto.PubkeyToAddress(key.PublicKey)
	ctx, err := application.CreateQueryContext(application.LastBlockHeight(), false)
	if err != nil {
		t.Fatal(err)
	}
	nonce := application.EVMKeeper.GetNonce(ctx, sender)
	contract := ethcrypto.CreateAddress(sender, nonce)
	chainID := new(big.Int).SetUint64(profile.Chain.EVMChainID)
	var lastSignedTx []byte
	run := func(to *common.Address, nonce uint64, code []byte, value int64) (*evmtypes.MsgEthereumTxResponse, []byte, common.Hash, common.Hash) {
		t.Helper()
		txHash, raw := encodePublicBEVMTransaction(t, application, key, profile.Chain.NativeDenom, &ethtypes.DynamicFeeTx{
			ChainID: chainID, Nonce: nonce, To: to, Data: code, Gas: 100_000,
			GasFeeCap: big.NewInt(1_000_000_000), GasTipCap: big.NewInt(0), Value: big.NewInt(value),
		})
		lastSignedTx = raw
		height := application.LastBlockHeight() + 1
		blockHash := sha256.Sum256([]byte{byte(height)})
		block, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
			Height: height, Time: genesisTime.Add(time.Duration(height-1) * time.Second), Hash: blockHash[:],
			Txs: [][]byte{raw}, NextValidatorsHash: validators.Hash(), ProposerAddress: validators.GetProposer().Address,
		})
		if err != nil || block == nil || len(block.TxResults) != 1 || block.TxResults[0].Code != 0 {
			t.Fatalf("contract transaction failed at height %d: %+v, %v", height, block, err)
		}
		result, err := evmtypes.DecodeTxResponse(block.TxResults[0].Data)
		if err != nil || result.Hash != txHash.Hex() || result.GasUsed == 0 {
			t.Fatalf("invalid contract transaction response: %+v, %v", result, err)
		}
		if _, err := application.Commit(); err != nil {
			t.Fatal(err)
		}
		recordCommit(height, block.AppHash)
		return result, block.TxResults[0].Data, txHash, blockHash
	}
	created, _, _, _ := run(nil, nonce, initCode, 0)
	ctx, err = application.CreateQueryContext(application.LastBlockHeight(), false)
	if err != nil {
		t.Fatal(err)
	}
	codeHash := application.EVMKeeper.GetCodeHash(ctx, contract)
	if code := application.EVMKeeper.GetCode(ctx, codeHash); !bytes.Equal(code, runtimeCode) || created.VmError != "" || len(created.Logs) != 0 {
		t.Fatalf("unexpected deployed runtime or constructor logs: code=%x logs=%v", code, created.Logs)
	}
	t.Logf("EVM contract deployed at height=%d gas=%d runtime_bytes=%d", application.LastBlockHeight(), created.GasUsed, len(runtimeCode))
	called, responseData, txHash, blockHash := run(&contract, nonce+1, nil, 0)
	height := application.LastBlockHeight()
	// Use the SDK decoder also used by its RPC backend. Raw message logs
	// omit metadata that the decoder restores from the response and height.
	logs, err := evmtypes.DecodeTxLogs(responseData, uint64(height))
	if err != nil || called.VmError != "" || len(logs) != 1 {
		t.Fatalf("expected one contract event log: got %d, err=%v", len(logs), err)
	}
	event := logs[0]
	if event.Address != contract || len(event.Topics) != 1 || event.Topics[0] != common.BigToHash(big.NewInt(1)) ||
		!bytes.Equal(event.Data, common.LeftPadBytes([]byte{42}, 32)) || event.TxHash != txHash || event.BlockHash != blockHash ||
		event.BlockNumber != uint64(height) || event.TxIndex != 0 || event.Index != 0 || event.Removed {
		t.Fatalf("unexpected contract event log: %+v", event)
	}
	t.Logf("EVM contract call committed at height=%d gas=%d logs=%d tx_index=%d log_index=%d", height, called.GasUsed, len(called.Logs), event.TxIndex, event.Index)
	ctx, err = application.CreateQueryContext(height, false)
	if err != nil {
		t.Fatal(err)
	}
	slot := common.Hash{}
	wantSlot := common.BigToHash(big.NewInt(42))
	if value := application.EVMKeeper.GetState(ctx, contract, slot); value != wantSlot {
		t.Fatalf("unexpected committed contract state: %s", value)
	}
	denom := profile.Chain.NativeDenom
	senderBefore := application.BankKeeper.GetBalance(ctx, sdk.AccAddress(sender.Bytes()), denom).Amount
	contractBefore := application.BankKeeper.GetBalance(ctx, sdk.AccAddress(contract.Bytes()), denom).Amount
	revertNonce := application.EVMKeeper.GetNonce(ctx, sender)
	reverted, responseData, _, _ := run(&contract, revertNonce, []byte{1}, 1)
	height = application.LastBlockHeight()
	logs, err = evmtypes.DecodeTxLogs(responseData, uint64(height))
	if err != nil || reverted.VmError != "execution reverted" || len(logs) != 0 {
		t.Fatalf("unexpected reverted transaction: vm_error=%q logs=%d decode_err=%v", reverted.VmError, len(logs), err)
	}
	ctx, err = application.CreateQueryContext(height, false)
	if err != nil {
		t.Fatal(err)
	}
	if value := application.EVMKeeper.GetState(ctx, contract, slot); value != wantSlot {
		t.Fatalf("reverted contract write persisted: %s", value)
	}
	senderAfter := application.BankKeeper.GetBalance(ctx, sdk.AccAddress(sender.Bytes()), denom).Amount
	contractAfter := application.BankKeeper.GetBalance(ctx, sdk.AccAddress(contract.Bytes()), denom).Amount
	nonceAfter := application.EVMKeeper.GetNonce(ctx, sender)
	fee := math.NewIntFromUint64(reverted.GasUsed).MulRaw(1_000_000_000)
	if !senderBefore.Sub(senderAfter).Equal(fee) || !contractAfter.Equal(contractBefore) || nonceAfter != revertNonce+1 {
		t.Fatalf("unexpected revert accounting: sender debit=%s contract credit=%s nonce=%d to %d",
			senderBefore.Sub(senderAfter), contractAfter.Sub(contractBefore), revertNonce, nonceAfter)
	}
	t.Logf("EVM contract reverted at height=%d gas=%d logs=%d storage=42 fee=%s nonce=%d to %d",
		height, reverted.GasUsed, len(logs), fee, revertNonce, nonceAfter)

	return contract, lastSignedTx
}

type publicBStoreState struct {
	Height      int64          `json:"height"`
	AppHash     string         `json:"app_hash"`
	Supply      string         `json:"supply"`
	Sender      common.Address `json:"sender"`
	SenderNonce uint64         `json:"sender_nonce"`
	Contract    common.Address `json:"contract"`
	CodeHash    common.Hash    `json:"code_hash"`
	Storage     common.Hash    `json:"storage"`
}

func openPublicBTestDB(t *testing.T, dir string) dbm.DB {
	t.Helper()
	if !filepath.IsAbs(dir) {
		t.Fatal("absolute TEST database directory required")
	}
	store, err := dbm.NewDB("application", dbm.GoLevelDBBackend, dir)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func newPublicBTestApp(t *testing.T, profile chainconfig.RuntimeConfig, store dbm.DB) *evmd.EVMD {
	t.Helper()
	options := publicBInitChainOptions{
		flags.FlagHome: t.TempDir(), evmflags.EVMChainID: profile.Chain.EVMChainID,
		sdkserver.FlagMinGasPrices: profile.MinimumGasPrice,
	}
	application := evmd.NewExampleApp(log.NewNopLogger(), store, false, options,
		baseapp.SetChainID(profile.Chain.CosmosChainID),
		baseapp.SetMinGasPrices(profile.MinimumGasPrice),
		func(b *baseapp.BaseApp) { b.SetName(app.Name) },
	)
	t.Cleanup(func() {
		if err := application.Close(); err != nil {
			t.Errorf("close TEST application: %v", err)
		}
	})
	application.SetVersion(app.Version)
	return application
}

func readPublicBStoreState(t *testing.T, application *evmd.EVMD, denom string, sender, contract common.Address) publicBStoreState {
	t.Helper()
	commit := application.LastCommitID()
	ctx, err := application.CreateQueryContext(commit.Version, false)
	if err != nil {
		t.Fatal(err)
	}
	return publicBStoreState{
		Height: commit.Version, AppHash: hex.EncodeToString(commit.Hash),
		Supply: checkPublicBNativeSupply(t, application, ctx, denom).String(),
		Sender: sender, SenderNonce: application.EVMKeeper.GetNonce(ctx, sender),
		Contract: contract, CodeHash: application.EVMKeeper.GetCodeHash(ctx, contract),
		Storage: application.EVMKeeper.GetState(ctx, contract, common.Hash{}),
	}
}

func reopenPublicBStore(t *testing.T, profile chainconfig.RuntimeConfig, dir string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var before publicBStoreState
	if err := json.Unmarshal(raw, &before); err != nil {
		t.Fatal(err)
	}
	application := newPublicBTestApp(t, profile, openPublicBTestDB(t, dir))
	if err := application.LoadLatestVersion(); err != nil {
		t.Fatal(err)
	}
	// Match LQC's persistent app load path and upstream EVMD: hydrate the
	// process-local EVM globals from the loaded store without rerunning Genesis.
	module, ok := application.ModuleManager.Modules[evmtypes.ModuleName].(interface{ HydrateGlobals(context.Context) })
	if !ok {
		t.Fatal("pinned EVM hydration API unavailable")
	}
	module.HydrateGlobals(application.NewContextLegacy(true, cmtproto.Header{
		Height: application.LastBlockHeight(), ChainID: profile.Chain.CosmosChainID,
	}))
	after := readPublicBStoreState(t, application, profile.Chain.NativeDenom, before.Sender, before.Contract)
	if after != before || after.Height != 9 || after.SenderNonce != 7 ||
		after.Storage != common.BigToHash(big.NewInt(42)) {
		t.Fatalf("unexpected reopened TEST state: before=%+v after=%+v", before, after)
	}
	t.Logf("Reopened TEST app database height=%d app_hash=%s storage=42 sender_nonce=%d supply=%s",
		after.Height, after.AppHash, after.SenderNonce, after.Supply)
	checkPublicBHistory(t, application, after)
	replay, err := os.ReadFile(filepath.Join(dir, "replay.tx"))
	if err != nil {
		t.Fatal(err)
	}
	resumePublicBStore(t, application, profile, after, replay)
	checkPublicBHistory(t, application, after)
}

func checkPublicBHistory(t *testing.T, application *evmd.EVMD, snapshot publicBStoreState) {
	t.Helper()
	latest := application.LastCommitID()
	for _, want := range []struct {
		height  int64
		hasCode bool
		storage int64
		nonce   uint64
	}{
		{height: 6, hasCode: false, storage: 0, nonce: 4},
		{height: 7, hasCode: true, storage: 0, nonce: 5},
		{height: 8, hasCode: true, storage: 42, nonce: 6},
		{height: 9, hasCode: true, storage: 42, nonce: 7},
	} {
		ctx, err := application.CreateQueryContext(want.height, false)
		if err != nil {
			t.Fatalf("historical query at height %d: %v", want.height, err)
		}
		codeHash := application.EVMKeeper.GetCodeHash(ctx, snapshot.Contract)
		code := application.EVMKeeper.GetCode(ctx, codeHash)
		storage := application.EVMKeeper.GetState(ctx, snapshot.Contract, common.Hash{})
		nonce := application.EVMKeeper.GetNonce(ctx, snapshot.Sender)
		if ctx.BlockHeight() != want.height || (len(code) != 0) != want.hasCode ||
			want.hasCode && (codeHash != snapshot.CodeHash || ethcrypto.Keccak256Hash(code) != snapshot.CodeHash) ||
			storage != common.BigToHash(big.NewInt(want.storage)) || nonce != want.nonce {
			t.Fatalf("historical state mismatch at height %d: code_bytes=%d storage=%s nonce=%d",
				want.height, len(code), storage, nonce)
		}
		t.Logf("Historical TEST state height=%d code_bytes=%d storage=%d sender_nonce=%d",
			want.height, len(code), want.storage, nonce)
	}
	if now := application.LastCommitID(); now.Version != latest.Version || !bytes.Equal(now.Hash, latest.Hash) {
		t.Fatalf("historical queries changed latest application commitment: before=%v after=%v", latest, now)
	}
}

func resumePublicBStore(t *testing.T, application *evmd.EVMD, profile chainconfig.RuntimeConfig, before publicBStoreState, replay []byte) {
	t.Helper()
	ctx, err := application.CreateQueryContext(before.Height, false)
	if err != nil {
		t.Fatal(err)
	}
	denom := profile.Chain.NativeDenom
	senderAddress := sdk.AccAddress(before.Sender.Bytes())
	balanceBefore := application.BankKeeper.GetBalance(ctx, senderAddress, denom).Amount
	bonded, err := application.StakingKeeper.GetBondedValidatorsByPower(ctx)
	if err != nil {
		t.Fatal(err)
	}
	validators := make([]*cmttypes.Validator, 0, len(bonded))
	for _, validator := range bonded {
		sdkKey, err := validator.ConsPubKey()
		if err != nil {
			t.Fatal(err)
		}
		key, err := cryptocodec.ToCmtPubKeyInterface(sdkKey)
		if err != nil {
			t.Fatal(err)
		}
		validators = append(validators, cmttypes.NewValidator(key, validator.ConsensusPower(sdk.DefaultPowerReduction)))
	}
	validatorSet := cmttypes.NewValidatorSet(validators)
	if validatorSet.Size() != 4 || validatorSet.TotalVotingPower() != 4_000 {
		t.Fatalf("unexpected validator set after reopening: %v", validatorSet)
	}

	const feePerGas int64 = 1_000_000_000
	senderKey := publicBFixtureSenderKey(t)
	if ethcrypto.PubkeyToAddress(senderKey.PublicKey) != before.Sender {
		t.Fatal("reopened sender differs from the fixture account")
	}
	txHash, rawTx := encodePublicBEVMTransaction(t, application, senderKey, profile.Chain.NativeDenom, &ethtypes.DynamicFeeTx{
		ChainID: new(big.Int).SetUint64(profile.Chain.EVMChainID), Nonce: before.SenderNonce, To: &before.Contract,
		Gas: 100_000, GasFeeCap: big.NewInt(feePerGas), GasTipCap: big.NewInt(0), Value: big.NewInt(0),
	})
	height := before.Height + 1
	hash := sha256.Sum256([]byte{byte(height)})
	block, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: height, Time: time.Unix(sdkGenesisFixtureUnix+height-1, 0).UTC(), Hash: hash[:],
		Txs: [][]byte{replay, rawTx}, NextValidatorsHash: validatorSet.Hash(), ProposerAddress: validatorSet.GetProposer().Address,
	})
	if err != nil || block == nil || len(block.TxResults) != 2 || block.TxResults[1].Code != 0 {
		t.Fatalf("first block after reopening failed: %v, %v", block, err)
	}
	stale := block.TxResults[0]
	if stale.Code == 0 || !strings.Contains(stale.Log, "invalid nonce") {
		t.Fatalf("expected the previously committed transaction to fail its nonce check: code=%d log=%s", stale.Code, stale.Log)
	}
	evm, err := evmtypes.DecodeTxResponse(block.TxResults[1].Data)
	if err != nil || evm.VmError != "" || evm.Hash != txHash.Hex() || len(evm.Logs) != 1 {
		t.Fatalf("unexpected resumed transaction response: %+v, %v", evm, err)
	}
	if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}
	after := readPublicBStoreState(t, application, profile.Chain.NativeDenom, before.Sender, before.Contract)
	if after.Height != height || after.AppHash == before.AppHash || after.AppHash != hex.EncodeToString(block.AppHash) ||
		after.SenderNonce != before.SenderNonce+1 || after.CodeHash != before.CodeHash || after.Storage != before.Storage {
		t.Fatalf("unexpected state after resumed block: before=%+v after=%+v", before, after)
	}
	query, err := application.CreateQueryContext(height, false)
	if err != nil {
		t.Fatal(err)
	}
	balanceAfter := application.BankKeeper.GetBalance(query, senderAddress, denom).Amount
	fee := math.NewIntFromUint64(evm.GasUsed).MulRaw(feePerGas)
	if debit := balanceBefore.Sub(balanceAfter); !debit.Equal(fee) {
		t.Fatalf("resumed block charged %s, expected the fee for only one successful call: %s", debit, fee)
	}
	t.Logf("Replayed pre-restart TEST transaction rejected at height=%d code=%d; sender paid one fee=%s", height, stale.Code, fee)
	t.Logf("Resumed TEST app at height=%d gas=%d logs=%d sender_nonce=%d", height, evm.GasUsed, len(evm.Logs), after.SenderNonce)
}

func checkPublicBNativeSupply(t *testing.T, application *evmd.EVMD, ctx sdk.Context, denom string) math.Int {
	t.Helper()
	ordinary, modules := math.ZeroInt(), math.ZeroInt()
	application.BankKeeper.IterateAllBalances(ctx, func(address sdk.AccAddress, coin sdk.Coin) bool {
		if coin.Denom == denom {
			if _, isModule := application.AccountKeeper.GetAccount(ctx, address).(sdk.ModuleAccountI); isModule {
				modules = modules.Add(coin.Amount)
			} else {
				ordinary = ordinary.Add(coin.Amount)
			}
		}
		return false
	})
	supply := application.BankKeeper.GetSupply(ctx, denom).Amount
	if summed := ordinary.Add(modules); !supply.Equal(summed) {
		t.Fatalf("native supply %s differs from account sum %s", supply, summed)
	}
	t.Logf("supply-ledger height=%d ordinary=%s modules=%s supply=%s", ctx.BlockHeight(), ordinary, modules, supply)
	return supply
}

func publicBNativeSupplyEvents(t *testing.T, block *abci.ResponseFinalizeBlock, denom string) (math.Int, math.Int) {
	t.Helper()
	minted, burned := math.ZeroInt(), math.ZeroInt()
	accumulate := func(events []abci.Event) {
		for _, event := range events {
			if event.Type != banktypes.EventTypeCoinMint && event.Type != banktypes.EventTypeCoinBurn {
				continue
			}
			for _, attr := range event.Attributes {
				if attr.Key != sdk.AttributeKeyAmount {
					continue
				}
				coins, err := sdk.ParseCoinsNormalized(attr.Value)
				if err != nil {
					t.Fatalf("invalid %s amount %q: %v", event.Type, attr.Value, err)
				}
				if event.Type == banktypes.EventTypeCoinMint {
					minted = minted.Add(coins.AmountOf(denom))
				} else {
					burned = burned.Add(coins.AmountOf(denom))
				}
			}
		}
	}
	accumulate(block.Events)
	for _, result := range block.TxResults {
		accumulate(result.Events)
	}
	return minted, burned
}
