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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	sdkmath "cosmossdk.io/math"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	clienttx "github.com/cosmos/cosmos-sdk/client/tx"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sim "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	secp "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/genesis"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

func TestQShieldWithdrawalThroughLQCTestBlock(t *testing.T) {
	home := t.TempDir()
	for _, phase := range []string{"prepare", "wrong-genesis", "settle", "wrong-policy", "no-commit", "retry"} {
		if !t.Run(phase, func(t *testing.T) { runQShieldWorker(t, home, phase) }) {
			return
		}
	}
}

func runQShieldWorker(t *testing.T, home, phase string, extraEnv ...string) {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "-test.run=^TestQShieldWithdrawalWorker$", "-test.v")
	cmd.Env = append(os.Environ(), "LQC_QSHIELD_TEST_HOME="+home, "LQC_QSHIELD_TEST_PHASE="+phase)
	cmd.Env = append(cmd.Env, extraEnv...)
	output, err := cmd.CombinedOutput()
	t.Logf("%s", output)
	if phase == "no-commit" {
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 77 || !bytes.Contains(output, []byte("QSHIELD_FINALIZED_WITHOUT_COMMIT")) {
			t.Fatalf("expected deliberate process exit before Commit, got %v", err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
}

func TestQShieldFourReplicaReplay(t *testing.T) {
	root := t.TempDir()
	genesisEnv := "LQC_QSHIELD_REPLAY=1"
	runQShieldWorker(t, root, "prepare", genesisEnv)
	genesisBytes, err := os.ReadFile(filepath.Join(root, "test-app-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reference []byte
	for i, workers := range []int{1, 2, 4, 8} {
		home := t.TempDir()
		if err := os.WriteFile(filepath.Join(home, "test-app-state.json"), genesisBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		env := []string{genesisEnv, "GOMAXPROCS=" + strconv.Itoa(workers)}
		for _, phase := range []string{"settle", "no-commit", "retry"} {
			runQShieldWorker(t, home, phase, env...)
		}
		trace, err := os.ReadFile(filepath.Join(home, "block-trace.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		lines := bytes.Split(bytes.TrimSpace(trace), []byte{'\n'})
		if len(lines) != 7 {
			t.Fatalf("replica %d incomplete trace: %s", i+1, trace)
		}
		var interrupted, recovered qshieldBlockTrace
		if err := json.Unmarshal(lines[5], &interrupted); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(lines[6], &recovered); err != nil {
			t.Fatal(err)
		}
		if interrupted.Height != 6 || recovered.Height != 6 || interrupted.Commit || !recovered.Commit ||
			interrupted.AppHash != recovered.AppHash || interrupted.ResultsHash != recovered.ResultsHash ||
			!slices.Equal(interrupted.TxHashes, recovered.TxHashes) {
			t.Fatalf("replica %d changed block on retry: interrupted=%+v recovered=%+v", i+1, interrupted, recovered)
		}
		if i == 0 {
			reference = trace
			t.Logf("reference blocks (height, Commit, ABCI tx results and hashes):\n%s", trace)
		} else if !bytes.Equal(reference, trace) {
			t.Fatalf("replica %d (GOMAXPROCS=%d) diverged:\nwant:\n%sgot:\n%s", i+1, workers, reference, trace)
		}
		t.Logf("replica %d GOMAXPROCS=%d identical trace sha256=%x", i+1, workers, sha256.Sum256(trace))
	}
}

type qshieldBlockTrace struct {
	Height      int64    `json:"height"`
	AppHash     string   `json:"app_hash"`
	Commit      bool     `json:"commit"`
	TxHashes    []string `json:"tx_hashes"`
	ResultCodes []uint32 `json:"result_codes"`
	ResultsHash string   `json:"results_hash"`
}

func appendQShieldBlockTrace(t *testing.T, home string, trace qshieldBlockTrace) {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(home, "block-trace.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(file).Encode(trace); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestQShieldWithdrawalWorker(t *testing.T) {
	home, phase := os.Getenv("LQC_QSHIELD_TEST_HOME"), os.Getenv("LQC_QSHIELD_TEST_PHASE")
	if home == "" || phase == "" {
		t.Skip("restart worker")
	}
	logger := log.NewNopLogger()
	// Fixed public fixture seeds are isolated from every operational network.
	first := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{0x11}, 32)}
	second := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{0x22}, 32)}
	replay := os.Getenv("LQC_QSHIELD_REPLAY") == "1"
	validatorCount := 1
	if replay {
		validatorCount = 4
	}
	validators := make([]*cmttypes.Validator, validatorCount)
	for i := range validators {
		seed := []byte(fmt.Sprintf("isolated QShield TEST validator %d", i))
		validators[i] = cmttypes.NewValidator(cmted25519.GenPrivKeyFromSecret(seed).PubKey(), 1)
	}
	validatorSet := cmttypes.NewValidatorSet(validators)
	receiver := sdk.AccAddress(bytes.Repeat([]byte{0x34}, 20))
	classical := secp.PrivKeyFromBytes(bytes.Repeat([]byte{0x55}, 32))
	seed := sha256.Sum256([]byte("isolated QShield ML-DSA TEST fixture"))
	public, quantum := mldsa65.NewKeyFromSeed(&seed)
	genesisPolicy := qshield.TestGenesisPolicy{KeyVersion: 1, ClassicalPublicKey: classical.PubKey().SerializeCompressed(), QuantumPublicKey: public.Bytes()}
	genesisPath := filepath.Join(home, "test-app-state.json")
	if phase == "prepare" {
		plain, err := app.New(logger, dbm.NewMemDB(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer plain.Close()
		if plain.SDK.MsgServiceRouter().Handler(&qshield.MsgWithdraw{}) != nil {
			t.Fatal("ordinary TEST app unexpectedly exposes QShield")
		}
		appState := qshieldGenesis(t, plain, validatorSet, receiver, genesisPolicy, first, second)
		if err := os.WriteFile(genesisPath, appState, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	appState, err := os.ReadFile(genesisPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0).UTC()
	params := cmttypes.DefaultConsensusParams().ToProto()
	initRequest := &abci.RequestInitChain{
		ChainId: qshield.TestChainID, Time: now, InitialHeight: 1,
		AppStateBytes: appState, ConsensusParams: &params,
		Validators: cmttypes.TM2PB.ValidatorUpdates(validatorSet),
	}
	commitment, err := qshield.TestGenesisCommitment(initRequest)
	if err != nil {
		t.Fatal(err)
	}
	policy := qshield.TestConfig{
		GenesisCommitment:  commitment,
		KeyVersion:         genesisPolicy.KeyVersion,
		ClassicalPublicKey: genesisPolicy.ClassicalPublicKey,
		QuantumPublicKey:   genesisPolicy.QuantumPublicKey,
	}

	open := func(settings qshield.TestConfig) (*app.App, error) {
		db, err := dbm.NewGoLevelDB("application", home, nil)
		if err != nil {
			return nil, err
		}
		a, err := app.NewQShieldTest(logger, db, home, settings)
		if err != nil {
			_ = db.Close()
		}
		return a, err
	}
	if phase == "wrong-genesis" {
		isolated, err := app.NewQShieldTest(logger, dbm.NewMemDB(), t.TempDir(), policy)
		if err != nil {
			t.Fatal(err)
		}
		defer isolated.Close()
		other := *initRequest
		other.Time = other.Time.Add(time.Second)
		if _, err := isolated.SDK.InitChain(&other); err == nil ||
			!strings.Contains(err.Error(), "QShield TEST policy does not match the genesis commitment") {
			t.Fatalf("expected distinct genesis rejection, got %v", err)
		}
		t.Log("changed consensus genesis time rejected before initialization")
		return
	}
	if phase == "wrong-policy" {
		mismatch := policy
		mismatch.KeyVersion++
		other, err := open(mismatch)
		if err == nil {
			_ = other.Close()
			t.Fatal("reopened committed QShield database with a different policy")
		}
		if !strings.Contains(err.Error(), "QShield TEST policy does not match persisted state") {
			t.Fatal(err)
		}
		t.Log("policy mismatch rejected on reopen")
		return
	}
	a, err := open(policy)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.SDK.MsgServiceRouter().Handler(&qshield.MsgWithdraw{}) == nil {
		t.Fatal("route not registered")
	}
	makeProof := func(amount int64, nonce uint64) (*qshield.MsgWithdraw, qshield.Withdrawal) {
		t.Helper()
		var encoded [32]byte
		binary.BigEndian.PutUint64(encoded[24:], uint64(amount))
		request := qshield.Withdrawal{
			Scope:      qshield.WithdrawalScope{EVMChainID: qshield.TestEVMChainID, Genesis: policy.GenesisCommitment, Vault: [20]byte(qshield.TestVaultAddress())},
			KeyVersion: policy.KeyVersion, AssetID: qshield.BankAssetID(qshield.TestDenom),
			Recipient: [20]byte(receiver), Amount: encoded, Nonce: nonce, ExpiresAt: uint64(now.Add(time.Hour).Unix()),
		}
		body := request.SigningBytes()
		hashed := sha256.Sum256(body)
		signature := make([]byte, mldsa65.SignatureSize)
		if err := mldsa65.SignTo(quantum, body, []byte(qshield.WithdrawalMLDSAContext), !replay, signature); err != nil {
			t.Fatal(err)
		}
		return &qshield.MsgWithdraw{
			Recipient: receiver, Amount: encoded[:], Nonce: nonce, ExpiresAt: request.ExpiresAt,
			KeyVersion: request.KeyVersion, EcdsaSignature: ecdsa.Sign(classical, hashed[:]).Serialize(), MldsaSignature: signature,
		}, request
	}
	var trace qshieldBlockTrace
	finalize := func(height int64, txs ...[]byte) []*abci.ExecTxResult {
		t.Helper()
		hash := sha256.Sum256(binary.BigEndian.AppendUint64(nil, uint64(height)))
		resp, err := a.SDK.FinalizeBlock(&abci.RequestFinalizeBlock{
			Height: height, Time: now.Add(time.Duration(height) * time.Second), Hash: hash[:],
			ProposerAddress: validatorSet.Validators[(height-1)%int64(len(validatorSet.Validators))].Address, Txs: txs,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.TxResults) != len(txs) {
			t.Fatalf("height %d: expected %d results, got %d", height, len(txs), len(resp.TxResults))
		}
		if replay {
			trace = qshieldBlockTrace{Height: height, AppHash: hex.EncodeToString(resp.AppHash)}
			for i, result := range resp.TxResults {
				trace.TxHashes = append(trace.TxHashes, fmt.Sprintf("%x", sha256.Sum256(txs[i])))
				trace.ResultCodes = append(trace.ResultCodes, result.Code)
			}
			trace.ResultsHash = hex.EncodeToString(cmttypes.NewResults(resp.TxResults).Hash())
		}
		return resp.TxResults
	}
	commit := func() {
		t.Helper()
		if _, err := a.SDK.Commit(); err != nil {
			t.Fatal(err)
		}
		if replay {
			id := a.SDK.CommitMultiStore().LastCommitID()
			if id.Version != trace.Height || hex.EncodeToString(id.Hash) != trace.AppHash {
				t.Fatalf("working hash does not match persisted commit: trace=%+v commit=%+v", trace, id)
			}
			trace.Commit = true
			appendQShieldBlockTrace(t, home, trace)
		}
	}
	assertBalances := func(vault, recipient int64) {
		t.Helper()
		ctx, err := a.SDK.CreateQueryContext(a.SDK.LastBlockHeight(), false)
		if err != nil {
			t.Fatal(err)
		}
		for _, pair := range []struct {
			addr sdk.AccAddress
			want int64
		}{{qshield.TestVaultAddress(), vault}, {receiver, recipient}} {
			got := a.SDK.BankKeeper.GetBalance(ctx, pair.addr, qshield.TestDenom)
			if !got.Amount.Equal(sdkmath.NewInt(pair.want)) {
				t.Fatalf("%s balance %s, expected %d", pair.addr, got, pair.want)
			}
		}
	}
	assertClaim := func(request qshield.Withdrawal, used bool) {
		t.Helper()
		marker := []byte("LQC/QShield/withdrawal-nonce/v1\x00")
		marker = binary.BigEndian.AppendUint64(marker, request.Scope.EVMChainID)
		marker = append(marker, request.Scope.Genesis[:]...)
		marker = append(marker, request.Scope.Vault[:]...)
		marker = binary.BigEndian.AppendUint64(marker, request.Nonce)
		hashed := sha256.Sum256(marker)
		reply, err := a.SDK.Query(context.Background(), &abci.RequestQuery{
			Path: "/store/qshield_test/key", Data: []byte(hex.EncodeToString(hashed[:]) + ".used"),
			Height: a.SDK.LastBlockHeight(),
		})
		if err != nil || reply.Code != 0 {
			t.Fatalf("nonce state query: %v %v", reply, err)
		}
		expected := sha256.Sum256(request.SigningBytes())
		if (used && !bytes.Equal(reply.Value, expected[:])) || (!used && len(reply.Value) != 0) {
			t.Fatalf("nonce %d state %x, used expected %v", request.Nonce, reply.Value, used)
		}
	}

	msg, approved := makeProof(7, 41)
	failedMsg, failedReq := makeProof(94, 42)
	switch phase {
	case "settle":
		if _, err := a.SDK.InitChain(initRequest); err != nil {
			t.Fatal(err)
		}
		finalize(1)
		commit()
		assertBalances(100, 7)

		withoutQuantum, withoutClassical := *msg, *msg
		withoutQuantum.MldsaSignature = nil
		withoutClassical.EcdsaSignature = nil
		out := finalize(2, qshieldTx(t, a, first, &withoutQuantum), qshieldTx(t, a, second, &withoutClassical))
		qshieldResult(t, out[0], "withdrawal authorization rejected")
		qshieldResult(t, out[1], "withdrawal authorization rejected")
		commit()
		assertBalances(100, 7)
		assertClaim(approved, false)
		t.Log("missing ML-DSA or ECDSA signature rejected, nonce stays unused and balances stay 100/7")

		out = finalize(3, qshieldTx(t, a, first, msg), qshieldTx(t, a, second, msg))
		qshieldResult(t, out[0], "")
		qshieldResult(t, out[1], "withdrawal nonce already consumed")
		commit()
		assertClaim(approved, true)
		assertBalances(93, 14)
		t.Log("same block, independent SDK signers: 1 withdrawal, 1 duplicate rejected; nonce + 93/14 committed")

		out = finalize(4, qshieldTx(t, a, first, failedMsg))
		qshieldResult(t, out[0], "insufficient funds")
		commit()
		assertBalances(93, 14)
		assertClaim(failedReq, false)
		t.Log("insufficient funds: nonce remains unused and balances stay 93/14")
	case "no-commit":
		assertClaim(approved, true)
		assertBalances(93, 14)
		assertClaim(failedReq, false)
		retry, retried := makeProof(8, 42)
		out := finalize(5, qshieldTx(t, a, second, msg), qshieldTx(t, a, first, retry))
		qshieldResult(t, out[0], "withdrawal nonce already consumed")
		qshieldResult(t, out[1], "")
		commit()
		assertBalances(85, 22)
		assertClaim(retried, true)
		t.Log("reopened DB: prior nonce blocked, 8 atest retry with previously unused nonce commits 85/22 together")

		pending, _ := makeProof(9, 43)
		out = finalize(6, qshieldTx(t, a, first, pending))
		qshieldResult(t, out[0], "")
		if replay {
			appendQShieldBlockTrace(t, home, trace)
		}
		os.Stdout.WriteString("QSHIELD_FINALIZED_WITHOUT_COMMIT\n")
		os.Exit(77)
	case "retry":
		pending, uncommitted := makeProof(9, 43)
		assertBalances(85, 22)
		assertClaim(uncommitted, false)
		out := finalize(6, qshieldTx(t, a, first, pending))
		qshieldResult(t, out[0], "")
		commit()
		assertBalances(76, 31)
		assertClaim(uncommitted, true)
		t.Log("FinalizeBlock without Commit discarded on reopen; retry commits nonce and balances 76/31")
	default:
		t.Fatalf("unknown phase %q", phase)
	}
}

func qshieldResult(t *testing.T, result *abci.ExecTxResult, failure string) {
	t.Helper()
	if failure == "" && result.Code == 0 {
		return
	}
	if failure != "" && result.Code != 0 && strings.Contains(result.Log, failure) {
		return
	}
	t.Fatalf("expected %q, got code %d log %q", failure, result.Code, result.Log)
}

func qshieldGenesis(t *testing.T, a *app.App, validators *cmttypes.ValidatorSet, recipient sdk.AccAddress, policy qshield.TestGenesisPolicy, relayers ...cryptotypes.PrivKey) []byte {
	t.Helper()
	location, err := genesis.Init(a, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(location)
	if err != nil {
		t.Fatal(err)
	}
	var doc genesis.Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(doc.AppState, &state); err != nil {
		t.Fatal(err)
	}
	codec := a.SDK.AppCodec()
	var bankOriginal banktypes.GenesisState
	codec.MustUnmarshalJSON(state[banktypes.ModuleName], &bankOriginal)
	vault := qshield.TestVaultAddress()
	accounts := []authtypes.GenesisAccount{
		authtypes.NewBaseAccountWithAddress(recipient),
		authtypes.NewEmptyModuleAccount(qshield.TestVaultName),
	}
	balances := []banktypes.Balance{
		{Address: vault.String(), Coins: sdk.NewCoins(sdk.NewInt64Coin(qshield.TestDenom, 100))},
		{Address: recipient.String(), Coins: sdk.NewCoins(sdk.NewInt64Coin(qshield.TestDenom, 7))},
	}
	for _, signer := range relayers {
		address := sdk.AccAddress(signer.PubKey().Address())
		accounts = append(accounts, authtypes.NewBaseAccountWithAddress(address))
		balances = append(balances, banktypes.Balance{Address: address.String(),
			Coins: sdk.NewCoins(sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000_000))})
	}
	state, err = sim.GenesisStateWithValSet(codec, state, validators, accounts, balances...)
	if err != nil {
		t.Fatal(err)
	}
	var staking stakingtypes.GenesisState
	codec.MustUnmarshalJSON(state[stakingtypes.ModuleName], &staking)
	staking.Params.BondDenom = qshield.TestDenom
	state[stakingtypes.ModuleName] = codec.MustMarshalJSON(&staking)
	if os.Getenv("LQC_QSHIELD_COMET_GENESIS") == "1" {
		var slashing slashingtypes.GenesisState
		codec.MustUnmarshalJSON(state[slashingtypes.ModuleName], &slashing)
		for _, validator := range validators.Validators {
			address := sdk.ConsAddress(validator.Address)
			info := slashingtypes.NewValidatorSigningInfo(address, 0, 0, time.Unix(0, 0).UTC(), false, 0)
			slashing.SigningInfos = append(slashing.SigningInfos, slashingtypes.SigningInfo{Address: address.String(), ValidatorSigningInfo: info})
		}
		state[slashingtypes.ModuleName] = codec.MustMarshalJSON(&slashing)
	}
	var bank banktypes.GenesisState
	codec.MustUnmarshalJSON(state[banktypes.ModuleName], &bank)
	bonded := authtypes.NewModuleAddress(stakingtypes.BondedPoolName).String()
	bank.Supply = sdk.NewCoins()
	for i, balance := range bank.Balances {
		if balance.Address == bonded {
			balance.Coins = sdk.NewCoins(sdk.NewCoin(qshield.TestDenom, sdk.DefaultPowerReduction.MulRaw(int64(len(validators.Validators)))))
			bank.Balances[i] = balance
		}
		bank.Supply = bank.Supply.Add(balance.Coins...)
	}
	bank.DenomMetadata = bankOriginal.DenomMetadata
	state[banktypes.ModuleName] = codec.MustMarshalJSON(&bank)
	if err := a.SDK.BasicModuleManager.ValidateGenesis(codec, a.SDK.GetTxConfig(), state); err != nil {
		t.Fatal(err)
	}
	policyJSON, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	state[qshield.TestGenesisPolicyKey] = policyJSON
	result, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func qshieldTx(t *testing.T, a *app.App, signer cryptotypes.PrivKey, proof *qshield.MsgWithdraw) []byte {
	t.Helper()
	msg := *proof
	msg.Submitter = sdk.AccAddress(signer.PubKey().Address()).String()
	return qshieldSignedSDKTx(t, a, signer, &msg)
}

func qshieldSignedSDKTx(t *testing.T, a *app.App, signer cryptotypes.PrivKey, msg sdk.Msg) []byte {
	t.Helper()
	return qshieldSignedSDKTxAtOffset(t, a, signer, msg, 0)
}

func qshieldSignedSDKTxAtOffset(t *testing.T, a *app.App, signer cryptotypes.PrivKey, msg sdk.Msg, sequenceOffset uint64) []byte {
	t.Helper()
	address := sdk.AccAddress(signer.PubKey().Address())
	ctx := a.SDK.NewUncachedContext(false, cmtproto.Header{ChainID: qshield.TestChainID})
	account := a.SDK.AccountKeeper.GetAccount(ctx, address)
	config := a.SDK.GetTxConfig()
	builder := config.NewTxBuilder()
	if err := builder.SetMsgs(msg); err != nil {
		t.Fatal(err)
	}
	builder.SetGasLimit(500_000)
	builder.SetFeeAmount(sdk.NewCoins(sdk.NewInt64Coin(qshield.TestDenom, 1_000_000_000_000_000)))
	mode := signing.SignMode_SIGN_MODE_DIRECT
	seq := account.GetSequence() + sequenceOffset
	if err := builder.SetSignatures(signing.SignatureV2{
		PubKey: signer.PubKey(), Data: &signing.SingleSignatureData{SignMode: mode}, Sequence: seq,
	}); err != nil {
		t.Fatal(err)
	}
	sig, err := clienttx.SignWithPrivKey(context.Background(), mode, authsigning.SignerData{
		Address: address.String(), ChainID: qshield.TestChainID, AccountNumber: account.GetAccountNumber(), Sequence: seq, PubKey: signer.PubKey(),
	}, builder, signer, config, seq)
	if err != nil {
		t.Fatal(err)
	}
	if err := builder.SetSignatures(sig); err != nil {
		t.Fatal(err)
	}
	out, err := config.TxEncoder()(builder.GetTx())
	if err != nil {
		t.Fatal(err)
	}
	return out
}
