//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/client"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	secp "github.com/decred/dcrd/dcrec/secp256k1/v4"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

type pqcTestTransactionState struct {
	Height               int64                               `json:"height"`
	CommitVersion        int64                               `json:"commit_version"`
	AppHash              string                              `json:"app_hash"`
	TransactionSHA256    string                              `json:"transaction_sha256"`
	TransactionCode      uint32                              `json:"transaction_code"`
	TransactionLog       string                              `json:"transaction_log"`
	WalletQueryHeight    int64                               `json:"wallet_query_height"`
	WalletKeySHA256      string                              `json:"wallet_key_sha256"`
	WalletKeyVersion     uint64                              `json:"wallet_key_version"`
	RegistrationSequence uint64                              `json:"registration_sequence"`
	WalletObservation    pqc05wallet.TestDBWalletObservation `json:"wallet_observation"`
	Validators           []pqcTestValidatorState             `json:"validators"`
}

type pqcTestValidatorState struct {
	OperatorAddress string `json:"operator_address"`
	ConsensusKeySHA string `json:"consensus_key_sha256"`
	VotingPower     int64  `json:"voting_power"`
	Status          string `json:"status"`
}

type pqcTestTransactionRun struct {
	GenesisCommitment string                  `json:"genesis_commitment"`
	Registration      pqcTestTransactionState `json:"registration"`
	Rotation          pqcTestTransactionState `json:"rotation"`
	DuplicateReplay   pqcTestTransactionState `json:"duplicate_replay"`
}

