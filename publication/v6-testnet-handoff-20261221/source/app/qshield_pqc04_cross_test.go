//go:build pqc04cross

package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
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
	cmthttp "github.com/cometbft/cometbft/rpc/client/http"
	cmtstate "github.com/cometbft/cometbft/state"
	cmtstore "github.com/cometbft/cometbft/store"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	sdkserver "github.com/cosmos/cosmos-sdk/server"
	"github.com/cosmos/cosmos-sdk/store/v2/snapshots"
	sdk "github.com/cosmos/cosmos-sdk/types"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc04 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc04lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

func init() {
	qshieldCometCross = qshieldCometHooks{p2pSnapshot: runQShieldP2PSnapshot, checkSnapshot: verifyQShieldPeerSnapshot, start: startPQC04CometNode, restore: runPQC04SnapshotRecovery, openReadiness: openPQC04Readiness, checkReadiness: checkPQC04Readiness, checkCopiedDB: checkPQC04CopiedDB}
}

func TestPQC04QShieldQuorumAndSnapshot(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	for _, scenario := range []string{"pass", "under"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("LQC_QSHIELD_PQC04", scenario)
			TestQShieldCometFourValidators(t)
		})
	}
}

func pqc04Fixture(t *testing.T, root string, doc *cmttypes.GenesisDoc) (*pqc04.Policy, []pqc04.Readiness, []*mldsa65.PrivateKey) {
	t.Helper()
	keys := make([]pqc04.ValidatorKey, 4)
	private := make([]*mldsa65.PrivateKey, 4)
	for i := range keys {
		seed := sha256.Sum256([]byte(fmt.Sprintf("PQC04 isolated QShield ML-DSA validator %d", i)))
		public, key := mldsa65.NewKeyFromSeed(&seed)
		private[i] = key
		keys[i] = pqc04.ValidatorKey{Address: [20]byte(qshieldCometValKey(i).PubKey().Address()), PublicKey: public.Bytes()}
	}
	genesis := sha256.Sum256(qshieldRead(t, filepath.Join(root, "genesis.json")))
	policy, err := pqc04.NewPolicy(doc.ChainID, genesis, qshieldPQC04Activation, []pqc04.Epoch{
		{Height: qshieldPQC04Activation, Version: 1, Validators: keys},
	})
	if err != nil {
		t.Fatal(err)
	}
	readiness := make([]pqc04.Readiness, len(keys))
	for i := range keys {
		if readiness[i], err = policy.SignReadiness(qshieldCometValKey(i), private[i]); err != nil {
			t.Fatal(err)
		}
	}
	return policy, readiness, private
}

type pqc04QShieldApp struct {
	abci.Application
	votes          *pqc04.Application
	legacy         bool
	t              *testing.T
	testApp        *app.App
	doc            *cmttypes.GenesisDoc
	home           string
	backupSnapshot bool
	registration   []*pqc04.ReadinessProof
}

// The opt-in TEST child exits after CometBFT stores the block and before
// it forwards FinalizeBlock. No failpoint runs on the restarted child.
func (a *pqc04QShieldApp) FinalizeBlock(ctx context.Context, req *abci.RequestFinalizeBlock) (*abci.ResponseFinalizeBlock, error) {
	if req.Height == qshieldPQC04Activation && os.Getenv("LQC_QSHIELD_CRASH_BEFORE_FINALIZE") == "1" {
		commit := a.testApp.SDK.LastCommitID()
		if commit.Version != req.Height-1 {
			return nil, fmt.Errorf("unexpected persisted app height at TEST crash point: %d", commit.Version)
		}
		fmt.Printf("TEST_CRASH_BEFORE_FINALIZE block=%d app=%d hash=%X\n", req.Height, commit.Version, commit.Hash)
		os.Exit(77)
	}
	return a.Application.FinalizeBlock(ctx, req)
}

