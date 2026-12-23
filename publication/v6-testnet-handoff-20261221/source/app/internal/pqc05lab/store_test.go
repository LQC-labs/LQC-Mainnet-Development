//go:build pqc05cross

package pqc05

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"cosmossdk.io/log/v2"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/store/v2/rootmulti"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

func openEnrollmentStore(t *testing.T, home string) (dbm.DB, *rootmulti.Store, sdk.Context, EnrollmentStore) {
	t.Helper()
	db, err := dbm.NewGoLevelDB("wallet-test", home, nil)
	if err != nil {
		t.Fatal(err)
	}
	logger := log.NewNopLogger()
	root := rootmulti.NewStore(db, logger)
	key := storetypes.NewKVStoreKey("pqc05_wallet_test")
	root.MountStoreWithDB(key, storetypes.StoreTypeIAVL, nil)
	if err := root.LoadLatestVersion(); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	store := EnrollmentStore{key: key, chainID: 917001, genesis: [32]byte{4}, closesAt: 80}
	return db, root, sdk.NewContext(root, cmtproto.Header{Height: 50}, false, logger), store
}

func persistentWalletFixture(label string) walletFixture {
	oldSeed := sha256.Sum256([]byte("LQC test-only classical " + label))
	newSeed := sha256.Sum256([]byte("LQC test-only ML-DSA " + label))
	old := secp256k1.PrivKeyFromBytes(oldSeed[:])
	public, next := mldsa65.NewKeyFromSeed(&newSeed)
	current := AccountState{ChainID: 917001, Genesis: [32]byte{4}, Address: evmAddress(old.PubKey()), EnrollmentSequence: 7}
	intent := Enrollment{
		ChainID: current.ChainID, Genesis: current.Genesis, Account: current.Address,
		Sequence: current.EnrollmentSequence, ExpiryHeight: 100,
		NewQuantumKey: [mldsa65.PublicKeySize]byte(public.Bytes()),
	}
	return walletFixture{state: current, request: intent, classical: old, quantum: next}
}

func TestEnrollmentStoreCommitAndRestart(t *testing.T) {
	home := t.TempDir()
	fixture := persistentWalletFixture("primary")
	other := persistentWalletFixture("untouched")
	db, root, ctx, store := openEnrollmentStore(t, home)
	kv := ctx.KVStore(store.key)
	kv.Set(store.accountKey(fixture.state.Address), encodeEnrollmentAccount(fixture.state))
	kv.Set(store.accountKey(other.state.Address), encodeEnrollmentAccount(other.state))
	genesis := root.Commit()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	runEnrollmentWorker(t, home, "before-commit")
	db, root, ctx, store = openEnrollmentStore(t, home)
	if commit := root.LastCommitID(); commit.Version != genesis.Version || !bytes.Equal(commit.Hash, genesis.Hash) {
		t.Fatal("uncommitted registration changed the persisted app root")
	}
	assertEnrollmentState(t, ctx, store, fixture.state)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	t.Log("before commit: persisted root unchanged, sequence=7 version=0 quantum key absent")

	runEnrollmentWorker(t, home, "after-commit")
	db, root, ctx, store = openEnrollmentStore(t, home)
	defer db.Close()
	committed := root.LastCommitID()
	if committed.Version != genesis.Version+1 || bytes.Equal(committed.Hash, genesis.Hash) {
		t.Fatal("receipt was not recorded in a new SDK commit")
	}
	want := fixture.state
	want.EnrollmentSequence++
	want.KeyVersion = 1
	want.QuantumKey = fixture.request.NewQuantumKey
	assertEnrollmentState(t, ctx, store, want)
	assertEnrollmentState(t, ctx, store, other.state)
	e, q := walletSign(t, fixture.request, fixture.classical, fixture.quantum, MLDSAContext)
	if err := store.Apply(ctx, fixture.request, fixture.classical.PubKey().SerializeCompressed(), e, q); err == nil || !strings.Contains(err.Error(), "already enrolled") {
		t.Fatalf("replayed enrollment after restart: %v", err)
	}
	assertEnrollmentState(t, ctx, store, want)
	if latest := root.LastCommitID(); latest.Version != committed.Version || !bytes.Equal(latest.Hash, committed.Hash) {
		t.Fatal("replay changed the SDK commit ID")
	}
	t.Log("after commit: sequence=8 version=1 quantum key matches, competing enrollment and post-restart replay rejected")
}

