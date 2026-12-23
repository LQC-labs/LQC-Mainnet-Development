// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	"bytes"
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

	"cosmossdk.io/log/v2"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	abci "github.com/cometbft/cometbft/abci/types"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

type persistentValidatorState struct {
	OperatorAddress string `json:"operator_address"`
	ConsensusKeySHA string `json:"consensus_key_sha256"`
	VotingPower     int64  `json:"voting_power"`
	Bonded          bool   `json:"bonded"`
}

type persistentGenesisNodeResult struct {
	GenesisSHA256     string                     `json:"genesis_sha256"`
	InitChainAppHash  string                     `json:"init_chain_app_hash"`
	FirstStateAppHash string                     `json:"first_state_app_hash"`
	CommitVersion     int64                      `json:"commit_version"`
	CommitAppHash     string                     `json:"commit_app_hash"`
	BlockHeight       int64                      `json:"block_height"`
	Validators        []persistentValidatorState `json:"validators"`
	ValidatorUpdates  []struct {
		ConsensusKeySHA string `json:"consensus_key_sha256"`
		VotingPower     int64  `json:"voting_power"`
	} `json:"validator_updates"`
}

// Four persistent TEST DBs are created in separate processes to respect
// process-global chain configuration. Each DB is committed once, closed,
// copied while closed, then reopened both in place and from its copy.
func TestSyntheticMultiValidatorPersistentCommitRestartBackupRestore(t *testing.T) {
	root := t.TempDir()
	created := make([]persistentGenesisNodeResult, 4)
	dbPaths := make([]string, 4)
	resultPaths := make([]string, 4)
	for index := range created {
		dbPaths[index] = filepath.Join(root, fmt.Sprintf("node-%d", index))
		resultPaths[index] = filepath.Join(root, fmt.Sprintf("node-%d-created.json", index))
		if output := runPersistentGenesisChild(t, "create", dbPaths[index], resultPaths[index], ""); output != "" {
			t.Fatalf("create node %d:\n%s", index, output)
		}
		created[index] = readPersistentGenesisResult(t, resultPaths[index])
	}
	for index := 1; index < len(created); index++ {
		if !reflect.DeepEqual(created[0], created[index]) {
			t.Fatalf("committed TEST DB %d differs from DB 0: first=%+v got=%+v", index, created[0], created[index])
		}
	}
	if created[0].CommitVersion != 1 || created[0].BlockHeight != 1 || created[0].CommitAppHash != created[0].FirstStateAppHash {
		t.Fatalf("unexpected first persisted commit: %+v", created[0])
	}

	for index := range created {
		backupPath := filepath.Join(root, fmt.Sprintf("node-%d-backup", index))
		if err := copyClosedDBTree(dbPaths[index], backupPath); err != nil {
			t.Fatalf("backup node %d DB: %v", index, err)
		}
		originalTreeHash, err := hashClosedDBTree(dbPaths[index])
		if err != nil {
			t.Fatal(err)
		}
		backupTreeHash, err := hashClosedDBTree(backupPath)
		if err != nil {
			t.Fatal(err)
		}
		if originalTreeHash != backupTreeHash {
			t.Fatalf("node %d backup tree SHA-256 mismatch: source=%s backup=%s", index, originalTreeHash, backupTreeHash)
		}
		for _, target := range []struct {
			name string
			path string
		}{{"reopen", dbPaths[index]}, {"restore", backupPath}} {
			observedPath := filepath.Join(root, fmt.Sprintf("node-%d-%s.json", index, target.name))
			if output := runPersistentGenesisChild(t, target.name, target.path, observedPath, resultPaths[index]); output != "" {
				t.Fatalf("%s node %d:\n%s", target.name, index, output)
			}
			observed := readPersistentGenesisResult(t, observedPath)
			if !reflect.DeepEqual(created[index], observed) {
				t.Fatalf("node %d %s result differs: committed=%+v observed=%+v", index, target.name, created[index], observed)
			}
		}
	}
	t.Logf("four independent persistent TEST DBs match: genesis_sha256=%s first_state_app_hash=%s commit_version=%d commit_app_hash=%s validators=%d; restart+backup+restore PASS", created[0].GenesisSHA256, created[0].FirstStateAppHash, created[0].CommitVersion, created[0].CommitAppHash, len(created[0].Validators))
}