// Exit after the TEST SDK has persisted height 3 but before CometBFT
// receives Commit's response and saves its consensus state.
func (a *pqc04QShieldApp) Commit(ctx context.Context, req *abci.RequestCommit) (*abci.ResponseCommit, error) {
	resp, err := a.Application.Commit(ctx, req)
	if err == nil && os.Getenv("LQC_QSHIELD_CRASH_AFTER_APP_COMMIT") == "1" {
		commit := a.testApp.SDK.LastCommitID()
		if commit.Version == qshieldPQC04Activation {
			fmt.Printf("TEST_CRASH_AFTER_APP_COMMIT block=%d app=%d hash=%X\n", commit.Version, commit.Version, commit.Hash)
			os.Exit(77)
		}
	}
	return resp, err
}

func (a *pqc04QShieldApp) ListSnapshots(ctx context.Context, req *abci.RequestListSnapshots) (*abci.ResponseListSnapshots, error) {
	if os.Getenv("LQC_QSHIELD_PQC04") == "ready-p2p" {
		_, err := os.Stat(filepath.Join(filepath.Dir(a.home), "pqc04-primary-chunk-missing"))
		// The backup becomes visible only after the primary loses its chunks.
		// The primary must stop advertising even if its P2P connection reopens.
		if a.backupSnapshot != (err == nil) {
			return &abci.ResponseListSnapshots{}, nil
		}
	}
	return a.Application.ListSnapshots(ctx, req)
}

func (a *pqc04QShieldApp) LoadSnapshotChunk(ctx context.Context, req *abci.RequestLoadSnapshotChunk) (*abci.ResponseLoadSnapshotChunk, error) {
	resp, err := a.Application.LoadSnapshotChunk(ctx, req)
	if err != nil || resp == nil || len(resp.Chunk) == 0 || os.Getenv("LQC_QSHIELD_PQC04") != "ready-p2p" {
		return resp, err
	}
	root := filepath.Dir(a.home)
	mode, err := os.ReadFile(filepath.Join(root, "pqc04-p2p-proof-mode"))
	failFrom := uint32(0)
	if os.Getenv("LQC_PQC04_MULTICHUNK") == "1" {
		failFrom = 1
	}
	if err == nil && string(mode) == "chunk-unavailable" && !a.backupSnapshot && req.Chunk >= failFrom {
		if err := os.WriteFile(filepath.Join(root, "pqc04-primary-chunk-missing"), nil, 0o600); err != nil {
			return nil, err
		}
		return &abci.ResponseLoadSnapshotChunk{}, nil
	}
	if _, err := os.Stat(filepath.Join(root, "pqc04-p2p-corrupt")); err == nil {
		copy := *resp
		copy.Chunk = bytes.Clone(resp.Chunk)
		copy.Chunk[0] ^= 1
		return &copy, nil
	}
	return resp, nil
}

func (a *pqc04QShieldApp) ExtendVote(ctx context.Context, req *abci.RequestExtendVote) (*abci.ResponseExtendVote, error) {
	if a.legacy {
		return &abci.ResponseExtendVote{}, nil
	}
	return a.votes.ExtendVote(ctx, req)
}

func (a *pqc04QShieldApp) VerifyVoteExtension(ctx context.Context, req *abci.RequestVerifyVoteExtension) (*abci.ResponseVerifyVoteExtension, error) {
	// The mixed-version fixture admits native legacy votes to exercise the
	// final commit guard with insufficient ML-DSA voting power.
	if len(req.VoteExtension) == 0 {
		return &abci.ResponseVerifyVoteExtension{Status: abci.ResponseVerifyVoteExtension_ACCEPT}, nil
	}
	return a.votes.VerifyVoteExtension(ctx, req)
}

