//go:build pqc05cross

package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtcmd "github.com/cometbft/cometbft/cmd/cometbft/commands"
	cmtcfg "github.com/cometbft/cometbft/config"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	cmtcli "github.com/cometbft/cometbft/libs/cli"
	cmtlog "github.com/cometbft/cometbft/libs/log"
	cmtnode "github.com/cometbft/cometbft/node"
	"github.com/cometbft/cometbft/p2p"
	"github.com/cometbft/cometbft/privval"
	"github.com/cometbft/cometbft/proxy"
	cmtlocal "github.com/cometbft/cometbft/rpc/client/local"
	rpctypes "github.com/cometbft/cometbft/rpc/core/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/client"
	sdkserver "github.com/cosmos/cosmos-sdk/server"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	"github.com/stretchr/testify/require"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

func TestPQC05WalletSDKCometIndexedRotation(t *testing.T) {
	t.Setenv("LQC_QSHIELD_COMET_GENESIS", "1")
	runPQC05SDKEnrollment(t, "original", "prepare", "comet-index-rotation", "comet-index-reopen")
}

func TestPQC05WalletSDKCometIndexedCompetingRotations(t *testing.T) {
	for _, firstCandidate := range []string{"alternate", "third"} {
		t.Run(firstCandidate+"-first", func(t *testing.T) {
			t.Setenv("LQC_QSHIELD_COMET_GENESIS", "1")
			t.Setenv("LQC_PQC05_COMET_ROTATION_FIRST_KEY", firstCandidate)
			runPQC05SDKEnrollment(t, "original", "prepare", "comet-index-rotation", "comet-index-unavailable", "comet-index-reopen",
				"comet-index-gap-commit", "comet-index-gap-check",
				"comet-index-reindex", "comet-index-gap-restored", "comet-index-reindex", "comet-index-gap-restored",
				"comet-index-archive", "comet-index-empty", "comet-index-reindex-prefix", "comet-index-prefix-restored",
				"comet-index-reindex-tail", "comet-index-rebuilt", "comet-index-resume-submit", "comet-index-resume-reopen")
		})
	}
}

type walletRotationPair struct {
	first  []byte
	second []byte
}

// Stage the second SDK transaction in the same proposal as the first. The TEST
// fixture controls placement while CometBFT runs its normal proposal verification,
// execution, commit and transaction indexing.
type walletRotationPairProposal struct {
	abci.Application
	pair atomic.Pointer[walletRotationPair]
}

func (proposal *walletRotationPairProposal) PrepareProposal(ctx context.Context, req *abci.RequestPrepareProposal) (*abci.ResponsePrepareProposal, error) {
	response, err := proposal.Application.PrepareProposal(ctx, req)
	pair := proposal.pair.Load()
	if err != nil || pair == nil {
		return response, err
	}
	index := slices.IndexFunc(response.Txs, func(tx []byte) bool { return bytes.Equal(tx, pair.first) })
	if index >= 0 {
		response.Txs = slices.Insert(response.Txs, index+1, pair.second)
	}
	return response, nil
}

type indexedWalletRotation struct {
	Raw     []byte
	Hash    [32]byte
	Index   uint32
	Height  int64
	AppHash []byte
}

type walletRotationIndexEvidence struct {
	Enrolled indexedWalletRotation
	Rotation indexedWalletRotation
	Rejected indexedWalletRotation
	Later    *indexedWalletRotation
}

