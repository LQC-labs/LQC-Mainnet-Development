package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtcfg "github.com/cometbft/cometbft/config"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	cmtlog "github.com/cometbft/cometbft/libs/log"
	cmtnode "github.com/cometbft/cometbft/node"
	"github.com/cometbft/cometbft/p2p"
	"github.com/cometbft/cometbft/privval"
	"github.com/cometbft/cometbft/proxy"
	"github.com/cometbft/cometbft/rpc/client"
	cmthttp "github.com/cometbft/cometbft/rpc/client/http"
	cmtlocal "github.com/cometbft/cometbft/rpc/client/local"
	ctypes "github.com/cometbft/cometbft/rpc/core/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	sdkserver "github.com/cosmos/cosmos-sdk/server"
	"github.com/cosmos/cosmos-sdk/store/v2/snapshots"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	"github.com/cosmos/gogoproto/proto"
	secp "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

const qshieldPQC04Activation = 3

type qshieldNodeStarter func(*testing.T, context.Context, *app.App, *cmtcfg.Config, *privval.FilePV, *p2p.NodeKey, *cmttypes.GenesisDoc, string, int) (*cmtnode.Node, error)

type qshieldCometHooks struct {
	p2pSnapshot    func(*testing.T, context.Context, string, *cmttypes.GenesisDoc, [4]qshieldCometPeer, [4]*cmthttp.HTTP, int64)
	checkSnapshot  func(*testing.T, context.Context, string, *cmttypes.GenesisDoc, *cmthttp.HTTP, *cmthttp.HTTP, int64)
	start          qshieldNodeStarter
	openReadiness  func(*testing.T, dbm.DB, string, *cmttypes.GenesisDoc, string, *snapshots.Store) (*app.App, qshieldNodeStarter, error)
	checkReadiness func(*testing.T, context.Context, *cmthttp.HTTP, int64, int)
	checkCopiedDB  func(*testing.T, context.Context, string, string)
	restore        func(*testing.T, context.Context, string, *cmttypes.GenesisDoc, *cmthttp.HTTP, int64)
}

var qshieldCometCross qshieldCometHooks

type qshieldCometPeer struct {
	Home string
	P2P  string
	RPC  string
	ID   string
}