func (a *pqc04QShieldApp) PrepareProposal(ctx context.Context, req *abci.RequestPrepareProposal) (*abci.ResponsePrepareProposal, error) {
	resp, err := a.Application.PrepareProposal(ctx, req)
	if err != nil {
		return resp, err
	}
	if req.Height == 2 && len(a.registration) > 0 {
		valid := &pqc04.MsgRegisterReadiness{Proofs: a.registration}
		signer := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{0x11}, 32)}
		valid.Submitter = sdk.AccAddress(signer.PubKey().Address()).String()
		badSigner := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{0x22}, 32)}
		bad := &pqc04.MsgRegisterReadiness{Submitter: sdk.AccAddress(badSigner.PubKey().Address()).String(), Proofs: append([]*pqc04.ReadinessProof(nil), a.registration...)}
		wrong := *bad.Proofs[0]
		wrong.MlDsaSignature = bytes.Clone(wrong.MlDsaSignature)
		wrong.MlDsaSignature[0] ^= 1
		bad.Proofs[0] = &wrong
		resp.Txs = [][]byte{qshieldSignedSDKTx(a.t, a.testApp, badSigner, bad), qshieldSignedSDKTx(a.t, a.testApp, signer, valid)}
		return resp, nil
	}
	if req.Height != qshieldPQC04Activation {
		return resp, nil
	}
	// Supply the same two fully signed SDK transactions to the activation
	// proposal regardless of proposer timing or mempool propagation.
	_, msg := qshieldCometProof(a.t, a.doc)
	var hashes [2][]byte
	resp.Txs = nil
	for i, key := range []byte{0x11, 0x22} {
		signer := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{key}, 32)}
		raw := qshieldTx(a.t, a.testApp, signer, msg)
		hash := sha256.Sum256(raw)
		hashes[i] = hash[:]
		resp.Txs = append(resp.Txs, raw)
	}
	qshieldWriteJSON(a.t, filepath.Join(a.home, "pqc04-proposal.json"), hashes)
	return resp, nil
}

type pqc04LabGuard struct {
	*pqc04.CommitGuard
	legacy bool
	home   string
	mu     sync.Mutex
}

func (g *pqc04LabGuard) CheckLocalVote(st cmtstate.State, vote *cmttypes.Vote) error {
	if g.legacy && len(vote.Extension) == 0 {
		return nil
	}
	return g.CommitGuard.CheckLocalVote(st, vote)
}

func (g *pqc04LabGuard) CheckCommit(st cmtstate.State, id cmttypes.BlockID, height int64, commit *cmttypes.ExtendedCommit) error {
	err := g.CommitGuard.CheckCommit(st, id, height, commit)
	if err != nil && height == qshieldPQC04Activation {
		g.mu.Lock()
		defer g.mu.Unlock()
		path := filepath.Join(g.home, "pqc04-rejection")
		if raw, _ := os.ReadFile(path); len(raw) == 0 || bytes.Contains([]byte(err.Error()), []byte("voting power 2 below")) {
			_ = os.WriteFile(path, []byte(err.Error()), 0o600)
		}
	}
	return err
}

func (g *pqc04LabGuard) CheckStored(st cmtstate.State, _ cmtstate.Store, blocks *cmtstore.BlockStore) error {
	if blocks.Height() != 0 || st.LastBlockHeight != 0 {
		return fmt.Errorf("cross-lab nodes require fresh CometBFT stores; snapshot restore is an isolated ABCI test")
	}
	return nil
}

func startPQC04CometNode(t *testing.T, ctx context.Context, a *app.App, config *cmtcfg.Config, pv *privval.FilePV, key *p2p.NodeKey, doc *cmttypes.GenesisDoc, root string, i int) (*cmtnode.Node, error) {
	return startPQC04Node(t, ctx, a, config, pv, key, doc, root, i, nil)
}

