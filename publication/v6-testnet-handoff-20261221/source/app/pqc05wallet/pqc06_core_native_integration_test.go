//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/genesis"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

// Run Core and the read-only PQC SDK fixture together against the synthetic
// four-validator TEST profile. The wallet fixture commitment remains a
// separate synthetic identity and is not a chain or validator proof.
func TestPQC06CoreNativeOfflineIntegration(t *testing.T) {
	home := t.TempDir()
	db := dbm.NewMemDB()
	a, err := app.New(log.NewNopLogger(), db, home)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	before := a.SDK.LastCommitID()
	raw, err := genesis.CreateSyntheticMultiValidatorTestGenesis(a, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := genesis.ValidateSyntheticMultiValidatorTestGenesis(a, raw); err != nil {
		t.Fatal(err)
	}
	var doc genesis.Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(doc.AppState, &state); err != nil {
		t.Fatal(err)
	}
	var bank banktypes.GenesisState
	if err := a.SDK.AppCodec().UnmarshalJSON(state[banktypes.ModuleName], &bank); err != nil {
		t.Fatal(err)
	}
	var staking stakingtypes.GenesisState
	if err := a.SDK.AppCodec().UnmarshalJSON(state[stakingtypes.ModuleName], &staking); err != nil {
		t.Fatal(err)
	}
	if len(staking.Validators) != 4 || len(staking.LastValidatorPowers) != 4 ||
		len(bank.DenomMetadata) != 1 || len(bank.Supply) != 1 || len(bank.Balances) != 1 {
		t.Fatal("expected the four-validator TEST initial state and bonded native supply")
	}
	metadata := bank.DenomMetadata[0]
	if metadata.Base != "atest" || metadata.Display != "test" || metadata.Symbol != "TEST" ||
		len(metadata.DenomUnits) != 2 || metadata.DenomUnits[1].Exponent != 18 ||
		metadata.Base != doc.Profile.Chain.NativeDenom || doc.Profile.Chain != a.Profile.Chain || doc.ChainID != a.Profile.Chain.CosmosChainID {
		t.Fatal("combined native metadata differs")
	}
	for _, validator := range staking.Validators {
		if validator.Status != stakingtypes.Bonded || validator.Jailed || validator.Tokens.Quo(sdk.DefaultPowerReduction).Int64() != 1 {
			t.Fatal("multi-validator TEST initial state differs from expected voting power")
		}
	}
	amount, err := chainconfig.PresentNativeAmount(a.Profile.Chain, metadata.Base, "1234567890123456789")
	if err != nil || amount.Amount != "1.234567890123456789" || amount.Symbol != metadata.Symbol {
		t.Fatalf("combined native display: %+v, %v", amount, err)
	}
	// Existing PQC synthetic in-memory query, with no sockets, real wallets,
	// signatures, actual Genesis commitment or committed application state.
	fixture, fixtureGenesis := pqc06ReadOnlyFixtureIdentity()
	addr := sdk.AccAddress(fixture[:])
	address, err := sdk.Bech32ifyAddressBytes(doc.Profile.Chain.Bech32Prefix, addr)
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, mldsa65.PublicKeySize)
	key[0] = 1
	const height int64 = 9007199254740993
	const version uint64 = 9007199254740995
	const sequence uint64 = 9007199254740997
	c := &pqc06ReadOnlyFixtureConn{response: pqc05.QueryWalletKeyResponse{
		Account: address, GenesisCommitment: append([]byte(nil), fixtureGenesis[:]...),
		EvmChainId: qshield.TestEVMChainID, Height: height,
		Registered: true, QuantumKey: key, KeyVersion: version, RegistrationSequence: sequence,
	}}
	if c.response.EvmChainId != doc.Profile.Chain.EVMChainID {
		t.Fatal("PQC synthetic query and multi-validator Genesis TEST EVM profiles differ")
	}
	view, err := QueryPQC06RecoveryPreview(context.Background(), c, pqc06ReadOnlyScope, addr, fixtureGenesis, height, version, sequence)
	if err != nil || c.calls != 1 {
		t.Fatalf("synthetic query: %v", err)
	}
	var b bytes.Buffer
	if err := view.WriteDisplayJSON(&b); err != nil {
		t.Fatal(err)
	}
	var display PQC06PreviewDisplay
	if err := json.Unmarshal(b.Bytes(), &display); err != nil {
		t.Fatal(err)
	}
	if display.Height != "9007199254740993" || display.Version != "9007199254740995" ||
		display.RegistrationSequence != "9007199254740997" || display.Disposition != "PREVIEW_ONLY" ||
		display.Scope != pqc06ReadOnlyScope || c.calls != 1 {
		t.Fatal("combined SDK display differs")
	}
	after := a.SDK.LastCommitID()
	if a.SDK.LastBlockHeight() != 0 || before.Version != after.Version || !bytes.Equal(before.Hash, after.Hash) {
		t.Fatal("combined offline check changed committed state")
	}
	for _, rel := range []string{"config/genesis.json", "config/priv_validator_key.json", "config/node_key.json"} {
		if _, err := os.Stat(filepath.Join(home, rel)); !os.IsNotExist(err) {
			t.Fatalf("unexpected artifact: %s", rel)
		}
	}
	t.Logf("COMBINED_CORE_PQC_MULTIVALIDATOR validators=%d power=%d base=%s display=%s native_amount=%s committed_height=%d fixture_height=%s scope=%s",
		len(staking.Validators), staking.LastTotalPower.Int64(), metadata.Base, metadata.Display, amount.Amount, a.SDK.LastBlockHeight(), display.Height, display.Scope)
	if dir := os.Getenv("LQC_PQC06_EXPORT_TEST_DIR"); dir != "" {
		path := filepath.Join(dir, "combined.json")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		writeErr := view.WriteDisplayJSON(f)
		closeErr := f.Close()
		if writeErr != nil || closeErr != nil {
			t.Fatalf("combined display export: %v / %v", writeErr, closeErr)
		}
	}
}