func TestQShieldCometFourValidators(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	cross := os.Getenv("LQC_QSHIELD_PQC04")
	if cross != "" && qshieldCometCross.start == nil {
		t.Fatal("PQC-04 requires the pqc04cross test target")
	}
	root := t.TempDir()
	runQShieldWorker(t, root, "prepare", "LQC_QSHIELD_REPLAY=1", "LQC_QSHIELD_COMET_GENESIS=1")
	appState := qshieldRead(t, filepath.Join(root, "test-app-state.json"))
	doc := &cmttypes.GenesisDoc{
		ChainID: qshield.TestChainID, GenesisTime: time.Now().UTC().Add(-time.Second).Truncate(time.Second),
		InitialHeight: 1, ConsensusParams: cmttypes.DefaultConsensusParams(), AppState: appState,
	}
	if cross != "" {
		doc.ConsensusParams.ABCI.VoteExtensionsEnableHeight = qshieldPQC04Activation
	}
	var peers [4]qshieldCometPeer
	var listeners []net.Listener
	for i := range peers {
		home := filepath.Join(root, strconv.Itoa(i))
		cmtcfg.EnsureRoot(home)
		config := cmtcfg.DefaultConfig().SetRoot(home)
		pv := qshieldCometValKey(i)
		privval.NewFilePV(pv, config.PrivValidatorKeyFile(), config.PrivValidatorStateFile()).Save()
		nodeKey, err := p2p.LoadOrGenNodeKey(config.NodeKeyFile())
		if err != nil {
			t.Fatal(err)
		}
		ports := make([]string, 2)
		for j := range ports {
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = listener.Close() })
			listeners = append(listeners, listener)
			ports[j] = listener.Addr().String()
		}
		peers[i] = qshieldCometPeer{Home: home, P2P: ports[0], RPC: ports[1], ID: string(nodeKey.ID())}
		doc.Validators = append(doc.Validators, cmttypes.GenesisValidator{Address: pv.PubKey().Address(), PubKey: pv.PubKey(), Power: 1})
	}
	if err := doc.SaveAs(filepath.Join(root, "genesis.json")); err != nil {
		t.Fatal(err)
	}
	doc, err := cmttypes.GenesisDocFromFile(filepath.Join(root, "genesis.json"))
	if err != nil {
		t.Fatal(err)
	}
	qshieldWriteJSON(t, filepath.Join(root, "peers.json"), peers)
	for _, listener := range listeners {
		_ = listener.Close()
	}

	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	processErrors := make(chan error, len(peers))
	var stop [4]func()
	var runs [4]int
	crashed := make(chan error, 1)
	start := func(i int) *cmthttp.HTTP {
		t.Helper()
		runs[i]++
		output, err := os.Create(filepath.Join(peers[i].Home, fmt.Sprintf("runtime-%d.log", runs[i])))
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, program, "-test.run=^TestQShieldCometWorker$", "-test.v")
		cmd.Env = append(os.Environ(), "LQC_COMET_QSHIELD_ROOT="+root, "LQC_COMET_QSHIELD_NODE="+strconv.Itoa(i), "GOMAXPROCS=2")
		injectCrash := strings.HasPrefix(cross, "ready-crash") && i == 0 && runs[i] == 1
		if injectCrash {
			failpoint := "LQC_QSHIELD_CRASH_BEFORE_FINALIZE=1"
			if cross == "ready-crash-ahead" {
				failpoint = "LQC_QSHIELD_CRASH_AFTER_APP_COMMIT=1"
			}
			cmd.Env = append(cmd.Env, failpoint)
		}
		cmd.Stdout, cmd.Stderr = output, output
		if err := cmd.Start(); err != nil {
			_ = output.Close()
			t.Fatal(err)
		}
		done := make(chan struct{})
		var expected atomic.Bool
		var runErr error
		go func() {
			defer close(done)
			runErr = cmd.Wait()
			if injectCrash {
				crashed <- runErr
			} else if !expected.Load() {
				processErrors <- fmt.Errorf("validator %d exited: %v", i+1, runErr)
			}
		}()
		stop[i] = func() {
			t.Helper()
			expected.Store(true)
			if err := cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
			select {
			case <-done:
				if runErr != nil {
					t.Fatalf("stopping validator %d: %v", i+1, runErr)
				}
			case <-ctx.Done():
				t.Fatalf("timed out stopping validator %d", i+1)
			}
		}
		t.Cleanup(func() {
			expected.Store(true)
			_ = cmd.Process.Kill()
			<-done
			_ = output.Close()
			if t.Failed() {
				t.Logf("validator %d: %s", i+1, qshieldRead(t, output.Name()))
			}
		})
		rpc, err := cmthttp.NewWithTimeout("http://"+peers[i].RPC, "/websocket", 3)
		if err != nil {
			t.Fatal(err)
		}
		return rpc
	}
	var rpc [4]*cmthttp.HTTP
	started := 3
	if cross == "under" || cross == "ready-under" || strings.HasPrefix(cross, "ready-crash") {
		started = 4
	}
	for i := 0; i < started; i++ {
		rpc[i] = start(i)
	}
	wait := func(label string, cond func() bool) {
		t.Helper()
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			if cond() {
				return
			}
			select {
			case err := <-processErrors:
				t.Fatalf("%s: %v", label, err)
			case <-ctx.Done():
				t.Fatalf("timed out waiting for %s", label)
			case <-tick.C:
			}
		}
	}
	if strings.HasPrefix(cross, "ready-crash") {
		select {
		case err := <-crashed:
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 77 {
				t.Fatalf("expected abrupt TEST process exit, got %v", err)
			}
		case err := <-processErrors:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal("timed out waiting for the withdrawal block crash point")
		}
		marker := "TEST_CRASH_BEFORE_FINALIZE block=3 app=2"
		appHeight := 2
		replayMode := "Replay last block using real app"
		if cross == "ready-crash-ahead" {
			marker = "TEST_CRASH_AFTER_APP_COMMIT block=3 app=3"
			appHeight = 3
			replayMode = "Replay last block using mock app"
		}
		if !bytes.Contains(qshieldRead(t, filepath.Join(peers[0].Home, "runtime-1.log")), []byte(marker)) {
			t.Fatal("TEST child exited at the wrong app height")
		}
		t.Logf("four-node TEST crash: blockstore=3 consensus state=2 app=%d (%s)", appHeight, marker)
		qshieldCometCross.checkCopiedDB(t, ctx, root, peers[0].Home)
		rpc[0] = start(0)
		wait("authenticated withdrawal replay and next header on all four nodes", func() bool {
			for _, endpoint := range rpc {
				info, err := endpoint.ABCIInfo(ctx)
				if err != nil || info.Response.LastBlockHeight < qshieldPQC04Activation+1 {
					return false
				}
			}
			return true
		})
		log := qshieldRead(t, filepath.Join(peers[0].Home, "runtime-2.log"))
		audit := bytes.Index(log, []byte(fmt.Sprintf("PQC readiness audited stored heights 3..3 before handshake, app=%d state=2", appHeight)))
		handshake := bytes.Index(log, []byte("ABCI Handshake App Info"))
		if audit < 0 || handshake <= audit || !bytes.Contains(log[handshake:], []byte(replayMode)) {
			t.Fatal("historical audit must precede the replay handshake")
		}
		reference, err := rpc[1].Block(ctx, ptrHeight(qshieldPQC04Activation+1))
		if err != nil {
			t.Fatal(err)
		}
		results, err := rpc[0].BlockResults(ctx, ptrHeight(qshieldPQC04Activation))
		if err != nil || len(results.TxsResults) != 2 {
			t.Fatalf("replayed block transaction results unavailable: %v %v", results, err)
		}
		ok := 0
		for _, result := range results.TxsResults {
			if result.Code == 0 {
				ok++
			} else if !strings.Contains(result.Log, "withdrawal nonce already consumed") {
				t.Fatalf("replayed block unexpected rejection: %s", result.Log)
			}
		}
		if ok != 1 {
			t.Fatalf("expected only one withdrawal after replay, got %d", ok)
		}
		request, _ := qshieldCometProof(t, doc)
		qshieldCometStateExpected(t, ctx, rpc[0], 2, request, 100, 7, false)
		qshieldCometCross.checkReadiness(t, ctx, rpc[0], 2, 3)
		for i, endpoint := range rpc {
			block, err := endpoint.Block(ctx, ptrHeight(qshieldPQC04Activation+1))
			if err != nil || !bytes.Equal(block.BlockID.Hash, reference.BlockID.Hash) || !bytes.Equal(block.Block.AppHash, reference.Block.AppHash) {
				t.Fatalf("validator %d post-replay hash mismatch: %v", i+1, err)
			}
			qshieldCometState(t, ctx, endpoint, 3, request)
		}
		t.Logf("authenticated recovery (%s): four nodes agree at height 3, appHash=%X vault=93 receiver=14 nonce=used; one withdrawal", replayMode, reference.Block.AppHash)
		return
	}
	wait("three validators to commit height 2", func() bool {
		for i := 0; i < 3; i++ {
			status, err := rpc[i].Status(ctx)
			if err != nil || status.SyncInfo.LatestBlockHeight < 2 {
				return false
			}
		}
		return true
	})
	if strings.HasPrefix(cross, "ready-") {
		wait("each ABCI app and block results to finish committing readiness height 2", func() bool {
			for _, endpoint := range rpc[:started] {
				info, err := endpoint.ABCIInfo(ctx)
				if err != nil || info.Response.LastBlockHeight < 2 {
					return false
				}
				results, err := endpoint.BlockResults(ctx, ptrHeight(2))
				if err != nil || len(results.TxsResults) != 2 {
					return false
				}
			}
			return true
		})
		expected := 3
		if cross == "ready-under" {
			expected = 2
		}
		for _, endpoint := range rpc[:started] {
			qshieldCometCross.checkReadiness(t, ctx, endpoint, 1, 0)
			qshieldCometCross.checkReadiness(t, ctx, endpoint, 2, expected)
		}
		t.Logf("readiness state: no registration at height 1, %d verified proofs committed at height 2; invalid transaction rejected", expected)
	}
	var hashes [2][]byte
	if cross == "" {
		if err := os.WriteFile(filepath.Join(root, "submit"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		wait("both accepted mempool submissions", func() bool {
			raw, err := os.ReadFile(filepath.Join(root, "submissions.json"))
			return err == nil && json.Unmarshal(raw, &hashes) == nil && len(hashes[0]) == 32 && len(hashes[1]) == 32
		})
	} else {
		wait("QShield withdrawal proposed at the activation height", func() bool {
			for _, peer := range peers {
				raw, err := os.ReadFile(filepath.Join(peer.Home, "pqc04-proposal.json"))
				if err == nil && json.Unmarshal(raw, &hashes) == nil && len(hashes[0]) == 32 && len(hashes[1]) == 32 {
					return true
				}
			}
			return false
		})
		if cross == "under" || cross == "ready-under" {
			guardFile := "pqc04-rejection"
			if cross == "ready-under" {
				guardFile = "pqc04-readiness-rejection"
			}
			for i, peer := range peers {
				wait(fmt.Sprintf("ML-DSA commit rejection on validator %d", i+1), func() bool {
					raw, err := os.ReadFile(filepath.Join(peer.Home, guardFile))
					return err == nil && strings.Contains(string(raw), "below quorum 3")
				})
				t.Logf("validator %d commit guard: %s", i+1, qshieldRead(t, filepath.Join(peer.Home, guardFile)))
			}
			request, _ := qshieldCometProof(t, doc)
			for i, endpoint := range rpc {
				status, err := endpoint.Status(ctx)
				if err != nil || status.SyncInfo.LatestBlockHeight != qshieldPQC04Activation-1 {
					t.Fatalf("validator %d committed past the rejected proposal: %v %v", i+1, status, err)
				}
				if block, err := endpoint.Block(ctx, ptrHeight(qshieldPQC04Activation)); err == nil && block.Block != nil {
					t.Fatalf("validator %d stored the rejected block", i+1)
				}
				qshieldCometStateExpected(t, ctx, endpoint, qshieldPQC04Activation-1, request, 100, 7, false)
			}
			t.Log("4/4 rejected the proposed withdrawal block at height 3, height 2 state remained 100/7 with unused nonce")
			return
		}
	}
	var results [2]*ctypes.ResultTx
	wait("both transactions to be indexed", func() bool {
		for i, hash := range hashes {
			var err error
			results[i], err = rpc[0].Tx(ctx, hash, false)
			if err != nil {
				return false
			}
		}
		return true
	})
	accepted := 0
	var height int64
	for _, tx := range results {
		if tx.TxResult.Code == 0 {
			accepted++
			height = tx.Height
			continue
		}
		if !strings.Contains(tx.TxResult.Log, "withdrawal nonce already consumed") {
			t.Fatalf("unexpected transaction rejection: %v", tx.TxResult)
		}
	}
	if accepted != 1 {
		t.Fatalf("expected 1 approval, got %d", accepted)
	}
	lateTarget := height + 5
	wait("additional blocks before starting fourth validator", func() bool {
		status, err := rpc[0].Status(ctx)
		return err == nil && status.SyncInfo.LatestBlockHeight >= lateTarget
	})
	commit, err := rpc[0].Commit(ctx, &height)
	if err != nil {
		t.Fatal(err)
	}
	validatorSet := qshieldCometValidators(doc)
	if err := validatorSet.VerifyCommit(doc.ChainID, commit.Commit.BlockID, height, commit.Commit); err != nil {
		t.Fatal(err)
	}
	votes := 0
	for _, signature := range commit.Commit.Signatures {
		if signature.BlockIDFlag == cmttypes.BlockIDFlagCommit {
			votes++
		}
	}
	if votes != 3 {
		t.Fatalf("expected three precommits without validator 4, got %d", votes)
	}
	t.Logf("withdrawal height=%d authenticated precommits=%d approval=1 duplicate=1", height, votes)

	if cross == "ready-p2p" {
		wait("two headers after the staged snapshot height", func() bool {
			for _, endpoint := range rpc[:3] {
				status, err := endpoint.Status(ctx)
				if err != nil || status.SyncInfo.LatestBlockHeight < lateTarget+2 {
					return false
				}
			}
			return true
		})
		qshieldCometCross.p2pSnapshot(t, ctx, root, doc, peers, rpc, lateTarget)
		return
	}
	rpc[3] = start(3)
	wait("fourth validator to catch up", func() bool {
		status, err := rpc[3].Status(ctx)
		return err == nil && !status.SyncInfo.CatchingUp && status.SyncInfo.LatestBlockHeight >= lateTarget
	})
	at := lateTarget
	wait("all four nodes serving the same historical query height", func() bool {
		for _, entry := range rpc {
			status, err := entry.Status(ctx)
			if err != nil || status.SyncInfo.LatestBlockHeight < at+1 {
				return false
			}
		}
		return true
	})
	firstBlock, err := rpc[0].Block(ctx, &at)
	if err != nil {
		t.Fatal(err)
	}
	// A Comet header carries the application commitment of the previous height.
	next := at + 1
	firstNext, err := rpc[0].Block(ctx, &next)
	if err != nil {
		t.Fatal(err)
	}
	txResults, err := rpc[0].BlockResults(ctx, &height)
	if err != nil {
		t.Fatal(err)
	}
	resultsHash := cmttypes.NewResults(txResults.TxsResults).Hash()
	request, _ := qshieldCometProof(t, doc)
	for i, entry := range rpc {
		block, err := entry.Block(ctx, &at)
		if err != nil || !bytes.Equal(firstBlock.BlockID.Hash, block.BlockID.Hash) {
			t.Fatalf("validator %d disagrees on the block hash at height %d: %v", i+1, at, err)
		}
		block, err = entry.Block(ctx, &next)
		if err != nil || !bytes.Equal(firstNext.Block.AppHash, block.Block.AppHash) {
			t.Fatalf("validator %d disagrees on the app hash at height %d: %v", i+1, at, err)
		}
		observed, err := entry.BlockResults(ctx, &height)
		if err != nil || !bytes.Equal(cmttypes.NewResults(observed.TxsResults).Hash(), resultsHash) {
			t.Fatalf("validator %d disagrees on the withdrawal block's transaction results: %v", i+1, err)
		}
		qshieldCometState(t, ctx, entry, at, request)
	}
	t.Logf("four validators verified height=%d block=%X app=%X withdrawal_results=%X; vault=93 receiver=14 nonce=used", at, firstBlock.BlockID.Hash, firstNext.Block.AppHash, resultsHash)

	if cross == "ready-pass" || cross == "ready-restart" || cross == "ready-checkpoint" {
		qshieldCometCross.checkReadiness(t, ctx, rpc[3], at, 3)
		t.Log("late validator synchronized readiness registrations and QShield withdrawal state")
		if cross == "ready-checkpoint" {
			qshieldCometCross.checkSnapshot(t, ctx, root, doc, rpc[1], rpc[3], at)
			return
		}
		if cross == "ready-pass" {
			return
		}
		before, err := rpc[0].ABCIInfo(ctx)
		if err != nil {
			t.Fatal(err)
		}
		stop[0]()
		qshieldCometCross.checkCopiedDB(t, ctx, root, peers[0].Home)
		watermark := before.Response.LastBlockHeight
		for _, peer := range rpc[1:] {
			info, err := peer.ABCIInfo(ctx)
			if err != nil {
				t.Fatal(err)
			}
			watermark = max(watermark, info.Response.LastBlockHeight)
		}
		rpc[0] = start(0)
		wait("restarted registered validator to resume commits", func() bool {
			info, err := rpc[0].ABCIInfo(ctx)
			return err == nil && info.Response.LastBlockHeight > watermark
		})
		target := watermark + 1
		var signed *ctypes.ResultCommit
		wait("peer's persisted commit after the registered validator rejoined", func() bool {
			var err error
			signed, err = rpc[1].Commit(ctx, &target)
			return err == nil && signed.Commit != nil
		})
		if err := validatorSet.VerifyCommit(doc.ChainID, signed.Commit.BlockID, target, signed.Commit); err != nil {
			t.Fatal(err)
		}
		address := qshieldCometValKey(0).PubKey().Address()
		rejoined := slices.ContainsFunc(signed.Commit.Signatures, func(signature cmttypes.CommitSig) bool {
			return signature.BlockIDFlag == cmttypes.BlockIDFlagCommit && bytes.Equal(signature.ValidatorAddress, address)
		})
		if !rejoined {
			t.Fatalf("restarted validator did not sign the first new commit at height %d", target)
		}
		restartLog := qshieldRead(t, filepath.Join(peers[0].Home, "runtime-2.log"))
		auditPos := bytes.Index(restartLog, []byte("PQC readiness audited stored heights"))
		handshakePos := bytes.Index(restartLog, []byte("ABCI Handshake App Info"))
		if auditPos < 0 || handshakePos < 0 || auditPos >= handshakePos {
			t.Fatal("restart lacks evidence that historical certificates were audited before handshake")
		}
		t.Logf("restarted validator signed verified precommit at height %d after pre-handshake readiness audit", target)
		info, err := rpc[0].ABCIInfo(ctx)
		if err != nil {
			t.Fatal(err)
		}
		recovered, err := rpc[0].Block(ctx, &at)
		if err != nil || !bytes.Equal(recovered.BlockID.Hash, firstBlock.BlockID.Hash) {
			t.Fatalf("restarted validator lost historical block %d: %v", at, err)
		}
		recovered, err = rpc[0].Block(ctx, &next)
		if err != nil || !bytes.Equal(recovered.Block.AppHash, firstNext.Block.AppHash) {
			t.Fatalf("restarted validator lost historical app hash %d: %v", at, err)
		}
		qshieldCometCross.checkReadiness(t, ctx, rpc[0], at, 3)
		qshieldCometState(t, ctx, rpc[0], at, request)
		qshieldCometState(t, ctx, rpc[0], info.Response.LastBlockHeight, request)
		t.Logf("restarted registered validator advanced %d -> %d, height %d block/app hashes preserved; readiness=3 vault=93 receiver=14 nonce=used", before.Response.LastBlockHeight, info.Response.LastBlockHeight, at)
		return
	}
	lateAddress := qshieldCometValKey(3).PubKey().Address()
	var joinedHeight int64
	candidate := next
	wait("fourth validator's precommit after block sync", func() bool {
		status, err := rpc[0].Status(ctx)
		if err != nil {
			return false
		}
		for candidate < status.SyncInfo.LatestBlockHeight {
			signed, err := rpc[0].Commit(ctx, &candidate)
			if err != nil {
				return false
			}
			for _, signature := range signed.Commit.Signatures {
				if signature.BlockIDFlag == cmttypes.BlockIDFlagCommit && bytes.Equal(signature.ValidatorAddress, lateAddress) {
					if err := validatorSet.VerifyCommit(doc.ChainID, signed.Commit.BlockID, candidate, signed.Commit); err != nil {
						t.Fatal(err)
					}
					joinedHeight = candidate
					return true
				}
			}
			candidate++
		}
		return false
	})
	t.Logf("validator 4 signed a verified precommit after block sync at height=%d", joinedHeight)
	if cross == "pass" {
		if height != qshieldPQC04Activation {
			t.Fatalf("QShield withdrawal was not included in the guarded activation block: %d", height)
		}
		qshieldCometCross.restore(t, ctx, root, doc, rpc[0], at)
	}
}

func ptrHeight(height int64) *int64 { return &height }

func TestQShieldCometWorker(t *testing.T) {
	root := os.Getenv("LQC_COMET_QSHIELD_ROOT")
	if root == "" {
		t.Skip("localhost worker only")
	}
	i, err := strconv.Atoi(os.Getenv("LQC_COMET_QSHIELD_NODE"))
	if err != nil || i < 0 || i > 3 {
		t.Fatalf("invalid validator index: %d", i)
	}
	var peers [4]qshieldCometPeer
	if err := json.Unmarshal(qshieldRead(t, filepath.Join(root, "peers.json")), &peers); err != nil {
		t.Fatal(err)
	}
	doc, err := cmttypes.GenesisDocFromFile(filepath.Join(root, "genesis.json"))
	if err != nil {
		t.Fatal(err)
	}
	policy := qshieldCometPolicy(t, doc)
	home := peers[i].Home
	auditOnly := os.Getenv("LQC_QSHIELD_AUDIT_HOME")
	if auditOnly != "" {
		home = auditOnly
	}
	db, err := dbm.NewGoLevelDB("application", filepath.Join(home, "data"), nil)
	if err != nil {
		t.Fatal(err)
	}
	cross := os.Getenv("LQC_QSHIELD_PQC04")
	var a *app.App
	startNode := qshieldCometCross.start
	if cross == "" {
		a, err = app.NewQShieldTest(log.NewNopLogger(), db, home, policy)
	} else {
		dir := filepath.Join(home, "snapshots")
		snapshotStore, snapshotErr := snapshots.NewStore(dbm.NewMemDB(), dir)
		if snapshotErr != nil {
			t.Fatal(snapshotErr)
		}
		if strings.HasPrefix(cross, "ready-") {
			a, startNode, err = qshieldCometCross.openReadiness(t, db, home, doc, root, snapshotStore)
		} else {
			a, err = app.NewQShieldSnapshotTest(log.NewNopLogger(), db, home, policy, snapshotStore)
		}
	}
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	defer a.Close()
	config := cmtcfg.DefaultConfig().SetRoot(home)
	config.P2P.ListenAddress = "tcp://" + peers[i].P2P
	config.Mempool.Type = cmtcfg.MempoolTypeApp
	config.Mempool.ReapInterval = 100 * time.Millisecond
	config.P2P.AddrBookStrict = false
	config.P2P.AllowDuplicateIP = true
	config.P2P.PexReactor = false
	config.P2P.PersistentPeersMaxDialPeriod = time.Second
	config.RPC.ListenAddress = "tcp://" + peers[i].RPC
	config.Consensus.TimeoutPropose = 700 * time.Millisecond
	config.Consensus.TimeoutCommit = 250 * time.Millisecond
	var others []string
	for j, peer := range peers {
		if j != i {
			others = append(others, peer.ID+"@"+peer.P2P)
		}
	}
	config.P2P.PersistentPeers = strings.Join(others, ",")
	key, err := p2p.LoadNodeKey(config.NodeKeyFile())
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.LoadFilePV(config.PrivValidatorKeyFile(), config.PrivValidatorStateFile())
	interrupt, stopSignal := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stopSignal()
	ctx, cancel := context.WithTimeout(interrupt, 100*time.Second)
	defer cancel()
	beforeAudit := a.SDK.LastCommitID()
	var n *cmtnode.Node
	if cross != "" {
		n, err = startNode(t, ctx, a, config, pv, key, doc, root, i)
	} else {
		n, err = cmtnode.NewNodeWithContext(ctx, config, pv, key, proxy.NewLocalClientCreator(sdkserver.NewCometABCIWrapper(a.SDK)),
			func() (*cmttypes.GenesisDoc, error) { return doc, nil }, cmtcfg.DefaultDBProvider,
			cmtnode.DefaultMetricsProvider(config.Instrumentation), cmtlog.NewFilter(cmtlog.NewTMLogger(cmtlog.NewSyncWriter(os.Stdout)), cmtlog.AllowInfo()))
	}
	if auditOnly != "" {
		after := a.SDK.LastCommitID()
		if err == nil || !strings.Contains(err.Error(), "blocked before ABCI handshake: stored height 3: ML-DSA voting power 2 below quorum 3") {
			t.Fatalf("copied deficient commit was not rejected as expected: %v", err)
		}
		if after.Version != beforeAudit.Version || !bytes.Equal(after.Hash, beforeAudit.Hash) {
			t.Fatal("blocked restart changed committed application state")
		}
		if strings.HasPrefix(cross, "ready-crash") {
			appHeight, wantVault, wantReceiver, used := int64(2), "100", "7", false
			if cross == "ready-crash-ahead" {
				appHeight, wantVault, wantReceiver, used = 3, "93", "14", true
			}
			if after.Version != appHeight {
				t.Fatalf("blocked replay app height: want %d, got %d", appHeight, after.Version)
			}
			qctx, ctxErr := a.SDK.CreateQueryContext(after.Version, false)
			if ctxErr != nil {
				t.Fatal(ctxErr)
			}
			request, _ := qshieldCometProof(t, doc)
			vault := a.SDK.BankKeeper.GetBalance(qctx, request.Scope.Vault[:], qshield.TestDenom).Amount
			recipient := a.SDK.BankKeeper.GetBalance(qctx, request.Recipient[:], qshield.TestDenom).Amount
			query, err := a.SDK.Query(ctx, &abci.RequestQuery{Path: "/store/qshield_test/key", Data: qshieldNonceMarker(request), Height: after.Version})
			if err != nil || query.Code != 0 {
				t.Fatalf("read rejected copy's nonce: %v %v", query, err)
			}
			wantDigest := sha256.Sum256(request.SigningBytes())
			if vault.String() != wantVault || recipient.String() != wantReceiver ||
				(used && !bytes.Equal(query.Value, wantDigest[:])) || (!used && len(query.Value) != 0) {
				t.Fatalf("rejected replay changed balances or nonce: %s/%s %v", vault, recipient, query)
			}
			t.Logf("rejected pending block: app=%d vault=%s receiver=%s nonce_used=%t", after.Version, vault, recipient, used)
		}
		t.Logf("copied DB rejected before handshake: %v; app height=%d hash=%X preserved", err, after.Version, after.Hash)
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = n.Stop(); n.Wait() }()
	if i != 0 || cross != "" {
		<-ctx.Done()
		return
	}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	peer := cmtlocal.New(n)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if _, err := os.Stat(filepath.Join(root, "submit")); err != nil {
				continue
			}
			_, proof := qshieldCometProof(t, doc)
			var hashes [2][]byte
			for j, b := range []byte{0x11, 0x22} {
				signer := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{b}, 32)}
				raw := qshieldTx(t, a, signer, proof)
				r, err := peer.BroadcastTxSync(ctx, raw)
				if err != nil || r.Code != 0 {
					t.Fatalf("submission %d: %v %v", j, r, err)
				}
				hashes[j] = r.Hash
			}
			qshieldWriteJSON(t, filepath.Join(root, "submissions.json"), hashes)
			<-ctx.Done()
			return
		}
	}
}

