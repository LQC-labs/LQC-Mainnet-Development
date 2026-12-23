//go:build pqc05cross

package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	cmtbytes "github.com/cometbft/cometbft/libs/bytes"
	cmtrpc "github.com/cometbft/cometbft/rpc/client"
	rpctypes "github.com/cometbft/cometbft/rpc/core/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/client"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdktx "github.com/cosmos/cosmos-sdk/types/tx"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	secp "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"github.com/stretchr/testify/require"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

type localCometWalletQuery struct {
	client.CometRPC
	query  func(context.Context, *abci.RequestQuery) (*abci.ResponseQuery, error)
	lookup func([]byte) (*rpctypes.ResultTx, error)
}

func (c localCometWalletQuery) Tx(_ context.Context, hash []byte, _ bool) (*rpctypes.ResultTx, error) {
	return c.lookup(hash)
}

func (c localCometWalletQuery) ABCIQueryWithOptions(ctx context.Context, path string, data cmtbytes.HexBytes,
	opts cmtrpc.ABCIQueryOptions,
) (*rpctypes.ResultABCIQuery, error) {
	reply, err := c.query(ctx, &abci.RequestQuery{Path: path, Data: data, Height: opts.Height, Prove: opts.Prove})
	if err != nil {
		return nil, err
	}
	return &rpctypes.ResultABCIQuery{Response: *reply}, nil
}

func TestPQC05WalletSDKRotationReceipt(t *testing.T) {
	runPQC05SDKEnrollment(t, "original", "prepare", "wallet-rotation-receipt")
}

func TestPQC05WalletSDKRegisteredKeyQuery(t *testing.T) {
	runPQC05SDKEnrollment(t, "original", "prepare", "query-wallet-key", "reopen-wallet-key-query")
}

func TestPQC05WalletSDKRotationAccountHeight(t *testing.T) {
	runPQC05SDKEnrollment(t, "original", "prepare", "coherent-wallet-account")
}

func TestPQC05WalletSDKRotation(t *testing.T) {
	runPQC05SDKEnrollment(t, "original", "prepare", "wallet-rotate", "verify-wallet-rotate")
}

func TestPQC05WalletSDKRotationExpiry(t *testing.T) {
	for _, tc := range []struct {
		name   string
		height string
	}{
		{"before-expiry", "3"},
		{"at-expiry", "4"},
		{"after-expiry", "5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LQC_PQC05_ROTATION_EXPIRY_BLOCK", tc.height)
			runPQC05SDKEnrollment(t, "original", "prepare", "rotation-expiry", "verify-rotation-expiry")
		})
	}
}

func TestPQC05WalletSDKRotationSameBlock(t *testing.T) {
	for _, first := range []string{"alternate", "third"} {
		t.Run(first, func(t *testing.T) {
			t.Setenv("LQC_PQC05_ROTATION_FIRST_KEY", first)
			runPQC05SDKEnrollment(t, "original", "prepare", "compete-rotations", "verify-competing-rotations")
		})
	}
}

func TestPQC05WalletSDKSubmission(t *testing.T) {
	runPQC05SDKEnrollment(t, "original", "prepare", "wallet-sdk-submit", "verify-wallet-sdk")
}

func TestPQC05SDKEnrollmentTransactionRestart(t *testing.T) {
	runPQC05SDKEnrollment(t, "original", "prepare", "enroll", "restart", "verify-restart")
}

func TestPQC05SDKEnrollmentSameBlock(t *testing.T) {
	for _, firstKey := range []string{"original", "alternate"} {
		t.Run(firstKey, func(t *testing.T) {
			runPQC05SDKEnrollment(t, firstKey, "prepare", "compete", "verify-competition")
		})
	}
}

func TestPQC05SDKEnrollmentInterruptedCommit(t *testing.T) {
	runPQC05SDKEnrollment(t, "original", "prepare", "exit-before-commit", "retry-and-exit-after-commit", "verify-retry")
}

func TestPQC05SDKEnrollmentCommitWriteFailure(t *testing.T) {
	for _, target := range []string{"enrollment-tree", "root-metadata"} {
		t.Run(target, func(t *testing.T) {
			t.Setenv("LQC_PQC05_COMMIT_WRITE_FAULT", target)
			runPQC05SDKEnrollment(t, "original", "prepare", "commit-write-failure", "retry-and-exit-after-commit", "verify-retry")
		})
	}
}

func TestPQC05WalletSDKRotationCommitWriteFailure(t *testing.T) {
	for _, target := range []string{"enrollment-tree", "root-metadata"} {
		t.Run(target, func(t *testing.T) {
			t.Setenv("LQC_PQC05_COMMIT_WRITE_FAULT", target)
			runPQC05SDKEnrollment(t, "original", "prepare", "rotation-write-failure", "rotation-retry-commit", "verify-rotation-retry")
		})
	}
}

func assertEnrollmentCommitWriteFault(t *testing.T, fault *enrollmentCommitFaultDB, height int64, commit func() (*abci.ResponseCommit, error)) {
	t.Helper()
	fault.armed.Store(true)
	failure := func() (commitFailure any) {
		defer func() {
			if recovered := recover(); recovered != nil {
				commitFailure = recovered
			}
		}()
		_, err := commit()
		return err
	}()
	commitFailure, ok := failure.(error)
	require.True(t, ok, "missing Commit error: %v", failure)
	require.ErrorIs(t, commitFailure, syscall.EIO)
	require.True(t, fault.fired.Load())
	require.Positive(t, fault.writes.Load(), "fault must follow successful LevelDB batches")
	if fault.target == "root-metadata" {
		require.Positive(t, fault.enrollmentWrites.Load(), "registration tree must reach disk before metadata failure")
	}
	t.Logf("height %d Commit failed at %s after %d successful LevelDB batches (%d enrollment batches): %v",
		height, fault.target, fault.writes.Load(), fault.enrollmentWrites.Load(), commitFailure)
}

type enrollmentHeightCase struct {
	height   int64
	expiry   uint64
	accepted bool
}

var enrollmentHeightCases = map[string]enrollmentHeightCase{
	"before-request-expiry": {height: 3, expiry: 4, accepted: true},
	"at-request-expiry":     {height: 4, expiry: 4},
	"before-test-close":     {height: 79, expiry: 82, accepted: true},
	"at-test-close":         {height: 80, expiry: 82},
}

func TestPQC05SDKEnrollmentHeightBoundaries(t *testing.T) {
	for _, name := range []string{"before-request-expiry", "at-request-expiry", "before-test-close", "at-test-close"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("LQC_PQC05_ENROLLMENT_HEIGHT_CASE", name)
			runPQC05SDKEnrollment(t, "original", "prepare", "check-height-policy", "verify-height-policy")
		})
	}
}

const (
	pqc05ExitBeforeCommit = 73
	pqc05ExitAfterCommit  = 74
	pqc05ExitWriteFailure = 75
	pqc05ExitRecordedWAL  = 76
)