func runPQC05WalletCometIndexedWorker(t *testing.T, phase, home string, appState []byte, owner *ethkeys.PrivKey,
	first, next *mldsa65.PrivateKey, validatorKey cmted25519.PrivKey, genesisPolicy qshield.TestGenesisPolicy,
) {
	t.Helper()
	firstCandidate := os.Getenv("LQC_PQC05_COMET_ROTATION_FIRST_KEY")
	var secondCandidate *mldsa65.PrivateKey
	if firstCandidate != "" {
		thirdSeed := sha256.Sum256([]byte("PQC-05 third public TEST rotation seed"))
		_, secondCandidate = mldsa65.NewKeyFromSeed(&thirdSeed)
		if firstCandidate == "third" {
			next, secondCandidate = secondCandidate, next
		}
	}
	config := cmtcfg.DefaultConfig().SetRoot(home)
	cmtcfg.EnsureRoot(home)
	config.RPC.ListenAddress = ""
	config.P2P.ListenAddress = "tcp://127.0.0.1:0"
	config.P2P.PexReactor = false
	config.Consensus.CreateEmptyBlocks = false
	config.Consensus.TimeoutCommit = 150 * time.Millisecond
	config.Mempool.Type = cmtcfg.MempoolTypeApp
	config.Mempool.ReapInterval = 50 * time.Millisecond
	config.TxIndex.Indexer = "kv"
	if phase == "comet-index-unavailable" || phase == "comet-index-gap-commit" {
		config.TxIndex.Indexer = "null"
	}
	config.DBBackend = "goleveldb"
	if phase == "comet-index-rotation" {
		key := validatorKey.PubKey()
		doc := &cmttypes.GenesisDoc{
			ChainID: qshield.TestChainID, GenesisTime: time.Now().UTC().Add(-time.Second).Truncate(time.Second),
			InitialHeight: 1, ConsensusParams: cmttypes.DefaultConsensusParams(), AppState: appState,
			Validators: []cmttypes.GenesisValidator{{Address: key.Address(), PubKey: key, Power: 1}},
		}
		require.NoError(t, doc.SaveAs(config.GenesisFile()))
		privval.NewFilePV(validatorKey, config.PrivValidatorKeyFile(), config.PrivValidatorStateFile()).Save()
	}
	doc, err := cmttypes.GenesisDocFromFile(config.GenesisFile())
	require.NoError(t, err)
	params := doc.ConsensusParams.ToProto()
	init := &abci.RequestInitChain{
		ChainId: doc.ChainID, Time: doc.GenesisTime, InitialHeight: doc.InitialHeight,
		ConsensusParams: &params, AppStateBytes: doc.AppState,
		Validators: cmttypes.TM2PB.ValidatorUpdates(qshieldCometValidators(doc)),
	}
	commitment, err := qshield.TestGenesisCommitment(init)
	require.NoError(t, err)
	key, err := p2p.LoadOrGenNodeKey(config.NodeKeyFile())
	require.NoError(t, err)
	db, err := dbm.NewGoLevelDB("application", config.DBDir(), nil)
	require.NoError(t, err)
	walletApp, _, err := app.NewQShieldWalletEnrollmentTest(log.NewNopLogger(), db, home, qshield.TestConfig{
		GenesisCommitment: commitment, KeyVersion: genesisPolicy.KeyVersion,
		ClassicalPublicKey: genesisPolicy.ClassicalPublicKey, QuantumPublicKey: genesisPolicy.QuantumPublicKey,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = walletApp.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	proposal := &walletRotationPairProposal{Application: sdkserver.NewCometABCIWrapper(walletApp.SDK)}
	node, err := cmtnode.NewNodeWithContext(ctx, config,
		privval.LoadFilePV(config.PrivValidatorKeyFile(), config.PrivValidatorStateFile()), key,
		proxy.NewLocalClientCreator(proposal),
		func() (*cmttypes.GenesisDoc, error) { return doc, nil }, cmtcfg.DefaultDBProvider,
		cmtnode.DefaultMetricsProvider(config.Instrumentation), cmtlog.NewNopLogger())
	require.NoError(t, err)
	require.NoError(t, node.Start())
	defer func() { require.NoError(t, node.Stop()) }()
	rpc := cmtlocal.New(node)
	conn := client.Context{}.WithCodec(walletApp.SDK.AppCodec()).WithClient(rpc)
	account := sdk.AccAddress(owner.PubKey().Address())
	wallet, err := pqc05wallet.New()
	require.NoError(t, err)
	waitIndexed := func(hash [32]byte) *rpctypes.ResultTx {
		t.Helper()
		var result *rpctypes.ResultTx
		var lastErr error
		ok := waitPQC05Comet(ctx, func() bool {
			result, lastErr = rpc.Tx(ctx, hash[:], false)
			return lastErr == nil && result != nil
		})
		require.True(t, ok, "transaction %x missing from CometBFT index: %v", hash, lastErr)
		return result
	}
	capture := func(raw []byte, failure string) indexedWalletRotation {
		t.Helper()
		hash := sha256.Sum256(raw)
		indexed := waitIndexed(hash)
		qshieldResult(t, &indexed.TxResult, failure)
		require.Equal(t, raw, []byte(indexed.Tx))
		height := indexed.Height
		results, err := rpc.BlockResults(ctx, &height)
		require.NoError(t, err)
		require.NotEmpty(t, results.AppHash)
		return indexedWalletRotation{Raw: raw, Hash: hash, Index: indexed.Index, Height: height, AppHash: results.AppHash}
	}

	submit := func(raw []byte, failure string) indexedWalletRotation {
		t.Helper()
		hash := sha256.Sum256(raw)
		accepted, err := rpc.BroadcastTxSync(ctx, raw)
		require.NoError(t, err)
		require.Zero(t, accepted.Code, accepted.Log)
		require.Equal(t, hash[:], []byte(accepted.Hash))
		return capture(raw, failure)
	}

	failure := "wallet key rotation request expired"
	if secondCandidate != nil {
		failure = "rotation key version or registration sequence unavailable"
	}
	evidencePath := filepath.Join(home, "indexed-rotation.json")
	var evidence walletRotationIndexEvidence
	if phase == "comet-index-rotation" {
		require.True(t, waitPQC05Comet(ctx, func() bool {
			info, err := rpc.ABCIInfo(ctx)
			return err == nil && info.Response.LastBlockHeight >= 1
		}), "first TEST block did not commit")
		accountInfo, err := authtypes.NewQueryClient(conn).AccountInfo(ctx, &authtypes.QueryAccountInfoRequest{Address: account.String()})
		require.NoError(t, err)
		require.NotNil(t, accountInfo.Info)
		fee := sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000)
		raw, err := wallet.SignInitialEnrollment(ctx, owner, first, pqc05wallet.EnrollmentOptions{
			Genesis: commitment, ExpiryHeight: 50, AccountNumber: accountInfo.Info.AccountNumber,
			AccountSequence: accountInfo.Info.Sequence, GasLimit: 500_000, Fee: fee,
		})
		require.NoError(t, err)
		enrolled := submit(raw, "")
		evidence.Enrolled = enrolled
		if secondCandidate != nil {
			info, err := authtypes.NewQueryClient(conn).AccountInfo(ctx, &authtypes.QueryAccountInfoRequest{Address: account.String()})
			require.NoError(t, err)
			require.NotNil(t, info.Info)
			options := pqc05wallet.RotationOptions{
				EnrollmentOptions: pqc05wallet.EnrollmentOptions{
					Genesis: commitment, ExpiryHeight: 50, AccountNumber: info.Info.AccountNumber,
					AccountSequence: info.Info.Sequence, GasLimit: 500_000, Fee: fee,
				},
				CurrentKeyVersion: 1, RegistrationSequence: 1,
			}
			winner, err := wallet.SignKeyRotation(ctx, owner, first, next, options)
			require.NoError(t, err)
			options.AccountSequence++
			loser, err := wallet.SignKeyRotation(ctx, owner, first, secondCandidate, options)
			require.NoError(t, err)
			require.NotEqual(t, sha256.Sum256(winner), sha256.Sum256(loser))
			proposal.pair.Store(&walletRotationPair{first: winner, second: loser})
			evidence.Rotation = submit(winner, "")
			evidence.Rejected = capture(loser, failure)
			require.Greater(t, evidence.Rotation.Height, enrolled.Height)

			// Sign a fresh request for the second candidate against the committed key
			// and registry sequence. Submit it through the ordinary mempool.
			later, err := wallet.SignKeyRotationAtCommit(ctx, conn, owner, next, secondCandidate, pqc05wallet.CommittedRotationOptions{
				Genesis: commitment, ExpiryHeight: 50, GasLimit: 500_000, Fee: fee, MinimumHeight: evidence.Rotation.Height,
			})
			require.NoError(t, err)
			record := submit(later, "")
			require.Equal(t, evidence.Rotation.Height+1, record.Height)
			require.NotEqual(t, evidence.Rejected.Hash, record.Hash)
			evidence.Later = &record
		} else {
			raw, err = wallet.SignKeyRotationAtCommit(ctx, conn, owner, first, next, pqc05wallet.CommittedRotationOptions{
				Genesis: commitment, ExpiryHeight: 50, GasLimit: 500_000, Fee: fee, MinimumHeight: enrolled.Height,
			})
			require.NoError(t, err)
			evidence.Rotation = submit(raw, "")
			require.Greater(t, evidence.Rotation.Height, enrolled.Height)

			info, err := authtypes.NewQueryClient(conn).AccountInfo(ctx, &authtypes.QueryAccountInfoRequest{Address: account.String()})
			require.NoError(t, err)
			require.NotNil(t, info.Info)
			// Let CheckTx admit the SDK transaction. The rotation handler then
			// rejects its wallet-message expiry at execution, producing a real index entry.
			expired, err := wallet.SignKeyRotation(ctx, owner, next, first, pqc05wallet.RotationOptions{
				EnrollmentOptions: pqc05wallet.EnrollmentOptions{
					Genesis: commitment, ExpiryHeight: uint64(evidence.Rotation.Height + 1),
					AccountNumber: info.Info.AccountNumber, AccountSequence: info.Info.Sequence,
					GasLimit: 500_000, Fee: fee,
				},
				CurrentKeyVersion: 2, RegistrationSequence: 2,
			})
			require.NoError(t, err)
			evidence.Rejected = submit(expired, failure)
			require.Greater(t, evidence.Rejected.Height, evidence.Rotation.Height)
		}
	} else {
		encoded, err := os.ReadFile(evidencePath)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(encoded, &evidence))
		switch phase {
		case "comet-index-resume-submit", "comet-index-resume-reopen":
			require.NotNil(t, secondCandidate)
			require.NotNil(t, evidence.Later)
			newest := readPQC05WalletCometGap(t, home)
			path := filepath.Join(home, "post-reindex-rotation.json")
			var resumed indexedWalletRotation
			if phase == "comet-index-resume-submit" {
				raw, err := wallet.SignKeyRotationAtCommit(ctx, conn, owner, next, secondCandidate, pqc05wallet.CommittedRotationOptions{
					Genesis: commitment, ExpiryHeight: 50, GasLimit: 500_000,
					Fee: sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000), MinimumHeight: newest.Height,
				})
				require.NoError(t, err)
				resumed = submit(raw, "")
				encoded, err := json.Marshal(resumed)
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(path, encoded, 0o600))
			} else {
				encoded, err := os.ReadFile(path)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(encoded, &resumed))
			}
			require.Equal(t, newest.Height+1, resumed.Height)
			require.NotEqual(t, newest.AppHash, resumed.AppHash)
			verifyPQC05ReindexedWalletRotations(t, ctx, rpc, conn, commitment, evidence, &newest, &resumed, next, secondCandidate)
			latest, err := pqc05wallet.QueryWalletKey(ctx, conn, account, commitment)
			require.NoError(t, err)
			public := [mldsa65.PublicKeySize]byte(secondCandidate.Public().(*mldsa65.PublicKey).Bytes())
			require.Equal(t, pqc05wallet.WalletKeyState{
				Height: resumed.Height, Registered: true, PublicKey: public, Version: 5, RegistrationSequence: 5,
			}, latest)
			info, err := rpc.ABCIInfo(ctx)
			require.NoError(t, err)
			require.Equal(t, resumed.Height, info.Response.LastBlockHeight)
			require.Equal(t, resumed.AppHash, info.Response.LastBlockAppHash)
			initial, err := rpc.Tx(ctx, evidence.Enrolled.Hash[:], false)
			require.NoError(t, err)
			require.Equal(t, evidence.Enrolled.Raw, []byte(initial.Tx))
			require.Equal(t, evidence.Enrolled.Height, initial.Height)
			require.Zero(t, initial.TxResult.Code)
			t.Logf("%s: tx %x height %d app hash %x key SHA-256 %x version %d sequence %d",
				phase, resumed.Hash, resumed.Height, resumed.AppHash, sha256.Sum256(public[:]), latest.Version, latest.RegistrationSequence)
			return
		case "comet-index-empty", "comet-index-prefix-restored", "comet-index-rebuilt":
			require.NotNil(t, secondCandidate)
			require.NotNil(t, evidence.Later)
			newest := readPQC05WalletCometGap(t, home)
			verifyPQC05FreshCometIndex(t, ctx, phase, rpc, conn, owner, first, next, secondCandidate, commitment, evidence, newest)
			return
		case "comet-index-gap-commit", "comet-index-gap-check", "comet-index-gap-restored":
			require.NotNil(t, secondCandidate)
			require.NotNil(t, evidence.Later)
			verifyPQC05WalletCometGap(t, ctx, phase, home, rpc, conn, wallet, owner, secondCandidate, next, commitment, *evidence.Later)
			if phase == "comet-index-gap-restored" {
				newest := readPQC05WalletCometGap(t, home)
				verifyPQC05ReindexedWalletRotations(t, ctx, rpc, conn, commitment, evidence, &newest, nil, next, secondCandidate)
			}
			return
		}
		records := []indexedWalletRotation{evidence.Rotation, evidence.Rejected}
		if secondCandidate != nil {
			require.NotNil(t, evidence.Later)
			records = append(records, *evidence.Later)
		}
		if phase == "comet-index-unavailable" {
			require.NotNil(t, secondCandidate)
			require.NotNil(t, evidence.Later)
			for _, record := range records {
				indexed, err := rpc.Tx(ctx, record.Hash[:], false)
				require.ErrorContains(t, err, "transaction indexing is disabled")
				require.Nil(t, indexed)
				receipt, err := pqc05wallet.ConfirmKeyRotation(ctx, conn, record.Raw, commitment)
				require.ErrorContains(t, err, "lookup rotation transaction: transaction indexing is disabled")
				require.Equal(t, pqc05wallet.RotationReceipt{}, receipt)

				block, err := rpc.Block(ctx, &record.Height)
				require.NoError(t, err)
				require.Less(t, int(record.Index), len(block.Block.Data.Txs))
				require.Equal(t, record.Raw, []byte(block.Block.Data.Txs[record.Index]))
				results, err := rpc.BlockResults(ctx, &record.Height)
				require.NoError(t, err)
				require.Equal(t, record.AppHash, results.AppHash)
				t.Logf("%s: tx %x at height %d is in the block; index lookup failed, no completion receipt", phase, record.Hash, record.Height)
			}

			public := [mldsa65.PublicKeySize]byte(secondCandidate.Public().(*mldsa65.PublicKey).Bytes())
			latest, err := pqc05wallet.QueryWalletKey(ctx, conn, account, commitment)
			require.NoError(t, err)
			require.Equal(t, pqc05wallet.WalletKeyState{
				Height: evidence.Later.Height, Registered: true, PublicKey: public, Version: 3, RegistrationSequence: 3,
			}, latest)
			info, err := rpc.ABCIInfo(ctx)
			require.NoError(t, err)
			require.Equal(t, latest.Height, info.Response.LastBlockHeight)
			require.Equal(t, evidence.Later.AppHash, info.Response.LastBlockAppHash)
			t.Logf("%s: app hash %x, registered key SHA-256 %x, version %d, sequence %d preserved",
				phase, info.Response.LastBlockAppHash, sha256.Sum256(public[:]), latest.Version, latest.RegistrationSequence)
			return
		}
		for _, record := range records {
			indexed, err := rpc.Tx(ctx, record.Hash[:], false)
			require.NoError(t, err, "persisted index must immediately return the transaction after restart")
			require.Equal(t, record.Height, indexed.Height)
			require.Equal(t, record.Index, indexed.Index)
			require.Equal(t, record.Raw, []byte(indexed.Tx))
			results, err := rpc.BlockResults(ctx, &record.Height)
			require.NoError(t, err)
			require.Equal(t, record.AppHash, results.AppHash)
		}
	}

	inclusion, err := rpc.Tx(ctx, evidence.Rotation.Hash[:], true)
	require.NoError(t, err)
	require.Equal(t, evidence.Rotation.Height, inclusion.Height)
	require.Equal(t, evidence.Rotation.Raw, []byte(inclusion.Proof.Data))
	blockAtHeight, err := rpc.Block(ctx, &evidence.Rotation.Height)
	require.NoError(t, err)
	require.NoError(t, inclusion.Proof.Validate(blockAtHeight.Block.DataHash))

	receipt, err := pqc05wallet.ConfirmKeyRotation(ctx, conn, evidence.Rotation.Raw, commitment)
	require.NoError(t, err)
	public := [mldsa65.PublicKeySize]byte(next.Public().(*mldsa65.PublicKey).Bytes())
	require.Equal(t, pqc05wallet.RotationReceipt{TxHash: evidence.Rotation.Hash, WalletKeyState: pqc05wallet.WalletKeyState{
		Height: evidence.Rotation.Height, Registered: true, PublicKey: public, Version: 2, RegistrationSequence: 2,
	}}, receipt)
	t.Logf("%s: CometBFT kv index returned tx %x at height %d, app hash %x, key SHA-256 %x, version %d, sequence %d; inclusion proof matches the block data hash",
		phase, evidence.Rotation.Hash, evidence.Rotation.Height, evidence.Rotation.AppHash, sha256.Sum256(public[:]), receipt.Version, receipt.RegistrationSequence)

	failed, err := rpc.Tx(ctx, evidence.Rejected.Hash[:], true)
	require.NoError(t, err)
	require.Equal(t, evidence.Rejected.Height, failed.Height)
	require.Equal(t, evidence.Rejected.Raw, []byte(failed.Proof.Data))
	failedHeight := failed.Height
	failedBlock, err := rpc.Block(ctx, &failedHeight)
	require.NoError(t, err)
	require.NoError(t, failed.Proof.Validate(failedBlock.Block.DataHash))
	qshieldResult(t, &failed.TxResult, failure)
	for _, event := range failed.TxResult.Events {
		require.NotEqual(t, pqc05.WalletKeyRotatedEventType, event.Type)
	}
	rejected, err := pqc05wallet.ConfirmKeyRotation(ctx, conn, evidence.Rejected.Raw, commitment)
	require.ErrorContains(t, err, "rotation transaction failed with code")
	require.Equal(t, pqc05wallet.RotationReceipt{}, rejected)
	state, err := pqc05wallet.QueryWalletKey(ctx, conn.WithHeight(failedHeight), account, commitment)
	require.NoError(t, err)
	require.Equal(t, pqc05wallet.WalletKeyState{
		Height: failedHeight, Registered: true, PublicKey: public, Version: 2, RegistrationSequence: 2,
	}, state)
	t.Logf("%s: indexed rejected rotation %x at height %d, code %d; inclusion verified, completion rejected, version %d and sequence %d unchanged",
		phase, evidence.Rejected.Hash, failedHeight, failed.TxResult.Code, state.Version, state.RegistrationSequence)
	if secondCandidate != nil {
		require.Equal(t, inclusion.Height, failed.Height)
		require.Equal(t, evidence.Rotation.AppHash, evidence.Rejected.AppHash)
		require.Zero(t, inclusion.Index)
		require.EqualValues(t, 1, failed.Index)
		require.Len(t, blockAtHeight.Block.Data.Txs, 2)
		require.Equal(t, evidence.Rotation.Raw, []byte(blockAtHeight.Block.Data.Txs[0]))
		require.Equal(t, evidence.Rejected.Raw, []byte(blockAtHeight.Block.Data.Txs[1]))
		require.NotNil(t, evidence.Later)
		later := evidence.Later
		laterTx, err := rpc.Tx(ctx, later.Hash[:], true)
		require.NoError(t, err)
		require.Equal(t, later.Height, laterTx.Height)
		require.Equal(t, later.Raw, []byte(laterTx.Proof.Data))
		laterBlock, err := rpc.Block(ctx, &later.Height)
		require.NoError(t, err)
		require.NoError(t, laterTx.Proof.Validate(laterBlock.Block.DataHash))

		newPublic := [mldsa65.PublicKeySize]byte(secondCandidate.Public().(*mldsa65.PublicKey).Bytes())
		require.NotEqual(t, public, newPublic)
		newState := pqc05wallet.WalletKeyState{
			Height: later.Height, Registered: true, PublicKey: newPublic, Version: 3, RegistrationSequence: 3,
		}
		laterReceipt, err := pqc05wallet.ConfirmKeyRotation(ctx, conn, later.Raw, commitment)
		require.NoError(t, err)
		require.Equal(t, pqc05wallet.RotationReceipt{TxHash: later.Hash, WalletKeyState: newState}, laterReceipt)
		latest, err := pqc05wallet.QueryWalletKey(ctx, conn, account, commitment)
		require.NoError(t, err)
		require.Equal(t, newState, latest)
		info, err := rpc.ABCIInfo(ctx)
		require.NoError(t, err)
		require.Equal(t, later.Height, info.Response.LastBlockHeight)
		require.Equal(t, later.AppHash, info.Response.LastBlockAppHash)
		require.NotEqual(t, evidence.Rotation.AppHash, later.AppHash)
		t.Logf("%s: historical receipt and failed entry preserved; latest receipt %x at height %d, app hash %x, key SHA-256 %x, version %d, sequence %d",
			phase, later.Hash, later.Height, later.AppHash, sha256.Sum256(newPublic[:]), latest.Version, latest.RegistrationSequence)
	}
	if phase == "comet-index-rotation" {
		encoded, err := json.Marshal(evidence)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(evidencePath, encoded, 0o600))
	}
}