func qshieldCometValKey(i int) cmted25519.PrivKey {
	return cmted25519.GenPrivKeyFromSecret([]byte(fmt.Sprintf("isolated QShield TEST validator %d", i)))
}

func qshieldCometValidators(doc *cmttypes.GenesisDoc) *cmttypes.ValidatorSet {
	var list []*cmttypes.Validator
	for _, validator := range doc.Validators {
		list = append(list, cmttypes.NewValidator(validator.PubKey, validator.Power))
	}
	return cmttypes.NewValidatorSet(list)
}

func qshieldCometPolicy(t *testing.T, doc *cmttypes.GenesisDoc) qshield.TestConfig {
	t.Helper()
	params := doc.ConsensusParams.ToProto()
	req := &abci.RequestInitChain{Time: doc.GenesisTime, ChainId: doc.ChainID, InitialHeight: doc.InitialHeight,
		ConsensusParams: &params, Validators: cmttypes.TM2PB.ValidatorUpdates(qshieldCometValidators(doc)), AppStateBytes: doc.AppState}
	commitment, err := qshield.TestGenesisCommitment(req)
	if err != nil {
		t.Fatal(err)
	}
	classical := secp.PrivKeyFromBytes(bytes.Repeat([]byte{0x55}, 32))
	seed := sha256.Sum256([]byte("isolated QShield ML-DSA TEST fixture"))
	public, _ := mldsa65.NewKeyFromSeed(&seed)
	return qshield.TestConfig{GenesisCommitment: commitment, KeyVersion: 1, ClassicalPublicKey: classical.PubKey().SerializeCompressed(), QuantumPublicKey: public.Bytes()}
}

