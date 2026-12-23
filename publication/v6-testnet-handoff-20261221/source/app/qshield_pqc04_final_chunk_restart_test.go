//go:build pqc04cross

package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtcfg "github.com/cometbft/cometbft/config"
	cmttypes "github.com/cometbft/cometbft/types"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc04 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc04lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

func TestPQC04FinalChunkRestart(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_PQC04_MULTICHUNK", "1")
	t.Setenv("LQC_PQC04_FINAL_CHUNK_RESTART", "1")
	TestPQC04GuardedP2PSnapshot(t)
}

func runFinalChunkRestart(t *testing.T, newWorker func() *exec.Cmd, home string, snapshot pqc04Snapshot, appHash []byte) {
	t.Helper()
	finalIndex := strconv.FormatUint(uint64(snapshot.Meta.Chunks-1), 10)
	worker := newWorker()
	worker.Env = append(worker.Env, "PQC_P2P_INTERRUPT_AT_CHUNK="+finalIndex)
	output, err := worker.CombinedOutput()
	var stopped *exec.ExitError
	log := string(output)
	if !errors.As(err, &stopped) || stopped.ExitCode() != snapshotInterruptedExitCode ||
		!strings.Contains(log, "PQC_P2P_SNAPSHOT_INTERRUPTED index="+finalIndex) ||
		!strings.Contains(log, "PQC_P2P_MULTICHUNK_PAYLOAD_VERIFIED bytes=22020096 ") ||
		strings.Count(log, "PQC_P2P_CHUNK_ACCEPT") != int(snapshot.Meta.Chunks) ||
		strings.Contains(log, "PQC staged P2P snapshot verified") {
		t.Fatalf("receiver did not exit between the final SDK chunk and CometBFT verification: %v\n%s", err, output)
	}
	t.Logf("receiver exited=%d after chunk %s was accepted by SDK and before CometBFT completion", stopped.ExitCode(), finalIndex)

	worker = newWorker()
	worker.Env = append(worker.Env, "PQC_P2P_AUDIT_FINAL_CHUNK=1")
	output, err = worker.CombinedOutput()
	want := "PQC_P2P_FINAL_CHUNK_AUDIT height=" + strconv.FormatUint(snapshot.Meta.Height, 10)
	if err != nil || !strings.Contains(string(output), want) {
		t.Fatalf("could not audit the completed app DB offline: %v\n%s", err, output)
	}
	t.Logf("reopened app at height=%d hash=%X vault=93 receiver=14 nonce=used readiness=verified; consensus=0 blockstore=0", snapshot.Meta.Height, appHash)

	output, err = newWorker().CombinedOutput()
	if !errors.As(err, &stopped) || stopped.ExitCode() != 1 ||
		!strings.Contains(string(output), "staged app DB must be empty") ||
		strings.Contains(string(output), "PQC_P2P_OFFER") {
		t.Fatalf("ordinary staging restart did not reject the nonempty app DB: %v\n%s", err, output)
	}
	requireNoPQC04SnapshotCompletion(t, home)
	t.Log("ordinary staged State Sync restart refused the existing app DB before P2P snapshot intake")
}

func auditFinalChunkApp(t *testing.T, config *cmtcfg.Config, a *app.App, doc *cmttypes.GenesisDoc, pin pqc04.SnapshotCheckpoint, appHash []byte) {
	t.Helper()
	checkInterruptedPQC04Stores(t, config)
	commit := a.SDK.LastCommitID()
	if commit.Version != pin.Height || !bytes.Equal(commit.Hash, appHash) {
		t.Fatalf("reopened application commitment differs from the trusted snapshot: %v", commit)
	}
	queryCtx, err := a.SDK.CreateQueryContext(pin.Height, false)
	if err != nil {
		t.Fatal(err)
	}
	request, _ := qshieldCometProof(t, doc)
	addresses := []sdk.AccAddress{request.Scope.Vault[:], request.Recipient[:]}
	want := []int64{93, 14}
	for i, addr := range addresses {
		got := a.SDK.BankKeeper.GetBalance(queryCtx, addr, qshield.TestDenom).Amount
		if !got.IsInt64() || got.Int64() != want[i] {
			t.Fatalf("balance %d differs from snapshot source: %s", i, got)
		}
	}
	query := func(path string, key []byte) *abci.ResponseQuery {
		t.Helper()
		response, err := a.SDK.Query(context.Background(), &abci.RequestQuery{Path: path, Data: key, Height: pin.Height})
		if err != nil || response.Code != 0 {
			t.Fatalf("reopened app query %s: %v %v", path, response, err)
		}
		return response
	}
	expected := sha256.Sum256(request.SigningBytes())
	if nonce := query("/store/qshield_test/key", qshieldNonceMarker(request)); !bytes.Equal(nonce.Value, expected[:]) {
		t.Fatal("reopened app nonce does not match the certified withdrawal")
	}
	ready := query("/store/"+pqc04.ReadinessStoreName+"/key", []byte("registered"))
	if len(ready.Value) == 0 {
		t.Fatal("reopened app lost committed readiness state")
	}
}
