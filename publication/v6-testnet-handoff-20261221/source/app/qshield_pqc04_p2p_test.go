//go:build pqc04cross

package app_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtcfg "github.com/cometbft/cometbft/config"
	cmtlog "github.com/cometbft/cometbft/libs/log"
	cmtnode "github.com/cometbft/cometbft/node"
	"github.com/cometbft/cometbft/p2p"
	"github.com/cometbft/cometbft/privval"
	ssproto "github.com/cometbft/cometbft/proto/tendermint/statesync"
	"github.com/cometbft/cometbft/proxy"
	client "github.com/cometbft/cometbft/rpc/client"
	cmthttp "github.com/cometbft/cometbft/rpc/client/http"
	"github.com/cometbft/cometbft/statesync"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	sdkserver "github.com/cosmos/cosmos-sdk/server"
	"github.com/cosmos/cosmos-sdk/store/v2/snapshots"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc04 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc04lab"
)

func TestPQC04GuardedP2PSnapshot(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_QSHIELD_PQC04", "ready-p2p")
	TestQShieldCometFourValidators(t)
}

type p2pSnapshotAuthorization struct {
	Header    cmttypes.Header
	Commit    *cmttypes.ExtendedCommit
	Readiness abci.ResponseQuery
}

type p2pSnapshotGuard struct {
	*committedReadinessGuard
	pin    pqc04.SnapshotCheckpoint
	params cmttypes.ConsensusParams
	proofs *snapshotProofReactor
	donors [2]p2p.ID
}

func (g p2pSnapshotGuard) VerifyStateSyncAppHash(ctx context.Context, height uint64, appHash []byte) error {
	if height != uint64(g.pin.Height) {
		return fmt.Errorf("P2P light client height does not match the pinned snapshot")
	}
	var failures []error
	for i, donor := range g.donors {
		if err := ctx.Err(); err != nil {
			return err
		}
		provider := i + 1
		proof, err := g.proofs.request(ctx, donor, height)
		if err != nil {
			fmt.Printf("PQC_P2P_AUTH_UNAVAILABLE provider=%d %v\n", provider, err)
			failures = append(failures, err)
			continue
		}
		fmt.Printf("PQC_P2P_AUTH_RECEIVED provider=%d height=%d\n", provider, height)
		if !bytes.Equal(appHash, proof.Header.AppHash) {
			err = fmt.Errorf("P2P light client AppHash does not match the pinned snapshot")
		} else {
			err = g.registry.VerifySnapshotAuthorization(g.pin, g.params, pqc04.SnapshotCandidate{
				Header: proof.Header, Commit: proof.Commit, Readiness: proof.Readiness,
			})
		}
		if err != nil {
			fmt.Printf("PQC_P2P_AUTH_REJECT provider=%d %v\n", provider, err)
			failures = append(failures, err)
			continue
		}
		fmt.Printf("PQC_P2P_AUTH_ACCEPT provider=%d height=%d\n", provider, height)
		return nil
	}
	fmt.Println("PQC_P2P_AUTH_EXHAUSTED")
	return errors.Join(failures...)
}

type p2pSnapshotApp struct {
	abci.Application
	interruptAt *uint32
}

func (a p2pSnapshotApp) OfferSnapshot(ctx context.Context, req *abci.RequestOfferSnapshot) (*abci.ResponseOfferSnapshot, error) {
	resp, err := a.Application.OfferSnapshot(ctx, req)
	if err == nil && resp.Result == abci.ResponseOfferSnapshot_ACCEPT {
		fmt.Printf("PQC_P2P_OFFER height=%d\n", req.Snapshot.Height)
	}
	return resp, err
}