func readPQC05WalletCometGap(t *testing.T, home string) indexedWalletRotation {
	t.Helper()
	encoded, err := os.ReadFile(filepath.Join(home, "unindexed-rotation.json"))
	require.NoError(t, err)
	var record indexedWalletRotation
	require.NoError(t, json.Unmarshal(encoded, &record))
	return record
}

func reindexPQC05WalletCometGap(t *testing.T, home, phase string) {
	t.Helper()
	record := readPQC05WalletCometGap(t, home)
	config := cmtcfg.DefaultConfig().SetRoot(home)
	config.DBBackend = "goleveldb"
	config.TxIndex.Indexer = "kv"
	cmtcfg.WriteConfigFile(filepath.Join(home, "config", "config.toml"), config)
	t.Setenv("CMTHOME", home)
	t.Setenv("CMT_HOME", home)
	cmtcmd.RootCmd.AddCommand(cmtcmd.ReIndexEventCmd)
	encoded, err := os.ReadFile(filepath.Join(home, "indexed-rotation.json"))
	require.NoError(t, err)
	var evidence walletRotationIndexEvidence
	require.NoError(t, json.Unmarshal(encoded, &evidence))
	start, end := evidence.Rotation.Height, record.Height
	switch phase {
	case "comet-index-reindex-prefix":
		require.DirExists(t, filepath.Join(home, "archived-tx_index.db"))
		require.NotNil(t, evidence.Later)
		start, end = evidence.Enrolled.Height, evidence.Later.Height
	case "comet-index-reindex-tail":
		start = record.Height
	}
	t.Logf("%s: running offline reindex for heights %d–%d", phase, start, end)
	cmtcmd.RootCmd.SetArgs([]string{"reindex-event", "--home", home, "--start-height",
		strconv.FormatInt(start, 10), "--end-height", strconv.FormatInt(end, 10)})
	require.NoError(t, cmtcli.PrepareBaseCmd(cmtcmd.RootCmd, "CMT", home).Execute())
}

