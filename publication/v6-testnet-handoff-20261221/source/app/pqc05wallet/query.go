//go:build pqc05cross

package pqc05wallet

import (
	"bytes"
	"context"
	"errors"
	"strconv"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	"github.com/cosmos/gogoproto/grpc"
	"google.golang.org/grpc/metadata"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

// WalletKeyState contains the registration data reported at a committed TEST height.
type WalletKeyState struct {
	Height               int64
	Registered           bool
	PublicKey            [mldsa65.PublicKeySize]byte
	Version              uint64
	RegistrationSequence uint64
}

// QueryWalletKey reads wallet registration state from a trusted TEST endpoint.
// The genesis comparison checks response scope and does not authenticate the endpoint.
func QueryWalletKey(ctx context.Context, conn grpc.ClientConn, account sdk.AccAddress, genesis [32]byte) (WalletKeyState, error) {
	if len(account) != 20 || genesis == ([32]byte{}) || conn == nil {
		return WalletKeyState{}, errors.New("TEST wallet query requires a connection, account and genesis commitment")
	}
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, account)
	if err != nil {
		return WalletKeyState{}, err
	}
	response, err := pqc05.NewQueryClient(conn).WalletKey(ctx, &pqc05.QueryWalletKeyRequest{Account: address})
	if err != nil {
		return WalletKeyState{}, err
	}
	if response.Account != address || response.EvmChainId != qshield.TestEVMChainID ||
		!bytes.Equal(response.GenesisCommitment, genesis[:]) || response.Height < 1 {
		return WalletKeyState{}, errors.New("wallet key query response does not match the expected TEST scope")
	}
	if !response.Registered {
		if len(response.QuantumKey) != 0 || response.KeyVersion != 0 || response.RegistrationSequence != 0 {
			return WalletKeyState{}, errors.New("unregistered wallet key response contains registration data")
		}
		return WalletKeyState{Height: response.Height}, nil
	}
	if len(response.QuantumKey) != mldsa65.PublicKeySize || response.KeyVersion == 0 || response.RegistrationSequence == 0 {
		return WalletKeyState{}, errors.New("invalid registered wallet key response")
	}
	public := [mldsa65.PublicKeySize]byte(response.QuantumKey)
	if public == ([mldsa65.PublicKeySize]byte{}) {
		return WalletKeyState{}, errors.New("registered wallet key response contains an empty public key")
	}
	return WalletKeyState{
		Height: response.Height, Registered: true, PublicKey: public,
		Version: response.KeyVersion, RegistrationSequence: response.RegistrationSequence,
	}, nil
}

func queryContextAtHeight(ctx context.Context, height int64) context.Context {
	md, _ := metadata.FromOutgoingContext(ctx)
	if md == nil {
		md = metadata.MD{}
	}
	md.Set(grpctypes.GRPCBlockHeightHeader, strconv.FormatInt(height, 10))
	return metadata.NewOutgoingContext(ctx, md)
}
