//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"

	sdk "github.com/cosmos/cosmos-sdk/types"
	gogogrpc "github.com/cosmos/gogoproto/grpc"
)

// Deliberately fixed synthetic identities; never use a real wallet or genesis
// in this experiment. No transaction or recovery authorization is produced.
const pqc06ReadOnlyScope = "PQC06-SYNTHETIC-POLICY-NOT-A-CHAIN"

func pqc06ReadOnlyFixtureIdentity() ([20]byte, [32]byte) {
	return [20]byte{0x06, 0x01}, sha256.Sum256([]byte("PQC06-04-FIXTURE-NOT-A-CHAIN"))
}

// PQC06RecoveryQueryView contains only an observed fixture's public metadata.
// Disposition PREVIEW_ONLY is not a recovery decision or a signed receipt.
type PQC06RecoveryQueryView struct {
	Height               int64
	Version              uint64
	RegistrationSequence uint64
	Disposition          string
}

// QueryPQC06RecoveryPreview reuses the approved PQC-05 read-only query in a
// doubly build-tagged synthetic experiment. It does not mount a service,
// access a private key, change state, or approve or execute recovery.
func QueryPQC06RecoveryPreview(ctx context.Context, conn gogogrpc.ClientConn, scope string,
	account sdk.AccAddress, genesis [32]byte, expectedHeight int64,
	expectedVersion, expectedSequence uint64) (PQC06RecoveryQueryView, error) {
	fixture, fixtureGenesis := pqc06ReadOnlyFixtureIdentity()
	if ctx == nil || conn == nil || scope != pqc06ReadOnlyScope ||
		!bytes.Equal(account, fixture[:]) || genesis != fixtureGenesis ||
		expectedHeight < 1 || expectedVersion == 0 || expectedSequence == 0 ||
		expectedVersion == ^uint64(0) || expectedSequence == ^uint64(0) {
		return PQC06RecoveryQueryView{}, errors.New("invalid synthetic query expectation")
	}
	if err := ctx.Err(); err != nil {
		return PQC06RecoveryQueryView{}, err
	}
	state, err := QueryWalletKey(queryContextAtHeight(ctx, expectedHeight), conn, account, genesis)
	if err != nil {
		return PQC06RecoveryQueryView{}, err
	}
	if err := ctx.Err(); err != nil {
		return PQC06RecoveryQueryView{}, err
	}
	if !state.Registered || state.Height != expectedHeight ||
		state.Version != expectedVersion || state.RegistrationSequence != expectedSequence {
		return PQC06RecoveryQueryView{}, errors.New("fixture observation mismatch")
	}
	// Do not include even the placeholder public key in this view.
	return PQC06RecoveryQueryView{
		Height: state.Height, Version: state.Version,
		RegistrationSequence: state.RegistrationSequence, Disposition: "PREVIEW_ONLY",
	}, nil
}
