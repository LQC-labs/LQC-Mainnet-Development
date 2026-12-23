//go:build pqc05cross

package pqc05wallet_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdktx "github.com/cosmos/cosmos-sdk/types/tx"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	"github.com/stretchr/testify/require"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

func TestSignInitialEnrollmentOffline(t *testing.T) {
	prefix := sdk.GetConfig().GetBech32AccountAddrPrefix()
	client, err := pqc05wallet.New()
	require.NoError(t, err)
	owner := &ethkeys.PrivKey{Key: bytes.Repeat([]byte{0x62}, ethkeys.PrivKeySize)}
	seed := sha256.Sum256([]byte("public TEST wallet SDK fixture"))
	public, quantum := mldsa65.NewKeyFromSeed(&seed)
	genesis := sha256.Sum256([]byte("public TEST genesis fixture"))
	opts := pqc05wallet.EnrollmentOptions{
		Genesis: genesis, ExpiryHeight: 50, AccountNumber: 7, AccountSequence: 3,
		GasLimit: 500_000, Fee: sdk.NewInt64Coin(qshield.TestDenom, 20),
	}
	raw, err := client.SignInitialEnrollment(context.Background(), owner, quantum, opts)
	require.NoError(t, err)
	require.Equal(t, prefix, sdk.GetConfig().GetBech32AccountAddrPrefix())
	var envelope sdktx.TxRaw
	require.NoError(t, envelope.Unmarshal(raw))
	require.Len(t, envelope.Signatures, 1)
	require.NotEmpty(t, envelope.Signatures[0])
	var auth sdktx.AuthInfo
	require.NoError(t, auth.Unmarshal(envelope.AuthInfoBytes))
	require.Len(t, auth.SignerInfos, 1)
	require.Equal(t, opts.AccountSequence, auth.SignerInfos[0].Sequence)
	var body sdktx.TxBody
	require.NoError(t, body.Unmarshal(envelope.BodyBytes))
	require.Len(t, body.Messages, 1)
	require.Equal(t, "/lqc.pqc05.v1.MsgRegisterWalletKey", body.Messages[0].TypeUrl)
	var message pqc05.MsgRegisterWalletKey
	require.NoError(t, message.Unmarshal(body.Messages[0].Value))
	require.Contains(t, message.Submitter, "lqctest1")
	require.Equal(t, uint64(0), message.Sequence)
	require.Equal(t, opts.ExpiryHeight, message.ExpiryHeight)
	require.Equal(t, public.Bytes(), message.NewQuantumKey)

	address := [20]byte(owner.PubKey().Address())
	current := pqc05.AccountState{ChainID: qshield.TestEVMChainID, Genesis: genesis, Address: address}
	request := pqc05.Enrollment{ChainID: current.ChainID, Genesis: genesis, Account: address,
		ExpiryHeight: message.ExpiryHeight, NewQuantumKey: [mldsa65.PublicKeySize]byte(message.NewQuantumKey)}
	state, err := pqc05.VerifyEnrollment(current, request, 1, 80, message.ClassicalPublicKey,
		message.ClassicalSignature, message.QuantumSignature)
	require.NoError(t, err)
	require.Equal(t, uint64(1), state.EnrollmentSequence)

	opts.Fee = sdk.NewInt64Coin(qshield.TestDenom, 0)
	_, err = client.SignInitialEnrollment(context.Background(), owner, quantum, opts)
	require.NoError(t, err)

	opts.Genesis = [32]byte{}
	_, err = client.SignInitialEnrollment(context.Background(), owner, quantum, opts)
	require.ErrorContains(t, err, "TEST genesis")
}
