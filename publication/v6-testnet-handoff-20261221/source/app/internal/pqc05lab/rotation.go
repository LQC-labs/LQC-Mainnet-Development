//go:build pqc05cross

package pqc05

import (
	"encoding/binary"
	"errors"
	"math"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

const (
	rotationDomain         = "LQC/PQC-05/wallet-key-rotation/v1\x00"
	RotationCurrentContext = "LQC/PQC-05/wallet-key-rotation/current/v1"
	RotationNewContext     = "LQC/PQC-05/wallet-key-rotation/new/v1"
)

type Rotation struct {
	ChainID           uint64
	Genesis           [32]byte
	Account           [20]byte
	Sequence          uint64
	ExpiryHeight      uint64
	CurrentKeyVersion uint64
	NewQuantumKey     [mldsa65.PublicKeySize]byte
}

func (request Rotation) SigningBytes() []byte {
	body := binary.BigEndian.AppendUint64([]byte(rotationDomain), request.ChainID)
	body = append(body, request.Genesis[:]...)
	body = append(body, request.Account[:]...)
	body = binary.BigEndian.AppendUint64(body, request.Sequence)
	body = binary.BigEndian.AppendUint64(body, request.ExpiryHeight)
	body = binary.BigEndian.AppendUint64(body, request.CurrentKeyVersion)
	return append(body, request.NewQuantumKey[:]...)
}

func verifyRotation(current AccountState, request Rotation, height uint64, currentSignature, newSignature []byte) (AccountState, error) {
	if current.ChainID == 0 || current.Genesis == ([32]byte{}) || current.Address == ([20]byte{}) ||
		request.ChainID != current.ChainID || request.Genesis != current.Genesis || request.Account != current.Address {
		return current, errors.New("rotation account or chain binding mismatch")
	}
	if current.KeyVersion == 0 || current.KeyVersion == math.MaxUint64 ||
		current.KeyVersion != request.CurrentKeyVersion || current.EnrollmentSequence != request.Sequence ||
		current.EnrollmentSequence == math.MaxUint64 {
		return current, errors.New("rotation key version or registration sequence unavailable")
	}
	if height == 0 || height >= request.ExpiryHeight {
		return current, errors.New("wallet key rotation request expired")
	}
	if request.NewQuantumKey == current.QuantumKey || request.NewQuantumKey == ([mldsa65.PublicKeySize]byte{}) {
		return current, errors.New("rotation requires a different valid public key")
	}
	body := request.SigningBytes()
	if !verifyRotationProof(current.QuantumKey, body, RotationCurrentContext, currentSignature) {
		return current, errors.New("invalid proof from the currently registered key")
	}
	if !verifyRotationProof(request.NewQuantumKey, body, RotationNewContext, newSignature) {
		return current, errors.New("invalid proof of possession of the replacement key")
	}
	current.QuantumKey = request.NewQuantumKey
	current.KeyVersion++
	current.EnrollmentSequence++
	return current, nil
}

func verifyRotationProof(rawKey [mldsa65.PublicKeySize]byte, body []byte, context string, signature []byte) bool {
	var key mldsa65.PublicKey
	return rawKey != ([mldsa65.PublicKeySize]byte{}) && len(signature) == mldsa65.SignatureSize &&
		key.UnmarshalBinary(rawKey[:]) == nil && mldsa65.Verify(&key, body, []byte(context), signature)
}

func (s EnrollmentStore) rotate(ctx sdk.Context, request Rotation, currentSignature, newSignature []byte) (AccountState, error) {
	if ctx.BlockHeight() <= 0 {
		return AccountState{}, errors.New("wallet key rotation requires a positive block height")
	}
	store := ctx.KVStore(s.key)
	key := s.accountKey(request.Account)
	current, err := s.decodeAccount(request.Account, store.Get(key))
	if err != nil {
		return AccountState{}, err
	}
	next, err := verifyRotation(current, request, uint64(ctx.BlockHeight()), currentSignature, newSignature)
	if err != nil {
		return AccountState{}, err
	}
	store.Set(key, encodeEnrollmentAccount(next))
	return next, nil
}