func (a p2pSnapshotApp) ApplySnapshotChunk(ctx context.Context, req *abci.RequestApplySnapshotChunk) (*abci.ResponseApplySnapshotChunk, error) {
	resp, err := a.Application.ApplySnapshotChunk(ctx, req)
	if err == nil && resp.Result == abci.ResponseApplySnapshotChunk_ABORT {
		fmt.Printf("PQC_P2P_CHUNK_ABORT index=%d\n", req.Index)
	}
	if err == nil && resp.Result == abci.ResponseApplySnapshotChunk_RETRY {
		fmt.Printf("PQC_P2P_CHUNK_REJECT index=%d\n", req.Index)
	}
	if err == nil && resp.Result == abci.ResponseApplySnapshotChunk_ACCEPT {
		fmt.Printf("PQC_P2P_CHUNK_ACCEPT sender=%s index=%d\n", req.Sender, req.Index)
		if a.interruptAt != nil && req.Index == *a.interruptAt {
			fmt.Printf("PQC_P2P_SNAPSHOT_INTERRUPTED index=%d\n", req.Index)
			os.Exit(snapshotInterruptedExitCode)
		}
	}
	return resp, err
}

func waitP2PFile(t *testing.T, ctx context.Context, path, marker string, done <-chan error) []byte {
	t.Helper()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	for {
		raw, err := os.ReadFile(path)
		if err == nil && bytes.Contains(raw, []byte(marker)) {
			return raw
		}
		select {
		case err := <-done:
			t.Fatalf("receiver exited early: %v", err)
		case <-timer.C:
			t.Fatalf("timed out waiting for %s in %s", marker, path)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-tick.C:
		}
	}
}

