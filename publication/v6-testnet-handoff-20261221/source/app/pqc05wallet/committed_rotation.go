//go:build pqc05cross

package pqc05wallet

import (
	"context"
	"errors"
	"strconv"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	ethkeys "github.com/cosmos/evm/crypto/ethsecp256k1"
	gogogrpc "github.com/cosmos/gogoproto/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
)

// CommittedRotationOptions describe a TEST rotation without requiring the
// caller to obtain the SDK account counters separately.
type CommittedRotationOptions struct {
	Genesis       [32]byte
	ExpiryHeight  uint64
	GasLimit      uint64
	Fee           sdk.Coin
	MinimumHeight int64
}

// SignKeyRotationAtCommit reads registration and SDK account metadata from
// the same committed height on a trusted TEST connection before signing.
func (c *Client) SignKeyRotationAtCommit(ctx context.Context, conn gogogrpc.ClientConn, owner *ethkeys.PrivKey,
	current, replacement *mldsa65.PrivateKey, opts CommittedRotationOptions,
) ([]byte, error) {
	txOpts := EnrollmentOptions{Genesis: opts.Genesis, ExpiryHeight: opts.ExpiryHeight, GasLimit: opts.GasLimit, Fee: opts.Fee}
	state, err := readRotationState(ctx, conn, owner, current, replacement, txOpts, opts.MinimumHeight)
	if err != nil {
		return nil, err
	}
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, owner.PubKey().Address())
	if err != nil {
		return nil, err
	}
	height := strconv.FormatInt(state.Height, 10)

	var responseHeader metadata.MD
	response, err := authtypes.NewQueryClient(conn).AccountInfo(queryContextAtHeight(ctx, state.Height),
		&authtypes.QueryAccountInfoRequest{Address: address}, grpc.Header(&responseHeader))
	if err != nil {
		return nil, err
	}
	responseHeights := responseHeader.Get(grpctypes.GRPCBlockHeightHeader)
	if len(responseHeights) != 1 || responseHeights[0] != height {
		return nil, errors.New("account info response is not from the wallet key query height")
	}
	if response.Info == nil || response.Info.Address != address {
		return nil, errors.New("account info response does not match the TEST wallet address")
	}
	txOpts.AccountNumber = response.Info.AccountNumber
	txOpts.AccountSequence = response.Info.Sequence
	return c.SignKeyRotation(ctx, owner, current, replacement, RotationOptions{
		EnrollmentOptions: txOpts, CurrentKeyVersion: state.Version, RegistrationSequence: state.RegistrationSequence,
	})
}
