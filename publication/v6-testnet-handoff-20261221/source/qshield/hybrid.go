package qshield

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

const (
	WithdrawalMLDSAContext = "LQC/QShield/withdrawal/ML-DSA-65/v1"
	withdrawalDomain       = "LQC/QShield/withdrawal/v1\x00"
)

// WithdrawalScope identifies the EVM network, genesis and vault.
type WithdrawalScope struct {
	EVMChainID uint64
	Genesis    [32]byte
	Vault      [20]byte
}

// Withdrawal is the unsigned request. Amount is a 256-bit unsigned
// big-endian integer in asset base units. ExpiresAt is Unix seconds.
type Withdrawal struct {
	Scope      WithdrawalScope
	KeyVersion uint64
	AssetID    [32]byte
	Recipient  [20]byte
	Amount     [32]byte
	Nonce      uint64
	ExpiresAt  uint64
}

// SigningBytes returns the versioned, fixed-width withdrawal transcript.
func (request Withdrawal) SigningBytes() []byte {
	body := make([]byte, 0, len(withdrawalDomain)+168)
	body = append(body, withdrawalDomain...)
	body = binary.BigEndian.AppendUint64(body, request.Scope.EVMChainID)
	body = append(body, request.Scope.Genesis[:]...)
	body = append(body, request.Scope.Vault[:]...)
	body = binary.BigEndian.AppendUint64(body, request.KeyVersion)
	body = append(body, request.AssetID[:]...)
	body = append(body, request.Recipient[:]...)
	body = append(body, request.Amount[:]...)
	body = binary.BigEndian.AppendUint64(body, request.Nonce)
	return binary.BigEndian.AppendUint64(body, request.ExpiresAt)
}

// WithdrawalPolicy is initialized with the active, trusted key pair.
// Public keys supplied alongside a withdrawal are never accepted here.
type WithdrawalPolicy struct {
	scope      WithdrawalScope
	keyVersion uint64
	classical  *secp256k1.PublicKey
	quantum    *mldsa65.PublicKey
}

func NewWithdrawalPolicy(scope WithdrawalScope, keyVersion uint64, classicalKey, quantumKey []byte) (*WithdrawalPolicy, error) {
	if scope.EVMChainID == 0 || scope.Genesis == ([32]byte{}) || scope.Vault == ([20]byte{}) || keyVersion == 0 {
		return nil, errors.New("withdrawal policy requires a network, genesis, vault and key version")
	}
	if len(classicalKey) != secp256k1.PubKeyBytesLenCompressed {
		return nil, errors.New("withdrawal policy requires a compressed secp256k1 public key")
	}
	classical, err := secp256k1.ParsePubKey(classicalKey)
	if err != nil {
		return nil, err
	}
	var quantum mldsa65.PublicKey
	if err := quantum.UnmarshalBinary(quantumKey); err != nil {
		return nil, err
	}
	return &WithdrawalPolicy{scope: scope, keyVersion: keyVersion, classical: classical, quantum: &quantum}, nil
}

// Verify checks the active scope and both signatures for one request.
// The caller supplies trusted time and is responsible for nonce consumption.
func (policy *WithdrawalPolicy) Verify(request Withdrawal, now uint64, classicalSignature, quantumSignature []byte) bool {
	if policy == nil || policy.classical == nil ||
		request.Scope != policy.scope || request.KeyVersion != policy.keyVersion ||
		request.ExpiresAt <= now || request.Amount == ([32]byte{}) || request.Recipient == ([20]byte{}) ||
		len(quantumSignature) != mldsa65.SignatureSize {
		return false
	}
	classical, err := ecdsa.ParseDERSignature(classicalSignature)
	if err != nil {
		return false
	}
	s := classical.S()
	if s.IsOverHalfOrder() {
		return false
	}
	body := request.SigningBytes()
	digest := sha256.Sum256(body)
	return classical.Verify(digest[:], policy.classical) &&
		mldsa65.Verify(policy.quantum, body, []byte(WithdrawalMLDSAContext), quantumSignature)
}