func runQShieldP2PSnapshot(t *testing.T, ctx context.Context, root string, doc *cmttypes.GenesisDoc,
	peers [4]qshieldCometPeer, rpc [4]*cmthttp.HTTP, height int64,
) {
	t.Helper()
	header, err := rpc[1].Block(ctx, ptrHeight(height+1))
	if err != nil {
		t.Fatal(err)
	}
	trustHash := hex.EncodeToString(header.Block.Hash())
	if err := os.WriteFile(filepath.Join(root, "pqc04-snapshot-height"), []byte(strconv.FormatInt(height, 10)), 0o600); err != nil {
		t.Fatal(err)
	}
	var exported pqc04Snapshot
	raw := waitP2PFile(t, ctx, filepath.Join(root, "pqc04-snapshot.json"), "", nil)
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatal(err)
	}
	var backup pqc04Snapshot
	raw = waitP2PFile(t, ctx, filepath.Join(root, "pqc04-backup-snapshot.json"), "", nil)
	if err := json.Unmarshal(raw, &backup); err != nil {
		t.Fatal(err)
	}
	if exported.Meta.Height != uint64(height) || exported.Meta.Chunks == 0 ||
		exported.Meta.Height != backup.Meta.Height || exported.Meta.Format != backup.Meta.Format ||
		exported.Meta.Chunks != backup.Meta.Chunks || !bytes.Equal(exported.Meta.Hash, backup.Meta.Hash) ||
		!bytes.Equal(exported.Meta.Metadata, backup.Meta.Metadata) || !slices.EqualFunc(exported.Chunks, backup.Chunks, bytes.Equal) {
		t.Fatal("independently exported snapshot manifests or chunks differ")
	}
	t.Logf("primary and backup independently exported matching snapshots at H=%d chunks=%d", height, exported.Meta.Chunks)
	result, err := rpc[2].ABCIQueryWithOptions(ctx, "/store/"+pqc04.ReadinessStoreName+"/key", []byte("registered"),
		client.ABCIQueryOptions{Height: height, Prove: true})
	if err != nil {
		t.Fatal(err)
	}
	request, _ := qshieldCometProof(t, doc)
	qshieldCometState(t, ctx, rpc[1], height, request)
	multiChunk := os.Getenv("LQC_PQC04_MULTICHUNK") == "1"
	modes := []string{"valid", "primary-timeout", "primary-invalid", "under", "bad-proof", "missing", "damaged", "chunk-unavailable"}
	if multiChunk {
		if exported.Meta.Chunks < 3 {
			t.Fatalf("expected at least three SDK chunks, got %d", exported.Meta.Chunks)
		}
		modes = []string{"chunk-unavailable"}
		if os.Getenv("LQC_PQC04_INTERRUPTED") == "1" {
			modes = []string{"restart-interrupted"}
		}
		if os.Getenv("LQC_PQC04_FINAL_CHUNK_RESTART") == "1" {
			modes = []string{"restart-final-chunk"}
		}
		if os.Getenv("LQC_PQC04_FRESH_STAGE_RETRY") == "1" {
			modes = []string{"fresh-stage-retry"}
		}
		if os.Getenv("LQC_PQC04_CHUNK_WRITE_FAILURE") == "1" {
			modes = []string{"write-failure-retry"}
		}
		if os.Getenv("LQC_PQC04_COMPLETION_RESTART") == "1" {
			modes = []string{"completion-restart"}
		}
	}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(root, "pqc04-p2p-proof-mode"), []byte(mode), 0o600); err != nil {
				t.Fatal(err)
			}
			if mode == "damaged" {
				flag := filepath.Join(root, "pqc04-p2p-corrupt")
				if err := os.WriteFile(flag, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				defer os.Remove(flag)
			}
			home := preparePQC04SnapshotHome(t, peers[3].Home)
			program, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			newWorker := func() *exec.Cmd {
				cmd := exec.CommandContext(ctx, program, "-test.run=^TestPQC04P2PSnapshotWorker$", "-test.v")
				cmd.Env = append(os.Environ(), "PQC_P2P_HOME="+home, "PQC_P2P_ROOT="+root,
					"PQC_P2P_TRUST_HEIGHT="+strconv.FormatInt(height+1, 10), "PQC_P2P_TRUST_HASH="+trustHash, "GOMAXPROCS=2")
				return cmd
			}
			if mode == "restart-final-chunk" || mode == "fresh-stage-retry" {
				finalWorker := func() *exec.Cmd {
					cmd := newWorker()
					cmd.Env = append(cmd.Env, "PQC_P2P_TRUSTED_APPHASH="+hex.EncodeToString(header.Block.AppHash))
					return cmd
				}
				runFinalChunkRestart(t, finalWorker, home, exported, header.Block.AppHash)
				if mode == "restart-final-chunk" {
					return
				}
				oldHome := home
				before := stageFiles(t, oldHome)
				home = preparePQC04SnapshotHome(t, peers[3].Home)
				defer checkPQC04StagePreserved(t, oldHome, before)
			}
			if mode == "write-failure-retry" {
				checkPQC04ChunkWriteFailure(t, ctx, newWorker(), home, peers[3].RPC, exported, header.Block.AppHash)
				audit := newWorker()
				audit.Env = append(audit.Env, "PQC_P2P_TRUSTED_APPHASH="+hex.EncodeToString(header.Block.AppHash))
				auditPQC04FailedChunkWrite(t, audit)
				oldHome := home
				before := stageFiles(t, oldHome)
				home = preparePQC04SnapshotHome(t, peers[3].Home)
				defer checkPQC04StagePreserved(t, oldHome, before)
			}
			logPath := filepath.Join(home, "worker.log")
			output, err := os.Create(logPath)
			if err != nil {
				t.Fatal(err)
			}
			defer output.Close()
			if mode == "restart-interrupted" {
				interruptPQC04Snapshot(t, newWorker(), home, exported)
			}
			cmd := newWorker()
			if mode == "restart-interrupted" {
				cmd.Env = append(cmd.Env, "PQC_P2P_AUDIT_INTERRUPTED=1")
			}
			cmd.Stdout, cmd.Stderr = output, output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait(); close(done) }()
			stopped := false
			stop := func() error {
				if stopped {
					return nil
				}
				stopped = true
				_ = cmd.Process.Signal(os.Interrupt)
				select {
				case err := <-done:
					return err
				case <-time.After(5 * time.Second):
					_ = cmd.Process.Kill()
					<-done
					return errors.New("P2P snapshot worker did not stop cleanly")
				}
			}
			defer func() {
				_ = stop()
				if t.Failed() {
					t.Log(string(qshieldRead(t, logPath)))
				}
			}()
			receiver, err := cmthttp.NewWithTimeout("http://"+peers[3].RPC, "/websocket", 3)
			if err != nil {
				t.Fatal(err)
			}
			marker := "PQC staged P2P snapshot verified"
			wantProvider, firstOutcome := 0, ""
			switch mode {
			case "valid", "chunk-unavailable", "restart-interrupted", "fresh-stage-retry", "write-failure-retry", "completion-restart":
				wantProvider = 1
			case "primary-timeout":
				wantProvider, firstOutcome = 2, "PQC_P2P_AUTH_UNAVAILABLE provider=1 snapshot proof response unavailable"
			case "primary-invalid":
				wantProvider, firstOutcome = 2, "PQC_P2P_AUTH_REJECT provider=1 readiness proof does not match trusted AppHash"
			case "under", "bad-proof", "missing":
				marker = "PQC_P2P_AUTH_EXHAUSTED"
			case "damaged":
				marker = "PQC_P2P_CHUNK_REJECT"
			}
			workerLog := string(waitP2PFile(t, ctx, logPath, marker, done))
			if wantProvider != 0 {
				accept := strings.Index(workerLog, fmt.Sprintf("PQC_P2P_AUTH_ACCEPT provider=%d height=%d", wantProvider, height))
				offer := strings.Index(workerLog, "PQC_P2P_OFFER")
				first := strings.Index(workerLog, firstOutcome)
				if accept < 0 || offer <= accept || (firstOutcome != "" && (first < 0 || first >= accept)) {
					t.Fatalf("unexpected proof provider sequence for %s", mode)
				}
			} else if mode != "damaged" {
				for provider := 1; provider <= 2; provider++ {
					var reason string
					switch mode {
					case "under":
						reason = fmt.Sprintf("PQC_P2P_AUTH_REJECT provider=%d snapshot commit rejected: ML-DSA voting power 2 below quorum 3", provider)
					case "bad-proof":
						reason = fmt.Sprintf("PQC_P2P_AUTH_REJECT provider=%d readiness proof does not match trusted AppHash", provider)
					case "missing":
						reason = fmt.Sprintf("PQC_P2P_AUTH_UNAVAILABLE provider=%d snapshot proof response unavailable", provider)
					}
					if !strings.Contains(workerLog, reason) {
						t.Fatalf("missing provider %d failure for %s", provider, mode)
					}
				}
			}
			info, err := receiver.ABCIInfo(ctx)
			if err != nil {
				t.Fatal(err)
			}
			status, err := receiver.Status(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if status.SyncInfo.LatestBlockHeight != 0 || !status.SyncInfo.CatchingUp {
				t.Fatal("staged P2P restore must not activate consensus or bootstrap block storage")
			}
			if wantProvider == 0 {
				requireNoPQC04SnapshotCompletion(t, home)
				if info.Response.LastBlockHeight != 0 || strings.Contains(workerLog, "PQC_P2P_CHUNK_ACCEPT") || (mode != "damaged" && strings.Contains(workerLog, "PQC_P2P_OFFER")) {
					t.Fatal("rejected P2P input reached app state")
				}
				t.Logf("%s rejected; ABCI height=0, blockstore height=0", mode)
				return
			}
			if !strings.Contains(workerLog, "PQC_P2P_CHUNK_ACCEPT") || info.Response.LastBlockHeight != height ||
				!bytes.Equal(info.Response.LastBlockAppHash, header.Block.AppHash) {
				t.Fatal("native reactor did not restore the trusted app hash via a P2P chunk")
			}
			if mode == "chunk-unavailable" {
				failover := strings.Index(workerLog, "PQC_P2P_CHUNK_FAILOVER")
				primary := "PQC_P2P_CHUNK_ACCEPT sender=" + peers[0].ID + " "
				backup := "PQC_P2P_CHUNK_ACCEPT sender=" + peers[2].ID + " "
				if failover < 0 || strings.Index(workerLog, backup) <= failover {
					t.Fatal("restore did not use backup P2P chunks after primary failure")
				}
				if multiChunk {
					last := strings.Index(workerLog, primary+"index=0")
					if last < 0 || strings.Count(workerLog, primary) != 1 ||
						strings.Count(workerLog, backup) != int(exported.Meta.Chunks)-1 {
						t.Fatal("restore did not retain the primary's first chunk and use only backup for remaining chunks")
					}
					for index := uint32(1); index < exported.Meta.Chunks; index++ {
						current := strings.Index(workerLog, fmt.Sprintf("%sindex=%d\n", backup, index))
						if current <= last {
							t.Fatalf("missing or out of order backup chunk %d", index)
						}
						last = current
					}
					payload := fmt.Sprintf("PQC_P2P_MULTICHUNK_PAYLOAD_VERIFIED bytes=%d sha256=", multiChunkPayloadBytes*multiChunkPayloadCount)
					if !strings.Contains(workerLog, payload) {
						t.Fatal("restored TEST snapshot extension payload was not verified")
					}
					for _, line := range strings.Split(workerLog, "\n") {
						if strings.HasPrefix(line, primary) || strings.HasPrefix(line, backup) || strings.HasPrefix(line, payload) {
							t.Log(line)
						}
					}
					t.Logf("primary supplied chunk 0; backup supplied chunks 1..%d via native State Sync", exported.Meta.Chunks-1)
				} else {
					if strings.Contains(workerLog, primary) {
						t.Fatal("restore accepted a chunk from the unavailable primary")
					}
					t.Log("primary chunk unavailable; backup peer supplied the accepted chunk via native State Sync")
				}
			}
			if mode == "restart-interrupted" {
				audit := strings.Index(workerLog, "PQC_P2P_INTERRUPTED_AUDIT app=0 consensus=0 blockstore=0")
				offer := strings.Index(workerLog, "PQC_P2P_OFFER")
				if audit < 0 || audit >= offer {
					t.Fatal("missing pre-restart audit")
				}
				requirePQC04DownloadedChunks(t, workerLog, peers[0].ID, exported.Meta.Chunks)
				t.Logf("same staging home audited app=0 consensus=0 blockstore=0; downloaded chunks 0..%d again; TEST payload verified", exported.Meta.Chunks-1)
			}
			if mode == "fresh-stage-retry" || mode == "write-failure-retry" {
				requirePQC04DownloadedChunks(t, workerLog, peers[0].ID, exported.Meta.Chunks)
				t.Logf("fresh staging independently verified proof and downloaded chunks 0..%d again; TEST payload verified", exported.Meta.Chunks-1)
			}
			completion := snapshotCompletion{
				ChainID: doc.ChainID, SnapshotHeight: height, CheckpointHash: trustHash,
				AppHash: hex.EncodeToString(header.Block.AppHash),
			}
			requirePQC04SnapshotCompletion(t, home, completion)
			t.Logf("staged completion recorded height=%d app hash=%X; consensus remains inactive", height, header.Block.AppHash)
			qshieldCometState(t, ctx, receiver, height, request)
			ready, err := receiver.ABCIQueryWithOptions(ctx, "/store/"+pqc04.ReadinessStoreName+"/key", []byte("registered"), client.ABCIQueryOptions{Height: height})
			if err != nil || ready.Response.Code != 0 || !bytes.Equal(ready.Response.Value, result.Response.Value) {
				t.Fatalf("restored readiness differs from certified source: %v", err)
			}
			t.Logf("%s accepted provider=%d; P2P proof and snapshot H=%d app hash=%X vault=93 receiver=14 nonce=used readiness matches; consensus remains inactive", mode, wantProvider, height, info.Response.LastBlockAppHash)
			if mode == "completion-restart" {
				requirePQC04DownloadedChunks(t, workerLog, peers[0].ID, exported.Meta.Chunks)
				if err := stop(); err != nil {
					t.Fatal(err)
				}
				auditPQC04CompletionRestart(t, home, newWorker(), completion)
				checkPQC04CompletionRestartDenials(t, home, newWorker, completion)
			}
		})
	}
}