// TestPQC05FourIndependentTransactionDBsAndRestoredReplay executes a real
// signed registration and key-rotation flow through Core's SDK. It verifies
// database-backed queries and a stale rotation replay across four stores.
func TestPQC05FourIndependentTransactionDBsAndRestoredReplay(t *testing.T) {
	root := t.TempDir()
	genesisPath := filepath.Join(root, "shared-test-app-state.json")
	if output := runPQCTransactionDBChild(t, "setup", "", genesisPath, "", ""); output != "" {
		t.Fatalf("create shared synthetic TEST-only Genesis: %s", output)
	}
	const peers = 4
	dbPaths := make([]string, peers)
	created := make([]pqcTestTransactionRun, peers)
	txPath := filepath.Join(root, "shared-signed-registration.tx")
	for i := range peers {
		dbPaths[i] = filepath.Join(root, fmt.Sprintf("db-%d", i))
		resultPath := filepath.Join(root, fmt.Sprintf("db-%d-registration.json", i))
		mode := "apply-shared"
		if i == 0 {
			mode = "create"
		}
		if output := runPQCTransactionDBChild(t, mode, dbPaths[i], genesisPath, txPath, resultPath); output != "" {
			t.Fatalf("create TEST DB %d and process registration: %s", i, output)
		}
		created[i] = readPQCTransactionRun(t, resultPath)
	}
	for i := 1; i < peers; i++ {
		if !reflect.DeepEqual(created[0], created[i]) {
			t.Fatalf("TEST registration/rotation transaction result in DB %d differs from DB 0: db0=%+v db%d=%+v", i, created[0], i, created[i])
		}
	}
	backupPath := filepath.Join(root, "db-0-height-3-backup")
	if err := copyClosedTransactionDB(dbPaths[0], backupPath); err != nil {
		t.Fatal(err)
	}
	backupTreeSHA, err := hashClosedTransactionDB(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	sourceTreeSHA, err := hashClosedTransactionDB(dbPaths[0])
	if err != nil || sourceTreeSHA != backupTreeSHA {
		t.Fatalf("height-2 TEST DB backup mismatch: source=%s backup=%s err=%v", sourceTreeSHA, backupTreeSHA, err)
	}

	results := make([]pqcTestTransactionState, 0, peers+1)
	for i := range peers {
		observed := filepath.Join(root, fmt.Sprintf("db-%d-duplicate-replay.json", i))
		if output := runPQCTransactionDBChild(t, "replay", dbPaths[i], genesisPath, txPath, observed); output != "" {
			t.Fatalf("replay duplicate transaction in DB %d: %s", i, output)
		}
		run := readPQCTransactionRun(t, observed)
		if !reflect.DeepEqual(run.Rotation, created[i].Rotation) || run.DuplicateReplay.TransactionCode == 0 {
			t.Fatalf("DB %d replay did not preserve rotated key state or reject stale rotation: %+v", i, run)
		}
		results = append(results, run.DuplicateReplay)
	}
	restoredResult := filepath.Join(root, "db-0-restored-duplicate-replay.json")
	if output := runPQCTransactionDBChild(t, "replay", backupPath, genesisPath, txPath, restoredResult); output != "" {
		t.Fatalf("replay duplicate transaction after restore: %s", output)
	}
	restoredRun := readPQCTransactionRun(t, restoredResult)
	if !reflect.DeepEqual(restoredRun.Rotation, created[0].Rotation) || restoredRun.DuplicateReplay.TransactionCode == 0 {
		t.Fatalf("restored DB did not reject stale rotation or retain wallet state: %+v", restoredRun)
	}
	for i, state := range results {
		if !reflect.DeepEqual(state, results[0]) {
			t.Fatalf("duplicate replay result in DB %d differs from peer DBs", i)
		}
	}
	if !reflect.DeepEqual(restoredRun.DuplicateReplay, results[0]) {
		t.Fatalf("restored duplicate replay differs: peers=%+v restored=%+v", results[0], restoredRun.DuplicateReplay)
	}
	if exportDir := os.Getenv("LQC_CORE_WALLET_CLIENT_E2E_DIR"); exportDir != "" {
		if err := os.MkdirAll(exportDir, 0700); err != nil {
			t.Fatal(err)
		}
		for name, observation := range map[string]pqc05wallet.TestDBWalletObservation{
			"core-registration.json": created[0].Registration.WalletObservation,
			"core-rotation.json":     created[0].Rotation.WalletObservation,
		} {
			data, err := json.Marshal(observation)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(exportDir, name)
			file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				t.Fatalf("create new actual Core TEST SDK export %s: %v", name, err)
			}
			if _, err := file.Write(data); err != nil {
				_ = file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	validator := created[0].Rotation.Validators[0]
	t.Logf("PQC_TEST_ROTATION_DB_FOURWAY registration_app_hash=%s registration_tx_sha256=%s rotated_app_hash=%s rotation_tx_sha256=%s rotated_key_sha256=%s rotated_version=%d rotated_sequence=%d height4_app_hash=%s stale_rotation_code=%d restore_tree_sha256=%s validator_count=%d validator_power=%d validator_status=%s sdk_db_query=true peers=4 actual_consensus=false", created[0].Registration.AppHash, created[0].Registration.TransactionSHA256, created[0].Rotation.AppHash, created[0].Rotation.TransactionSHA256, created[0].Rotation.WalletKeySHA256, created[0].Rotation.WalletKeyVersion, created[0].Rotation.RegistrationSequence, results[0].AppHash, results[0].TransactionCode, backupTreeSHA, len(created[0].Rotation.Validators), validator.VotingPower, validator.Status)
}

func TestPQC05FourIndependentTransactionDBsChild(t *testing.T) {
	mode := os.Getenv("LQC_PQC_TX_DB_MODE")
	if mode == "" {
		t.Skip("child-only synthetic TEST transaction DB runner")
	}
	genesisPath := os.Getenv("LQC_PQC_TX_DB_GENESIS")
	dbPath := os.Getenv("LQC_PQC_TX_DB_PATH")
	txPath := os.Getenv("LQC_PQC_TX_DB_TX")
	resultPath := os.Getenv("LQC_PQC_TX_DB_RESULT")
	if mode == "setup" {
		plain, err := app.New(log.NewNopLogger(), dbm.NewMemDB(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer plain.Close()
		owner, _, _, _, _, policy, validatorSet := deterministicPQCTransactionMaterial(t)
		recipient := sdk.AccAddress(bytes.Repeat([]byte{0x64}, 20))
		raw := qshieldGenesis(t, plain, validatorSet, recipient, policy, owner)
		if err := os.WriteFile(genesisPath, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	rawGenesis, err := os.ReadFile(genesisPath)
	if err != nil {
		t.Fatal(err)
	}
	owner, quantumPublic, quantumPrivate, alternatePublic, alternatePrivate, policy, validatorSet := deterministicPQCTransactionMaterial(t)
	genesisTime := time.Unix(1_800_000_000, 0).UTC()
	params := cmttypes.DefaultConsensusParams().ToProto()
	init := &abci.RequestInitChain{ChainId: qshield.TestChainID, Time: genesisTime, InitialHeight: 1,
		AppStateBytes: rawGenesis, ConsensusParams: &params, Validators: cmttypes.TM2PB.ValidatorUpdates(validatorSet)}
	genesisCommitment, err := qshield.TestGenesisCommitment(init)
	if err != nil {
		t.Fatal(err)
	}
	genesisHash := genesisCommitment
	db, err := dbm.NewGoLevelDB("application", dbPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	application, _, err := app.NewQShieldWalletEnrollmentTest(log.NewNopLogger(), db, filepath.Join(dbPath, "home"), qshield.TestConfig{
		GenesisCommitment: genesisHash, KeyVersion: 1, ClassicalPublicKey: policy.ClassicalPublicKey, QuantumPublicKey: quantumPublic.Bytes(),
	})
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := application.Close(); err != nil {
			t.Error(err)
		}
	}()

	address := sdk.AccAddress(owner.PubKey().Address())
	queryWallet := func(height int64) pqc05wallet.WalletKeyState {
		t.Helper()
		conn := client.Context{}.WithCodec(application.SDK.AppCodec()).WithClient(localCometWalletQuery{query: application.SDK.Query})
		state, err := pqc05wallet.QueryWalletKey(context.Background(), conn.WithHeight(height), address, genesisHash)
		if err != nil {
			t.Fatalf("read-only PQC SDK query at TEST DB height %d: %v", height, err)
		}
		return state
	}
	finalize := func(height int64, txs ...[]byte) *abci.ResponseFinalizeBlock {
		t.Helper()
		blockHash := sha256.Sum256([]byte(fmt.Sprintf("PQC-TEST-BLOCK-%d", height)))
		response, err := application.SDK.FinalizeBlock(&abci.RequestFinalizeBlock{Height: height,
			Time: genesisTime.Add(time.Duration(height) * time.Minute), Hash: blockHash[:], ProposerAddress: validatorSet.Validators[0].Address, Txs: txs})
		if err != nil {
			t.Fatalf("FinalizeBlock height %d: %v", height, err)
		}
		if _, err := application.SDK.Commit(); err != nil {
			t.Fatalf("Commit height %d: %v", height, err)
		}
		if application.SDK.LastBlockHeight() != height || application.SDK.LastCommitID().Version != height || !bytes.Equal(application.SDK.LastCommitID().Hash, response.AppHash) {
			t.Fatalf("commit state mismatch at height %d", height)
		}
		return response
	}
	var output pqcTestTransactionRun
	output.GenesisCommitment = hex.EncodeToString(genesisHash[:])
	if mode == "create" || mode == "apply-shared" {
		if _, err := application.SDK.InitChain(init); err != nil {
			t.Fatal(err)
		}
		block1 := finalize(1)
		if len(block1.TxResults) != 0 {
			t.Fatal("unexpected transaction result in initial empty TEST block")
		}
		account, err := application.SDK.CreateQueryContext(1, false)
		if err != nil {
			t.Fatal(err)
		}
		accountState := application.SDK.AccountKeeper.GetAccount(account, address)
		if accountState == nil {
			t.Fatal("TEST transaction signer missing from initialized DB")
		}
		var tx []byte
		if mode == "create" {
			wallet, err := pqc05wallet.New()
			if err != nil {
				t.Fatal(err)
			}
			options := pqc05wallet.EnrollmentOptions{Genesis: genesisHash, ExpiryHeight: 50,
				AccountNumber: accountState.GetAccountNumber(), AccountSequence: accountState.GetSequence(), GasLimit: 500_000,
				Fee: sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000)}
			tx, err = wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, options)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(txPath, tx, 0600); err != nil {
				t.Fatal(err)
			}
		} else {
			tx, err = os.ReadFile(txPath)
			if err != nil {
				t.Fatal(err)
			}
		}
		txHash := sha256.Sum256(tx)
		block2 := finalize(2, tx)
		if len(block2.TxResults) != 1 || block2.TxResults[0].Code != 0 {
			t.Fatalf("registration transaction failed: %+v", block2.GetTxResults())
		}
		query := queryWallet(2)
		walletObservation, err := pqc05wallet.NewTestDBWalletObservation(query)
		if err != nil {
			t.Fatalf("sanitize registration SDK state for CLI/client: %v", err)
		}
		keyHash := sha256.Sum256(query.PublicKey[:])
		if !query.Registered || query.Version != 1 || query.RegistrationSequence != 1 || query.Height != 2 {
			t.Fatalf("actual TEST DB PQC query after registration differs: %+v", query)
		}
		output.Registration = pqcTestTransactionState{Height: 2, CommitVersion: application.SDK.LastCommitID().Version,
			AppHash: hex.EncodeToString(application.SDK.LastCommitID().Hash), TransactionSHA256: hex.EncodeToString(txHash[:]),
			TransactionCode: block2.TxResults[0].Code, TransactionLog: block2.TxResults[0].Log, WalletQueryHeight: query.Height,
			WalletKeySHA256: hex.EncodeToString(keyHash[:]), WalletKeyVersion: query.Version, RegistrationSequence: query.RegistrationSequence,
			WalletObservation: walletObservation,
			Validators:        queryPQCTransactionValidators(t, application, 2)}
		rotationPath := txPath + ".rotation"
		var rotationTx []byte
		if mode == "create" {
			wallet, err := pqc05wallet.New()
			if err != nil {
				t.Fatal(err)
			}
			rotationAccount, err := application.SDK.CreateQueryContext(2, false)
			if err != nil {
				t.Fatal(err)
			}
			accountState := application.SDK.AccountKeeper.GetAccount(rotationAccount, address)
			if accountState == nil {
				t.Fatal("TEST rotation signer missing after registration")
			}
			options := pqc05wallet.EnrollmentOptions{Genesis: genesisHash, ExpiryHeight: 50,
				AccountNumber: accountState.GetAccountNumber(), AccountSequence: accountState.GetSequence(), GasLimit: 500_000,
				Fee: sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000)}
			rotationTx, err = wallet.SignKeyRotation(context.Background(), owner, quantumPrivate, alternatePrivate,
				pqc05wallet.RotationOptions{EnrollmentOptions: options, CurrentKeyVersion: 1, RegistrationSequence: 1})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(rotationPath, rotationTx, 0600); err != nil {
				t.Fatal(err)
			}
		} else {
			rotationTx, err = os.ReadFile(rotationPath)
			if err != nil {
				t.Fatal(err)
			}
		}
		rotationHash := sha256.Sum256(rotationTx)
		block3 := finalize(3, rotationTx)
		if len(block3.TxResults) != 1 || block3.TxResults[0].Code != 0 {
			t.Fatalf("key-rotation transaction failed: %+v", block3.GetTxResults())
		}
		rotated := queryWallet(3)
		rotatedObservation, err := pqc05wallet.NewTestDBWalletObservation(rotated)
		if err != nil {
			t.Fatalf("sanitize rotated SDK state for CLI/client: %v", err)
		}
		rotatedKeyHash := sha256.Sum256(rotated.PublicKey[:])
		wantAlternateHash := sha256.Sum256(alternatePublic.Bytes())
		if !rotated.Registered || rotated.Version != 2 || rotated.RegistrationSequence != 2 || rotated.Height != 3 ||
			!bytes.Equal(rotated.PublicKey[:], alternatePublic.Bytes()) || !bytes.Equal(rotatedKeyHash[:], wantAlternateHash[:]) {
			t.Fatalf("actual TEST DB PQC query after key rotation differs: %+v", rotated)
		}
		output.Rotation = pqcTestTransactionState{Height: 3, CommitVersion: application.SDK.LastCommitID().Version,
			AppHash: hex.EncodeToString(application.SDK.LastCommitID().Hash), TransactionSHA256: hex.EncodeToString(rotationHash[:]),
			TransactionCode: block3.TxResults[0].Code, TransactionLog: block3.TxResults[0].Log, WalletQueryHeight: rotated.Height,
			WalletKeySHA256: hex.EncodeToString(rotatedKeyHash[:]), WalletKeyVersion: rotated.Version, RegistrationSequence: rotated.RegistrationSequence,
			WalletObservation: rotatedObservation,
			Validators:        queryPQCTransactionValidators(t, application, 3)}
	} else if mode == "replay" {
		if application.SDK.LastBlockHeight() != 3 || application.SDK.LastCommitID().Version != 3 {
			t.Fatalf("rotation replay requires DB at persisted height 3, found height=%d version=%d", application.SDK.LastBlockHeight(), application.SDK.LastCommitID().Version)
		}
		rotationTx, err := os.ReadFile(txPath + ".rotation")
		if err != nil {
			t.Fatal(err)
		}
		before := queryWallet(3)
		beforeObservation, err := pqc05wallet.NewTestDBWalletObservation(before)
		if err != nil {
			t.Fatalf("sanitize restored SDK state for CLI/client: %v", err)
		}
		beforeHash := sha256.Sum256(before.PublicKey[:])
		rotationHash := sha256.Sum256(rotationTx)
		if !before.Registered || before.Version != 2 || before.RegistrationSequence != 2 {
			t.Fatalf("restored TEST DB is missing rotated key at height 3: %+v", before)
		}
		output.Rotation = pqcTestTransactionState{Height: before.Height, CommitVersion: application.SDK.LastCommitID().Version,
			AppHash: hex.EncodeToString(application.SDK.LastCommitID().Hash), TransactionSHA256: hex.EncodeToString(rotationHash[:]),
			WalletQueryHeight: before.Height, WalletKeySHA256: hex.EncodeToString(beforeHash[:]), WalletKeyVersion: before.Version,
			RegistrationSequence: before.RegistrationSequence, WalletObservation: beforeObservation,
			Validators: queryPQCTransactionValidators(t, application, 3)}
		block4 := finalize(4, rotationTx)
		if len(block4.TxResults) != 1 || block4.TxResults[0].Code == 0 {
			t.Fatalf("stale rotation transaction replay was not rejected: %+v", block4.GetTxResults())
		}
		after := queryWallet(4)
		afterObservation, err := pqc05wallet.NewTestDBWalletObservation(after)
		if err != nil {
			t.Fatalf("sanitize post-replay SDK state for CLI/client: %v", err)
		}
		afterHash := sha256.Sum256(after.PublicKey[:])
		if !after.Registered || after.Version != before.Version || after.RegistrationSequence != before.RegistrationSequence || !bytes.Equal(after.PublicKey[:], before.PublicKey[:]) {
			t.Fatalf("stale rotation replay changed registered TEST state: before=%+v after=%+v", before, after)
		}
		output.DuplicateReplay = pqcTestTransactionState{Height: 4, CommitVersion: application.SDK.LastCommitID().Version,
			AppHash: hex.EncodeToString(application.SDK.LastCommitID().Hash), TransactionSHA256: hex.EncodeToString(rotationHash[:]),
			TransactionCode: block4.TxResults[0].Code, TransactionLog: block4.TxResults[0].Log, WalletQueryHeight: after.Height,
			WalletKeySHA256: hex.EncodeToString(afterHash[:]), WalletKeyVersion: after.Version, RegistrationSequence: after.RegistrationSequence,
			WalletObservation: afterObservation,
			Validators:        queryPQCTransactionValidators(t, application, 3)}
	} else {
		t.Fatalf("unknown PQC TEST DB worker mode %q", mode)
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resultPath, encoded, 0600); err != nil {
		t.Fatal(err)
	}
}

func queryPQCTransactionValidators(t *testing.T, application *app.App, height int64) []pqcTestValidatorState {
	t.Helper()
	ctx, err := application.SDK.CreateQueryContext(height, false)
	if err != nil {
		t.Fatal(err)
	}
	validators, err := application.SDK.StakingKeeper.GetAllValidators(ctx)
	if err != nil {
		t.Fatal(err)
	}
	states := make([]pqcTestValidatorState, 0, len(validators))
	for _, validator := range validators {
		pub, ok := validator.ConsensusPubkey.GetCachedValue().(cryptotypes.PubKey)
		if !ok {
			t.Fatalf("TEST validator %s has no consensus public key", validator.OperatorAddress)
		}
		power := validator.Tokens.Quo(sdk.DefaultPowerReduction)
		if !power.IsInt64() {
			t.Fatalf("TEST validator %s voting power is not int64", validator.OperatorAddress)
		}
		keyHash := sha256.Sum256(pub.Bytes())
		states = append(states, pqcTestValidatorState{OperatorAddress: validator.OperatorAddress,
			ConsensusKeySHA: hex.EncodeToString(keyHash[:]), VotingPower: power.Int64(), Status: validator.Status.String()})
	}
	sort.Slice(states, func(i, j int) bool { return states[i].OperatorAddress < states[j].OperatorAddress })
	return states
}

func deterministicPQCTransactionMaterial(t *testing.T) (*ethkeys.PrivKey, *mldsa65.PublicKey, *mldsa65.PrivateKey, *mldsa65.PublicKey, *mldsa65.PrivateKey, qshield.TestGenesisPolicy, *cmttypes.ValidatorSet) {
	t.Helper()
	owner := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{0x62}, 32)}
	classical := secp.PrivKeyFromBytes(owner.Key)
	quantumSeed := sha256.Sum256([]byte("PQC-05 public TEST four-db transaction consistency"))
	quantumPublic, quantumPrivate := mldsa65.NewKeyFromSeed(&quantumSeed)
	alternateSeed := sha256.Sum256([]byte("PQC-05 alternate public TEST four-db transaction consistency"))
	alternatePublic, alternatePrivate := mldsa65.NewKeyFromSeed(&alternateSeed)
	validatorKey := cmted25519.GenPrivKeyFromSecret([]byte("PQC TEST four-db deterministic validator"))
	validator := cmttypes.NewValidator(validatorKey.PubKey(), 1)
	policy := qshield.TestGenesisPolicy{KeyVersion: 1, ClassicalPublicKey: classical.PubKey().SerializeCompressed(), QuantumPublicKey: quantumPublic.Bytes()}
	return owner, quantumPublic, quantumPrivate, alternatePublic, alternatePrivate, policy, cmttypes.NewValidatorSet([]*cmttypes.Validator{validator})
}

func runPQCTransactionDBChild(t *testing.T, mode, dbPath, genesisPath, txPath, resultPath string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPQC05FourIndependentTransactionDBsChild$")
	command.Env = append(os.Environ(), "LQC_PQC_TX_DB_MODE="+mode, "LQC_PQC_TX_DB_PATH="+dbPath,
		"LQC_PQC_TX_DB_GENESIS="+genesisPath, "LQC_PQC_TX_DB_TX="+txPath, "LQC_PQC_TX_DB_RESULT="+resultPath)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("%v\n%s", err, output)
	}
	return ""
}

func readPQCTransactionRun(t *testing.T, path string) pqcTestTransactionRun {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var run pqcTestTransactionRun
	if err := json.Unmarshal(data, &run); err != nil {
		t.Fatal(err)
	}
	return run
}

func copyClosedTransactionDB(source, destination string) error {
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
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refuse symlink in closed TEST DB: %s", relative)
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refuse non-regular object in closed TEST DB: %s", relative)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func hashClosedTransactionDB(root string) (string, error) {
	files := make([]string, 0)
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("invalid object in closed TEST DB: %s", path)
		}
		files = append(files, path)
		return nil
	}); err != nil {
		return "", err
	}
	sort.Strings(files)
	digest := sha256.New()
	for _, path := range files {
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return "", err
		}
		_, _ = io.WriteString(digest, filepath.ToSlash(relative)+"\x00")
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		fileDigest := sha256.New()
		_, copyErr := io.Copy(fileDigest, file)
		closeErr := file.Close()
		if copyErr != nil || closeErr != nil {
			return "", fmt.Errorf("read closed TEST DB file %s: copy=%v close=%v", relative, copyErr, closeErr)
		}
		_, _ = digest.Write(fileDigest.Sum(nil))
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
