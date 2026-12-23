//go:build pqc05cross

// Package pqc05wallet builds offline wallet transactions for the isolated LQC TEST chain.
package pqc05wallet

import (
	"context"
	"crypto/sha256"
	"errors"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cosmos/cosmos-sdk/client"
	clienttx "github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/codec/address"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/std"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	txsigning "github.com/cosmos/cosmos-sdk/x/tx/signing"
	evmcodec "github.com/cosmos/evm/crypto/codec"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	gogoproto "github.com/cosmos/gogoproto/proto"
	secp "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

const direct = signing.SignMode_SIGN_MODE_DIRECT

// EnrollmentOptions are the trusted TEST genesis, expiry and account metadata
// used to build the transaction. AccountSequence is the SDK transaction sequence.
type EnrollmentOptions struct {
	Genesis         [32]byte
	ExpiryHeight    uint64
	AccountNumber   uint64
	AccountSequence uint64
	GasLimit        uint64
	Fee             sdk.Coin
}

type Client struct {
	txConfig client.TxConfig
}

// New creates a TEST wallet codec independent of the running application.
func New() (*Client, error) {
	prefix := chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix
	registry, err := codectypes.NewInterfaceRegistryWithOptions(codectypes.InterfaceRegistryOptions{
		ProtoFiles: gogoproto.HybridResolver,
		SigningOptions: txsigning.Options{
			AddressCodec:          address.NewBech32Codec(prefix),
			ValidatorAddressCodec: address.NewBech32Codec(prefix + "valoper"),
		},
	})
	if err != nil {
		return nil, err
	}
	std.RegisterInterfaces(registry)
	evmcodec.RegisterInterfaces(registry)
	pqc05.RegisterEnrollmentInterfaces(registry)
	config, err := authtx.NewTxConfigWithOptions(codec.NewProtoCodec(registry), authtx.ConfigOptions{
		EnabledSignModes: []signing.SignMode{direct},
		SigningContext:   registry.SigningContext(),
	})
	if err != nil {
		return nil, err
	}
	return &Client{txConfig: config}, nil
}

// SignInitialEnrollment returns a SIGN_MODE_DIRECT transaction ready for the
// caller to submit to the isolated TEST chain.
func (c *Client) SignInitialEnrollment(ctx context.Context, owner *ethkeys.PrivKey, quantum *mldsa65.PrivateKey, opts EnrollmentOptions) ([]byte, error) {
	if owner == nil || quantum == nil {
		return nil, errors.New("both wallet signing keys are required")
	}
	var scalar secp.ModNScalar
	if len(owner.Key) != ethkeys.PrivKeySize || scalar.SetByteSlice(owner.Key) || scalar.IsZero() {
		return nil, errors.New("invalid TEST owner key")
	}
	defer scalar.Zero()
	if err := validateOptions(opts); err != nil {
		return nil, err
	}
	ownerKey := owner.PubKey()
	ownerAddress := ownerKey.Address()
	submitter, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, ownerAddress)
	if err != nil {
		return nil, err
	}
	pub := quantum.Public().(*mldsa65.PublicKey).Bytes()
	request := pqc05.Enrollment{
		ChainID: qshield.TestEVMChainID, Genesis: opts.Genesis, Account: [20]byte(ownerAddress),
		ExpiryHeight: opts.ExpiryHeight, NewQuantumKey: [mldsa65.PublicKeySize]byte(pub),
	}
	body := request.SigningBytes()
	digest := sha256.Sum256(body)
	quantumSignature := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(quantum, body, []byte(pqc05.MLDSAContext), true, quantumSignature); err != nil {
		return nil, err
	}
	classical := secp.NewPrivateKey(&scalar)
	defer classical.Zero()
	msg := &pqc05.MsgRegisterWalletKey{
		Submitter: submitter, Sequence: request.Sequence, ExpiryHeight: request.ExpiryHeight,
		NewQuantumKey: pub, ClassicalPublicKey: classical.PubKey().SerializeCompressed(),
		ClassicalSignature: ecdsa.Sign(classical, digest[:]).Serialize(), QuantumSignature: quantumSignature,
	}
	return c.signTestMessage(ctx, owner, submitter, msg, opts)
}

func validateOptions(opts EnrollmentOptions) error {
	if opts.Genesis == ([32]byte{}) || opts.ExpiryHeight == 0 || opts.GasLimit == 0 ||
		!opts.Fee.IsValid() || opts.Fee.Denom != qshield.TestDenom {
		return errors.New("TEST genesis, expiry, gas and a valid TEST fee are required")
	}
	return nil
}

func (c *Client) signTestMessage(ctx context.Context, owner *ethkeys.PrivKey, submitter string, msg sdk.Msg, opts EnrollmentOptions) ([]byte, error) {
	ownerKey := owner.PubKey()
	builder := c.txConfig.NewTxBuilder()
	if err := builder.SetMsgs(msg); err != nil {
		return nil, err
	}
	builder.SetGasLimit(opts.GasLimit)
	builder.SetFeeAmount(sdk.NewCoins(opts.Fee))
	if err := builder.SetSignatures(signing.SignatureV2{
		PubKey: ownerKey, Sequence: opts.AccountSequence, Data: &signing.SingleSignatureData{SignMode: direct},
	}); err != nil {
		return nil, err
	}
	sig, err := clienttx.SignWithPrivKey(ctx, direct, authsigning.SignerData{
		Address: submitter, ChainID: qshield.TestChainID, AccountNumber: opts.AccountNumber,
		Sequence: opts.AccountSequence, PubKey: ownerKey,
	}, builder, owner, c.txConfig, opts.AccountSequence)
	if err != nil {
		return nil, err
	}
	if err := builder.SetSignatures(sig); err != nil {
		return nil, err
	}
	return c.txConfig.TxEncoder()(builder.GetTx())
}
