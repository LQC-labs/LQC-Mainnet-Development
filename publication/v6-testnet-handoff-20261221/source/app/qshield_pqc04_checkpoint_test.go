//go:build pqc04cross

package app_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	client "github.com/cometbft/cometbft/rpc/client"
	cmthttp "github.com/cometbft/cometbft/rpc/client/http"
	cmttypes "github.com/cometbft/cometbft/types"

	pqc04 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc04lab"
)

func TestPQC04PeerSnapshotCheckpoint(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_QSHIELD_PQC04", "ready-checkpoint")
	TestQShieldCometFourValidators(t)
}

func verifyQShieldPeerSnapshot(t *testing.T, ctx context.Context, root string, doc *cmttypes.GenesisDoc, operator, peer *cmthttp.HTTP, height int64) {
	t.Helper()
	// The operator's checkpoint source is separate from the snapshot exporter
	// and from the peer furnishing the existence proof. The verifier receives
	// the selected hash; it cannot substitute anything supplied by those peers.
	anchored, err := operator.Block(ctx, ptrHeight(height+1))
	if err != nil {
		t.Fatal(err)
	}
	trusted := pqc04.SnapshotCheckpoint{Height: height, HeaderHash: [32]byte(anchored.Block.Hash())}
	if err := os.WriteFile(filepath.Join(root, "pqc04-snapshot-height"), []byte(strconv.FormatInt(height, 10)), 0o600); err != nil {
		t.Fatal(err)
	}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	var bundle pqc04Snapshot
	for {
		raw, err := os.ReadFile(filepath.Join(root, "pqc04-snapshot.json"))
		if err == nil {
			if err := json.Unmarshal(raw, &bundle); err != nil {
				t.Fatal(err)
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for a real SDK snapshot")
		case <-tick.C:
		}
	}
	query, err := peer.ABCIQueryWithOptions(ctx, "/store/"+pqc04.ReadinessStoreName+"/key", []byte("registered"),
		client.ABCIQueryOptions{Height: height, Prove: true})
	if err != nil {
		t.Fatal(err)
	}
	candidate := pqc04.SnapshotCandidate{Header: bundle.Header, Commit: bundle.Commit, Readiness: query.Response, Metadata: bundle.Meta, Chunks: bundle.Chunks}
	policy, _, _ := pqc04Fixture(t, root, doc)
	registry := pqc04.NewTestRegistry(policy, qshieldCometValidators(doc))
	verify := func(anchor pqc04.SnapshotCheckpoint, c pqc04.SnapshotCandidate) error {
		return registry.VerifySnapshotCandidate(anchor, *doc.ConsensusParams, c)
	}
	if err := verify(trusted, candidate); err != nil {
		t.Fatal(err)
	}
	t.Logf("snapshot authorized: H=%d header=%d hash=%X chunks=%d, committed readiness proof and ML-DSA quorum verified", height, bundle.Header.Height, trusted.HeaderHash, len(bundle.Chunks))

	bad := trusted
	bad.HeaderHash[0] ^= 1
	invalidRoot := candidate
	invalidRoot.Header.AppHash = bytes.Clone(candidate.Header.AppHash)
	invalidRoot.Header.AppHash[0] ^= 1
	invalidChain := candidate
	invalidChain.Header.ChainID += "-wrong"
	stale, err := peer.ABCIQueryWithOptions(ctx, "/store/"+pqc04.ReadinessStoreName+"/key", []byte("registered"),
		client.ABCIQueryOptions{Height: 2, Prove: true})
	if err != nil {
		t.Fatal(err)
	}
	staleReady := candidate
	staleReady.Readiness = stale.Response
	staleReady.Readiness.Height = height
	twoSigs := candidate
	copyCommit := *candidate.Commit
	copyCommit.ExtendedSignatures = append([]cmttypes.ExtendedCommitSig(nil), candidate.Commit.ExtendedSignatures...)
	n := 0
	for i, sig := range copyCommit.ExtendedSignatures {
		if sig.BlockIDFlag != cmttypes.BlockIDFlagCommit {
			continue
		}
		n++
		if n > 2 {
			copyCommit.ExtendedSignatures[i] = cmttypes.NewExtendedCommitSigAbsent()
		}
	}
	if n != 3 {
		t.Fatalf("expected three registered validators on the snapshot commit, got %d", n)
	}
	twoSigs.Commit = &copyCommit
	damaged := candidate
	damaged.Chunks = append([][]byte(nil), candidate.Chunks...)
	damaged.Chunks[0] = bytes.Clone(damaged.Chunks[0])
	damaged.Chunks[0][0] ^= 1
	for _, invalid := range []struct {
		name   string
		anchor pqc04.SnapshotCheckpoint
		bundle pqc04.SnapshotCandidate
		want   string
	}{
		{"missing independent trust", pqc04.SnapshotCheckpoint{}, candidate, "independent snapshot checkpoint required"},
		{"wrong checkpoint", bad, candidate, "snapshot header does not match"},
		{"wrong chain", trusted, invalidChain, "snapshot header does not match"},
		{"wrong app root", trusted, invalidRoot, "snapshot header does not match"},
		{"stale readiness proof with claimed current height", trusted, staleReady, "readiness proof does not match trusted AppHash"},
		{"two valid ML-DSA signatures", trusted, twoSigs, "ML-DSA voting power 2 below quorum 3"},
		{"damaged snapshot chunk", trusted, damaged, "checksum mismatch"},
	} {
		if err := verify(invalid.anchor, invalid.bundle); err == nil || !strings.Contains(err.Error(), invalid.want) {
			t.Fatalf("%s should be rejected: %v", invalid.name, err)
		}
		t.Logf("rejected before restore: %s", invalid.name)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"checkpoint", "checkpoint-reopen"} {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestPQC04QShieldSnapshotWorker$", "-test.v")
		cmd.Env = append(os.Environ(), "LQC_PQC04_RESTORE_ROOT="+root,
			"LQC_PQC04_RESTORE_MODE="+mode, "LQC_PQC04_RESTORE_APPHASH="+hex.EncodeToString(anchored.Block.AppHash))
		output, err := cmd.CombinedOutput()
		t.Logf("%s", output)
		if err != nil {
			t.Fatal(err)
		}
	}

}
