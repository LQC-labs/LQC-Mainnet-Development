//go:build pqc05cross

// Package pqc05 implements an isolated prototype for initial wallet key enrollment.
package pqc05

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"golang.org/x/crypto/sha3"
)

const (
	enrollmentDomain = "LQC/PQC-05/wallet-key-enrollment/v1\x00"
	MLDSAContext     = "LQC/PQC-05/wallet-key-possession/v1"
)

// AccountState is the caller's trusted snapshot of an existing EVM account.
// EnrollmentSequence is independent of the EVM transaction nonce in this prototype.
type AccountState struct {
	ChainID            uint64
	Genesis            [32]byte
	Address            [20]byte
	EnrollmentSequence uint64
	KeyVersion         uint64
	QuantumKey         [mldsa65.PublicKeySize]byte
}

type Enrollment struct {
	ChainID       uint64
	Genesis       [32]byte
	Account       [20]byte
	Sequence      uint64
	ExpiryHeight  uint64
	NewQuantumKey [mldsa65.PublicKeySize]byte
}

// SigningBytes binds both signatures to exactly one enrollment request.
func (request Enrollment) SigningBytes() []byte {
	body := []byte(enrollmentDomain)
	body = binary.BigEndian.AppendUint64(body, request.ChainID)
	body = append(body, request.Genesis[:]...)
	body = append(body, request.Account[:]...)
	body = binary.BigEndian.AppendUint64(body, request.Sequence)
	body = binary.BigEndian.AppendUint64(body, request.ExpiryHeight)
	return append(body, request.NewQuantumKey[:]...)
}

// VerifyEnrollment returns the successor state only after the existing account
// and new ML-DSA key both authorize enrollment. The caller must apply the returned
// state atomically against the trusted prior state to serialize competing requests.
func VerifyEnrollment(current AccountState, request Enrollment, height, enrollmentClosesAt uint64,
	classicalKey, classicalSignature, quantumSignature []byte,
) (AccountState, error) {
	if current.ChainID == 0 || current.Genesis == ([32]byte{}) || current.Address == ([20]byte{}) ||
		request.ChainID != current.ChainID || request.Genesis != current.Genesis || request.Account != current.Address {
		return current, errors.New("enrollment account or chain binding mismatch")
	}
	if current.KeyVersion != 0 || current.QuantumKey != ([mldsa65.PublicKeySize]byte{}) ||
		request.Sequence != current.EnrollmentSequence || current.EnrollmentSequence == math.MaxUint64 {
		return current, errors.New("account already enrolled or enrollment sequence unavailable")
	}
	if height == 0 || height >= enrollmentClosesAt || height >= request.ExpiryHeight {
		return current, errors.New("enrollment window or request expired")
	}
	if request.NewQuantumKey == ([mldsa65.PublicKeySize]byte{}) ||
		len(classicalKey) != secp256k1.PubKeyBytesLenCompressed || len(quantumSignature) != mldsa65.SignatureSize {
		return current, errors.New("both enrollment proofs are required")
	}
	classical, err := secp256k1.ParsePubKey(classicalKey)
	if err != nil || evmAddress(classical) != current.Address {
		return current, errors.New("classical signer does not own the EVM account")
	}
	signature, err := ecdsa.ParseDERSignature(classicalSignature)
	if err != nil {
		return current, errors.New("invalid classical enrollment signature")
	}
	s := signature.S()
	body := request.SigningBytes()
	digest := sha256.Sum256(body)
	if s.IsOverHalfOrder() || !signature.Verify(digest[:], classical) {
		return current, errors.New("invalid classical enrollment signature")
	}
	var quantum mldsa65.PublicKey
	if err := quantum.UnmarshalBinary(request.NewQuantumKey[:]); err != nil ||
		!mldsa65.Verify(&quantum, body, []byte(MLDSAContext), quantumSignature) {
		return current, errors.New("no valid proof of possession of the new key")
	}
	next := current
	next.QuantumKey = request.NewQuantumKey
	next.KeyVersion = 1
	next.EnrollmentSequence++
	return next, nil
}

func evmAddress(key *secp256k1.PublicKey) [20]byte {
	hash := sha3.NewLegacyKeccak256()
	_, _ = hash.Write(key.SerializeUncompressed()[1:])
	digest := hash.Sum(nil)
	var address [20]byte
	copy(address[:], digest[len(digest)-len(address):])
	return address
}