func TestPQC04P2PSnapshotWorker(t *testing.T) {
	home, root := os.Getenv("PQC_P2P_HOME"), os.Getenv("PQC_P2P_ROOT")
	if home == "" {
		t.Skip("P2P staging worker")
	}
	var peers [4]qshieldCometPeer
	if err := json.Unmarshal(qshieldRead(t, filepath.Join(root, "peers.json")), &peers); err != nil {
		t.Fatal(err)
	}
	doc, err := cmttypes.GenesisDocFromFile(filepath.Join(root, "genesis.json"))
	if err != nil {
		t.Fatal(err)
	}
	config := cmtcfg.DefaultConfig().SetRoot(home)
	config.P2P.ListenAddress = "tcp://" + peers[3].P2P
	config.P2P.AddrBookStrict = false
	config.P2P.AllowDuplicateIP = true
	config.P2P.PexReactor = false
	config.P2P.PersistentPeers = peers[0].ID + "@" + peers[0].P2P + "," + peers[2].ID + "@" + peers[2].P2P
	config.RPC.ListenAddress = "tcp://" + peers[3].RPC
	config.Mempool.Type = cmtcfg.MempoolTypeApp
	config.BlockSync.AdaptiveSync = false
	config.StateSync.Enable = true
	config.StateSync.RPCServers = []string{"http://" + peers[1].RPC, "http://" + peers[2].RPC}
	config.StateSync.DiscoveryTime = 5 * time.Second
	config.StateSync.ChunkFetchers = 1
	config.StateSync.ChunkRequestTimeout = 5 * time.Second
	config.StateSync.TrustHeight, err = strconv.ParseInt(os.Getenv("PQC_P2P_TRUST_HEIGHT"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	config.StateSync.TrustHash = os.Getenv("PQC_P2P_TRUST_HASH")
	trustedHeader, err := hex.DecodeString(config.StateSync.TrustHash)
	if err != nil || len(trustedHeader) != 32 {
		t.Fatal("invalid trusted header hash")
	}
	if err := config.ValidateBasic(); err != nil {
		t.Fatal(err)
	}
	pin := pqc04.SnapshotCheckpoint{Height: config.StateSync.TrustHeight - 1, HeaderHash: [32]byte(trustedHeader)}
	policy, _, _ := pqc04Fixture(t, root, doc)
	registry := pqc04.NewTestRegistry(policy, qshieldCometValidators(doc))
	db, err := dbm.NewGoLevelDB("application", config.DBDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	snapStore, err := snapshots.NewStore(dbm.NewMemDB(), filepath.Join(home, "snapshots"))
	if err != nil {
		t.Fatal(err)
	}
	appLogger := log.NewNopLogger()
	if os.Getenv("PQC_P2P_LOG_SNAPSHOT_IO") == "1" {
		appLogger = log.NewLogger(os.Stdout)
	}
	a, err := app.NewQShieldReadinessTest(appLogger, db, home, qshieldCometPolicy(t, doc), snapStore, registry)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	defer a.Close()
	if os.Getenv("LQC_PQC04_MULTICHUNK") == "1" {
		if err := a.SDK.SnapshotManager().RegisterExtensions(multiChunkFixture{}); err != nil {
			t.Fatal(err)
		}
		config.P2P.SendRate = multiChunkLoopbackRate
		config.P2P.RecvRate = multiChunkLoopbackRate
	}
	if os.Getenv("PQC_P2P_AUDIT_COMPLETION_RESTART") == "1" {
		trusted := os.Getenv("PQC_P2P_TRUSTED_APPHASH")
		hash, err := hex.DecodeString(trusted)
		if err != nil || len(hash) != 32 {
			t.Fatal("invalid reference app hash for completion audit")
		}
		expected := snapshotCompletion{
			ChainID: doc.ChainID, SnapshotHeight: pin.Height,
			CheckpointHash: hex.EncodeToString(pin.HeaderHash[:]), AppHash: trusted,
		}
		commit := a.SDK.LastCommitID()
		if err := checkReopenedPQC04SnapshotCompletion(home, expected, commit.Version, commit.Hash); err != nil {
			checkInterruptedPQC04Stores(t, config)
			if commit.Version != pin.Height || !bytes.Equal(commit.Hash, hash) {
				t.Fatal("reopened application does not match the independent checkpoint")
			}
			fmt.Printf("PQC_P2P_COMPLETION_REOPEN_DENIED height=%d consensus=0 blockstore=0\n", commit.Version)
			t.Fatal(err)
		}
		auditFinalChunkApp(t, config, a, doc, pin, hash)
		fmt.Printf("PQC_P2P_COMPLETION_REOPEN_VERIFIED height=%d app_hash=%X vault=93 receiver=14 nonce=used consensus=0 blockstore=0\n", pin.Height, hash)
		return
	}
	if os.Getenv("PQC_P2P_AUDIT_FINAL_CHUNK") == "1" {
		hash, err := hex.DecodeString(os.Getenv("PQC_P2P_TRUSTED_APPHASH"))
		if err != nil || len(hash) != 32 {
			t.Fatal("invalid reference app hash for offline audit")
		}
		auditFinalChunkApp(t, config, a, doc, pin, hash)
		fmt.Printf("PQC_P2P_FINAL_CHUNK_AUDIT height=%d\n", pin.Height)
		return
	}
	if os.Getenv("PQC_P2P_AUDIT_IO_ABORT") == "1" {
		checkInterruptedPQC04Stores(t, config)
		commit := a.SDK.LastCommitID()
		hash, err := hex.DecodeString(os.Getenv("PQC_P2P_TRUSTED_APPHASH"))
		if err != nil || len(hash) != 32 {
			t.Fatal("invalid reference app hash for I/O failure audit")
		}
		if commit.Version != 0 && (commit.Version != pin.Height || !bytes.Equal(commit.Hash, hash)) {
			t.Fatalf("unexpected stored app commitment after aborted restore: %v", commit)
		}
		fmt.Printf("PQC_P2P_IO_ABORT_AUDIT app=%d consensus=0 blockstore=0\n", commit.Version)
		return
	}
	if a.SDK.LastBlockHeight() != 0 {
		t.Fatal("staged app DB must be empty")
	}
	if os.Getenv("PQC_P2P_AUDIT_INTERRUPTED") == "1" {
		checkInterruptedPQC04Stores(t, config)
		fmt.Println("PQC_P2P_INTERRUPTED_AUDIT app=0 consensus=0 blockstore=0")
	}
	key, err := p2p.LoadNodeKey(config.NodeKeyFile())
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.LoadFilePV(config.PrivValidatorKeyFile(), config.PrivValidatorStateFile())
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	donors := [2]p2p.ID{p2p.ID(peers[0].ID), p2p.ID(peers[2].ID)}
	proofReactor := newSnapshotProofReactor(nil, "", false, donors[:]...)
	guard := p2pSnapshotGuard{committedReadinessGuard: &committedReadinessGuard{policy: policy, registry: registry, application: a, home: home},
		pin: pin, params: *doc.ConsensusParams, proofs: proofReactor, donors: donors}
	snapshotApp := p2pSnapshotApp{Application: sdkserver.NewCometABCIWrapper(a.SDK)}
	if index := os.Getenv("PQC_P2P_INTERRUPT_AT_CHUNK"); index != "" {
		parsed, err := strconv.ParseUint(index, 10, 32)
		if err != nil {
			t.Fatal(err)
		}
		chunk := uint32(parsed)
		snapshotApp.interruptAt = &chunk
	}
	n, err := cmtnode.NewGuardedNodeWithContext(ctx, config, pv, key, proxy.NewLocalClientCreator(snapshotApp),
		func() (*cmttypes.GenesisDoc, error) { return doc, nil }, cmtcfg.DefaultDBProvider, cmtnode.DefaultMetricsProvider(config.Instrumentation),
		cmtlog.NewFilter(cmtlog.NewTMLogger(cmtlog.NewSyncWriter(os.Stdout)), cmtlog.AllowInfo()), guard,
		cmtnode.CustomReactors(map[string]p2p.Reactor{snapshotProofReactorID: proofReactor}))
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = n.Stop(); n.Wait() }()
	mode, err := os.ReadFile(filepath.Join(root, "pqc04-p2p-proof-mode"))
	if err != nil {
		t.Fatal(err)
	}
	if string(mode) == "chunk-unavailable" {
		waitP2PFile(t, ctx, filepath.Join(root, "pqc04-primary-chunk-missing"), "", nil)
		peerSwitch := n.Switch()
		backup := peerSwitch.Peers().Get(donors[1])
		if backup == nil {
			t.Fatal("backup chunk provider is not connected")
		}
		fmt.Println("PQC_P2P_CHUNK_FAILOVER")
		if !backup.TrySend(p2p.Envelope{ChannelID: statesync.SnapshotChannel, Message: &ssproto.SnapshotsRequest{}}) {
			t.Fatal("could not request the backup snapshot advertisement")
		}
		if primary := peerSwitch.Peers().Get(donors[0]); primary != nil {
			peerSwitch.StopPeerGracefully(primary)
		}
	}

	<-ctx.Done()
}
