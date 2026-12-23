//go:build pqc04cross

package app_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cosmossdk.io/log/v2"
	cmtcfg "github.com/cometbft/cometbft/config"
	cmtnode "github.com/cometbft/cometbft/node"
	"github.com/cometbft/cometbft/p2p"
	"github.com/cometbft/cometbft/privval"
	client "github.com/cometbft/cometbft/rpc/client"
	cmthttp "github.com/cometbft/cometbft/rpc/client/http"
	cmtstate "github.com/cometbft/cometbft/state"
	cmtstore "github.com/cometbft/cometbft/store"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/store/v2/rootmulti"
	"github.com/cosmos/cosmos-sdk/store/v2/snapshots"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc04 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc04lab"
)

func TestPQC04CommittedReadiness(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	for _, scenario := range []string{"ready-pass", "ready-under"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("LQC_QSHIELD_PQC04", scenario)
			TestQShieldCometFourValidators(t)
		})
	}
}

func openPQC04Readiness(t *testing.T, db dbm.DB, home string, doc *cmttypes.GenesisDoc, root string, snapshots *snapshots.Store) (*app.App, qshieldNodeStarter, error) {
	policy, _, _ := pqc04Fixture(t, root, doc)
	registry := pqc04.NewTestRegistry(policy, qshieldCometValidators(doc))
	a, err := app.NewQShieldReadinessTest(log.NewNopLogger(), db, home, qshieldCometPolicy(t, doc), snapshots, registry)
	start := func(t *testing.T, ctx context.Context, a *app.App, cfg *cmtcfg.Config, pv *privval.FilePV, key *p2p.NodeKey, doc *cmttypes.GenesisDoc, root string, i int) (*cmtnode.Node, error) {
		return startPQC04Node(t, ctx, a, cfg, pv, key, doc, root, i, registry)
	}
	return a, start, err
}

func readinessRegistration(proofs []pqc04.Readiness, scenario string) []*pqc04.ReadinessProof {
	n := 3
	if scenario == "ready-under" {
		n = 2
	}
	result := make([]*pqc04.ReadinessProof, 0, n)
	for _, proof := range proofs[:n] {
		result = append(result, &pqc04.ReadinessProof{Validator: proof.Address[:], Ed25519Signature: proof.Classical, MlDsaSignature: proof.Quantum})
	}
	slices.SortFunc(result, func(a, b *pqc04.ReadinessProof) int { return bytes.Compare(a.Validator, b.Validator) })
	return result
}

type committedReadinessGuard struct {
	policy      *pqc04.Policy
	registry    *pqc04.TestRegistry
	application *app.App
	home        string
}

func (g *committedReadinessGuard) guard(st cmtstate.State, height int64) (*pqc04.CommitGuard, error) {
	proofs, err := g.registry.Committed(g.application.SDK.BaseApp, height-1, st.AppHash, st.Validators)
	if err != nil {
		return nil, err
	}
	return pqc04.NewRegisteredCommitGuard(g.policy, proofs)
}

func (g *committedReadinessGuard) CheckLocalVote(st cmtstate.State, vote *cmttypes.Vote) error {
	if vote.Height < qshieldPQC04Activation {
		return nil
	}
	guard, err := g.guard(st, vote.Height)
	if err == nil {
		err = guard.CheckLocalVote(st, vote)
	}
	if err != nil && vote.Height == qshieldPQC04Activation {
		_ = os.WriteFile(filepath.Join(g.home, "pqc04-readiness-rejection"), []byte(err.Error()), 0o600)
	}
	return err
}

func (g *committedReadinessGuard) CheckCommit(st cmtstate.State, id cmttypes.BlockID, height int64, commit *cmttypes.ExtendedCommit) error {
	if height < qshieldPQC04Activation {
		return nil
	}
	guard, err := g.guard(st, height)
	if err != nil {
		return err
	}
	return guard.CheckCommit(st, id, height, commit)
}

