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
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
)

type persistentBlockRecord struct {
	Height       int64                      `json:"height"`
	InputSHA256  string                     `json:"input_sha256"`
	AppHash      string                     `json:"app_hash"`
	StoreVersion int64                      `json:"store_version"`
	Validators   []persistentValidatorState `json:"validators"`
}

type persistentBlockRun struct {
	StartHeight int64                   `json:"start_height"`
	EndHeight   int64                   `json:"end_height"`
	Blocks      []persistentBlockRecord `json:"blocks"`
}

// TestSyntheticMultiValidatorBlockHashRestoreContinuity runs deterministic,
// empty TEST blocks against four independent persistent DBs. One DB is copied
// after height 2, and both its original and restored copy process heights 3-4.
// This checks reproducible local state transitions, not distributed consensus.
func TestSyntheticMultiValidatorBlockHashRestoreContinuity(t *testing.T) {
	root := t.TempDir()
	const dbCount = 4
	dbPaths := make([]string, dbCount)
	for i := range dbPaths {
		dbPaths[i] = filepath.Join(root, fmt.Sprintf("node-%d", i))
		result := filepath.Join(root, fmt.Sprintf("node-%d-initial.json", i))
		if output := runPersistentGenesisChild(t, "create", dbPaths[i], result, ""); output != "" {
			t.Fatalf("initial TEST DB %d: %s", i, output)
		}
	}

	allRuns := make([]persistentBlockRun, dbCount)
	middlePath := filepath.Join(root, "node-0-middle.json")
	if output := runPersistentBlockChild(t, dbPaths[0], middlePath, 2, 2); output != "" {
		t.Fatalf("node 0 middle block: %s", output)
	}
	middle := readPersistentBlockRun(t, middlePath)
	backup := filepath.Join(root, "node-0-height-2-backup")
	if err := copyClosedDBTree(dbPaths[0], backup); err != nil {
		t.Fatal(err)
	}
	var middleBackupHash string
	if sourceHash, err := hashClosedDBTree(dbPaths[0]); err != nil {
		t.Fatal(err)
	} else if backupHash, err := hashClosedDBTree(backup); err != nil || backupHash != sourceHash {
		t.Fatalf("height-2 TEST backup tree mismatch: source=%s backup=%s err=%v", sourceHash, backupHash, err)
	} else {
		middleBackupHash = backupHash
	}

	originalTailPath := filepath.Join(root, "node-0-original-tail.json")
	if output := runPersistentBlockChild(t, dbPaths[0], originalTailPath, 3, 4); output != "" {
		t.Fatalf("node 0 original continuation: %s", output)
	}
	originalTail := readPersistentBlockRun(t, originalTailPath)
	restoredTailPath := filepath.Join(root, "node-0-restored-tail.json")
	if output := runPersistentBlockChild(t, backup, restoredTailPath, 3, 4); output != "" {
		t.Fatalf("node 0 restored continuation: %s", output)
	}
	restoredTail := readPersistentBlockRun(t, restoredTailPath)
	if !reflect.DeepEqual(originalTail, restoredTail) {
		t.Fatalf("restored height-2 DB diverged while replaying heights 3-4: original=%+v restored=%+v", originalTail, restoredTail)
	}
	allRuns[0] = persistentBlockRun{StartHeight: 2, EndHeight: 4, Blocks: append(append([]persistentBlockRecord{}, middle.Blocks...), originalTail.Blocks...)}

	for i := 1; i < dbCount; i++ {
		result := filepath.Join(root, fmt.Sprintf("node-%d-blocks.json", i))
		if output := runPersistentBlockChild(t, dbPaths[i], result, 2, 4); output != "" {
			t.Fatalf("node %d block run: %s", i, output)
		}
		allRuns[i] = readPersistentBlockRun(t, result)
	}
	for i := 1; i < dbCount; i++ {
		if !reflect.DeepEqual(allRuns[0], allRuns[i]) {
			t.Fatalf("four-validator TEST DB %d block-by-block results differ from DB 0", i)
		}
	}
	for i := range allRuns[0].Blocks {
		block := allRuns[0].Blocks[i]
		if block.Height != int64(i+2) || block.StoreVersion != block.Height || len(block.AppHash) != 64 || len(block.Validators) != 4 {
			t.Fatalf("unexpected committed block record at index %d: %+v", i, block)
		}
		t.Logf("SYNTHETIC_TEST_BLOCK height=%d input_sha256=%s app_hash=%s store_version=%d validators=%d", block.Height, block.InputSHA256, block.AppHash, block.StoreVersion, len(block.Validators))
	}
	t.Logf("four independent TEST DBs match across heights 2-4; mid-height 2 backup+restore replay matches; backup_tree_sha256=%s blocks=%d final_app_hash=%s final_version=%d validators=4 no_network_consensus=true", middleBackupHash, len(allRuns[0].Blocks), allRuns[0].Blocks[2].AppHash, allRuns[0].Blocks[2].StoreVersion)
}