func qshieldCometProof(t *testing.T, doc *cmttypes.GenesisDoc) (qshield.Withdrawal, *qshield.MsgWithdraw) {
	t.Helper()
	policy := qshieldCometPolicy(t, doc)
	request := qshield.Withdrawal{Scope: qshield.WithdrawalScope{EVMChainID: qshield.TestEVMChainID, Genesis: policy.GenesisCommitment, Vault: [20]byte(qshield.TestVaultAddress())},
		KeyVersion: policy.KeyVersion, AssetID: qshield.BankAssetID(qshield.TestDenom), Recipient: [20]byte(bytes.Repeat([]byte{0x34}, 20)), Nonce: 41, ExpiresAt: uint64(doc.GenesisTime.Add(time.Hour).Unix())}
	request.Amount[31] = 7
	body := request.SigningBytes()
	hash := sha256.Sum256(body)
	classical := secp.PrivKeyFromBytes(bytes.Repeat([]byte{0x55}, 32))
	seed := sha256.Sum256([]byte("isolated QShield ML-DSA TEST fixture"))
	_, quantum := mldsa65.NewKeyFromSeed(&seed)
	signature := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(quantum, body, []byte(qshield.WithdrawalMLDSAContext), false, signature); err != nil {
		t.Fatal(err)
	}
	msg := &qshield.MsgWithdraw{Recipient: request.Recipient[:], Amount: request.Amount[:], Nonce: request.Nonce, ExpiresAt: request.ExpiresAt,
		KeyVersion: request.KeyVersion, EcdsaSignature: ecdsa.Sign(classical, hash[:]).Serialize(), MldsaSignature: signature}
	return request, msg
}