func verifyPQC05WalletCometGap(t *testing.T, ctx context.Context, phase, home string, rpc *cmtlocal.Local,
	conn client.Context, wallet *pqc05wallet.Client, owner *ethkeys.PrivKey, current, next *mldsa65.PrivateKey,
	commitment [32]byte, prior indexedWalletRotation,
) {
	t.Helper()
	var record indexedWalletRotation
	if phase == "comet-index-gap-commit" {
		raw, err := wallet.SignKeyRotationAtCommit(ctx, conn, owner, current, next, pqc05wallet.CommittedRotationOptions{
			Genesis: commitment, ExpiryHeight: 50, GasLimit: 500_000,
			Fee: sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000), MinimumHeight: prior.Height,
		})
		require.NoError(t, err)
		record = indexedWalletRotation{Raw: raw, Hash: sha256.Sum256(raw), Height: prior.Height + 1}
		broadcast, err := rpc.BroadcastTxSync(ctx, raw)
		require.NoError(t, err)
		require.Zero(t, broadcast.Code, broadcast.Log)
		require.Equal(t, record.Hash[:], []byte(broadcast.Hash))
		require.True(t, waitPQC05Comet(ctx, func() bool {
			info, err := rpc.ABCIInfo(ctx)
			return err == nil && info.Response.LastBlockHeight == record.Height
		}), "rotation did not commit with indexing disabled")
	} else {
		record = readPQC05WalletCometGap(t, home)
	}

	block, err := rpc.Block(ctx, &record.Height)
	require.NoError(t, err)
	require.Len(t, block.Block.Data.Txs, 1)
	require.Equal(t, record.Raw, []byte(block.Block.Data.Txs[0]))
	results, err := rpc.BlockResults(ctx, &record.Height)
	require.NoError(t, err)
	require.Len(t, results.TxsResults, 1)
	qshieldResult(t, results.TxsResults[0], "")
	require.NotEmpty(t, results.AppHash)
	require.NotEqual(t, prior.AppHash, results.AppHash)
	if phase == "comet-index-gap-commit" {
		record.AppHash = results.AppHash
		encoded, err := json.Marshal(record)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(home, "unindexed-rotation.json"), encoded, 0o600))
	}
	require.Equal(t, record.AppHash, results.AppHash)
	public := [mldsa65.PublicKeySize]byte(next.Public().(*mldsa65.PublicKey).Bytes())
	want := pqc05wallet.WalletKeyState{
		Height: record.Height, Registered: true, PublicKey: public, Version: 4, RegistrationSequence: 4,
	}
	state, err := pqc05wallet.QueryWalletKey(ctx, conn, sdk.AccAddress(owner.PubKey().Address()), commitment)
	require.NoError(t, err)
	require.Equal(t, want, state)
	info, err := rpc.ABCIInfo(ctx)
	require.NoError(t, err)
	require.Equal(t, record.Height, info.Response.LastBlockHeight)
	require.Equal(t, record.AppHash, info.Response.LastBlockAppHash)

	indexed, indexErr := rpc.Tx(ctx, record.Hash[:], true)
	receipt, receiptErr := pqc05wallet.ConfirmKeyRotation(ctx, conn, record.Raw, commitment)
	if phase == "comet-index-gap-restored" {
		require.NoError(t, indexErr)
		require.Equal(t, record.Height, indexed.Height)
		require.Zero(t, indexed.Index)
		require.Equal(t, record.Raw, []byte(indexed.Proof.Data))
		require.NoError(t, indexed.Proof.Validate(block.Block.DataHash))
		require.NoError(t, receiptErr)
		require.Equal(t, pqc05wallet.RotationReceipt{TxHash: record.Hash, WalletKeyState: want}, receipt)
	} else {
		message := "transaction indexing is disabled"
		if phase == "comet-index-gap-check" {
			message = "not found"
			previous, err := rpc.Tx(ctx, prior.Hash[:], false)
			require.NoError(t, err)
			require.Equal(t, prior.Height, previous.Height)
		}
		require.ErrorContains(t, indexErr, message)
		require.Nil(t, indexed)
		require.ErrorContains(t, receiptErr, message)
		require.Equal(t, pqc05wallet.RotationReceipt{}, receipt)
	}
	t.Logf("%s: tx %x height %d app hash %x key SHA-256 %x version %d sequence %d receipt %t",
		phase, record.Hash, want.Height, record.AppHash, sha256.Sum256(public[:]), want.Version, want.RegistrationSequence, receiptErr == nil)
}

