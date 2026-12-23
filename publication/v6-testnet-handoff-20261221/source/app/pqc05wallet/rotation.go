//go:build pqc05cross

package pqc05wallet

import (
	"context"
	"errors"
	"math"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	"github.com/cosmos/gogoproto/grpc"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

// RotationOptions include the wallet key version and registration sequence
// from the last trusted TEST commitment, distinct from the SDK account sequence.
type RotationOptions struct {
	EnrollmentOptions
	CurrentKeyVersion    uint64
	RegistrationSequence uint64
}

// SignKeyRotationFromQuery checks the current key against a trusted TEST
// connection and uses the returned version and registration sequence. A
// positive minimumHeight rejects older responses known to the caller.
func (c *Client) SignKeyRotationFromQuery(ctx context.Context, conn grpc.ClientConn, owner *ethkeys.PrivKey,
	current, replacement *mldsa65.PrivateKey, opts EnrollmentOptions, minimumHeight int64,
) ([]byte, error) {
	state, err := readRotationState(ctx, conn, owner, current, replacement, opts, minimumHeight)
	if err != nil {
		return nil, err
	}
	return c.SignKeyRotation(ctx, owner, current, replacement, RotationOptions{
		EnrollmentOptions: opts, CurrentKeyVersion: state.Version, RegistrationSequence: state.RegistrationSequence,
	})
}

func readRotationState(ctx context.Context, conn grpc.ClientConn, owner *ethkeys.PrivKey,
	current, replacement *mldsa65.PrivateKey, opts EnrollmentOptions, minimumHeight int64,
) (WalletKeyState, error) {
	if owner == nil || current == nil || replacement == nil {
		return WalletKeyState{}, errors.New("rotation requires the TEST owner and both ML-DSA signing keys")
	}
	ownerKey := owner.PubKey()
	if ownerKey == nil {
		return WalletKeyState{}, errors.New("invalid TEST owner key")
	}
	if err := validateOptions(opts); err != nil {
		return WalletKeyState{}, err
	}
	if minimumHeight < 0 {
		return WalletKeyState{}, errors.New("negative minimum wallet query height")
	}
	state, err := QueryWalletKey(ctx, conn, sdk.AccAddress(ownerKey.Address()), opts.Genesis)
	if err != nil {
		return WalletKeyState{}, err
	}
	if state.Height < minimumHeight {
		return WalletKeyState{}, errors.New("wallet key query predates the minimum trusted height")
	}
	if !state.Registered {
		return WalletKeyState{}, errors.New("wallet has no registered key to rotate")
	}
	if uint64(state.Height) >= opts.ExpiryHeight {
		return WalletKeyState{}, errors.New("wallet key rotation request has expired at the queried height")
	}
	if state.PublicKey != [mldsa65.PublicKeySize]byte(current.Public().(*mldsa65.PublicKey).Bytes()) {
		return WalletKeyState{}, errors.New("local current key does not match the registered wallet key")
	}
	return state, nil
}

// SignKeyRotation builds a TEST transaction with proofs from the current and
// replacement ML-DSA keys and a Cosmos SDK signature from the EVM account owner.
func (c *Client) SignKeyRotation(ctx context.Context, owner *ethkeys.PrivKey, current, replacement *mldsa65.PrivateKey, opts RotationOptions) ([]byte, error) {
	if owner == nil || current == nil || replacement == nil {
		return nil, errors.New("rotation requires the TEST owner and both ML-DSA signing keys")
	}
	ownerKey := owner.PubKey()
	if ownerKey == nil {
		return nil, errors.New("invalid TEST owner key")
	}
	if err := validateOptions(opts.EnrollmentOptions); err != nil {
		return nil, err
	}
	if opts.CurrentKeyVersion == 0 || opts.CurrentKeyVersion == math.MaxUint64 || opts.RegistrationSequence == math.MaxUint64 {
		return nil, errors.New("invalid rotation key version or registration sequence")
	}
	newKey := replacement.Public().(*mldsa65.PublicKey).Bytes()
	if current.Public().(*mldsa65.PublicKey).Equal(replacement.Public()) {
		return nil, errors.New("rotation requires a different replacement key")
	}
	account := ownerKey.Address()
	submitter, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, account)
	if err != nil {
		return nil, err
	}
	req := pqc05.Rotation{
		ChainID: qshield.TestEVMChainID, Genesis: opts.Genesis, Account: [20]byte(account),
		Sequence: opts.RegistrationSequence, ExpiryHeight: opts.ExpiryHeight, CurrentKeyVersion: opts.CurrentKeyVersion,
		NewQuantumKey: [mldsa65.PublicKeySize]byte(newKey),
	}
	body := req.SigningBytes()
	currentProof := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(current, body, []byte(pqc05.RotationCurrentContext), true, currentProof); err != nil {
		return nil, err
	}
	newProof := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(replacement, body, []byte(pqc05.RotationNewContext), true, newProof); err != nil {
		return nil, err
	}
	msg := &pqc05.MsgRotateWalletKey{
		Submitter: submitter, Sequence: req.Sequence, ExpiryHeight: req.ExpiryHeight, NewQuantumKey: newKey,
		CurrentKeyVersion: req.CurrentKeyVersion, CurrentQuantumSignature: currentProof, NewQuantumSignature: newProof,
	}
	return c.signTestMessage(ctx, owner, submitter, msg, opts.EnrollmentOptions)
}