func qshieldCometState(t *testing.T, ctx context.Context, rpc *cmthttp.HTTP, height int64, request qshield.Withdrawal) {
	t.Helper()
	qshieldCometStateExpected(t, ctx, rpc, height, request, 93, 14, true)
}

func qshieldCometStateExpected(t *testing.T, ctx context.Context, rpc *cmthttp.HTTP, height int64, request qshield.Withdrawal, vault, receiver int64, used bool) {
	t.Helper()
	query := func(path string, data []byte) []byte {
		resp, err := rpc.ABCIQueryWithOptions(ctx, path, data, client.ABCIQueryOptions{Height: height})
		if err != nil || resp.Response.Code != 0 {
			t.Fatalf("query %s: %v %v", path, resp, err)
		}
		return resp.Response.Value
	}
	for i, addr := range []sdk.AccAddress{request.Scope.Vault[:], request.Recipient[:]} {
		bech, err := sdk.Bech32ifyAddressBytes("lqctest", addr)
		if err != nil {
			t.Fatal(err)
		}
		input, err := proto.Marshal(&banktypes.QueryBalanceRequest{Address: bech, Denom: qshield.TestDenom})
		if err != nil {
			t.Fatal(err)
		}
		var result banktypes.QueryBalanceResponse
		if err := proto.Unmarshal(query("/cosmos.bank.v1beta1.Query/Balance", input), &result); err != nil {
			t.Fatal(err)
		}
		want := []int64{vault, receiver}[i]
		if result.Balance == nil || !result.Balance.Amount.IsInt64() || result.Balance.Amount.Int64() != want {
			t.Fatalf("balance %v, expected %d", result.Balance, want)
		}
	}
	expected := sha256.Sum256(request.SigningBytes())
	if found := query("/store/qshield_test/key", qshieldNonceMarker(request)); (used && !bytes.Equal(found, expected[:])) || (!used && len(found) != 0) {
		t.Fatalf("unexpected nonce state %x", found)
	}
}

func qshieldNonceMarker(request qshield.Withdrawal) []byte {
	marker := binary.BigEndian.AppendUint64([]byte("LQC/QShield/withdrawal-nonce/v1\x00"), request.Scope.EVMChainID)
	marker = append(marker, request.Scope.Genesis[:]...)
	marker = append(marker, request.Scope.Vault[:]...)
	marker = binary.BigEndian.AppendUint64(marker, request.Nonce)
	hashed := sha256.Sum256(marker)
	return []byte(hex.EncodeToString(hashed[:]) + ".used")
}

func qshieldRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func qshieldWriteJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
}
