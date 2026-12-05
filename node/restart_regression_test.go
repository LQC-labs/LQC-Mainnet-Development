//go:build linux

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package node

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	cmtdb "github.com/cometbft/cometbft-db"
	cmtjson "github.com/cometbft/cometbft/libs/json"
	"github.com/cometbft/cometbft/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmtstate "github.com/cometbft/cometbft/state"
	cmtstore "github.com/cometbft/cometbft/store"
	evmmempool "github.com/cosmos/evm/mempool"
	"github.com/syndtr/goleveldb/leveldb/opt"
	"golang.org/x/sys/unix"
)

func TestCloseCancelsStartupWithoutHoldingMutex(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	n := &Node{fd: -1, cancel: cancel, startDone: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- n.Close() }()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("Close did not cancel startup")
	}
	if !n.mu.TryLock() {
		t.Fatal("Close held lifecycle mutex while waiting for startup")
	}
	n.mu.Unlock()
	close(n.startDone)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not finish")
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
}

// This opt-in integration test creates ONLY a new Linux home, retains its DBs,
// keys and evidence, and launches two independent node processes. Normal unit
// test runs never start consensus. Run explicitly with the environment flag.
func TestPersistentNodeRestartAtHeight11(t *testing.T) {
	if os.Getenv("LQC_RUN_RESTART_REGRESSION") != "1" {
		t.Skip("explicit local-node integration opt-in required")
	}
	root, err := os.MkdirTemp("/tmp", "lqc-restart-regression.")
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	t.Logf("PRESERVED_RESTART_EVIDENCE=%s", root)
	invokeRestartChild(t, root, "prepare", "^TestNodeFixture$", []string{"LQC_NODE_FIXTURE_HOME=" + home})
	initial := restartFileHashes(t, home)
	invokeRestartChild(t, root, "first", "^TestRestartRuntimeChild$", []string{"LQC_RESTART_HOME=" + home, "LQC_RESTART_TARGET=11"})
	before, err := readRestartEvidence(home)
	if err != nil {
		t.Fatal(err)
	}
	if before.Height != 11 {
		t.Fatalf("regression requires exact committed height 11; got %d", before.Height)
	}
	writeRestartEvidence(t, root, "before.json", before)
	signingSnapshot, err := os.ReadFile(filepath.Join(home, "data", "priv_validator_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	invokeRestartChild(t, root, "restart", "^TestRestartRuntimeChild$", []string{"LQC_RESTART_HOME=" + home, "LQC_RESTART_TARGET=21"})
	after, err := readRestartEvidence(home)
	if err != nil {
		t.Fatal(err)
	}
	writeRestartEvidence(t, root, "after.json", after)
	if after.Height < 21 || after.SignedHeight < before.SignedHeight || after.Block1 != before.Block1 || after.Block11 != before.Block11 || after.PublicKey != before.PublicKey || after.Power != 1 || before.Power != 1 || before.Validators != 1 || after.Validators != 1 {
		t.Fatal("restart did not preserve blocks/validator/signing state or increase height")
	}
	for name, hash := range initial {
		if restartFileHashes(t, home)[name] != hash {
			t.Fatalf("Genesis or key changed: %s", name)
		}
	}
	fd, err := openDevnetHome(home)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal("home lock leaked")
	}
	unix.Flock(fd, unix.LOCK_UN)
	t.Logf("RESTART PASS: height %d -> %d; block1=%s block11=%s; validators=1 power=1; signing %d -> %d; keys/Genesis unchanged; Close and flock PASS", before.Height, after.Height, before.Block1, before.Block11, before.SignedHeight, after.SignedHeight)
	for _, tc := range []struct {
		name, child, homeEnv string
		signingHeightOffset  int64
	}{
		{"same-height-app-hash-mismatch", "TestRestartAppHashMismatchChild", "LQC_RESTART_HASH_MISMATCH_HOME", 0},
		{"signer-next-height", "TestRestartSignerNextHeightChild", "LQC_RESTART_SIGNER_NEXT_HOME", 1},
		{"signer-ahead", "TestRestartSignerHeightMismatchChild", "LQC_RESTART_SIGNER_MISMATCH_HOME", 2},
		{"signer-behind", "TestRestartSignerHeightMismatchChild", "LQC_RESTART_SIGNER_MISMATCH_HOME", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copyHome := filepath.Join(root, tc.name+"-home")
			if err := os.CopyFS(copyHome, os.DirFS(home)); err != nil {
				t.Fatal(err)
			}
			// CopyFS uses conventional creation modes. Preserve the TEST home's
			// private modes so the startup check reaches the stored-state guard.
			if err := filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				relative, err := filepath.Rel(home, path)
				if err != nil {
					return err
				}
				info, err := entry.Info()
				if err != nil {
					return err
				}
				return os.Chmod(filepath.Join(copyHome, relative), info.Mode().Perm())
			}); err != nil {
				t.Fatal(err)
			}
			switch {
			case tc.name == "signer-behind":
				// Replay the signed snapshot from the first clean shutdown in the copy.
				if err := os.WriteFile(filepath.Join(copyHome, "data", "priv_validator_state.json"), signingSnapshot, 0600); err != nil {
					t.Fatal(err)
				}
			case tc.signingHeightOffset > 0:
				signFutureRestartVote(t, copyHome, after.Height+tc.signingHeightOffset)
			}
			invokeRestartChild(t, root, tc.name, "^"+tc.child+"$", []string{tc.homeEnv + "=" + copyHome})
			unchanged, err := readRestartEvidence(home)
			if err != nil || unchanged != after {
				t.Fatalf("original TEST restart evidence changed: %+v, %v", unchanged, err)
			}
		})
	}
}