func TestSyntheticMultiValidatorPersistentChild(t *testing.T) {
	mode := os.Getenv("LQC_PERSISTENT_GENESIS_MODE")
	if mode == "" {
		t.Skip("child-only persistent TEST DB helper")
	}
	dbPath := os.Getenv("LQC_PERSISTENT_GENESIS_DB")
	resultPath := os.Getenv("LQC_PERSISTENT_GENESIS_RESULT")
	expectedPath := os.Getenv("LQC_PERSISTENT_GENESIS_EXPECTED")
	db, err := dbm.NewGoLevelDB("application", dbPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(log.NewNopLogger(), db, filepath.Join(dbPath, "home"))
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	}()

	var result persistentGenesisNodeResult
	switch mode {
	case "create":
		data, err := CreateSyntheticMultiValidatorTestGenesis(a, 4)
		if err != nil {
			t.Fatal(err)
		}
		data, err = normalizeSyntheticTestGenesisTime(data)
		if err != nil {
			t.Fatal(err)
		}
		var doc SyntheticMultiValidatorTestDocument
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		fixturePath := filepath.Join("..", "tools", "lqc-testnet-preflight", "testdata", "synthetic-four-validator-test-genesis.json")
		fixture, err := os.ReadFile(fixturePath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, fixture) {
			t.Fatal("persistent DB TEST Genesis differs from the topology-bound fixture")
		}
		if err := ValidateSyntheticMultiValidatorTestGenesis(a, data); err != nil {
			t.Fatal(err)
		}
		requestValidators := make([]*cmttypes.Validator, 4)
		for index := range requestValidators {
			key, err := SyntheticMultiValidatorPublicKey(index)
			if err != nil {
				t.Fatal(err)
			}
			requestValidators[index] = cmttypes.NewValidator(cmted25519.PubKey(key), 1)
		}
		before := a.SDK.LastCommitID()
		params := doc.Consensus.Params.ToProto()
		initResponse, err := a.SDK.InitChain(&abci.RequestInitChain{ChainId: doc.ChainID, Time: doc.GenesisTime, InitialHeight: doc.InitialHeight, ConsensusParams: &params, Validators: cmttypes.TM2PB.ValidatorUpdates(cmttypes.NewValidatorSet(requestValidators)), AppStateBytes: doc.AppState})
		if err != nil || initResponse == nil || len(initResponse.Validators) != 4 {
			t.Fatalf("persistent Core InitChain: response=%+v err=%v", initResponse, err)
		}
		if !bytes.Equal(initResponse.AppHash, before.Hash) {
			t.Fatal("persistent InitChain AppHash differs from the initial LastCommit hash")
		}
		finalized, err := a.SDK.FinalizeBlock(&abci.RequestFinalizeBlock{Height: doc.InitialHeight, Time: doc.GenesisTime})
		if err != nil || finalized == nil || len(finalized.AppHash) == 0 {
			t.Fatalf("persistent first-state AppHash: response=%+v err=%v", finalized, err)
		}
		if _, err := a.SDK.Commit(); err != nil {
			t.Fatal(err)
		}
		commit := a.SDK.LastCommitID()
		if !bytes.Equal(commit.Hash, finalized.AppHash) {
			t.Fatal("first persisted commit AppHash differs from finalized initial TEST state")
		}
		validators := persistentValidators(t, a)
		updates := make([]struct {
			ConsensusKeySHA string `json:"consensus_key_sha256"`
			VotingPower     int64  `json:"voting_power"`
		}, 0, 4)
		for _, update := range initResponse.Validators {
			keyHash := sha256.Sum256(update.PubKey.GetEd25519())
			updates = append(updates, struct {
				ConsensusKeySHA string `json:"consensus_key_sha256"`
				VotingPower     int64  `json:"voting_power"`
			}{ConsensusKeySHA: hex.EncodeToString(keyHash[:]), VotingPower: update.Power})
		}
		genesisHash := sha256.Sum256(data)
		result = persistentGenesisNodeResult{GenesisSHA256: hex.EncodeToString(genesisHash[:]), InitChainAppHash: hex.EncodeToString(initResponse.AppHash), FirstStateAppHash: hex.EncodeToString(finalized.AppHash), CommitVersion: commit.Version, CommitAppHash: hex.EncodeToString(commit.Hash), BlockHeight: a.SDK.LastBlockHeight(), Validators: validators, ValidatorUpdates: updates}
	case "reopen", "restore":
		expected := readPersistentGenesisResult(t, expectedPath)
		commit := a.SDK.LastCommitID()
		if commit.Version != expected.CommitVersion || !bytes.Equal(commit.Hash, mustDecodeHash(t, expected.CommitAppHash)) || a.SDK.LastBlockHeight() != expected.BlockHeight {
			t.Fatalf("reopened DB commit/height mismatch: expected=%+v got version=%d hash=%x height=%d", expected, commit.Version, commit.Hash, a.SDK.LastBlockHeight())
		}
		validators := persistentValidators(t, a)
		if !reflect.DeepEqual(validators, expected.Validators) {
			t.Fatalf("reopened DB validator state mismatch: expected=%+v got=%+v", expected.Validators, validators)
		}
		if hex.EncodeToString(commit.Hash) != expected.FirstStateAppHash {
			t.Fatal("reopened DB AppHash differs from the committed first TEST state")
		}
		result = expected
	default:
		t.Fatalf("unknown persistent TEST mode %q", mode)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resultPath, encoded, 0600); err != nil {
		t.Fatal(err)
	}
}