// CheckStored is called before the CometBFT ABCI handshake. Check all
// retained consensus certificates against the app roots that authorized them.
func (g *committedReadinessGuard) CheckStored(st cmtstate.State, states cmtstate.Store, blocks *cmtstore.BlockStore) error {
	appCommit := g.application.SDK.LastCommitID()
	highest := blocks.Height()
	if appCommit.Version == 0 && st.LastBlockHeight == 0 && highest == 0 {
		return nil
	}
	consensusHeight := st.LastBlockHeight
	if st.ChainID != g.application.Profile.Chain.CosmosChainID || appCommit.Version < consensusHeight ||
		highest < appCommit.Version || highest > consensusHeight+1 {
		return fmt.Errorf("PQC recovery cannot reconcile app=%d state=%d blockstore=%d", appCommit.Version, consensusHeight, highest)
	}
	if consensusHeight > 0 {
		root, ok := g.application.SDK.CommitMultiStore().(*rootmulti.Store)
		if !ok {
			return fmt.Errorf("PQC recovery requires the TEST versioned root store")
		}
		prior, err := root.GetCommitInfo(consensusHeight)
		if err != nil || !bytes.Equal(st.AppHash, prior.Hash()) {
			return fmt.Errorf("PQC recovery app hash differs from CometBFT state at height %d", consensusHeight)
		}
		last := blocks.LoadBlockMeta(consensusHeight)
		if last == nil || !last.BlockID.Equals(st.LastBlockID) {
			return fmt.Errorf("PQC recovery block identity differs from CometBFT state")
		}
	}
	if highest == consensusHeight+1 && consensusHeight > 0 {
		pending := blocks.LoadBlockMeta(highest)
		if pending == nil || !bytes.Equal(pending.Header.AppHash, st.AppHash) ||
			!pending.Header.LastBlockID.Equals(st.LastBlockID) {
			return fmt.Errorf("PQC recovery pending block does not extend the last committed state")
		}
	}
	if appCommit.Version > consensusHeight {
		// CometBFT uses this persisted result to catch the consensus state up
		// without invoking the already-committed application's FinalizeBlock.
		result, err := states.LoadLastFinalizeBlockResponse(appCommit.Version)
		if err != nil || result == nil || !bytes.Equal(result.AppHash, appCommit.Hash) {
			return fmt.Errorf("PQC recovery saved FinalizeBlock result does not match app height %d", appCommit.Version)
		}
	}
	if highest < qshieldPQC04Activation {
		return nil
	}
	previous := blocks.LoadBlockMeta(qshieldPQC04Activation - 1)
	if previous == nil {
		return fmt.Errorf("PQC recovery is missing the block before activation")
	}
	prev := previous.BlockID
	for h := int64(qshieldPQC04Activation); h <= highest; h++ {
		block := blocks.LoadBlock(h)
		commit := blocks.LoadBlockExtendedCommit(h)
		if block == nil || commit == nil {
			return fmt.Errorf("PQC recovery missing block or extended commit at height %d", h)
		}
		if block.ChainID != st.ChainID || block.Height != h || !block.LastBlockID.Equals(prev) {
			return fmt.Errorf("PQC recovery invalid chain linkage at height %d", h)
		}
		validators, err := states.LoadValidators(h)
		if err != nil {
			return fmt.Errorf("load historical validators at height %d: %w", h, err)
		}
		params, err := states.LoadConsensusParams(h)
		if err != nil {
			return fmt.Errorf("load historical consensus parameters at height %d: %w", h, err)
		}
		if !bytes.Equal(block.ValidatorsHash, validators.Hash()) {
			return fmt.Errorf("historical validator hash mismatch at height %d", h)
		}
		parts, err := block.MakePartSet(cmttypes.BlockPartSizeBytes)
		if err != nil {
			return fmt.Errorf("encode historical block parts at height %d: %w", h, err)
		}
		id := cmttypes.BlockID{Hash: block.Hash(), PartSetHeader: parts.Header()}
		historical := cmtstate.State{ChainID: st.ChainID, AppHash: block.AppHash, Validators: validators, ConsensusParams: params}
		if err := g.CheckCommit(historical, id, h, commit); err != nil {
			return fmt.Errorf("stored height %d: %w", h, err)
		}
		prev = id
	}
	fmt.Printf("PQC readiness audited stored heights %d..%d before handshake, app=%d state=%d\n", qshieldPQC04Activation, highest, appCommit.Version, consensusHeight)
	return nil
}

func checkPQC04Readiness(t *testing.T, ctx context.Context, rpc *cmthttp.HTTP, height int64, expected int) {
	t.Helper()
	result, err := rpc.ABCIQueryWithOptions(ctx, "/store/"+pqc04.ReadinessStoreName+"/key", []byte("registered"), client.ABCIQueryOptions{Height: height})
	if err != nil || result.Response.Code != 0 {
		t.Fatalf("query readiness at committed height %d: %v %v", height, result, err)
	}
	if expected == 0 {
		if len(result.Response.Value) != 0 {
			t.Fatal("readiness already exists before its block was committed")
		}
		return
	}
	var msg pqc04.MsgRegisterReadiness
	if err := msg.Unmarshal(result.Response.Value); err != nil {
		t.Fatal(err)
	}
	proofs, err := pqc04.ParseReadiness(&msg, 4)
	if err != nil || len(proofs) != expected {
		t.Fatalf("committed readiness at height %d: got %d expected %d, %v", height, len(proofs), expected, err)
	}
	results, err := rpc.BlockResults(ctx, ptrHeight(2))
	if err != nil || len(results.TxsResults) != 2 || results.TxsResults[0].Code == 0 || !strings.Contains(results.TxsResults[0].Log, "invalid Ed25519 or ML-DSA readiness proof") || results.TxsResults[1].Code != 0 {
		t.Fatalf("expected forged registration rejected and valid registration accepted: %v %v", results, err)
	}
}
