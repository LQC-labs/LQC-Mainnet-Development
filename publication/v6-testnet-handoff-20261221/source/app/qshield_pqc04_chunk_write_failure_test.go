//go:build pqc04cross

package app_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	cmthttp "github.com/cometbft/cometbft/rpc/client/http"
)

func TestPQC04ChunkWriteFailure(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_PQC04_MULTICHUNK", "1")
	t.Setenv("LQC_PQC04_CHUNK_WRITE_FAILURE", "1")
	TestPQC04GuardedP2PSnapshot(t)
}

func checkPQC04ChunkWriteFailure(t *testing.T, ctx context.Context, worker *exec.Cmd, home, rpcAddress string, snapshot pqc04Snapshot, trustedAppHash []byte) {
	t.Helper()
	dir := filepath.Join(home, "snapshots", strconv.FormatUint(snapshot.Meta.Height, 10), strconv.FormatUint(uint64(snapshot.Meta.Format), 10))
	// A directory where chunk 1 must be written reproduces a local I/O
	// failure in the SDK, without modifying a provider or filling the disk.
	if err := os.MkdirAll(filepath.Join(dir, "1"), 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(home, "write-failure-worker.log")
	output, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	worker.Env = append(worker.Env, "PQC_P2P_LOG_SNAPSHOT_IO=1")
	worker.Stdout, worker.Stderr = output, output
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- worker.Wait(); close(done) }()
	defer func() {
		_ = worker.Process.Signal(os.Interrupt)
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("stop failed snapshot receiver: %v", err)
			}
		case <-time.After(5 * time.Second):
			_ = worker.Process.Kill()
			<-done
			t.Error("failed snapshot receiver did not stop cleanly")
		}
		if t.Failed() {
			t.Log(string(qshieldRead(t, logPath)))
		}
	}()
	log := string(waitP2PFile(t, ctx, logPath, "state sync aborted", done))
	if strings.Count(log, "PQC_P2P_CHUNK_ACCEPT") != 1 ||
		!strings.Contains(log, "index=0\n") ||
		!strings.Contains(log, "PQC_P2P_CHUNK_ABORT index=1") ||
		!strings.Contains(log, "save chunk content 1") ||
		!strings.Contains(log, "is a directory") ||
		strings.Contains(log, "PQC staged P2P snapshot verified") {
		t.Fatal("local SDK write failure did not abort the incomplete snapshot")
	}
	if !bytes.Equal(qshieldRead(t, filepath.Join(dir, "0")), snapshot.Chunks[0]) {
		t.Fatal("first accepted chunk differs from snapshot source")
	}
	if _, err := os.Stat(filepath.Join(dir, "2")); !os.IsNotExist(err) {
		t.Fatalf("SDK persisted a later chunk after the failed write: %v", err)
	}
	rpc, err := cmthttp.NewWithTimeout("http://"+rpcAddress, "/websocket", 3)
	if err != nil {
		t.Fatal(err)
	}
	info, err := rpc.ABCIInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	status, err := rpc.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	appHeight := info.Response.LastBlockHeight
	if status.SyncInfo.LatestBlockHeight != 0 || !status.SyncInfo.CatchingUp {
		t.Fatalf("failed restore left staged state: app=%d blockstore=%d catching_up=%t", appHeight, status.SyncInfo.LatestBlockHeight, status.SyncInfo.CatchingUp)
	}
	if appHeight != 0 && (appHeight != int64(snapshot.Meta.Height) || !bytes.Equal(info.Response.LastBlockAppHash, trustedAppHash)) {
		t.Fatalf("unexpected app commitment after aborted restore: app=%d hash=%X", appHeight, info.Response.LastBlockAppHash)
	}
	requireNoPQC04SnapshotCompletion(t, home)
	t.Logf("SDK accepted chunk 0, write of chunk 1 failed with EISDIR, native State Sync aborted; live app=%d blockstore=0", appHeight)
}

func auditPQC04FailedChunkWrite(t *testing.T, worker *exec.Cmd) {
	t.Helper()
	worker.Env = append(worker.Env, "PQC_P2P_AUDIT_IO_ABORT=1")
	output, err := worker.CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte("PQC_P2P_IO_ABORT_AUDIT app=")) {
		t.Fatalf("failed snapshot stores did not reopen at height zero: %v\n%s", err, output)
	}
	for _, line := range strings.Split(string(output), "\n") {
		if strings.HasPrefix(line, "PQC_P2P_IO_ABORT_AUDIT ") {
			t.Log(line)
		}
	}
}
