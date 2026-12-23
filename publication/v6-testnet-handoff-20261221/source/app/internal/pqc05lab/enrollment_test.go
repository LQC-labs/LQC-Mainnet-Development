//go:build pqc05cross

package pqc05

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

type walletFixture struct {
	state     AccountState
	request   Enrollment
	classical *secp256k1.PrivateKey
	quantum   *mldsa65.PrivateKey
}

func makeWallet(t *testing.T) walletFixture {
	t.Helper()
	old, err := secp256k1.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	public, next, err := mldsa65.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	current := AccountState{ChainID: 917001, Genesis: [32]byte{4}, Address: evmAddress(old.PubKey()), EnrollmentSequence: 7}
	intent := Enrollment{ChainID: current.ChainID, Genesis: current.Genesis, Account: current.Address,
		Sequence: current.EnrollmentSequence, ExpiryHeight: 100}
	copy(intent.NewQuantumKey[:], public.Bytes())
	return walletFixture{state: current, request: intent, classical: old, quantum: next}
}

func walletSign(t *testing.T, request Enrollment, old *secp256k1.PrivateKey, new *mldsa65.PrivateKey, context string) ([]byte, []byte) {
	t.Helper()
	body := request.SigningBytes()
	hash := sha256.Sum256(body)
	e := ecdsa.Sign(old, hash[:]).Serialize()
	q := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(new, body, []byte(context), true, q); err != nil {
		t.Fatal(err)
	}
	return e, q
}

func TestValidEnrollmentAndReplay(t *testing.T) {
	f := makeWallet(t)
	e, q := walletSign(t, f.request, f.classical, f.quantum, MLDSAContext)
	pub := f.classical.PubKey().SerializeCompressed()
	next, err := VerifyEnrollment(f.state, f.request, 50, 80, pub, e, q)
	if err != nil || next.Address != f.state.Address || next.KeyVersion != 1 ||
		next.QuantumKey != f.request.NewQuantumKey || next.EnrollmentSequence != f.state.EnrollmentSequence+1 {
		t.Fatalf("invalid enrollment successor: %v", err)
	}
	again, err := VerifyEnrollment(next, f.request, 50, 80, pub, e, q)
	if err == nil || again != next {
		t.Fatal("repeat enrollment changed committed state")
	}
	other := makeWallet(t)
	replace := f.request
	replace.Sequence = next.EnrollmentSequence
	replace.NewQuantumKey = other.request.NewQuantumKey
	e, q = walletSign(t, replace, f.classical, other.quantum, MLDSAContext)
	again, err = VerifyEnrollment(next, replace, 50, 80, pub, e, q)
	if err == nil || again != next {
		t.Fatal("classical owner replaced the enrolled PQ key")
	}
}

func TestRejectChangedRequest(t *testing.T) {
	f := makeWallet(t)
	e, q := walletSign(t, f.request, f.classical, f.quantum, MLDSAContext)
	pub := f.classical.PubKey().SerializeCompressed()
	for _, test := range []struct {
		name   string
		tamper func(*Enrollment)
	}{
		{"chain", func(r *Enrollment) { r.ChainID++ }},
		{"genesis", func(r *Enrollment) { r.Genesis[0]++ }},
		{"account", func(r *Enrollment) { r.Account[0]++ }},
		{"sequence", func(r *Enrollment) { r.Sequence++ }},
		{"expiry", func(r *Enrollment) { r.ExpiryHeight++ }},
		{"new key", func(r *Enrollment) { r.NewQuantumKey[0] ^= 1 }},
		{"zero key", func(r *Enrollment) { r.NewQuantumKey = [mldsa65.PublicKeySize]byte{} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := f.request
			test.tamper(&request)
			next, err := VerifyEnrollment(f.state, request, 50, 80, pub, e, q)
			if err == nil || next != f.state {
				t.Fatal("tampered request changed state")
			}
		})
	}
}

func TestBothOwnersRequired(t *testing.T) {
	f := makeWallet(t)
	other := makeWallet(t)
	e, q := walletSign(t, f.request, f.classical, f.quantum, MLDSAContext)
	wrongOld, wrongNew := walletSign(t, f.request, other.classical, other.quantum, MLDSAContext)
	_, wrongContext := walletSign(t, f.request, f.classical, f.quantum, "LQC/PQC-03/other-operation")
	pub := f.classical.PubKey().SerializeCompressed()
	for _, test := range []struct {
		name      string
		pub, e, q []byte
	}{
		{"missing ECDSA proof", pub, nil, q},
		{"missing ML-DSA proof", pub, e, nil},
		{"foreign ECDSA owner", other.classical.PubKey().SerializeCompressed(), wrongOld, q},
		{"foreign ML-DSA owner", pub, e, wrongNew},
		{"wrong ML-DSA context", pub, e, wrongContext},
		{"malformed DER", pub, append(bytes.Clone(e), 0), q},
	} {
		t.Run(test.name, func(t *testing.T) {
			next, err := VerifyEnrollment(f.state, f.request, 50, 80, test.pub, test.e, test.q)
			if err == nil || next != f.state {
				t.Fatal("invalid proof changed state")
			}
		})
	}
}

func TestCutoffExpiryAndSequenceOverflow(t *testing.T) {
	f := makeWallet(t)
	e, q := walletSign(t, f.request, f.classical, f.quantum, MLDSAContext)
	pub := f.classical.PubKey().SerializeCompressed()
	for _, test := range []struct {
		height, cutoff uint64
		want           bool
	}{
		{79, 80, true}, {80, 80, false}, {99, 110, true}, {100, 110, false}, {0, 80, false},
	} {
		if _, err := VerifyEnrollment(f.state, f.request, test.height, test.cutoff, pub, e, q); (err == nil) != test.want {
			t.Fatalf("height %d cutoff %d: %v", test.height, test.cutoff, err)
		}
	}
	f.state.EnrollmentSequence = math.MaxUint64
	f.request.Sequence = math.MaxUint64
	e, q = walletSign(t, f.request, f.classical, f.quantum, MLDSAContext)
	next, err := VerifyEnrollment(f.state, f.request, 50, 80, pub, e, q)
	if err == nil || next != f.state {
		t.Fatal("sequence overflow accepted")
	}
}

func TestEVMAddress(t *testing.T) {
	var scalar [32]byte
	scalar[31] = 1 // Publicly known test scalar.
	key := secp256k1.PrivKeyFromBytes(scalar[:])
	address := evmAddress(key.PubKey())
	if hex.EncodeToString(address[:]) != "7e5f4552091a69125d5dfcb7b8c2659029395bdf" {
		t.Fatalf("unexpected EVM test address: %x", address)
	}
}

func TestCanonicalEnrollmentBytes(t *testing.T) {
	request := Enrollment{ChainID: 917001, Genesis: [32]byte{1}, Account: [20]byte{2},
		Sequence: 7, ExpiryHeight: 100, NewQuantumKey: [mldsa65.PublicKeySize]byte{3}}
	want := "83c3fbd11cc7d2c65fd361d49799d5885cd617e7b861c351f99feaec59bc2c31" // Independent fixed-width encoding fixture.
	digest := sha256.Sum256(request.SigningBytes())
	if hex.EncodeToString(digest[:]) != want {
		t.Fatalf("enrollment transcript changed: %x", digest)
	}
}