// TestPQC06CommittedBlockRestorePreviewContinuity checks Core's persisted
// TEST height/validator state and the read-only PQC SDK preview response before
// and after reopening an independent closed-DB copy. The preview connection is
// synthetic and does not attest chain identity or consensus.
func TestPQC06CommittedBlockRestorePreviewContinuity(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "source-db")
	createdPath := filepath.Join(root, "created.json")
	if output := runPQC06PersistentChild(t, "create", dbPath, createdPath, ""); output != "" {
		t.Fatalf("create persistent Core/PQC TEST state: %s", output)
	}
	backupPath := filepath.Join(root, "restored-db")
	if err := copyPQC06ClosedDBTree(dbPath, backupPath); err != nil {
		t.Fatal(err)
	}
	originalObserved := filepath.Join(root, "original-observed.json")
	if output := runPQC06PersistentChild(t, "observe", dbPath, originalObserved, createdPath); output != "" {
		t.Fatalf("reopen original Core/PQC TEST DB: %s", output)
	}
	restoredObserved := filepath.Join(root, "restored-observed.json")
	if output := runPQC06PersistentChild(t, "observe", backupPath, restoredObserved, createdPath); output != "" {
		t.Fatalf("restore Core/PQC TEST DB: %s", output)
	}
	original, err := os.ReadFile(originalObserved)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(restoredObserved)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, restored) {
		t.Fatalf("Core/PQC SDK observations differ after backup restore: original=%s restored=%s", original, restored)
	}
	created, err := os.ReadFile(createdPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(created, restored) {
		t.Fatalf("Core/PQC SDK observation changed after DB copy restore: created=%s restored=%s", created, restored)
	}
	var observation pqc06PersistentObservation
	if err := json.Unmarshal(restored, &observation); err != nil {
		t.Fatal(err)
	}
	t.Logf("CORE_PQC_RESTORE_CONTINUITY height=%d commit_version=%d app_hash=%s validator_count=%d core_state_and_sdk_preview_preserved=true synthetic_fixture_only=true", observation.Height, observation.CommitVersion, observation.AppHash, observation.ValidatorCount)
}

