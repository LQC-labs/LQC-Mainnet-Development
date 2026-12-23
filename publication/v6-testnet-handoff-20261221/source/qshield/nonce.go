package qshield

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
)

var (
	ErrInvalidAuthorization = errors.New("withdrawal authorization rejected")
	ErrNonceUsed            = errors.New("withdrawal nonce already consumed")
)

// NonceStore binds approval to the SDK transaction's nonce write.
type NonceStore struct {
	claim func(WithdrawalScope, uint64) error
}

// ApproveOnce verifies both signatures, then consumes the scope's nonce.
// A storage error must never be treated as permission to execute a withdrawal.
func (policy *WithdrawalPolicy) ApproveOnce(store *NonceStore, request Withdrawal, now uint64,
	classicalSignature, quantumSignature []byte,
) error {
	if !policy.Verify(request, now, classicalSignature, quantumSignature) {
		return ErrInvalidAuthorization
	}
	if store == nil || store.claim == nil {
		return errors.New("withdrawal nonce store unavailable")
	}
	return store.claim(request.Scope, request.Nonce)
}

func nonceMarker(scope WithdrawalScope, nonce uint64) string {
	// Key rotation changes the signing policy, but never resets used nonces.
	body := []byte("LQC/QShield/withdrawal-nonce/v1\x00")
	body = binary.BigEndian.AppendUint64(body, scope.EVMChainID)
	body = append(body, scope.Genesis[:]...)
	body = append(body, scope.Vault[:]...)
	body = binary.BigEndian.AppendUint64(body, nonce)
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:]) + ".used"
}