func TestRestartAppHashMismatchChild(t *testing.T) {
	home := os.Getenv("LQC_RESTART_HASH_MISMATCH_HOME")
	if home == "" {
		t.Skip("isolated app hash mismatch subprocess only")
	}
	signingPath := filepath.Join(home, "data", "priv_validator_state.json")
	signingBefore, err := os.ReadFile(signingPath)
	if err != nil {
		t.Fatal(err)
	}
	database, err := cmtdb.NewGoLevelDBWithOpts("state", filepath.Join(home, "data"), &opt.Options{ErrorIfMissing: true})
	if err != nil {
		t.Fatal(err)
	}
	store := cmtstate.NewStore(database, cmtstate.StoreOptions{})
	state, err := store.Load()
	if err == nil && (state.LastBlockHeight <= 0 || len(state.AppHash) != sha256.Size) {
		err = fmt.Errorf("expected a committed TEST block with an application hash")
	}
	if err == nil {
		state.AppHash = bytes.Clone(state.AppHash)
		state.AppHash[0] ^= 1
		err = store.Save(state)
	}
	if err = errors.Join(err, database.Close()); err != nil {
		t.Fatal(err)
	}

	n, err := Open(home)
	if n != nil {
		_ = n.Close()
		t.Fatal("mismatched application hash returned a runnable node")
	}
	if err == nil || !strings.Contains(err.Error(), "application/Comet app hashes differ; recovery required") {
		t.Fatalf("expected same-height application hash rejection, got %v", err)
	}
	signingAfter, err := os.ReadFile(signingPath)
	if err != nil || !bytes.Equal(signingBefore, signingAfter) {
		t.Fatalf("TEST signing state changed after rejection: %v", err)
	}
	t.Logf("APP_HASH_MISMATCH_REJECTED height=%d signing state unchanged", state.LastBlockHeight)
}

func signFutureRestartVote(t *testing.T, home string, height int64) {
	t.Helper()
	fd, err := openDevnetHome(home)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	signer, _, err := loadRuntimeKeys(fd, home)
	if err != nil {
		t.Fatal(err)
	}
	vote := &cmtproto.Vote{
		Type: cmtproto.PrecommitType, Height: height,
		ValidatorAddress: signer.Key.Address,
		Timestamp:        time.Unix(1, 0).UTC(),
	}
	if err := signer.SignVote("lqc-devnet-test-1", vote); err != nil {
		t.Fatal(err)
	}
}

