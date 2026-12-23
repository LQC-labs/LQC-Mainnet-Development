//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"context"
	"errors"
	"strconv"

	sdk "github.com/cosmos/cosmos-sdk/types"
	gogogrpc "github.com/cosmos/gogoproto/grpc"
)

// observeWalletKeyPair performs two read-only queries pinned to the same
// observation version. It returns a result only when the two observations
// are identical. It is a consistency check, not endpoint authentication.
func observeWalletKeyPair(ctx context.Context, conn gogogrpc.ClientConn, account sdk.AccAddress, identity [32]byte, height int64) (WalletKeyState, error) {
	if ctx == nil || conn == nil || height < 1 {
		return WalletKeyState{}, errors.New("observation needs a context, reader and positive version")
	}
	if err := ctx.Err(); err != nil {
		return WalletKeyState{}, err
	}
	queryCtx := queryContextAtHeight(ctx, height)
	first, err := QueryWalletKey(queryCtx, conn, account, identity)
	if err != nil {
		return WalletKeyState{}, err
	}
	if first.Height != height {
		return WalletKeyState{}, errors.New("first observation version differs")
	}
	if err := ctx.Err(); err != nil {
		return WalletKeyState{}, err
	}
	second, err := QueryWalletKey(queryCtx, conn, account, identity)
	if err != nil {
		return WalletKeyState{}, err
	}
	if err := ctx.Err(); err != nil {
		return WalletKeyState{}, err
	}
	if first != second {
		return WalletKeyState{}, errors.New("pinned observations differ")
	}
	return first, nil
}

// PQC06SyntheticWalletObservation is a separate display DTO for the fixed
// synthetic fixture. It is not a registered-wallet proof, a live chain
// observation, a transaction, or a recovery authorization.
type PQC06SyntheticWalletObservation struct {
	Schema               string `json:"schema"`
	Scope                string `json:"scope"`
	FixtureHeight        string `json:"fixtureHeight"`
	Registered           bool   `json:"registered"`
	Version              string `json:"version"`
	RegistrationSequence string `json:"registrationSequence"`
	Consistency          string `json:"consistency"`
	RolloutStatus        string `json:"rolloutStatus"`
}

// QueryPQC06SyntheticWalletObservation reads only the existing fixed synthetic
// identity and serializes metadata without exposing the key or an account.
func QueryPQC06SyntheticWalletObservation(ctx context.Context, conn gogogrpc.ClientConn, fixtureHeight int64) (PQC06SyntheticWalletObservation, error) {
	fixture, identity := pqc06ReadOnlyFixtureIdentity()
	state, err := observeWalletKeyPair(ctx, conn, sdk.AccAddress(fixture[:]), identity, fixtureHeight)
	if err != nil {
		return PQC06SyntheticWalletObservation{}, err
	}
	return PQC06SyntheticWalletObservation{
		Schema: "PQC06-SYNTHETIC-WALLET-OBSERVATION-V1", Scope: pqc06ReadOnlyScope,
		FixtureHeight: strconv.FormatInt(state.Height, 10), Registered: state.Registered,
		Version: strconv.FormatUint(state.Version, 10), RegistrationSequence: strconv.FormatUint(state.RegistrationSequence, 10),
		Consistency: "MATCHED_READS_ONLY", RolloutStatus: "MAINNET_NO_GO",
	}, nil
}