func startPQC04Node(t *testing.T, ctx context.Context, a *app.App, config *cmtcfg.Config, pv *privval.FilePV, key *p2p.NodeKey, doc *cmttypes.GenesisDoc, root string, i int, registry *pqc04.TestRegistry) (*cmtnode.Node, error) {
	policy, proofs, private := pqc04Fixture(t, root, doc)
	legacy := os.Getenv("LQC_QSHIELD_PQC04") == "under" && i >= 2
	signer := &pqc04.LocalSigner{ClassicalPublicKey: pv.Key.PubKey.(cmted25519.PubKey), KeysByVersion: map[uint64]*mldsa65.PrivateKey{1: private[i]}}
	votes, err := pqc04.NewApplication(policy, signer)
	if err != nil {
		return nil, err
	}
	guard, err := pqc04.NewCommitGuard(policy, proofs)
	if err != nil {
		return nil, err
	}
	application := &pqc04QShieldApp{Application: sdkserver.NewCometABCIWrapper(a.SDK), votes: votes, legacy: legacy, t: t, testApp: a, doc: doc, home: config.RootDir}
	var recoveryGuard cmtnode.RecoveryGuard = &pqc04LabGuard{CommitGuard: guard, legacy: legacy, home: config.RootDir}
	if registry != nil {
		application.registration = readinessRegistration(proofs, os.Getenv("LQC_QSHIELD_PQC04"))
		recoveryGuard = &committedReadinessGuard{policy: policy, registry: registry, application: a, home: config.RootDir}
	}
	scenario := os.Getenv("LQC_QSHIELD_PQC04")
	if scenario == "ready-p2p" && os.Getenv("LQC_PQC04_MULTICHUNK") == "1" {
		if err := a.SDK.SnapshotManager().RegisterExtensions(multiChunkFixture{}); err != nil {
			return nil, err
		}
		config.P2P.SendRate = multiChunkLoopbackRate
		config.P2P.RecvRate = multiChunkLoopbackRate
	}
	application.backupSnapshot = i == 2 && scenario == "ready-p2p"
	var opts []cmtnode.Option
	var proofReactor *snapshotProofReactor
	if (i == 0 || i == 2) && scenario == "ready-p2p" {
		proofReactor = newSnapshotProofReactor(application, root, i == 0)
		opts = append(opts, cmtnode.CustomReactors(map[string]p2p.Reactor{snapshotProofReactorID: proofReactor}))
	}
	n, err := cmtnode.NewGuardedNodeWithContext(ctx, config, pv, key, proxy.NewLocalClientCreator(application),
		func() (*cmttypes.GenesisDoc, error) { return doc, nil }, cmtcfg.DefaultDBProvider,
		cmtnode.DefaultMetricsProvider(config.Instrumentation), cmtlog.NewFilter(cmtlog.NewTMLogger(cmtlog.NewSyncWriter(os.Stdout)), cmtlog.AllowInfo()),
		recoveryGuard, opts...)
	if err != nil {
		return nil, err
	}
	if proofReactor != nil {
		proofReactor.blocks = n.BlockStore()
	}
	if i == 0 && (scenario == "pass" || scenario == "ready-checkpoint" || scenario == "ready-p2p") {
		go publishPQC04Snapshot(ctx, root, "pqc04-snapshot.json", a, n)
	}
	if application.backupSnapshot {
		go publishPQC04Snapshot(ctx, root, "pqc04-backup-snapshot.json", a, n)
	}
	return n, nil
}

type pqc04Snapshot struct {
	Meta             abci.Snapshot
	Chunks           [][]byte
	Header           cmttypes.Header
	Commit           *cmttypes.ExtendedCommit
	ActivationHeader cmttypes.Header
	ActivationCommit *cmttypes.ExtendedCommit
}