func verifyPQC05ReindexedWalletRotations(t *testing.T, ctx context.Context, rpc *cmtlocal.Local, conn client.Context,
	commitment [32]byte, evidence walletRotationIndexEvidence, newest, resumed *indexedWalletRotation, first, second *mldsa65.PrivateKey,
) {
	t.Helper()
	type rotationCase struct {
		record  indexedWalletRotation
		key     *mldsa65.PrivateKey
		version uint64
	}
	cases := []rotationCase{
		{evidence.Rotation, first, 2},
		{evidence.Rejected, nil, 0},
		{*evidence.Later, second, 3},
	}
	if newest != nil {
		cases = append(cases, rotationCase{*newest, first, 4})
	}
	if resumed != nil {
		cases = append(cases, rotationCase{*resumed, second, 5})
	}
	lastHeight := cases[len(cases)-1].record.Height
	query := fmt.Sprintf("tx.height >= %d AND tx.height <= %d", evidence.Rotation.Height, lastHeight)
	matches, err := rpc.TxSearch(ctx, query, true, nil, nil, "asc")
	require.NoError(t, err)
	require.Equal(t, len(cases), matches.TotalCount)
	require.Len(t, matches.Txs, len(cases))
	for i, test := range cases {
		record := test.record
		found := matches.Txs[i]
		require.Equal(t, record.Hash[:], []byte(found.Hash))
		require.Equal(t, record.Height, found.Height)
		require.Equal(t, record.Index, found.Index)
		require.Equal(t, record.Raw, []byte(found.Tx))
		require.Equal(t, record.Raw, []byte(found.Proof.Data))
		block, err := rpc.Block(ctx, &record.Height)
		require.NoError(t, err)
		require.NoError(t, found.Proof.Validate(block.Block.DataHash))
		results, err := rpc.BlockResults(ctx, &record.Height)
		require.NoError(t, err)
		require.Equal(t, record.AppHash, results.AppHash)
		require.Equal(t, *results.TxsResults[record.Index], found.TxResult)
		receipt, err := pqc05wallet.ConfirmKeyRotation(ctx, conn, record.Raw, commitment)
		events := 0
		for _, event := range found.TxResult.Events {
			if event.Type == pqc05.WalletKeyRotatedEventType {
				events++
			}
		}
		if test.key == nil {
			qshieldResult(t, &found.TxResult, "rotation key version or registration sequence unavailable")
			require.Zero(t, events)
			require.ErrorContains(t, err, "rotation transaction failed with code")
			require.Equal(t, pqc05wallet.RotationReceipt{}, receipt)
			continue
		}
		require.Zero(t, found.TxResult.Code)
		require.Equal(t, 1, events)
		require.NoError(t, err)
		public := [mldsa65.PublicKeySize]byte(test.key.Public().(*mldsa65.PublicKey).Bytes())
		require.Equal(t, pqc05wallet.RotationReceipt{TxHash: record.Hash, WalletKeyState: pqc05wallet.WalletKeyState{
			Height: record.Height, Registered: true, PublicKey: public, Version: test.version, RegistrationSequence: test.version,
		}}, receipt)
	}
	t.Logf("range reindex verified: heights %d–%d, %d unique transactions, %d successful receipts, 1 failed and no receipt; proofs and app hashes match",
		evidence.Rotation.Height, lastHeight, len(cases), len(cases)-1)
}

