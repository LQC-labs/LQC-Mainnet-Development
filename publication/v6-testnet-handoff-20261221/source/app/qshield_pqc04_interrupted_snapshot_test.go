//go:build pqc04cross

package app_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	cmtcfg "github.com/cometbft/cometbft/config"
	cmtstate "github.com/cometbft/cometbft/state"
	cmtstore "github.com/cometbft/cometbft/store"
)

const snapshotInterruptedExitCode = 77

func TestPQC04InterruptedSnapshotRestart(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_PQC04_MULTICHUNK", "1")
	t.Setenv("LQC_PQC04_INTERRUPTED", "1")
	TestPQC04GuardedP2PSnapshot(t)
}

func interruptPQC04Snapshot(t *testing.T, cmd *exec.Cmd, home string, snapshot pqc04Snapshot) {
	t.Helper()
	cmd.Env = append(cmd.Env, "PQC_P2P_INTERRUPT_AT_CHUNK=0")
	output, err := cmd.CombinedOutput()
	var stopped *exec.ExitError
	if !errors.As(err, &stopped) || stopped.ExitCode() != snapshotInterruptedExitCode {
		t.Fatalf("receiver did not exit after the first accepted chunk: %v\n%s", err, output)
	}
	log := string(output)
	if strings.Count(log, "PQC_P2P_CHUNK_ACCEPT") != 1 ||
		!strings.Contains(log, "PQC_P2P_SNAPSHOT_INTERRUPTED index=0") ||
		strings.Contains(log, "PQC staged P2P snapshot verified") ||
		strings.Contains(log, "PQC_P2P_MULTICHUNK_PAYLOAD_VERIFIED") {
		t.Fatalf("receiver did not stop during a partial restore\n%s", log)
	}
	requireNoPQC04SnapshotCompletion(t, home)
	dir := filepath.Join(home, "snapshots", strconv.FormatUint(snapshot.Meta.Height, 10), strconv.FormatUint(uint64(snapshot.Meta.Format), 10))
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "0" || !bytes.Equal(qshieldRead(t, filepath.Join(dir, "0")), snapshot.Chunks[0]) {
		t.Fatal("interrupted receiver did not retain exactly the verified first chunk")
	}
	t.Logf("receiver exited=%d after chunk 0; only chunk 0 persisted (%d bytes), snapshot incomplete", stopped.ExitCode(), len(snapshot.Chunks[0]))
}

func checkInterruptedPQC04Stores(t *testing.T, config *cmtcfg.Config) {
	t.Helper()
	stateDB, err := cmtcfg.DefaultDBProvider(&cmtcfg.DBContext{ID: "state", Config: config})
	if err != nil {
		t.Fatal(err)
	}
	states := cmtstate.NewStore(stateDB, cmtstate.StoreOptions{})
	defer func() {
		if err := states.Close(); err != nil {
			t.Error(err)
		}
	}()
	state, err := states.Load()
	if err != nil {
		t.Fatal(err)
	}
	db, err := cmtcfg.DefaultDBProvider(&cmtcfg.DBContext{ID: "blockstore", Config: config})
	if err != nil {
		t.Fatal(err)
	}
	blocks := cmtstore.NewBlockStore(db)
	defer func() {
		if err := blocks.Close(); err != nil {
			t.Error(err)
		}
	}()
	if state.LastBlockHeight != 0 || blocks.Height() != 0 {
		t.Fatalf("interrupted restore changed consensus=%d or blockstore=%d", state.LastBlockHeight, blocks.Height())
	}
}