func publishPQC04Snapshot(ctx context.Context, root, name string, a *app.App, n *cmtnode.Node) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		raw, err := os.ReadFile(filepath.Join(root, "pqc04-snapshot-height"))
		if err != nil {
			continue
		}
		height, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil {
			return
		}
		block := n.BlockStore().LoadBlock(height + 1)
		proof := n.BlockStore().LoadBlockExtendedCommit(height + 1)
		if block == nil || proof == nil {
			continue
		}
		snapshot, err := a.SDK.SnapshotManager().Create(uint64(height))
		if err != nil {
			fmt.Printf("create QShield SDK snapshot: %v\n", err)
			return
		}
		meta, err := snapshot.ToABCI()
		if err != nil {
			fmt.Printf("encode snapshot: %v\n", err)
			return
		}
		activation := n.BlockStore().LoadBlock(qshieldPQC04Activation)
		activationProof := n.BlockStore().LoadBlockExtendedCommit(qshieldPQC04Activation)
		if activation == nil || activationProof == nil {
			fmt.Println("missing persisted activation block or extended commit")
			return
		}
		out := pqc04Snapshot{Meta: meta, Header: block.Header, Commit: proof, ActivationHeader: activation.Header, ActivationCommit: activationProof}
		for i := uint32(0); i < meta.Chunks; i++ {
			chunk, err := a.SDK.LoadSnapshotChunk(&abci.RequestLoadSnapshotChunk{Height: meta.Height, Format: meta.Format, Chunk: i})
			if err != nil || len(chunk.Chunk) == 0 {
				fmt.Printf("snapshot chunk %d: %v\n", i, err)
				return
			}
			out.Chunks = append(out.Chunks, chunk.Chunk)
		}
		payload, err := json.Marshal(out)
		if err != nil {
			fmt.Printf("serialize snapshot: %v\n", err)
			return
		}
		tmp := filepath.Join(root, name+".tmp")
		if err = os.WriteFile(tmp, payload, 0o600); err == nil {
			err = os.Rename(tmp, filepath.Join(root, name))
		}
		if err != nil {
			fmt.Printf("publish snapshot: %v\n", err)
		}
		return
	}
}

func pqc04CheckSnapshotBinding(t *testing.T, root string, doc *cmttypes.GenesisDoc, b pqc04Snapshot, trusted []byte) (*pqc04.CommitGuard, cmtstate.State, error) {
	t.Helper()
	policy, proofs, _ := pqc04Fixture(t, root, doc)
	guard, err := pqc04.NewCommitGuard(policy, proofs)
	vals := qshieldCometValidators(doc)
	st := cmtstate.State{ChainID: doc.ChainID, Validators: vals, ConsensusParams: *doc.ConsensusParams}
	if err != nil {
		return nil, st, err
	}
	if b.Commit == nil || b.Meta.Height < qshieldPQC04Activation || b.Header.Height != int64(b.Meta.Height)+1 ||
		b.Header.ChainID != doc.ChainID || !bytes.Equal(b.Header.ValidatorsHash, vals.Hash()) ||
		!bytes.Equal(b.Header.AppHash, trusted) || !bytes.Equal(b.Header.Hash(), b.Commit.BlockID.Hash) {
		return nil, st, fmt.Errorf("snapshot does not match the checked height, header and trusted app hash")
	}
	return guard, st, nil
}

