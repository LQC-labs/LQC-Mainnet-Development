// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	sdkmath "cosmossdk.io/math"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	abci "github.com/cometbft/cometbft/abci/types"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	"github.com/cosmos/cosmos-sdk/x/staking/types"
	evmtypes "github.com/cosmos/evm/x/vm/types"
)

func TestSyntheticMultiValidatorTestGenesis(t *testing.T) {
	// This test initializes the SDK chain config. Run it in a child process so
	// other tests in the genesis package cannot make it order-dependent through
	// the process-global chain-config singleton.
	if os.Getenv("LQC_TEST_MULTIVALIDATOR_RESULT") == "" {
		resultPath := filepath.Join(t.TempDir(), "init-chain-result.json")
		command := exec.Command(os.Args[0], "-test.run=^TestSyntheticMultiValidatorTestGenesis$")
		command.Env = append(os.Environ(), "LQC_TEST_MULTIVALIDATOR_RESULT="+resultPath)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("independent Core TEST InitChain process: %v\n%s", err, output)
		}
		data, err := os.ReadFile(resultPath)
		if err != nil {
			t.Fatalf("independent InitChain result: %v", err)
		}
		var result independentInitChainResult
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatalf("independent InitChain result JSON: %v", err)
		}
		if len(result.ValidatorUpdates) != 4 || result.Height != 0 || !result.CommitUnchanged {
			t.Fatalf("initial state result incomplete: %+v", result)
		}
		t.Logf("isolated synthetic 4-validator TEST InitChain PASS: genesis=%s init_app_hash=%s first_state_app_hash=%s validators=%d power=1 height=0 commit=false", result.GenesisSHA256, result.InitChainAppHash, result.FirstStateAppHash, len(result.ValidatorUpdates))
		return
	}
	a, err := app.New(log.NewNopLogger(), dbm.NewMemDB(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	initialCommit := a.SDK.LastCommitID()
	data, err := CreateSyntheticMultiValidatorTestGenesis(a, 4)
	if err != nil {
		t.Fatal(err)
	}
	repeatedData, err := CreateSyntheticMultiValidatorTestGenesis(a, 4)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, repeatedData) {
		t.Fatal("independently generated synthetic TEST Genesis bytes differ")
	}
	data, err = normalizeSyntheticTestGenesisTime(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = ValidateSyntheticMultiValidatorTestGenesis(a, data); err != nil {
		t.Fatal(err)
	}

	var doc SyntheticMultiValidatorTestDocument
	if err = json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var state map[string]json.RawMessage
	if err = json.Unmarshal(doc.AppState, &state); err != nil {
		t.Fatal(err)
	}
	var staking types.GenesisState
	a.SDK.AppCodec().MustUnmarshalJSON(state[types.ModuleName], &staking)
	var genutil genutiltypes.GenesisState
	if err = a.SDK.AppCodec().UnmarshalJSON(state[genutiltypes.ModuleName], &genutil); err != nil {
		t.Fatal(err)
	}
	if len(staking.Validators) != 4 || len(staking.Delegations) != 4 || len(staking.LastValidatorPowers) != 4 || len(genutil.GenTxs) != 0 {
		t.Fatalf("expected four initialized validators and no gentx: validators=%d delegations=%d powers=%d gentxs=%d", len(staking.Validators), len(staking.Delegations), len(staking.LastValidatorPowers), len(genutil.GenTxs))
	}
	if doc.Scope != SyntheticMultiValidatorScope || doc.ChainID != "lqc-devnet-test-1" || doc.Profile.Chain.EVMChainID != 917001 || doc.Profile.Chain.NativeDenom != "atest" {
		t.Fatalf("unexpected TEST profile: scope=%s chain=%s profile=%+v", doc.Scope, doc.ChainID, doc.Profile)
	}

	mutate := func(change func(*SyntheticMultiValidatorTestDocument, map[string]json.RawMessage, *types.GenesisState) error) []byte {
		t.Helper()
		var altered SyntheticMultiValidatorTestDocument
		if err := json.Unmarshal(data, &altered); err != nil {
			t.Fatal(err)
		}
		var modules map[string]json.RawMessage
		if err := json.Unmarshal(altered.AppState, &modules); err != nil {
			t.Fatal(err)
		}
		var alteredStaking types.GenesisState
		if err := a.SDK.AppCodec().UnmarshalJSON(modules[types.ModuleName], &alteredStaking); err != nil {
			t.Fatal(err)
		}
		if err := change(&altered, modules, &alteredStaking); err != nil {
			t.Fatal(err)
		}
		altered.AppState, err = json.Marshal(modules)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(altered)
		if err != nil {
			t.Fatal(err)
		}
		return encoded
	}
	badCases := map[string][]byte{
		"duplicate-key": mutate(func(_ *SyntheticMultiValidatorTestDocument, modules map[string]json.RawMessage, stakingState *types.GenesisState) error {
			stakingState.Validators[1].ConsensusPubkey = stakingState.Validators[0].ConsensusPubkey
			modules[types.ModuleName] = a.SDK.AppCodec().MustMarshalJSON(stakingState)
			return nil
		}),
		"power-mismatch": mutate(func(_ *SyntheticMultiValidatorTestDocument, modules map[string]json.RawMessage, stakingState *types.GenesisState) error {
			stakingState.LastTotalPower = stakingState.LastTotalPower.AddRaw(1)
			modules[types.ModuleName] = a.SDK.AppCodec().MustMarshalJSON(stakingState)
			return nil
		}),
		"profile-mismatch": mutate(func(doc *SyntheticMultiValidatorTestDocument, _ map[string]json.RawMessage, _ *types.GenesisState) error {
			doc.Profile.Chain.EVMChainID = 768167
			return nil
		}),
		"denom-mismatch": mutate(func(_ *SyntheticMultiValidatorTestDocument, modules map[string]json.RawMessage, _ *types.GenesisState) error {
			var evm evmtypes.GenesisState
			if err := a.SDK.AppCodec().UnmarshalJSON(modules[evmtypes.ModuleName], &evm); err != nil {
				return err
			}
			evm.Params.EvmDenom = "alqc"
			modules[evmtypes.ModuleName] = a.SDK.AppCodec().MustMarshalJSON(&evm)
			return nil
		}),
		"supply-mismatch": mutate(func(_ *SyntheticMultiValidatorTestDocument, modules map[string]json.RawMessage, _ *types.GenesisState) error {
			var bank banktypes.GenesisState
			if err := a.SDK.AppCodec().UnmarshalJSON(modules[banktypes.ModuleName], &bank); err != nil {
				return err
			}
			bank.Supply = bank.Supply.Add(sdk.NewCoin("atest", sdkmath.OneInt()))
			modules[banktypes.ModuleName] = a.SDK.AppCodec().MustMarshalJSON(&bank)
			return nil
		}),
	}
	if _, err = CreateSyntheticMultiValidatorTestGenesis(a, 1); err == nil {
		t.Fatal("single validator must use the separate signed single-validator path")
	}
	for name, invalid := range badCases {
		t.Run(name, func(t *testing.T) {
			if err := ValidateSyntheticMultiValidatorTestGenesis(a, invalid); err == nil {
				t.Fatal("invalid multi-validator TEST genesis accepted")
			}
		})
	}

	validators := make([]*cmttypes.Validator, 4)
	for i := range validators {
		pubBytes, keyErr := SyntheticMultiValidatorPublicKey(i)
		if keyErr != nil {
			t.Fatal(keyErr)
		}
		validators[i] = cmttypes.NewValidator(cmted25519.PubKey(pubBytes), 1)
	}
	validatorSet := cmttypes.NewValidatorSet(validators)
	params := doc.Consensus.Params.ToProto()
	expectedUpdates := make(map[string]struct{}, 4)
	for i := range 4 {
		pubBytes, keyErr := SyntheticMultiValidatorPublicKey(i)
		if keyErr != nil {
			t.Fatal(keyErr)
		}
		expectedUpdates[string(pubBytes)] = struct{}{}
	}
	response, err := a.SDK.InitChain(&abci.RequestInitChain{ChainId: doc.ChainID, Time: doc.GenesisTime, InitialHeight: doc.InitialHeight, ConsensusParams: &params, Validators: cmttypes.TM2PB.ValidatorUpdates(validatorSet), AppStateBytes: doc.AppState})
	if err != nil {
		t.Fatal(err)
	}
	if response == nil || len(response.Validators) != 4 {
		t.Fatalf("expected four InitChain validator updates, got %+v", response)
	}
	for _, update := range response.Validators {
		if update.Power != 1 {
			t.Fatalf("unexpected voting power %d", update.Power)
		}
		key := string(update.PubKey.GetEd25519())
		if _, exists := expectedUpdates[key]; !exists {
			t.Fatalf("unexpected InitChain public key %x", []byte(key))
		}
		delete(expectedUpdates, key)
	}
	if len(expectedUpdates) != 0 {
		t.Fatal("one or more synthetic validators missing from InitChain updates")
	}
	if len(expectedUpdates) != 0 {
		t.Fatal("one or more synthetic validators missing from InitChain updates")
	}
	finalCommit := a.SDK.LastCommitID()
	if a.SDK.LastBlockHeight() != 0 || initialCommit.Version != finalCommit.Version || !bytes.Equal(initialCommit.Hash, finalCommit.Hash) {
		t.Fatalf("in-memory InitChain unexpectedly produced a block/commit: height=%d before=%+v after=%+v", a.SDK.LastBlockHeight(), initialCommit, finalCommit)
	}
	finalized, err := a.SDK.FinalizeBlock(&abci.RequestFinalizeBlock{Height: doc.InitialHeight, Time: doc.GenesisTime})
	if err != nil || finalized == nil || len(finalized.AppHash) == 0 {
		t.Fatalf("offline TEST first-state AppHash: len=%d err=%v", len(finalized.GetAppHash()), err)
	}
	finalCommit = a.SDK.LastCommitID()
	if a.SDK.LastBlockHeight() != 0 || initialCommit.Version != finalCommit.Version || !bytes.Equal(initialCommit.Hash, finalCommit.Hash) {
		t.Fatal("offline first-state hashing unexpectedly committed state")
	}
	validatorResults := make([]struct {
		PublicKeySHA256 string `json:"public_key_sha256"`
		Power           int64  `json:"power"`
	}, 0, len(response.Validators))
	for _, update := range response.Validators {
		keyHash := sha256.Sum256(update.PubKey.GetEd25519())
		validatorResults = append(validatorResults, struct {
			PublicKeySHA256 string `json:"public_key_sha256"`
			Power           int64  `json:"power"`
		}{PublicKeySHA256: hex.EncodeToString(keyHash[:]), Power: update.Power})
	}
	genesisHash := sha256.Sum256(data)
	result := independentInitChainResult{GenesisSHA256: hex.EncodeToString(genesisHash[:]),
		InitChainAppHash: hex.EncodeToString(response.AppHash), FirstStateAppHash: hex.EncodeToString(finalized.AppHash),
		ValidatorUpdates: validatorResults, Height: a.SDK.LastBlockHeight(), CommitUnchanged: true}
	if resultPath := os.Getenv("LQC_TEST_MULTIVALIDATOR_RESULT"); resultPath != "" {
		writeIndependentInitChainResult(t, resultPath, result)
	}
	t.Logf("synthetic 4-validator TEST InitChain PASS: genesis=%s init_app_hash=%s first_state_app_hash=%s validators=%d power=1 height=%d commit=false", result.GenesisSHA256, result.InitChainAppHash, result.FirstStateAppHash, len(result.ValidatorUpdates), result.Height)
}

func normalizeSyntheticTestGenesisTime(data []byte) ([]byte, error) {
	var doc SyntheticMultiValidatorTestDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	fixedTime := time.Date(2026, time.December, 20, 10, 7, 15, 403484582, time.UTC)
	oldTimeJSON := []byte(`"genesis_time": "` + doc.GenesisTime.Format(time.RFC3339Nano) + `"`)
	newTimeJSON := []byte(`"genesis_time": "` + fixedTime.Format(time.RFC3339Nano) + `"`)
	if bytes.Count(data, oldTimeJSON) != 1 {
		return nil, fmt.Errorf("generated TEST Genesis timestamp was not found exactly once")
	}
	return bytes.Replace(data, oldTimeJSON, newTimeJSON, 1), nil
}

func writeIndependentInitChainResult(t *testing.T, path string, result independentInitChainResult) {
	t.Helper()
	resultJSON, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(append(resultJSON, '\n')); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

type independentInitChainResult struct {
	GenesisSHA256     string `json:"genesis_sha256"`
	InitChainAppHash  string `json:"init_chain_app_hash"`
	FirstStateAppHash string `json:"first_state_app_hash"`
	ValidatorUpdates  []struct {
		PublicKeySHA256 string `json:"public_key_sha256"`
		Power           int64  `json:"power"`
	} `json:"validator_updates"`
	Height          int64 `json:"height"`
	CommitUnchanged bool  `json:"commit_unchanged"`
}

// Each planned TEST validator gets an independent Go test process and MemDB
// Core app. This avoids the process-global chain-config singleton while
// comparing the same Genesis and pre-commit AppHash outputs.
func TestSyntheticMultiValidatorGenesisIndependentInitChain(t *testing.T) {
	tempDir := t.TempDir()
	results := make([]independentInitChainResult, 4)
	for nodeIndex := range results {
		resultPath := filepath.Join(tempDir, fmt.Sprintf("node-%d-result.json", nodeIndex))
		command := exec.Command(os.Args[0], "-test.run=^TestSyntheticMultiValidatorTestGenesis$")
		command.Env = append(os.Environ(), "LQC_TEST_MULTIVALIDATOR_RESULT="+resultPath)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("node %d independent Core InitChain process: %v\n%s", nodeIndex, err, output)
		}
		data, err := os.ReadFile(resultPath)
		if err != nil {
			t.Fatalf("node %d InitChain result: %v", nodeIndex, err)
		}
		if err := json.Unmarshal(data, &results[nodeIndex]); err != nil {
			t.Fatalf("node %d InitChain result JSON: %v", nodeIndex, err)
		}
		if len(results[nodeIndex].ValidatorUpdates) != 4 || results[nodeIndex].Height != 0 || !results[nodeIndex].CommitUnchanged {
			t.Fatalf("node %d initial state result incomplete: %+v", nodeIndex, results[nodeIndex])
		}
	}
	for nodeIndex := 1; nodeIndex < len(results); nodeIndex++ {
		if !reflect.DeepEqual(results[0], results[nodeIndex]) {
			t.Fatalf("independent TEST node %d initial state differs from node 0: first=%+v got=%+v", nodeIndex, results[0], results[nodeIndex])
		}
	}
	t.Logf("four independent offline TEST InitChain processes match: genesis_sha256=%s init_app_hash=%s first_state_app_hash=%s validators=%d power=1 height=0 commit=false", results[0].GenesisSHA256, results[0].InitChainAppHash, results[0].FirstStateAppHash, len(results[0].ValidatorUpdates))
}