func TestEnrollmentStoreRejectsInvalidScopedState(t *testing.T) {
	db, _, ctx, store := openEnrollmentStore(t, t.TempDir())
	defer db.Close()
	f := persistentWalletFixture("primary")
	pub := f.classical.PubKey().SerializeCompressed()
	e, q := walletSign(t, f.request, f.classical, f.quantum, MLDSAContext)
	key := store.accountKey(f.state.Address)
	kv := ctx.KVStore(store.key)
	if err := store.Apply(ctx, f.request, pub, e, q); err == nil || kv.Has(key) {
		t.Fatal("enrollment created a record for an unknown existing account")
	}
	corrupt := []byte{1, 2, 3}
	kv.Set(key, corrupt)
	if err := store.Apply(ctx, f.request, pub, e, q); err == nil || !bytes.Equal(kv.Get(key), corrupt) {
		t.Fatal("enrollment changed a malformed stored record")
	}
	kv.Set(key, encodeEnrollmentAccount(f.state))
	otherChain := f.request
	otherChain.Genesis[0]++
	e, q = walletSign(t, otherChain, f.classical, f.quantum, MLDSAContext)
	if err := store.Apply(ctx, otherChain, pub, e, q); err == nil {
		t.Fatal("enrollment from another genesis changed the TEST store")
	}
	assertEnrollmentState(t, ctx, store, f.state)
	e, q = walletSign(t, f.request, f.classical, f.quantum, MLDSAContext)
	if err := store.Apply(ctx.WithBlockHeight(int64(store.closesAt)), f.request, pub, e, q); err == nil {
		t.Fatal("enrollment was accepted at the closing height")
	}
	assertEnrollmentState(t, ctx, store, f.state)
	t.Log("unknown account, invalid stored record, foreign genesis and closing height rejected")
}

func assertEnrollmentState(t *testing.T, ctx sdk.Context, store EnrollmentStore, expected AccountState) {
	t.Helper()
	state, err := store.decodeAccount(expected.Address, ctx.KVStore(store.key).Get(store.accountKey(expected.Address)))
	if err != nil || state != expected {
		t.Fatalf("stored enrollment state differs for %x: %v", expected.Address, err)
	}
}

func TestEnrollmentStoreWorker(t *testing.T) {
	home := os.Getenv("LQC_PQC05_TEST_HOME")
	if home == "" {
		t.Skip("local restart process only")
	}
	_, root, ctx, store := openEnrollmentStore(t, home)
	f := persistentWalletFixture("primary")
	pub := f.classical.PubKey().SerializeCompressed()
	e, q := walletSign(t, f.request, f.classical, f.quantum, MLDSAContext)
	staging, write := ctx.CacheContext()
	if err := store.Apply(staging, f.request, pub, e, nil); err == nil {
		t.Fatal("enrollment without ML-DSA proof was accepted")
	}
	assertEnrollmentState(t, staging, store, f.state)
	if err := store.Apply(staging, f.request, pub, e, q); err != nil {
		t.Fatal(err)
	}
	want := f.state
	want.EnrollmentSequence++
	want.KeyVersion = 1
	want.QuantumKey = f.request.NewQuantumKey
	assertEnrollmentState(t, staging, store, want)
	assertEnrollmentState(t, ctx, store, f.state)
	competing := persistentWalletFixture("competing")
	request := f.request
	request.NewQuantumKey = competing.request.NewQuantumKey
	e, q = walletSign(t, request, f.classical, competing.quantum, MLDSAContext)
	if err := store.Apply(staging, request, pub, e, q); err == nil {
		t.Fatal("competing enrollment changed the cached state")
	}
	assertEnrollmentState(t, staging, store, want)
	write()
	if os.Getenv("LQC_PQC05_TEST_PHASE") == "after-commit" {
		root.Commit()
	}
	os.Exit(77)
}

func runEnrollmentWorker(t *testing.T, home, phase string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestEnrollmentStoreWorker$")
	cmd.Env = append(os.Environ(), "LQC_PQC05_TEST_HOME="+home, "LQC_PQC05_TEST_PHASE="+phase)
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 77 {
		t.Fatalf("%s worker did not exit at the intended point: %v\n%s", phase, err, output)
	}
}