func runPQC05SDKEnrollment(t *testing.T, firstKey string, phases ...string) {
	t.Helper()
	home := t.TempDir()
	program, err := os.Executable()
	require.NoError(t, err)
	for _, phase := range phases {
		if !t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, program, "-test.run=^TestPQC05SDKEnrollmentWorker$", "-test.v")
			cmd.Env = append(os.Environ(), "LQC_PQC05_SDK_HOME="+home, "LQC_PQC05_SDK_PHASE="+phase, "LQC_PQC05_SDK_FIRST_KEY="+firstKey)
			out, err := cmd.CombinedOutput()
			t.Logf("%s", out)
			switch phase {
			case "exit-before-commit", "retry-and-exit-after-commit", "commit-write-failure", "record-wal", "record-enrollment-wal", "rotation-write-failure", "rotation-retry-commit", "rotation-record-wal":
				want := map[string]int{
					"exit-before-commit":          pqc05ExitBeforeCommit,
					"retry-and-exit-after-commit": pqc05ExitAfterCommit,
					"commit-write-failure":        pqc05ExitWriteFailure,
					"record-wal":                  pqc05ExitRecordedWAL,
					"record-enrollment-wal":       pqc05ExitRecordedWAL,
					"rotation-write-failure":      pqc05ExitWriteFailure,
					"rotation-retry-commit":       pqc05ExitAfterCommit,
					"rotation-record-wal":         pqc05ExitRecordedWAL,
				}[phase]
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.Equal(t, want, exitErr.ExitCode())
			default:
				require.NoError(t, err)
			}
		}) {
			return
		}
	}
}