func verifyPQC05FreshCometIndex(t *testing.T, ctx context.Context, phase string, rpc *cmtlocal.Local, conn client.Context,
	owner *ethkeys.PrivKey, enrolled, first, second *mldsa65.PrivateKey, commitment [32]byte,
	evidence walletRotationIndexEvidence, newest indexedWalletRotation,
) {
	t.Helper()
	query := fmt.Sprintf("tx.height >= %d AND tx.height <= %d", evidence.Enrolled.Height, newest.Height)
	found, err := rpc.TxSearch(ctx, query, true, nil, nil, "asc")
	require.NoError(t, err)
	account := sdk.AccAddress(owner.PubKey().Address())
	latest, err := pqc05wallet.QueryWalletKey(ctx, conn, account, commitment)
	require.NoError(t, err)
	require.Equal(t, pqc05wallet.WalletKeyState{
		Height: newest.Height, Registered: true, Version: 4, RegistrationSequence: 4,
		PublicKey: [mldsa65.PublicKeySize]byte(first.Public().(*mldsa65.PublicKey).Bytes()),
	}, latest)
	info, err := rpc.ABCIInfo(ctx)
	require.NoError(t, err)
	require.Equal(t, newest.Height, info.Response.LastBlockHeight)
	require.Equal(t, newest.AppHash, info.Response.LastBlockAppHash)
	if phase == "comet-index-empty" {
		require.Zero(t, found.TotalCount)
		require.Empty(t, found.Txs)
		for _, record := range []indexedWalletRotation{evidence.Enrolled, evidence.Rotation, evidence.Rejected, *evidence.Later, newest} {
			tx, err := rpc.Tx(ctx, record.Hash[:], false)
			require.ErrorContains(t, err, "not found")
			require.Nil(t, tx)
		}
		t.Log("empty index: zero wallet transactions; committed key version and sequence 4 preserved")
		return
	}
	expectedCount := 5
	if phase == "comet-index-prefix-restored" {
		expectedCount = 4
	}
	require.Equal(t, expectedCount, found.TotalCount)
	require.Len(t, found.Txs, expectedCount)
	registration := found.Txs[0]
	require.Equal(t, evidence.Enrolled.Hash[:], []byte(registration.Hash))
	require.Equal(t, evidence.Enrolled.Height, registration.Height)
	require.Equal(t, evidence.Enrolled.Raw, []byte(registration.Tx))
	require.Equal(t, evidence.Enrolled.Raw, []byte(registration.Proof.Data))
	require.Equal(t, evidence.Enrolled.Index, registration.Index)
	require.Zero(t, registration.TxResult.Code)
	block, err := rpc.Block(ctx, &registration.Height)
	require.NoError(t, err)
	require.NoError(t, registration.Proof.Validate(block.Block.DataHash))
	results, err := rpc.BlockResults(ctx, &registration.Height)
	require.NoError(t, err)
	require.Equal(t, evidence.Enrolled.AppHash, results.AppHash)
	require.Equal(t, *results.TxsResults[registration.Index], registration.TxResult)
	state, err := pqc05wallet.QueryWalletKey(ctx, conn.WithHeight(registration.Height), account, commitment)
	require.NoError(t, err)
	require.Equal(t, pqc05wallet.WalletKeyState{
		Height: registration.Height, Registered: true, Version: 1, RegistrationSequence: 1,
		PublicKey: [mldsa65.PublicKeySize]byte(enrolled.Public().(*mldsa65.PublicKey).Bytes()),
	}, state)

	if phase == "comet-index-prefix-restored" {
		tx, err := rpc.Tx(ctx, newest.Hash[:], false)
		require.ErrorContains(t, err, "not found")
		require.Nil(t, tx)
		receipt, err := pqc05wallet.ConfirmKeyRotation(ctx, conn, newest.Raw, commitment)
		require.ErrorContains(t, err, "lookup rotation transaction")
		require.ErrorContains(t, err, "not found")
		require.Equal(t, pqc05wallet.RotationReceipt{}, receipt)
		verifyPQC05ReindexedWalletRotations(t, ctx, rpc, conn, commitment, evidence, nil, nil, first, second)
		t.Logf("partial index: 4 unique transactions; height %d receipt pending; app hash %x", newest.Height, newest.AppHash)
		return
	}
	verifyPQC05ReindexedWalletRotations(t, ctx, rpc, conn, commitment, evidence, &newest, nil, first, second)
	t.Logf("fresh index: 5 unique transactions; enrollment at height %d and version 1; latest height %d app hash %x",
		registration.Height, newest.Height, newest.AppHash)
}

func waitPQC05Comet(ctx context.Context, ready func() bool) bool {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ready() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}