func TestRestartSignerNextHeightChild(t *testing.T) {
	home := os.Getenv("LQC_RESTART_SIGNER_NEXT_HOME")
	if home == "" {
		t.Skip("isolated next signer height subprocess only")
	}
	evidence, err := readRestartEvidence(home)
	if err != nil {
		t.Fatal(err)
	}
	if evidence.SignedHeight != evidence.Height+1 {
		t.Fatalf("expected signing height %d, got %d", evidence.Height+1, evidence.SignedHeight)
	}
	signingPath := filepath.Join(home, "data", "priv_validator_state.json")
	signingBefore, err := os.ReadFile(signingPath)
	if err != nil {
		t.Fatal(err)
	}
	n, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	signingAfter, err := os.ReadFile(signingPath)
	if err != nil || !bytes.Equal(signingBefore, signingAfter) {
		t.Fatalf("TEST signing state changed during Open and Close: %v", err)
	}
	t.Logf("SIGNER_NEXT_HEIGHT_ACCEPTED committed=%d signed=%d; signing state unchanged", evidence.Height, evidence.SignedHeight)
}

func TestRestartSignerHeightMismatchChild(t *testing.T) {
	home := os.Getenv("LQC_RESTART_SIGNER_MISMATCH_HOME")
	if home == "" {
		t.Skip("isolated signer height subprocess only")
	}
	signingPath := filepath.Join(home, "data", "priv_validator_state.json")
	signingBefore, err := os.ReadFile(signingPath)
	if err != nil {
		t.Fatal(err)
	}
	n, err := Open(home)
	if n != nil {
		_ = n.Close()
		t.Fatal("inconsistent signing state returned a runnable node")
	}
	if err == nil || !strings.Contains(err.Error(), "signing state inconsistent with committed height") {
		t.Fatalf("expected signer height rejection, got %v", err)
	}
	signingAfter, err := os.ReadFile(signingPath)
	if err != nil || !bytes.Equal(signingBefore, signingAfter) {
		t.Fatalf("TEST signing state changed after rejection: %v", err)
	}
	var signed privval.FilePVLastSignState
	if err = cmtjson.Unmarshal(signingAfter, &signed); err != nil {
		t.Fatal(err)
	}
	t.Logf("SIGNER_HEIGHT_MISMATCH_REJECTED signed=%d; signing state unchanged", signed.Height)
}