func TestPQC05SDKEnrollmentWorker(t *testing.T) {
	phase := os.Getenv("LQC_PQC05_SDK_PHASE")
	if phase == "" {
		t.Skip("run through a PQC-05 SDK integration test")
	}
	home := os.Getenv("LQC_PQC05_SDK_HOME")
	require.NotEmpty(t, home)
	if phase == "edit-wal" {
		editEnrollmentWAL(t, home, os.Getenv("LQC_PQC05_WAL_MUTATION"))
		return
	}
	logger := log.NewNopLogger()
	owner := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{0x62}, 32)}
	other := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{0x63}, 32)}
	address := sdk.AccAddress(owner.PubKey().Address())
	classical := secp.PrivKeyFromBytes(owner.Key)
	seed := sha256.Sum256([]byte("PQC-05 public TEST enrollment seed"))
	quantumPublic, quantumPrivate := mldsa65.NewKeyFromSeed(&seed)
	alternateSeed := sha256.Sum256([]byte("PQC-05 alternate public TEST enrollment seed"))
	alternatePublic, alternatePrivate := mldsa65.NewKeyFromSeed(&alternateSeed)
	validatorKey := cmted25519.GenPrivKeyFromSecret([]byte("PQC-05 public TEST validator seed"))
	validator := cmttypes.NewValidator(validatorKey.PubKey(), 1)
	validators := cmttypes.NewValidatorSet([]*cmttypes.Validator{validator})
	policy := qshield.TestGenesisPolicy{
		KeyVersion: 1, ClassicalPublicKey: classical.PubKey().SerializeCompressed(), QuantumPublicKey: quantumPublic.Bytes(),
	}
	genesisPath := filepath.Join(home, "app-state.json")
	if phase == "prepare" {
		plain, err := app.New(logger, dbm.NewMemDB(), t.TempDir())
		require.NoError(t, err)
		defer plain.Close()
		require.Nil(t, plain.SDK.MsgServiceRouter().Handler(&pqc05.MsgRegisterWalletKey{}))
		require.Nil(t, plain.SDK.MsgServiceRouter().Handler(&pqc05.MsgRotateWalletKey{}))
		require.Nil(t, plain.SDK.GRPCQueryRouter().Route("/lqc.pqc05.v1.Query/WalletKey"))
		recipient := sdk.AccAddress(bytes.Repeat([]byte{0x64}, 20))
		raw := qshieldGenesis(t, plain, validators, recipient, policy, owner, other)
		require.NoError(t, os.WriteFile(genesisPath, raw, 0o600))
		t.Log("ordinary app has no PQC-05 registration route")
		return
	}
	raw, err := os.ReadFile(genesisPath)
	require.NoError(t, err)
	switch phase {
	case "comet-index-archive":
		indexPath := filepath.Join(home, "data", "tx_index.db")
		archivePath := filepath.Join(home, "archived-tx_index.db")
		require.NoFileExists(t, archivePath)
		require.NoDirExists(t, archivePath)
		require.DirExists(t, indexPath)
		require.NoError(t, os.Rename(indexPath, archivePath))
		require.NoDirExists(t, indexPath)
		return
	case "comet-index-reindex", "comet-index-reindex-prefix", "comet-index-reindex-tail":
		reindexPQC05WalletCometGap(t, home, phase)
		return
	case "comet-index-rotation", "comet-index-unavailable", "comet-index-reopen",
		"comet-index-gap-commit", "comet-index-gap-check", "comet-index-gap-restored",
		"comet-index-empty", "comet-index-prefix-restored", "comet-index-rebuilt",
		"comet-index-resume-submit", "comet-index-resume-reopen":
		runPQC05WalletCometIndexedWorker(t, phase, home, raw, owner, quantumPrivate, alternatePrivate, validatorKey, policy)
		return
	}
	now := time.Unix(1_800_000_000, 0).UTC()
	params := cmttypes.DefaultConsensusParams().ToProto()
	init := &abci.RequestInitChain{ChainId: qshield.TestChainID, Time: now, InitialHeight: 1,
		AppStateBytes: raw, ConsensusParams: &params, Validators: cmttypes.TM2PB.ValidatorUpdates(validators)}
	genesis, err := qshield.TestGenesisCommitment(init)
	require.NoError(t, err)
	db, err := dbm.NewGoLevelDB("application", home, nil)
	require.NoError(t, err)
	var appDB dbm.DB = db
	var fault *enrollmentCommitFaultDB
	switch phase {
	case "commit-write-failure", "rotation-write-failure":
		fault = &enrollmentCommitFaultDB{DB: db, target: os.Getenv("LQC_PQC05_COMMIT_WRITE_FAULT")}
		appDB = fault
	case "record-wal", "record-enrollment-wal", "rotation-record-wal":
		height, target := int64(2), "root-metadata"
		switch phase {
		case "record-enrollment-wal":
			target = "enrollment-tree"
		case "rotation-record-wal":
			height, target = 3, os.Getenv("LQC_PQC05_ROTATION_WAL_TARGET")
		}
		fault = &enrollmentCommitFaultDB{DB: db}
		switch target {
		case "root-metadata":
			fault.captureMetadata = func(write func() error) error {
				return captureEnrollmentWALAppend(t, home, target, height, write)
			}
		case "enrollment-tree":
			fault.captureEnrollment = func(write func() error) error {
				if err := captureEnrollmentWALAppend(t, home, target, height, write); err != nil {
					return err
				}
				os.Exit(pqc05ExitRecordedWAL)
				return nil
			}
		default:
			t.Fatalf("unknown wallet WAL capture target %q", target)
		}
		appDB = fault
	}
	a, service, err := app.NewQShieldWalletEnrollmentTest(logger, appDB, home, qshield.TestConfig{
		GenesisCommitment: genesis, KeyVersion: policy.KeyVersion,
		ClassicalPublicKey: policy.ClassicalPublicKey, QuantumPublicKey: policy.QuantumPublicKey,
	})
	require.NoError(t, err)
	defer a.Close()
	request := pqc05.Enrollment{ChainID: qshield.TestEVMChainID, Genesis: genesis,
		Account: [20]byte(address), ExpiryHeight: 50, NewQuantumKey: [mldsa65.PublicKeySize]byte(quantumPublic.Bytes())}
	var heightCase enrollmentHeightCase
	if phase == "check-height-policy" || phase == "verify-height-policy" {
		name := os.Getenv("LQC_PQC05_ENROLLMENT_HEIGHT_CASE")
		var ok bool
		heightCase, ok = enrollmentHeightCases[name]
		require.True(t, ok, "unknown height boundary case %q", name)
		request.ExpiryHeight = heightCase.expiry
	}
	makeMessage := func(public *mldsa65.PublicKey, private *mldsa65.PrivateKey) *pqc05.MsgRegisterWalletKey {
		payload := request
		payload.NewQuantumKey = [mldsa65.PublicKeySize]byte(public.Bytes())
		body := payload.SigningBytes()
		digest := sha256.Sum256(body)
		quantumSignature := make([]byte, mldsa65.SignatureSize)
		require.NoError(t, mldsa65.SignTo(private, body, []byte(pqc05.MLDSAContext), false, quantumSignature))
		return &pqc05.MsgRegisterWalletKey{Submitter: address.String(), Sequence: payload.Sequence,
			ExpiryHeight: payload.ExpiryHeight, NewQuantumKey: public.Bytes(), ClassicalPublicKey: policy.ClassicalPublicKey,
			ClassicalSignature: ecdsa.Sign(classical, digest[:]).Serialize(), QuantumSignature: quantumSignature}
	}
	msg := makeMessage(quantumPublic, quantumPrivate)
	competitor := makeMessage(alternatePublic, alternatePrivate)
	if os.Getenv("LQC_PQC05_SDK_FIRST_KEY") == "alternate" {
		msg, competitor = competitor, msg
	}
	var lastTxResults []*abci.ExecTxResult
	type blockTx struct {
		raw     []byte
		failure string
	}
	finalize := func(height int64, transactions ...blockTx) []byte {
		t.Helper()
		var txs [][]byte
		for _, tx := range transactions {
			txs = append(txs, tx.raw)
		}
		hash := sha256.Sum256(binary.BigEndian.AppendUint64(nil, uint64(height)))
		resp, err := a.SDK.FinalizeBlock(&abci.RequestFinalizeBlock{
			Height: height, Time: now.Add(time.Duration(height) * time.Second), Hash: hash[:],
			ProposerAddress: validators.Validators[0].Address, Txs: txs,
		})
		require.NoError(t, err)
		require.Len(t, resp.TxResults, len(txs))
		lastTxResults = resp.TxResults
		for i, tx := range transactions {
			qshieldResult(t, resp.TxResults[i], tx.failure)
			t.Logf("height %d SDK transaction %d result code %d %s", height, i+1, resp.TxResults[i].Code, resp.TxResults[i].Log)
		}
		require.NotEmpty(t, resp.AppHash)
		return resp.AppHash
	}
	block := func(height int64, transactions ...blockTx) []byte {
		t.Helper()
		appHash := finalize(height, transactions...)
		_, err := a.SDK.Commit()
		require.NoError(t, err)
		require.Equal(t, appHash, a.SDK.LastCommitID().Hash)
		return appHash
	}
	assertCommitted := func(height int64, registered bool) {
		t.Helper()
		require.Equal(t, height, a.SDK.LastBlockHeight())
		ctx, err := a.SDK.CreateQueryContext(height, false)
		require.NoError(t, err)
		state, found, err := service.Enrollment(ctx, request.Account)
		require.NoError(t, err)
		require.Equal(t, registered, found)
		if registered {
			require.Equal(t, pqc05.AccountState{
				ChainID: request.ChainID, Genesis: request.Genesis, Address: request.Account,
				EnrollmentSequence: 1, KeyVersion: 1, QuantumKey: [mldsa65.PublicKeySize]byte(msg.NewQuantumKey),
			}, state)
			t.Logf("height %d committed key SHA-256 %x, registration sequence %d, version %d",
				height, sha256.Sum256(state.QuantumKey[:]), state.EnrollmentSequence, state.KeyVersion)
		}
	}
	txHashPath := filepath.Join(home, "first-tx-hash")
	switch phase {
	case "wallet-rotate", "verify-wallet-rotate", "compete-rotations", "verify-competing-rotations", "query-wallet-key", "reopen-wallet-key-query", "coherent-wallet-account", "rotation-write-failure", "rotation-retry-commit", "verify-rotation-retry", "rotation-record-wal", "rotation-expiry", "verify-rotation-expiry", "wallet-rotation-receipt":
		wallet, err := pqc05wallet.New()
		require.NoError(t, err)
		optionsAt := func(height int64) pqc05wallet.EnrollmentOptions {
			t.Helper()
			ctx, err := a.SDK.CreateQueryContext(height, false)
			require.NoError(t, err)
			account := a.SDK.AccountKeeper.GetAccount(ctx, address)
			return pqc05wallet.EnrollmentOptions{
				Genesis: genesis, ExpiryHeight: 50, AccountNumber: account.GetAccountNumber(),
				AccountSequence: account.GetSequence(), GasLimit: 500_000,
				Fee: sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000),
			}
		}
		assertRotationState := func(height int64, public *mldsa65.PublicKey, version, sequence uint64) {
			t.Helper()
			require.Equal(t, height, a.SDK.LastBlockHeight())
			ctx, err := a.SDK.CreateQueryContext(height, false)
			require.NoError(t, err)
			state, found, err := service.Enrollment(ctx, request.Account)
			require.NoError(t, err)
			require.True(t, found)
			require.Equal(t, pqc05.AccountState{
				ChainID: request.ChainID, Genesis: genesis, Address: request.Account,
				EnrollmentSequence: sequence, KeyVersion: version, QuantumKey: [mldsa65.PublicKeySize]byte(public.Bytes()),
			}, state)
			t.Logf("height %d key SHA-256 %x, version %d, registration sequence %d",
				height, sha256.Sum256(state.QuantumKey[:]), state.KeyVersion, state.EnrollmentSequence)
		}
		assertRotationEvent := func(result *abci.ExecTxResult, public *mldsa65.PublicKey, version, sequence uint64) {
			t.Helper()
			var events []abci.Event
			for _, event := range result.Events {
				if event.Type == pqc05.WalletKeyRotatedEventType {
					events = append(events, event)
				}
			}
			if public == nil {
				require.Empty(t, events, "no successful key rotation event expected")
				return
			}
			require.Len(t, events, 1)
			fingerprint := sha256.Sum256(public.Bytes())
			attributes := make(map[string]string, len(events[0].Attributes))
			for _, attr := range events[0].Attributes {
				require.NotContains(t, attributes, attr.Key)
				attributes[attr.Key] = attr.Value
			}
			require.Equal(t, map[string]string{
				"account":               address.String(),
				"key_version":           strconv.FormatUint(version, 10),
				"registration_sequence": strconv.FormatUint(sequence, 10),
				"public_key_sha256":     hex.EncodeToString(fingerprint[:]),
				"msg_index":             "0",
			}, attributes)
			t.Logf("rotation event matches committed key SHA-256 %x, version %d, registration sequence %d",
				fingerprint, version, sequence)
		}
		signRotation := func(opts pqc05wallet.EnrollmentOptions, old, next *mldsa65.PrivateKey, version, sequence uint64) []byte {
			t.Helper()
			raw, err := wallet.SignKeyRotation(context.Background(), owner, old, next, pqc05wallet.RotationOptions{
				EnrollmentOptions: opts, CurrentKeyVersion: version, RegistrationSequence: sequence,
			})
			require.NoError(t, err)
			return raw
		}
		if phase == "wallet-rotation-receipt" {
			_, err := a.SDK.InitChain(init)
			require.NoError(t, err)
			block(1)
			initial, err := wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, optionsAt(1))
			require.NoError(t, err)
			block(2, blockTx{raw: initial})
			thirdSeed := sha256.Sum256([]byte("PQC-05 third public TEST rotation seed"))
			thirdPublic, thirdPrivate := mldsa65.NewKeyFromSeed(&thirdSeed)
			opts := optionsAt(2)
			winner := signRotation(opts, quantumPrivate, alternatePrivate, 1, 1)
			opts.AccountSequence++
			loser := signRotation(opts, quantumPrivate, thirdPrivate, 1, 1)
			candidate := finalize(3, blockTx{raw: winner},
				blockTx{loser, "rotation key version or registration sequence unavailable"})
			winnerHash, loserHash := sha256.Sum256(winner), sha256.Sum256(loser)
			receipts := map[[32]byte]*rpctypes.ResultTx{
				winnerHash: {Hash: winnerHash[:], Height: 3, Tx: cmttypes.Tx(winner), TxResult: *lastTxResults[0]},
				loserHash:  {Hash: loserHash[:], Height: 3, Index: 1, Tx: cmttypes.Tx(loser), TxResult: *lastTxResults[1]},
			}
			mode := ""
			node := localCometWalletQuery{query: a.SDK.Query, lookup: func(hash []byte) (*rpctypes.ResultTx, error) {
				record, found := receipts[[32]byte(hash)]
				if !found {
					return nil, errors.New("rotation transaction is not indexed")
				}
				reply := *record
				switch mode {
				case "wrong-tx":
					reply.Tx = append([]byte(nil), record.Tx...)
					reply.Tx[0] ^= 1
				case "no-event":
					reply.TxResult.Events = nil
				case "wrong-event":
					reply.TxResult.Events = append([]abci.Event(nil), record.TxResult.Events...)
					for i := range reply.TxResult.Events {
						event := &reply.TxResult.Events[i]
						if event.Type == pqc05.WalletKeyRotatedEventType {
							event.Attributes = append([]abci.EventAttribute(nil), event.Attributes...)
							for j := range event.Attributes {
								if event.Attributes[j].Key == "key_version" {
									event.Attributes[j].Value = "99"
								}
							}
						}
					}
				case "duplicate-event":
					reply.TxResult.Events = append([]abci.Event(nil), record.TxResult.Events...)
					for _, event := range record.TxResult.Events {
						if event.Type == pqc05.WalletKeyRotatedEventType {
							reply.TxResult.Events = append(reply.TxResult.Events, event)
						}
					}
				}
				return &reply, nil
			}}
			conn := client.Context{}.WithCodec(a.SDK.AppCodec()).WithClient(node)
			_, err = pqc05wallet.ConfirmKeyRotation(context.Background(), conn, winner, genesis)
			require.Error(t, err, "a successful event without the commit must not confirm a rotation")
			t.Log("execution event before height 3 commit did not confirm rotation")

			_, err = a.SDK.Commit()
			require.NoError(t, err)
			require.Equal(t, candidate, a.SDK.LastCommitID().Hash)
			assertRotationState(3, alternatePublic, 2, 2)
			_, err = pqc05wallet.ConfirmKeyRotation(context.Background(), conn, loser, genesis)
			require.ErrorContains(t, err, "failed with code")
			for _, tc := range []struct{ mode, failure string }{
				{"wrong-tx", "does not match the signed transaction"},
				{"no-event", "does not match the signed request"},
				{"wrong-event", "does not match the signed request"},
				{"duplicate-event", "does not match the signed request"},
			} {
				mode = tc.mode
				_, err = pqc05wallet.ConfirmKeyRotation(context.Background(), conn, winner, genesis)
				require.ErrorContains(t, err, tc.failure)
			}
			mode = ""
			t.Log("failed transaction, mismatched transaction bytes and missing, wrong or duplicate events did not confirm rotation")

			// Change the live key again: the first receipt must read height 3.
			block(4, blockTx{raw: signRotation(optionsAt(3), alternatePrivate, thirdPrivate, 2, 2)})
			assertRotationState(4, thirdPublic, 3, 3)
			receipt, err := pqc05wallet.ConfirmKeyRotation(context.Background(), conn.WithHeight(4), winner, genesis)
			require.NoError(t, err)
			require.Equal(t, pqc05wallet.RotationReceipt{TxHash: winnerHash, WalletKeyState: pqc05wallet.WalletKeyState{
				Height: 3, Registered: true, PublicKey: [mldsa65.PublicKeySize]byte(alternatePublic.Bytes()),
				Version: 2, RegistrationSequence: 2,
			}}, receipt)
			t.Logf("confirmed rotation %x at height %d after the live key changed at height 4", receipt.TxHash, receipt.Height)
			return
		}
		if phase == "rotation-expiry" || phase == "verify-rotation-expiry" {
			const expiryHeight = 4
			height, err := strconv.ParseInt(os.Getenv("LQC_PQC05_ROTATION_EXPIRY_BLOCK"), 10, 64)
			require.NoError(t, err)
			require.Contains(t, []int64{3, 4, 5}, height)
			wantKey, wantCounter := quantumPublic, uint64(1)
			if height < expiryHeight {
				wantKey, wantCounter = alternatePublic, 2
			}
			hashPath := filepath.Join(home, "rotation-expiry-app-hash")
			if phase == "rotation-expiry" {
				_, err := a.SDK.InitChain(init)
				require.NoError(t, err)
				block(1)
				raw, err := wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, optionsAt(1))
				require.NoError(t, err)
				block(2, blockTx{raw: raw})
				assertRotationState(2, quantumPublic, 1, 1)

				opts := optionsAt(2)
				opts.ExpiryHeight = expiryHeight
				// Sign before expiry in all cases, then vary the height at
				// which the app itself executes the pre-signed transaction.
				tx := blockTx{raw: signRotation(opts, quantumPrivate, alternatePrivate, 1, 1)}
				if height >= expiryHeight {
					tx.failure = "wallet key rotation request expired"
				}
				for h := int64(3); h < height; h++ {
					block(h)
				}
				hash := block(height, tx)
				assertRotationState(height, wantKey, wantCounter, wantCounter)
				if height < expiryHeight {
					assertRotationEvent(lastTxResults[0], wantKey, wantCounter, wantCounter)
				} else {
					assertRotationEvent(lastTxResults[0], nil, 0, 0)
				}
				t.Logf("rotation signed at height 2 with expiry %d; executed at height %d; committed app hash %x",
					expiryHeight, height, hash)
				require.NoError(t, os.WriteFile(hashPath, hash, 0o600))
			} else {
				assertRotationState(height, wantKey, wantCounter, wantCounter)
				hash, err := os.ReadFile(hashPath)
				require.NoError(t, err)
				require.Equal(t, hash, a.SDK.LastCommitID().Hash)
				t.Logf("reopened rotation expiry test at height %d; app hash %x matches", height, hash)
			}
			return
		}
		if phase == "rotation-write-failure" || phase == "rotation-retry-commit" || phase == "verify-rotation-retry" || phase == "rotation-record-wal" {
			beforePath := filepath.Join(home, "before-rotation")
			candidatePath := filepath.Join(home, "candidate-rotation")
			txPath := filepath.Join(home, "rotation-tx")
			switch phase {
			case "rotation-write-failure", "rotation-record-wal":
				_, err := a.SDK.InitChain(init)
				require.NoError(t, err)
				block(1)
				raw, err := wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, optionsAt(1))
				require.NoError(t, err)
				before := block(2, blockTx{raw: raw})
				assertRotationState(2, quantumPublic, 1, 1)
				tx := signRotation(optionsAt(2), quantumPrivate, alternatePrivate, 1, 1)
				candidate := finalize(3, blockTx{raw: tx})
				require.NotEqual(t, before, candidate)
				require.NoError(t, os.WriteFile(beforePath, before, 0o600))
				require.NoError(t, os.WriteFile(candidatePath, candidate, 0o600))
				require.NoError(t, os.WriteFile(txPath, tx, 0o600))
				if phase == "rotation-record-wal" {
					fault.enrollmentKeyBytes = alternatePublic.Bytes()
					fault.armed.Store(true)
					_, err := a.SDK.Commit()
					require.NoError(t, err)
					require.True(t, fault.fired.Load())
					require.Positive(t, fault.enrollmentWrites.Load())
					require.Equal(t, candidate, a.SDK.LastCommitID().Hash)
					os.Exit(pqc05ExitRecordedWAL)
				}
				assertEnrollmentCommitWriteFault(t, fault, 3, a.SDK.Commit)
				os.Exit(pqc05ExitWriteFailure)
			case "rotation-retry-commit":
				assertRotationState(2, quantumPublic, 1, 1)
				before, err := os.ReadFile(beforePath)
				require.NoError(t, err)
				require.Equal(t, before, a.SDK.LastCommitID().Hash)
				require.Equal(t, uint64(1), optionsAt(2).AccountSequence)
				failedCommit, err := db.Get([]byte("s/3"))
				require.NoError(t, err)
				require.Nil(t, failedCommit)
				t.Logf("rotation restart at height 2; original key and SDK account sequence 1 retained; hash %x", before)
				raw, err := os.ReadFile(txPath)
				require.NoError(t, err)
				candidate, err := os.ReadFile(candidatePath)
				require.NoError(t, err)
				require.Equal(t, candidate, block(3, blockTx{raw: raw}))
				assertRotationState(3, alternatePublic, 2, 2)
				t.Logf("identical rotation transaction committed with app hash %x", candidate)
				os.Exit(pqc05ExitAfterCommit)
			case "verify-rotation-retry":
				assertRotationState(3, alternatePublic, 2, 2)
				candidate, err := os.ReadFile(candidatePath)
				require.NoError(t, err)
				require.Equal(t, candidate, a.SDK.LastCommitID().Hash)
				require.Equal(t, uint64(2), optionsAt(3).AccountSequence)
				thirdSeed := sha256.Sum256([]byte("PQC-05 third public TEST rotation seed"))
				_, third := mldsa65.NewKeyFromSeed(&thirdSeed)
				retired := signRotation(optionsAt(3), quantumPrivate, third, 2, 2)
				block(4, blockTx{retired, "invalid proof from the currently registered key"})
				assertRotationState(4, alternatePublic, 2, 2)
			}
			return
		}
		if phase == "coherent-wallet-account" {
			_, err := a.SDK.InitChain(init)
			require.NoError(t, err)
			block(1)
			raw, err := wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, optionsAt(1))
			require.NoError(t, err)
			block(2, blockTx{raw: raw})
			assertRotationState(2, quantumPublic, 1, 1)
			repeat, err := wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, optionsAt(2))
			require.NoError(t, err)
			const accountInfoPath = "/cosmos.auth.v1beta1.Query/AccountInfo"
			opts := pqc05wallet.CommittedRotationOptions{
				Genesis: genesis, ExpiryHeight: 50, GasLimit: 500_000,
				Fee: sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000), MinimumHeight: 2,
			}
			advanced := false
			var queriedAccountHeight int64
			conn := client.Context{}.WithCodec(a.SDK.AppCodec()).WithClient(localCometWalletQuery{
				query: func(ctx context.Context, req *abci.RequestQuery) (*abci.ResponseQuery, error) {
					if req.Path == accountInfoPath {
						queriedAccountHeight = req.Height
						require.Equal(t, int64(3), a.SDK.LastBlockHeight())
						return a.SDK.Query(ctx, req)
					}
					reply, err := a.SDK.Query(ctx, req)
					require.NoError(t, err)
					require.Zero(t, reply.Code)
					require.False(t, advanced)
					advanced = true
					block(3, blockTx{repeat, "account already enrolled or enrollment sequence unavailable"})
					return reply, nil
				},
			})
			snapshotTx, err := wallet.SignKeyRotationAtCommit(context.Background(), conn, owner, quantumPrivate, alternatePrivate, opts)
			require.NoError(t, err)
			require.True(t, advanced)
			require.Equal(t, int64(2), queriedAccountHeight)
			require.Equal(t, uint64(2), optionsAt(3).AccountSequence)
			var envelope sdktx.TxRaw
			require.NoError(t, envelope.Unmarshal(snapshotTx))
			var auth sdktx.AuthInfo
			require.NoError(t, auth.Unmarshal(envelope.AuthInfoBytes))
			require.Len(t, auth.SignerInfos, 1)
			require.Equal(t, optionsAt(2).AccountSequence, auth.SignerInfos[0].Sequence)
			t.Logf("tip advanced to height 3 with sequence 2; signed snapshot uses height %d and SDK sequence %d",
				queriedAccountHeight, auth.SignerInfos[0].Sequence)

			// Simulate an endpoint ignoring the pinned account height.
			wrongHeight := client.Context{}.WithCodec(a.SDK.AppCodec()).WithClient(localCometWalletQuery{
				query: func(ctx context.Context, req *abci.RequestQuery) (*abci.ResponseQuery, error) {
					if req.Path == accountInfoPath {
						req.Height = 2
					}
					return a.SDK.Query(ctx, req)
				},
			})
			rejected, err := wallet.SignKeyRotationAtCommit(context.Background(), wrongHeight, owner, quantumPrivate, alternatePrivate, opts)
			require.ErrorContains(t, err, "not from the wallet key query height")
			require.Empty(t, rejected)
			t.Log("mismatched account response height produced no signed transaction")
			block(4, blockTx{snapshotTx, "account sequence mismatch"})
			assertRotationState(4, quantumPublic, 1, 1)

			latest := client.Context{}.WithCodec(a.SDK.AppCodec()).WithClient(localCometWalletQuery{query: a.SDK.Query})
			raw, err = wallet.SignKeyRotationAtCommit(context.Background(), latest, owner, quantumPrivate, alternatePrivate, opts)
			require.NoError(t, err)
			block(5, blockTx{raw: raw})
			assertRotationState(5, alternatePublic, 2, 2)
			return
		}
		if phase == "query-wallet-key" || phase == "reopen-wallet-key-query" {
			conn := client.Context{}.WithCodec(a.SDK.AppCodec()).WithClient(localCometWalletQuery{query: a.SDK.Query})
			query := func(height int64, account sdk.AccAddress, pinnedGenesis [32]byte) (pqc05wallet.WalletKeyState, error) {
				return pqc05wallet.QueryWalletKey(context.Background(), conn.WithHeight(height), account, pinnedGenesis)
			}
			assertQuery := func(height int64, public *mldsa65.PublicKey, version uint64) {
				t.Helper()
				state, err := query(height, address, genesis)
				require.NoError(t, err)
				want := pqc05wallet.WalletKeyState{Height: height, Registered: true,
					PublicKey: [mldsa65.PublicKeySize]byte(public.Bytes()), Version: version, RegistrationSequence: version}
				require.Equal(t, want, state)
				t.Logf("wallet query height %d returned key SHA-256 %x, key version %d, sequence %d",
					state.Height, sha256.Sum256(state.PublicKey[:]), state.Version, state.RegistrationSequence)
			}
			if phase == "query-wallet-key" {
				_, err := a.SDK.InitChain(init)
				require.NoError(t, err)
				block(1)
				state, err := query(1, address, genesis)
				require.NoError(t, err)
				require.Equal(t, pqc05wallet.WalletKeyState{Height: 1}, state)
				t.Log("wallet query at height 1 returned unregistered with no key or counters")
				unsigned, err := wallet.SignKeyRotationFromQuery(context.Background(), conn, owner,
					quantumPrivate, alternatePrivate, optionsAt(1), 1)
				require.ErrorContains(t, err, "no registered key to rotate")
				require.Empty(t, unsigned)

				raw, err := wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, optionsAt(1))
				require.NoError(t, err)
				block(2, blockTx{raw: raw})
				assertQuery(2, quantumPublic, 1)
				latest, err := query(0, address, genesis)
				require.NoError(t, err)
				require.Equal(t, int64(2), latest.Height)
				raw, err = wallet.SignKeyRotationFromQuery(context.Background(), conn, owner,
					quantumPrivate, alternatePrivate, optionsAt(2), 2)
				require.NoError(t, err)
				hash := block(3, blockTx{raw: raw})
				assertQuery(3, alternatePublic, 2)
				require.NoError(t, os.WriteFile(filepath.Join(home, "wallet-query-app-hash"), hash, 0o600))
			} else {
				hash, err := os.ReadFile(filepath.Join(home, "wallet-query-app-hash"))
				require.NoError(t, err)
				require.Equal(t, hash, a.SDK.LastCommitID().Hash)
				assertQuery(2, quantumPublic, 1)
				assertQuery(3, alternatePublic, 2)
				latest, err := query(0, address, genesis)
				require.NoError(t, err)
				require.Equal(t, int64(3), latest.Height)
				require.Equal(t, uint64(2), latest.Version)
				state, err := query(3, sdk.AccAddress(other.PubKey().Address()), genesis)
				require.NoError(t, err)
				require.Equal(t, pqc05wallet.WalletKeyState{Height: 3}, state)
				foreignGenesis := genesis
				foreignGenesis[0] ^= 1
				_, err = query(3, address, foreignGenesis)
				require.ErrorContains(t, err, "expected TEST scope")
				_, err = query(4, address, genesis)
				require.Error(t, err)
				t.Log("separate account remained unregistered; foreign genesis and future height queries rejected")
				thirdSeed := sha256.Sum256([]byte("PQC-05 third public TEST rotation seed"))
				thirdPublic, thirdPrivate := mldsa65.NewKeyFromSeed(&thirdSeed)
				opts := optionsAt(3)
				unsigned, err := wallet.SignKeyRotationFromQuery(context.Background(), conn, owner,
					quantumPrivate, thirdPrivate, opts, 3)
				require.ErrorContains(t, err, "local current key does not match")
				require.Empty(t, unsigned, "a retired key must produce no signed transaction")
				unsigned, err = wallet.SignKeyRotationFromQuery(context.Background(), conn.WithHeight(2), owner,
					quantumPrivate, thirdPrivate, opts, 3)
				require.ErrorContains(t, err, "predates the minimum trusted height")
				require.Empty(t, unsigned, "historical state must produce no signed transaction")
				expired := opts
				expired.ExpiryHeight = 3
				unsigned, err = wallet.SignKeyRotationFromQuery(context.Background(), conn, owner,
					alternatePrivate, thirdPrivate, expired, 3)
				require.ErrorContains(t, err, "expired at the queried height")
				require.Empty(t, unsigned)
				t.Log("rotation SDK produced no transaction for retired key, stale query height or expired request")

				raw, err := wallet.SignKeyRotationFromQuery(context.Background(), conn, owner,
					alternatePrivate, thirdPrivate, opts, 3)
				require.NoError(t, err)
				block(4, blockTx{raw: raw})
				assertQuery(4, thirdPublic, 3)

			}
			return
		}
		commitHashPath := filepath.Join(home, "rotation-app-hash")
		if phase == "wallet-rotate" || phase == "compete-rotations" {
			_, err := a.SDK.InitChain(init)
			require.NoError(t, err)
			block(1)
			raw, err := wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, optionsAt(1))
			require.NoError(t, err)
			block(2, blockTx{raw: raw})
			assertRotationState(2, quantumPublic, 1, 1)
		}
		if phase == "compete-rotations" || phase == "verify-competing-rotations" {
			thirdSeed := sha256.Sum256([]byte("PQC-05 third public TEST rotation seed"))
			thirdPublic, thirdPrivate := mldsa65.NewKeyFromSeed(&thirdSeed)
			firstPublic, firstPrivate, secondPrivate := alternatePublic, alternatePrivate, thirdPrivate
			if os.Getenv("LQC_PQC05_ROTATION_FIRST_KEY") == "third" {
				firstPublic, firstPrivate, secondPrivate = thirdPublic, thirdPrivate, alternatePrivate
			}

			const stale = "rotation key version or registration sequence unavailable"
			if phase == "compete-rotations" {
				opts := optionsAt(2)
				first := signRotation(opts, quantumPrivate, firstPrivate, 1, 1)
				opts.AccountSequence++
				second := signRotation(opts, quantumPrivate, secondPrivate, 1, 1)
				commitHash := block(3, blockTx{raw: first}, blockTx{second, stale})
				assertRotationState(3, firstPublic, 2, 2)
				assertRotationEvent(lastTxResults[0], firstPublic, 2, 2)
				assertRotationEvent(lastTxResults[1], nil, 0, 0)
				t.Log("successful rotation event only on the winning transaction")
				require.NoError(t, os.WriteFile(commitHashPath, commitHash, 0o600))
			} else {
				assertRotationState(3, firstPublic, 2, 2)
				hash, err := os.ReadFile(commitHashPath)
				require.NoError(t, err)
				require.Equal(t, hash, a.SDK.LastCommitID().Hash)
				t.Logf("reopened competing rotations at height 3; app hash %x matches", hash)
				opts := optionsAt(3)
				// Both requests have valid key proofs and fresh SDK account sequences.
				// In each, only one of the two key-state counters is stale.
				oldVersion := signRotation(opts, firstPrivate, secondPrivate, 1, 2)
				opts.AccountSequence++
				oldSequence := signRotation(opts, firstPrivate, secondPrivate, 2, 1)
				block(4, blockTx{oldVersion, stale}, blockTx{oldSequence, stale})
				assertRotationState(4, firstPublic, 2, 2)
				for _, result := range lastTxResults {
					assertRotationEvent(result, nil, 0, 0)
				}
			}
			return
		}
		if phase == "wallet-rotate" {
			raw := signRotation(optionsAt(2), quantumPrivate, alternatePrivate, 1, 1)
			tx, err := a.SDK.GetTxConfig().TxDecoder()(raw)
			require.NoError(t, err)
			require.Len(t, tx.GetMsgs(), 1)
			rotate, ok := tx.GetMsgs()[0].(*pqc05.MsgRotateWalletKey)
			require.True(t, ok)
			withoutCurrent, withoutNew := *rotate, *rotate
			withoutCurrent.CurrentQuantumSignature = nil
			withoutNew.NewQuantumSignature = nil
			block(3, blockTx{qshieldSignedSDKTx(t, a, owner, &withoutCurrent), "invalid proof from the currently registered key"})
			assertRotationState(3, quantumPublic, 1, 1)
			block(4, blockTx{qshieldSignedSDKTx(t, a, owner, &withoutNew), "invalid proof of possession of the replacement key"})
			assertRotationState(4, quantumPublic, 1, 1)

			commitHash := block(5, blockTx{raw: signRotation(optionsAt(4), quantumPrivate, alternatePrivate, 1, 1)})
			assertRotationState(5, alternatePublic, 2, 2)
			require.NoError(t, os.WriteFile(commitHashPath, commitHash, 0o600))
		} else {
			assertRotationState(5, alternatePublic, 2, 2)
			hash, err := os.ReadFile(commitHashPath)
			require.NoError(t, err)
			require.Equal(t, hash, a.SDK.LastCommitID().Hash)
			t.Logf("reopened rotation commit at height 5; app hash %x matches", hash)

			thirdSeed := sha256.Sum256([]byte("PQC-05 third public TEST rotation seed"))
			thirdPublic, thirdPrivate := mldsa65.NewKeyFromSeed(&thirdSeed)
			// Use the current version and sequence, but sign with the retired key.
			retired := signRotation(optionsAt(5), quantumPrivate, thirdPrivate, 2, 2)
			block(6, blockTx{retired, "invalid proof from the currently registered key"})
			assertRotationState(6, alternatePublic, 2, 2)
			block(7, blockTx{raw: signRotation(optionsAt(6), alternatePrivate, thirdPrivate, 2, 2)})
			assertRotationState(7, thirdPublic, 3, 3)
		}
	case "wallet-sdk-submit":
		_, err := a.SDK.InitChain(init)
		require.NoError(t, err)
		block(1)
		wallet, err := pqc05wallet.New()
		require.NoError(t, err)
		signTransaction := func(height int64) []byte {
			t.Helper()
			ctx, err := a.SDK.CreateQueryContext(height, false)
			require.NoError(t, err)
			account := a.SDK.AccountKeeper.GetAccount(ctx, address)
			raw, err := wallet.SignInitialEnrollment(context.Background(), owner, quantumPrivate, pqc05wallet.EnrollmentOptions{
				Genesis: genesis, ExpiryHeight: request.ExpiryHeight, AccountNumber: account.GetAccountNumber(),
				AccountSequence: account.GetSequence(), GasLimit: 500_000,
				Fee: sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000),
			})
			require.NoError(t, err)
			return raw
		}
		signed := signTransaction(1)
		var outer sdktx.TxRaw
		require.NoError(t, outer.Unmarshal(signed))
		var body sdktx.TxBody
		require.NoError(t, body.Unmarshal(outer.BodyBytes))
		require.Len(t, body.Messages, 1)
		var altered pqc05.MsgRegisterWalletKey
		require.NoError(t, altered.Unmarshal(body.Messages[0].Value))
		require.Equal(t, request.ExpiryHeight, altered.ExpiryHeight)
		altered.ExpiryHeight++
		body.Messages[0].Value, err = altered.Marshal()
		require.NoError(t, err)
		outer.BodyBytes, err = body.Marshal()
		require.NoError(t, err)
		changed, err := outer.Marshal()
		require.NoError(t, err)
		block(2, blockTx{changed, "signature verification failed"})
		assertCommitted(2, false)

		// Give the edited request a new valid SDK envelope while preserving
		// the original enrollment proofs from the wallet SDK.
		block(3, blockTx{qshieldSignedSDKTx(t, a, owner, &altered), "invalid classical enrollment signature"})
		assertCommitted(3, false)

		altered.ExpiryHeight--
		altered.QuantumSignature[0] ^= 1
		block(4, blockTx{qshieldSignedSDKTx(t, a, owner, &altered), "no valid proof of possession of the new key"})
		assertCommitted(4, false)

		unchanged := signTransaction(4)
		commitHash := block(5, blockTx{raw: unchanged})
		assertCommitted(5, true)
		require.NoError(t, os.WriteFile(filepath.Join(home, "wallet-sdk-app-hash"), commitHash, 0o600))
	case "verify-wallet-sdk":
		assertCommitted(5, true)
		commitHash, err := os.ReadFile(filepath.Join(home, "wallet-sdk-app-hash"))
		require.NoError(t, err)
		require.Equal(t, commitHash, a.SDK.LastCommitID().Hash)
		t.Logf("reopened wallet SDK registration at height 5; app hash %x matches", commitHash)
	case "check-height-policy":
		_, err := a.SDK.InitChain(init)
		require.NoError(t, err)
		for h := int64(1); h < heightCase.height; h++ {
			block(h)
		}
		assertCommitted(heightCase.height-1, false)
		tx := blockTx{raw: qshieldSignedSDKTx(t, a, owner, msg)}
		if !heightCase.accepted {
			tx.failure = "enrollment window or request expired"
		}
		commitHash := block(heightCase.height, tx)
		assertCommitted(heightCase.height, heightCase.accepted)
		t.Logf("signed expiry %d; block %d; registered %t; committed app hash %x",
			heightCase.expiry, heightCase.height, heightCase.accepted, commitHash)
		require.NoError(t, os.WriteFile(filepath.Join(home, "height-policy-app-hash"), commitHash, 0o600))
	case "verify-height-policy":
		assertCommitted(heightCase.height, heightCase.accepted)
		commitHash, err := os.ReadFile(filepath.Join(home, "height-policy-app-hash"))
		require.NoError(t, err)
		require.Equal(t, commitHash, a.SDK.LastCommitID().Hash)
		t.Logf("reopened height %d; registered %t; app hash %x matches",
			heightCase.height, heightCase.accepted, commitHash)
	case "enroll":
		_, err := a.SDK.InitChain(init)
		require.NoError(t, err)
		block(1)
		assertCommitted(1, false)
		block(2, blockTx{qshieldSignedSDKTx(t, a, other, msg), "pubKey does not match signer address"})
		assertCommitted(2, false)
		invalid := *msg
		invalid.QuantumSignature = nil
		block(3, blockTx{qshieldSignedSDKTx(t, a, owner, &invalid), "both enrollment proofs are required"})
		assertCommitted(3, false)
		tx := qshieldSignedSDKTx(t, a, owner, msg)
		block(4, blockTx{raw: tx})
		assertCommitted(4, true)
		hash := sha256.Sum256(tx)
		require.NoError(t, os.WriteFile(txHashPath, hash[:], 0o600))
	case "restart":
		assertCommitted(4, true)
		firstHash, err := os.ReadFile(txHashPath)
		require.NoError(t, err)
		tx := qshieldSignedSDKTx(t, a, owner, msg)
		hash := sha256.Sum256(tx)
		require.NotEqual(t, firstHash, hash[:], "retry must be a newly signed SDK transaction")
		block(5, blockTx{tx, "account already enrolled or enrollment sequence unavailable"})
		assertCommitted(5, true)
	case "verify-restart":
		assertCommitted(5, true)
	case "compete":
		_, err := a.SDK.InitChain(init)
		require.NoError(t, err)
		block(1)
		assertCommitted(1, false)
		require.Equal(t, uint64(0), msg.Sequence)
		require.Equal(t, msg.Sequence, competitor.Sequence)
		require.NotEqual(t, msg.NewQuantumKey, competitor.NewQuantumKey)
		first := qshieldSignedSDKTxAtOffset(t, a, owner, msg, 0)
		second := qshieldSignedSDKTxAtOffset(t, a, owner, competitor, 1)
		appHash := block(2, blockTx{raw: first},
			blockTx{second, "account already enrolled or enrollment sequence unavailable"})
		assertCommitted(2, true)
		ctx, err := a.SDK.CreateQueryContext(2, false)
		require.NoError(t, err)
		require.Equal(t, uint64(2), a.SDK.AccountKeeper.GetAccount(ctx, address).GetSequence())
		t.Logf("SDK account sequence 2, committed app hash %x", appHash)
		require.NoError(t, os.WriteFile(filepath.Join(home, "app-hash"), appHash, 0o600))
	case "verify-competition":
		assertCommitted(2, true)
		appHash, err := os.ReadFile(filepath.Join(home, "app-hash"))
		require.NoError(t, err)
		require.Equal(t, appHash, a.SDK.LastCommitID().Hash)
		t.Logf("reopened app hash %x matches the winning registration commit", appHash)
	case "exit-before-commit", "commit-write-failure", "record-wal", "record-enrollment-wal":
		_, err := a.SDK.InitChain(init)
		require.NoError(t, err)
		before := block(1)
		assertCommitted(1, false)
		tx := qshieldSignedSDKTx(t, a, owner, msg)
		candidate := finalize(2, blockTx{raw: tx})
		require.NotEqual(t, before, candidate)
		require.Equal(t, int64(1), a.SDK.LastBlockHeight())
		require.Equal(t, before, a.SDK.LastCommitID().Hash)
		require.NoError(t, os.WriteFile(filepath.Join(home, "before-commit-hash"), before, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(home, "candidate-hash"), candidate, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(home, "registration-tx"), tx, 0o600))
		if phase == "record-enrollment-wal" {
			fault.enrollmentKeyBytes = msg.NewQuantumKey
			fault.armed.Store(true)
			_, err := a.SDK.Commit()
			require.NoError(t, err)
			t.Fatal("Commit returned before test captured the enrollment WAL batch")
		}
		if phase == "record-wal" {
			fault.armed.Store(true)
			_, err := a.SDK.Commit()
			require.NoError(t, err)
			require.True(t, fault.fired.Load())
			require.Positive(t, fault.enrollmentWrites.Load())
			require.Equal(t, candidate, a.SDK.LastCommitID().Hash)
			os.Exit(pqc05ExitRecordedWAL)
		}
		if fault != nil {
			assertEnrollmentCommitWriteFault(t, fault, 2, a.SDK.Commit)
			os.Exit(pqc05ExitWriteFailure)
		}
		t.Logf("height 2 executed successfully, candidate app hash %x; exiting before Commit at height 1, app hash %x", candidate, before)
		os.Exit(pqc05ExitBeforeCommit)
	case "retry-and-exit-after-commit":
		assertCommitted(1, false)
		failedCommitInfo, err := db.Get([]byte("s/2"))
		require.NoError(t, err)
		require.Nil(t, failedCommitInfo, "failed height must have no root commit record")
		before, err := os.ReadFile(filepath.Join(home, "before-commit-hash"))
		require.NoError(t, err)
		require.Equal(t, before, a.SDK.LastCommitID().Hash)
		ctx, err := a.SDK.CreateQueryContext(1, false)
		require.NoError(t, err)
		require.Equal(t, uint64(0), a.SDK.AccountKeeper.GetAccount(ctx, address).GetSequence())
		t.Logf("restart preserved height 1, app hash %x, SDK account sequence 0 and no registration", before)
		tx, err := os.ReadFile(filepath.Join(home, "registration-tx"))
		require.NoError(t, err)
		candidate, err := os.ReadFile(filepath.Join(home, "candidate-hash"))
		require.NoError(t, err)
		require.Equal(t, candidate, block(2, blockTx{raw: tx}))
		assertCommitted(2, true)
		t.Logf("identical transaction bytes committed at height 2 with app hash %x; exiting without closing the app", candidate)
		os.Exit(pqc05ExitAfterCommit)
	case "verify-retry":
		assertCommitted(2, true)
		candidate, err := os.ReadFile(filepath.Join(home, "candidate-hash"))
		require.NoError(t, err)
		require.Equal(t, candidate, a.SDK.LastCommitID().Hash)
		ctx, err := a.SDK.CreateQueryContext(2, false)
		require.NoError(t, err)
		require.Equal(t, uint64(1), a.SDK.AccountKeeper.GetAccount(ctx, address).GetSequence())
		t.Logf("restart preserved committed app hash %x and SDK account sequence 1", candidate)
		block(3, blockTx{qshieldSignedSDKTx(t, a, owner, msg), "account already enrolled or enrollment sequence unavailable"})
		assertCommitted(3, true)
	default:
		t.Fatalf("unknown phase %q", phase)
	}
}