type pqc06PersistentObservation struct {
	Height         int64           `json:"height"`
	CommitVersion  int64           `json:"commit_version"`
	AppHash        string          `json:"app_hash"`
	ValidatorCount int             `json:"validator_count"`
	SDKDisplay     json.RawMessage `json:"sdk_display"`
}

func TestPQC06CommittedBlockRestorePreviewContinuityChild(t *testing.T) {
	mode := os.Getenv("LQC_PQC06_PERSISTENT_MODE")
	if mode == "" {
		t.Skip("child-only persistent Core/PQC TEST runner")
	}
	dbPath := os.Getenv("LQC_PQC06_PERSISTENT_DB")
	resultPath := os.Getenv("LQC_PQC06_PERSISTENT_RESULT")
	expectedPath := os.Getenv("LQC_PQC06_PERSISTENT_EXPECTED")
	db, err := dbm.NewGoLevelDB("application", dbPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	application, err := app.New(log.NewNopLogger(), db, filepath.Join(filepath.Dir(dbPath), "home"))
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := application.Close(); err != nil {
			t.Error(err)
		}
	}()

	if mode == "create" {
		data, err := genesis.CreateSyntheticMultiValidatorTestGenesis(application, 4)
		if err != nil {
			t.Fatal(err)
		}
		var document genesis.Document
		if err := json.Unmarshal(data, &document); err != nil {
			t.Fatal(err)
		}
		validators := make([]*cmttypes.Validator, 4)
		for i := range validators {
			key, err := genesis.SyntheticMultiValidatorPublicKey(i)
			if err != nil {
				t.Fatal(err)
			}
			validators[i] = cmttypes.NewValidator(cmted25519.PubKey(key), 1)
		}
		params := document.Consensus.Params.ToProto()
		initialized, err := application.SDK.InitChain(&abci.RequestInitChain{ChainId: document.ChainID, Time: document.GenesisTime, InitialHeight: document.InitialHeight, ConsensusParams: &params, Validators: cmttypes.TM2PB.ValidatorUpdates(cmttypes.NewValidatorSet(validators)), AppStateBytes: document.AppState})
		if err != nil || initialized == nil || len(initialized.Validators) != 4 {
			t.Fatalf("synthetic Core InitChain: response=%+v err=%v", initialized, err)
		}
		finalized, err := application.SDK.FinalizeBlock(&abci.RequestFinalizeBlock{Height: document.InitialHeight, Time: document.GenesisTime})
		if err != nil || finalized == nil {
			t.Fatalf("synthetic Core first TEST block: response=%+v err=%v", finalized, err)
		}
		if _, err := application.SDK.Commit(); err != nil {
			t.Fatal(err)
		}
		for height := document.InitialHeight + 1; height <= 3; height++ {
			blockTime := document.GenesisTime.Add(time.Duration(height) * time.Minute)
			finalized, err = application.SDK.FinalizeBlock(&abci.RequestFinalizeBlock{Height: height, Time: blockTime})
			if err != nil || finalized == nil {
				t.Fatalf("synthetic Core TEST block %d: response=%+v err=%v", height, finalized, err)
			}
			if _, err := application.SDK.Commit(); err != nil {
				t.Fatalf("synthetic Core TEST block %d commit: %v", height, err)
			}
		}
	} else if mode != "observe" {
		t.Fatalf("unknown persistent Core/PQC mode %q", mode)
	}

	if application.SDK.LastBlockHeight() != 3 || application.SDK.LastCommitID().Version != 3 {
		t.Fatalf("Core persisted height/version mismatch: height=%d commit=%+v", application.SDK.LastBlockHeight(), application.SDK.LastCommitID())
	}
	context := application.SDK.NewNextBlockContext(cmtproto.Header{ChainID: application.SDK.ChainID(), Height: 4})
	coreValidators, err := application.SDK.StakingKeeper.GetAllValidators(context)
	if err != nil || len(coreValidators) != 4 {
		t.Fatalf("Core state query after committed TEST blocks: validators=%d err=%v", len(coreValidators), err)
	}
	observation := pqc06ObserveCommittedCoreState(t, application.SDK.ChainID(), application.Profile.Chain.EVMChainID, application.SDK.LastBlockHeight(), application.SDK.LastCommitID().Version, application.SDK.LastCommitID().Hash, len(coreValidators))
	if mode == "observe" {
		expected, err := os.ReadFile(expectedPath)
		if err != nil {
			t.Fatal(err)
		}
		var expectedObservation pqc06PersistentObservation
		if err := json.Unmarshal(expected, &expectedObservation); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(observation)
		if err != nil {
			t.Fatal(err)
		}
		var actualObservation pqc06PersistentObservation
		if err := json.Unmarshal(encoded, &actualObservation); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(expectedObservation, actualObservation) {
			t.Fatalf("Core/PQC restored observation differs: expected=%+v actual=%+v", expectedObservation, actualObservation)
		}
	}
	encoded, err := json.Marshal(observation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resultPath, encoded, 0600); err != nil {
		t.Fatal(err)
	}
}