func TestSyntheticMultiValidatorBlockContinuityChild(t *testing.T) {
	mode := os.Getenv("LQC_PERSISTENT_BLOCK_MODE")
	if mode == "" {
		t.Skip("child-only persistent TEST block runner")
	}
	var start, end int64
	if _, err := fmt.Sscanf(mode, "%d:%d", &start, &end); err != nil || start < 2 || end < start || end > 100 {
		t.Fatalf("invalid synthetic TEST height range %q", mode)
	}
	dbPath := os.Getenv("LQC_PERSISTENT_BLOCK_DB")
	resultPath := os.Getenv("LQC_PERSISTENT_BLOCK_RESULT")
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
	if a.SDK.LastBlockHeight() != start-1 {
		t.Fatalf("block runner requires persisted height %d, found %d", start-1, a.SDK.LastBlockHeight())
	}

	run := persistentBlockRun{StartHeight: start, EndHeight: end, Blocks: make([]persistentBlockRecord, 0, end-start+1)}
	for height := start; height <= end; height++ {
		inputTime := time.Date(2026, time.December, 20, 12, 0, 0, 0, time.UTC).Add(time.Duration(height) * time.Minute)
		input, err := json.Marshal(struct {
			ChainID string    `json:"chain_id"`
			Height  int64     `json:"height"`
			Time    time.Time `json:"time"`
			Txs     []string  `json:"txs"`
		}{ChainID: "lqc-devnet-test-1", Height: height, Time: inputTime, Txs: []string{}})
		if err != nil {
			t.Fatal(err)
		}
		inputHash := sha256.Sum256(input)
		response, err := a.SDK.FinalizeBlock(&abci.RequestFinalizeBlock{Height: height, Time: inputTime})
		if err != nil || response == nil || len(response.AppHash) == 0 {
			t.Fatalf("synthetic TEST block %d FinalizeBlock: response=%+v err=%v", height, response, err)
		}
		if _, err := a.SDK.Commit(); err != nil {
			t.Fatalf("synthetic TEST block %d commit: %v", height, err)
		}
		commit := a.SDK.LastCommitID()
		if a.SDK.LastBlockHeight() != height || commit.Version != height || !bytes.Equal(commit.Hash, response.AppHash) {
			t.Fatalf("synthetic TEST block %d commit mismatch: height=%d version=%d apphash_match=%v", height, a.SDK.LastBlockHeight(), commit.Version, bytes.Equal(commit.Hash, response.AppHash))
		}
		ctx := a.SDK.NewNextBlockContext(cmtproto.Header{ChainID: "lqc-devnet-test-1", Height: height + 1, Time: inputTime})
		validators, err := a.SDK.StakingKeeper.GetAllValidators(ctx)
		if err != nil || len(validators) != 4 {
			t.Fatalf("synthetic TEST block %d Core state query: validators=%d err=%v", height, len(validators), err)
		}
		run.Blocks = append(run.Blocks, persistentBlockRecord{Height: height, InputSHA256: hex.EncodeToString(inputHash[:]), AppHash: hex.EncodeToString(commit.Hash), StoreVersion: commit.Version, Validators: persistentValidators(t, a)})
	}
	encoded, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resultPath, encoded, 0600); err != nil {
		t.Fatal(err)
	}
}

func runPersistentBlockChild(t *testing.T, dbPath, resultPath string, start, end int64) string {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestSyntheticMultiValidatorBlockContinuityChild$")
	command.Env = append(os.Environ(), "LQC_PERSISTENT_BLOCK_MODE="+fmt.Sprintf("%d:%d", start, end), "LQC_PERSISTENT_BLOCK_DB="+dbPath, "LQC_PERSISTENT_BLOCK_RESULT="+resultPath)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("%v\n%s", err, output)
	}
	return ""
}

func readPersistentBlockRun(t *testing.T, path string) persistentBlockRun {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var run persistentBlockRun
	if err := json.Unmarshal(data, &run); err != nil {
		t.Fatal(err)
	}
	return run
}