func invokeRestartChild(t *testing.T, root, name, pattern string, environment []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run="+pattern, "-test.v")
	command.Env = append(os.Environ(), environment...)
	output, err := command.CombinedOutput()
	if writeErr := os.WriteFile(filepath.Join(root, name+".log"), output, 0600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if err != nil {
		t.Fatalf("%s process failed: %v\n%s", name, err, output)
	}
	t.Log(string(output))
}

func TestRestartRuntimeChild(t *testing.T) {
	home := os.Getenv("LQC_RESTART_HOME")
	if home == "" {
		t.Skip("integration child only")
	}
	target, err := strconv.ParseInt(os.Getenv("LQC_RESTART_TARGET"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if err = runRestartChild(home, target); err != nil {
		t.Fatal(err)
	}
}

func runRestartChild(home string, target int64) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	n, err := Open(home)
	if err != nil {
		return err
	}
	defer func() {
		done := make(chan error, 1)
		go func() { done <- n.Close() }()
		select {
		case closeErr := <-done:
			err = errors.Join(err, closeErr)
			if closeErr == nil {
				fmt.Println("NORMAL_CLOSE_PASS")
			}
		case <-time.After(15 * time.Second):
			err = errors.Join(err, fmt.Errorf("normal Close deadline"))
		}
	}()
	if n.application.SDK.LastBlockHeight() > 0 {
		if err = n.application.CheckPersistentMempoolReady(ctx); err != nil {
			return err
		}
		pool := n.application.SDK.EVMMempool.(*evmmempool.Mempool)
		fmt.Printf("MEMPOOL_REAL_RECHECK_READY committed_height=%d evm_head=%d cosmos_evm_recheck_complete=%d\n", n.application.SDK.LastBlockHeight(), pool.GetBlockchain().CurrentBlock().Number.Int64(), n.application.SDK.LastBlockHeight())
	}
	if err = n.Start(ctx); err != nil {
		return err
	}
	client := &http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var response struct {
			Result struct {
				Info struct {
					Network string `json:"network"`
				} `json:"node_info"`
				Sync struct {
					Height string `json:"latest_block_height"`
				} `json:"sync_info"`
			} `json:"result"`
		}
		r, e := client.Get("http://127.0.0.1:26657/status")
		if e == nil {
			e = json.NewDecoder(r.Body).Decode(&response)
			r.Body.Close()
			if e == nil {
				if response.Result.Info.Network != "lqc-devnet-test-1" {
					return fmt.Errorf("wrong RPC chain")
				}
				height, parseErr := strconv.ParseInt(response.Result.Sync.Height, 10, 64)
				if parseErr != nil {
					return parseErr
				}
				if height >= target {
					fmt.Printf("RPC_TARGET height=%d target=%d\n", height, target)
					return checkRestartSockets()
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func checkRestartSockets() error {
	output, err := exec.Command("ss", "-tanp").Output()
	if err != nil {
		return err
	}
	marker := fmt.Sprintf("pid=%d,", os.Getpid())
	listeners := 0
	for _, line := range strings.Split(string(output), "\n") {
		if !strings.Contains(line, marker) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasPrefix(fields[3], "127.0.0.1:") || fields[0] != "LISTEN" && !strings.HasPrefix(fields[4], "127.0.0.1:") {
			return fmt.Errorf("nonlocal socket")
		}
		if fields[0] == "LISTEN" {
			listeners++
		}
		fmt.Println("SOCKET", line)
	}
	if listeners != 2 {
		return fmt.Errorf("expected exactly two loopback listeners")
	}
	return nil
}

type restartEvidence struct {
	Height                     int64
	Block1, Block11, PublicKey string
	Validators                 int
	Power, SignedHeight        int64
	Round                      int32
	Step                       int8
}

func readRestartEvidence(home string) (restartEvidence, error) {
	var result restartEvidence
	blocks, err := cmtdb.NewGoLevelDBWithOpts("blockstore", filepath.Join(home, "data"), &opt.Options{ReadOnly: true, ErrorIfMissing: true})
	if err != nil {
		return result, err
	}
	blockStore := cmtstore.NewBlockStore(blocks)
	defer blockStore.Close()
	states, err := cmtdb.NewGoLevelDBWithOpts("state", filepath.Join(home, "data"), &opt.Options{ReadOnly: true, ErrorIfMissing: true})
	if err != nil {
		return result, err
	}
	defer states.Close()
	state, err := cmtstate.NewStore(states, cmtstate.StoreOptions{}).Load()
	if err != nil {
		return result, err
	}
	if state.ChainID != "lqc-devnet-test-1" || state.Validators == nil || state.Validators.Size() != 1 {
		return result, fmt.Errorf("invalid persisted chain/validator set")
	}
	first, eleventh := blockStore.LoadBlock(1), blockStore.LoadBlock(11)
	if first == nil || eleventh == nil || blockStore.Height() != state.LastBlockHeight {
		return result, fmt.Errorf("historical block/height missing")
	}
	validator := state.Validators.Validators[0]
	raw, err := os.ReadFile(filepath.Join(home, "data/priv_validator_state.json"))
	if err != nil {
		return result, err
	}
	var signed privval.FilePVLastSignState
	if cmtjson.Unmarshal(raw, &signed) != nil || !validator.PubKey.VerifySignature(signed.SignBytes, signed.Signature) {
		return result, fmt.Errorf("invalid signing state")
	}
	if signed.Height < state.LastBlockHeight || signed.Height > state.LastBlockHeight+1 {
		return result, fmt.Errorf("signing height inconsistent")
	}
	result = restartEvidence{Height: state.LastBlockHeight, Block1: fmt.Sprintf("%X", first.Hash()), Block11: fmt.Sprintf("%X", eleventh.Hash()), PublicKey: hex.EncodeToString(validator.PubKey.Bytes()), Validators: 1, Power: validator.VotingPower, SignedHeight: signed.Height, Round: signed.Round, Step: signed.Step}
	return result, nil
}

func restartFileHashes(t *testing.T, home string) map[string][32]byte {
	t.Helper()
	hashes := make(map[string][32]byte)
	for _, name := range []string{"config/genesis.json", "config/priv_validator_key.json", "config/node_key.json"} {
		raw, err := os.ReadFile(filepath.Join(home, name))
		if err != nil {
			t.Fatal(err)
		}
		hashes[name] = sha256.Sum256(raw)
	}
	return hashes
}

func writeRestartEvidence(t *testing.T, root, name string, value restartEvidence) {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, name), raw, 0600); err != nil {
		t.Fatal(err)
	}
}