func pqc06ObserveCommittedCoreState(t *testing.T, chainID string, evmChainID uint64, height int64, version int64, appHash []byte, validatorCount int) pqc06PersistentObservation {
	t.Helper()
	if chainID != "lqc-devnet-test-1" || evmChainID == 0 || height != version || validatorCount != 4 || len(appHash) == 0 {
		t.Fatalf("unexpected committed Core TEST state: chain=%s evm=%d height=%d version=%d validators=%d", chainID, evmChainID, height, version, validatorCount)
	}
	fixture, fixtureGenesis := pqc06ReadOnlyFixtureIdentity()
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, sdk.AccAddress(fixture[:]))
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, mldsa65.PublicKeySize)
	key[0] = 1
	connection := &pqc06ReadOnlyFixtureConn{response: pqc05.QueryWalletKeyResponse{Account: address, GenesisCommitment: append([]byte(nil), fixtureGenesis[:]...), EvmChainId: evmChainID, Height: height, Registered: true, QuantumKey: key, KeyVersion: uint64(version), RegistrationSequence: 1}}
	view, err := QueryPQC06RecoveryPreview(context.Background(), connection, pqc06ReadOnlyScope, sdk.AccAddress(fixture[:]), fixtureGenesis, height, uint64(version), 1)
	if err != nil || connection.calls != 1 {
		t.Fatalf("PQC SDK committed-state preview: err=%v calls=%d response_account=%s expected_account=%s evm=%d expected_evm=%d height=%d key_version=%d sequence=%d genesis_match=%v", err, connection.calls, connection.response.Account, address, connection.response.EvmChainId, qshield.TestEVMChainID, connection.response.Height, connection.response.KeyVersion, connection.response.RegistrationSequence, bytes.Equal(connection.response.GenesisCommitment, fixtureGenesis[:]))
	}
	var display bytes.Buffer
	if err := view.WriteDisplayJSON(&display); err != nil {
		t.Fatal(err)
	}
	return pqc06PersistentObservation{Height: height, CommitVersion: version, AppHash: fmt.Sprintf("%x", appHash), ValidatorCount: validatorCount, SDKDisplay: append(json.RawMessage(nil), display.Bytes()...)}
}

func runPQC06PersistentChild(t *testing.T, mode, dbPath, resultPath, expectedPath string) string {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestPQC06CommittedBlockRestorePreviewContinuityChild$")
	command.Env = append(os.Environ(), "LQC_PQC06_PERSISTENT_MODE="+mode, "LQC_PQC06_PERSISTENT_DB="+dbPath, "LQC_PQC06_PERSISTENT_RESULT="+resultPath, "LQC_PQC06_PERSISTENT_EXPECTED="+expectedPath)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("%v\n%s", err, output)
	}
	return ""
}

func copyPQC06ClosedDBTree(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return os.MkdirAll(destination, 0700)
		}
		target := filepath.Join(destination, relative)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refuse symlink in closed TEST DB backup: %s", relative)
		}
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refuse non-regular object in closed TEST DB backup: %s", relative)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}
