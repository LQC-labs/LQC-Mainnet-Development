//go:build pqc05cross

package pqc05

import (
	"encoding/binary"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

const enrollmentStoreValueSize = 16 + mldsa65.PublicKeySize

// EnrollmentStore is the TEST wallet enrollment state machine for a mounted
// SDK KV store. It runs inside the caller's serialized SDK transaction context.
type EnrollmentStore struct {
	key      *storetypes.KVStoreKey
	chainID  uint64
	genesis  [32]byte
	closesAt uint64
}

// Apply loads the current persisted account state and updates the initial key,
// key version, and independent sequence with one KV write.
func (s EnrollmentStore) Apply(ctx sdk.Context, request Enrollment, classicalKey, classicalSignature, quantumSignature []byte) error {
	return s.apply(ctx, request, classicalKey, classicalSignature, quantumSignature, false)
}

func (s EnrollmentStore) apply(ctx sdk.Context, request Enrollment, classicalKey, classicalSignature, quantumSignature []byte, allowInitial bool) error {
	if ctx.BlockHeight() <= 0 {
		return fmt.Errorf("enrollment block height must be positive")
	}
	store := ctx.KVStore(s.key)
	key := s.accountKey(request.Account)
	value := store.Get(key)
	current := AccountState{ChainID: s.chainID, Genesis: s.genesis, Address: request.Account}
	if value != nil || !allowInitial {
		var err error
		current, err = s.decodeAccount(request.Account, value)
		if err != nil {
			return err
		}
	}
	next, err := VerifyEnrollment(current, request, uint64(ctx.BlockHeight()), s.closesAt,
		classicalKey, classicalSignature, quantumSignature)
	if err != nil {
		return err
	}
	store.Set(key, encodeEnrollmentAccount(next))
	return nil
}

func (s EnrollmentStore) accountKey(address [20]byte) []byte {
	key := binary.BigEndian.AppendUint64(make([]byte, 0, 8+len(s.genesis)+len(address)), s.chainID)
	key = append(key, s.genesis[:]...)
	return append(key, address[:]...)
}

func (s EnrollmentStore) decodeAccount(address [20]byte, value []byte) (AccountState, error) {
	if value == nil {
		return AccountState{}, fmt.Errorf("existing account is not registered in the TEST store")
	}
	if len(value) != enrollmentStoreValueSize {
		return AccountState{}, fmt.Errorf("invalid stored enrollment account size %d", len(value))
	}
	return AccountState{
		ChainID: s.chainID, Genesis: s.genesis, Address: address,
		EnrollmentSequence: binary.BigEndian.Uint64(value[:8]),
		KeyVersion:         binary.BigEndian.Uint64(value[8:16]),
		QuantumKey:         [mldsa65.PublicKeySize]byte(value[16:]),
	}, nil
}

func encodeEnrollmentAccount(state AccountState) []byte {
	value := binary.BigEndian.AppendUint64(make([]byte, 0, enrollmentStoreValueSize), state.EnrollmentSequence)
	value = binary.BigEndian.AppendUint64(value, state.KeyVersion)
	return append(value, state.QuantumKey[:]...)
}