func runPersistentGenesisChild(t *testing.T, mode, dbPath, resultPath, expectedPath string) string {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestSyntheticMultiValidatorPersistentChild$")
	command.Env = append(os.Environ(), "LQC_PERSISTENT_GENESIS_MODE="+mode,
		"LQC_PERSISTENT_GENESIS_DB="+dbPath, "LQC_PERSISTENT_GENESIS_RESULT="+resultPath,
		"LQC_PERSISTENT_GENESIS_EXPECTED="+expectedPath)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("%v\n%s", err, output)
	}
	return ""
}

func readPersistentGenesisResult(t *testing.T, path string) persistentGenesisNodeResult {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var result persistentGenesisNodeResult
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func persistentValidators(t *testing.T, a *app.App) []persistentValidatorState {
	t.Helper()
	ctx := a.SDK.NewNextBlockContext(cmtproto.Header{Height: a.SDK.LastBlockHeight() + 1})
	validators, err := a.SDK.StakingKeeper.GetAllValidators(ctx)
	if err != nil {
		t.Fatal(err)
	}
	result := make([]persistentValidatorState, 0, len(validators))
	for _, validator := range validators {
		publicKey, ok := validator.ConsensusPubkey.GetCachedValue().(cryptotypes.PubKey)
		if !ok {
			t.Fatalf("validator %s consensus public key missing", validator.OperatorAddress)
		}
		keyHash := sha256.Sum256(publicKey.Bytes())
		power := validator.Tokens.Quo(sdk.DefaultPowerReduction)
		if !power.IsInt64() {
			t.Fatalf("validator %s voting power outside int64", validator.OperatorAddress)
		}
		result = append(result, persistentValidatorState{OperatorAddress: validator.OperatorAddress, ConsensusKeySHA: hex.EncodeToString(keyHash[:]), VotingPower: power.Int64(), Bonded: validator.Status.String() == "BOND_STATUS_BONDED"})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].OperatorAddress < result[j].OperatorAddress })
	return result
}

func mustDecodeHash(t *testing.T, value string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func copyClosedDBTree(source, destination string) error {
	if err := os.MkdirAll(destination, 0700); err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refuse symlink in closed DB backup: %s", relative)
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refuse non-regular DB backup object: %s", relative)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func hashClosedDBTree(root string) (string, error) {
	var files []string
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("non-regular object in DB tree: %s", path)
		}
		files = append(files, path)
		return nil
	}); err != nil {
		return "", err
	}
	sort.Strings(files)
	tree := sha256.New()
	for _, path := range files {
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return "", err
		}
		if _, err := io.WriteString(tree, filepath.ToSlash(relative)+"\x00"); err != nil {
			return "", err
		}
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		digest := sha256.New()
		_, copyErr := io.Copy(digest, file)
		closeErr := file.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if _, err := tree.Write(digest.Sum(nil)); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(tree.Sum(nil)), nil
}