func runPQC04SnapshotRecovery(t *testing.T, ctx context.Context, root string, doc *cmttypes.GenesisDoc, rpc *cmthttp.HTTP, height int64) {
	t.Helper()
	h := height + 1
	result, err := rpc.Block(ctx, &h)
	if err != nil {
		t.Fatal(err)
	}
	trusted := result.Block.AppHash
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
			t.Fatal("timed out waiting for real Cosmos SDK snapshot export")
		case <-tick.C:
		}
	}
	guard, st, err := pqc04CheckSnapshotBinding(t, root, doc, bundle, trusted)
	if err != nil {
		t.Fatal(err)
	}
	if err := guard.CheckCommit(st, bundle.Commit.BlockID, bundle.Header.Height, bundle.Commit); err != nil {
		t.Fatal(err)
	}
	if bundle.ActivationCommit == nil || bundle.ActivationHeader.Height != qshieldPQC04Activation ||
		!bytes.Equal(bundle.ActivationHeader.Hash(), bundle.ActivationCommit.BlockID.Hash) {
		t.Fatal("missing or mismatched on-disk activation block proof")
	}
	if err := guard.CheckCommit(st, bundle.ActivationCommit.BlockID, qshieldPQC04Activation, bundle.ActivationCommit); err != nil {
		t.Fatal(err)
	}
	policy, _, _ := pqc04Fixture(t, root, doc)
	verifier, err := pqc04.NewApplication(policy, nil)
	if err != nil {
		t.Fatal(err)
	}
	power := int64(0)
	for i, sig := range bundle.ActivationCommit.ExtendedSignatures {
		if sig.BlockIDFlag != cmttypes.BlockIDFlagCommit {
			continue
		}
		response, err := verifier.VerifyVoteExtension(ctx, &abci.RequestVerifyVoteExtension{
			Height: qshieldPQC04Activation, Hash: bundle.ActivationHeader.Hash(), ValidatorAddress: sig.ValidatorAddress, VoteExtension: sig.Extension,
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.IsAccepted() {
			_, validator := st.Validators.GetByIndex(int32(i))
			power += validator.VotingPower
		}
	}
	if power != 3 || st.Validators.TotalVotingPower() != 4 {
		t.Fatalf("activation block: expected ML-DSA power 3 of 4, got %d/%d", power, st.Validators.TotalVotingPower())
	}
	t.Logf("persisted QShield withdrawal block height=%d native and ML-DSA proof verified, ML-DSA voting power=3/4", qshieldPQC04Activation)
	t.Logf("SDK snapshot height=%d chunks=%d authenticated by extended commit at height=%d appHash=%X", height, len(bundle.Chunks), bundle.Header.Height, trusted)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"under", "valid", "reopen"} {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestPQC04QShieldSnapshotWorker$", "-test.v")
		cmd.Env = append(os.Environ(), "LQC_PQC04_RESTORE_ROOT="+root, "LQC_PQC04_RESTORE_MODE="+mode, "LQC_PQC04_RESTORE_APPHASH="+hex.EncodeToString(trusted))
		output, err := cmd.CombinedOutput()
		t.Logf("%s", output)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestPQC04QShieldSnapshotWorker(t *testing.T) {
	root, mode := os.Getenv("LQC_PQC04_RESTORE_ROOT"), os.Getenv("LQC_PQC04_RESTORE_MODE")
	if root == "" {
		t.Skip("snapshot worker")
	}
	trusted, err := hex.DecodeString(os.Getenv("LQC_PQC04_RESTORE_APPHASH"))
	if err != nil || len(trusted) != 32 {
		t.Fatal("invalid trusted hash")
	}
	doc, err := cmttypes.GenesisDocFromFile(filepath.Join(root, "genesis.json"))
	if err != nil {
		t.Fatal(err)
	}
	var bundle pqc04Snapshot
	if err := json.Unmarshal(qshieldRead(t, filepath.Join(root, "pqc04-snapshot.json")), &bundle); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "restored-app")
	if mode == "under" {
		home = t.TempDir()
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := dbm.NewGoLevelDB("application", home, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshotStore, err := snapshots.NewStore(dbm.NewMemDB(), filepath.Join(home, "snapshots"))
	if err != nil {
		t.Fatal(err)
	}
	var a *app.App
	var registry *pqc04.TestRegistry
	if mode == "checkpoint" || mode == "checkpoint-reopen" {
		policy, _, _ := pqc04Fixture(t, root, doc)
		registry = pqc04.NewTestRegistry(policy, qshieldCometValidators(doc))
		a, err = app.NewQShieldReadinessTest(log.NewNopLogger(), db, home, qshieldCometPolicy(t, doc), snapshotStore, registry)
	} else {
		a, err = app.NewQShieldSnapshotTest(log.NewNopLogger(), db, home, qshieldCometPolicy(t, doc), snapshotStore)
	}
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	defer a.Close()
	guard, st, err := pqc04CheckSnapshotBinding(t, root, doc, bundle, trusted)
	if err != nil {
		t.Fatal(err)
	}
	if mode == "under" {
		keep := 0
		for i, sig := range bundle.Commit.ExtendedSignatures {
			if sig.BlockIDFlag != cmttypes.BlockIDFlagCommit {
				continue
			}
			if keep >= 2 {
				bundle.Commit.ExtendedSignatures[i] = cmttypes.NewExtendedCommitSigAbsent()
			}
			keep++
		}
	}
	err = guard.CheckCommit(st, bundle.Commit.BlockID, bundle.Header.Height, bundle.Commit)
	if mode == "under" {
		if err == nil || a.SDK.LastBlockHeight() != 0 {
			t.Fatalf("quorum-deficient snapshot passed preflight: %v", err)
		}
		t.Logf("snapshot guard rejected two valid proofs before OfferSnapshot: %v; target height=0", err)
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if mode != "valid" && mode != "reopen" && mode != "checkpoint" && mode != "checkpoint-reopen" {
		t.Fatal("unknown restore case")
	}
	if mode == "valid" || mode == "checkpoint" {
		resp, err := a.SDK.OfferSnapshot(&abci.RequestOfferSnapshot{Snapshot: &bundle.Meta, AppHash: trusted})
		if err != nil || resp.Result != abci.ResponseOfferSnapshot_ACCEPT {
			t.Fatalf("OfferSnapshot: %v %v", resp, err)
		}
		for i, chunk := range bundle.Chunks {
			resp, err := a.SDK.ApplySnapshotChunk(&abci.RequestApplySnapshotChunk{Index: uint32(i), Chunk: chunk, Sender: "local TEST snapshot"})
			if err != nil || resp.Result != abci.ResponseApplySnapshotChunk_ACCEPT {
				t.Fatalf("ApplySnapshotChunk %d: %v %v", i, resp, err)
			}
		}
	}
	commit := a.SDK.LastCommitID()
	if commit.Version != int64(bundle.Meta.Height) || !bytes.Equal(commit.Hash, trusted) {
		t.Fatalf("restored commitment mismatch: %v", commit)
	}
	request, _ := qshieldCometProof(t, doc)
	ctx, err := a.SDK.CreateQueryContext(commit.Version, false)
	if err != nil {
		t.Fatal(err)
	}
	for i, addr := range []sdk.AccAddress{request.Scope.Vault[:], request.Recipient[:]} {
		if got := a.SDK.BankKeeper.GetBalance(ctx, addr, qshield.TestDenom).Amount; !got.IsInt64() || got.Int64() != []int64{93, 14}[i] {
			t.Fatalf("restored balance %s", got)
		}
	}
	marker := binary.BigEndian.AppendUint64([]byte("LQC/QShield/withdrawal-nonce/v1\x00"), request.Scope.EVMChainID)
	marker = append(marker, request.Scope.Genesis[:]...)
	marker = append(marker, request.Scope.Vault[:]...)
	marker = binary.BigEndian.AppendUint64(marker, request.Nonce)
	hashed, expected := sha256.Sum256(marker), sha256.Sum256(request.SigningBytes())
	reply, err := a.SDK.Query(context.Background(), &abci.RequestQuery{Path: "/store/qshield_test/key", Data: []byte(hex.EncodeToString(hashed[:]) + ".used"), Height: commit.Version})
	if err != nil || reply.Code != 0 || !bytes.Equal(reply.Value, expected[:]) {
		t.Fatalf("restored nonce differs: %v %v", reply, err)
	}
	if registry != nil {
		proofs, err := registry.Committed(a.SDK.BaseApp, commit.Version, trusted, qshieldCometValidators(doc))
		if err != nil || len(proofs) != 3 {
			t.Fatalf("restored committed readiness does not match the checkpoint: %d %v", len(proofs), err)
		}
		t.Log("restored snapshot contains 3 validated readiness registrations")
	}
	t.Logf("snapshot %s height=%d appHash=%X vault=93 receiver=14 nonce=used", mode, commit.Version, commit.Hash)
}
