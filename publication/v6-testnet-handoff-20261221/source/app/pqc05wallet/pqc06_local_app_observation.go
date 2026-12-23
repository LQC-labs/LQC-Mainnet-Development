//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"

	"cosmossdk.io/log/v2"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	ggrpc "google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// localObservationConn forwards precisely one typed, read-only SDK query to
// the real BaseApp ABCI query router. No listener or transport is created.
type localObservationConn struct {
	app   *app.App
	calls int
}

const observationRoute = "/lqc.pqc05.v1.Query/WalletKey"

func (c *localObservationConn) Invoke(ctx context.Context, method string, in, out interface{}, _ ...ggrpc.CallOption) error {
	req, ok := in.(*pqc05.QueryWalletKeyRequest)
	dst, outOK := out.(*pqc05.QueryWalletKeyResponse)
	if ctx == nil || c == nil || c.app == nil || c.app.SDK == nil || !ok || req == nil || !outOK || dst == nil || method != observationRoute {
		return errors.New("unsupported local observation query")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.app.Profile.Chain != chainconfig.TestOnlyDevnetConfig().Chain {
		return errors.New("local observation requires TEST app")
	}
	account, _ := app.PQC06LocalObservationIdentity()
	address, err := sdk.Bech32ifyAddressBytes(c.app.Profile.Chain.Bech32Prefix, sdk.AccAddress(account[:]))
	if err != nil || req.Account != address {
		return errors.New("local observation requires fixed fixture account")
	}
	md, _ := metadata.FromOutgoingContext(ctx)
	heights := md.Get(grpctypes.GRPCBlockHeightHeader)
	if len(heights) != 1 {
		return errors.New("local observation requires a storage version")
	}
	height, err := strconv.ParseInt(heights[0], 10, 64)
	if err != nil || height != 1 {
		return errors.New("local observation requires storage version one")
	}
	raw, err := req.Marshal()
	if err != nil {
		return err
	}
	c.calls++
	response, err := c.app.SDK.Query(ctx, &abci.RequestQuery{Path: observationRoute, Data: raw, Height: height})
	if err != nil {
		return err
	}
	if response == nil || response.Code != 0 || response.Height != height {
		return errors.New("local application query unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return dst.Unmarshal(response.Value)
}
func (c *localObservationConn) NewStream(context.Context, *ggrpc.StreamDesc, string, ...ggrpc.CallOption) (ggrpc.ClientStream, error) {
	return nil, errors.New("streaming unavailable in local observation")
}

// LocalObservationResult is a distinct storage-only result, not the synthetic
// registered-wallet preview schema, a chain-height proof, or an approval.
type LocalObservationResult struct {
	Scope          string `json:"scope"`
	RolloutStatus  string `json:"rolloutStatus"`
	StorageVersion string `json:"storageVersion"`
	Registered     bool   `json:"registered"`
	Disposition    string `json:"disposition"`
}

// RunPQC06LocalObservation queries the actual application store through the
// existing SDK reader. This fresh empty memory DB has no accounts or keys.
// It commits an empty storage version solely for the local read regression;
// no InitChain, block finalization, transaction, consensus, or node startup.
func RunPQC06LocalObservation(ctx context.Context) (result LocalObservationResult, err error) {
	if ctx == nil {
		return result, errors.New("context required")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	home, err := os.MkdirTemp("", "lqc-pqc06-local-observation-")
	if err != nil {
		return result, err
	}
	defer func() {
		if e := os.RemoveAll(home); e != nil && err == nil {
			result = LocalObservationResult{}
			err = e
		}
	}()
	a, err := app.NewPQC06LocalObservationApp(log.NewNopLogger(), home)
	if err != nil {
		return result, err
	}
	defer func() {
		if e := a.Close(); e != nil && err == nil {
			result = LocalObservationResult{}
			err = e
		}
	}()
	if a.SDK.LastBlockHeight() != 0 || a.SDK.GRPCQueryRouter().Route(observationRoute) == nil ||
		a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRegisterWalletKey{}) != nil || a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRotateWalletKey{}) != nil {
		return result, errors.New("unexpected fixture app state or routes")
	}
	account, identity := app.PQC06LocalObservationIdentity()
	conn := &localObservationConn{app: a}
	queryCtx := queryContextAtHeight(ctx, 1)
	if _, err := QueryWalletKey(queryCtx, conn, sdk.AccAddress(account[:]), identity); err == nil || conn.calls != 1 {
		return result, errors.New("uncommitted fixture query must be unavailable")
	}
	// Version 1 is an empty storage checkpoint, not a blockchain block.
	id := a.SDK.CommitMultiStore().Commit()
	if id.Version != 1 {
		return result, errors.New("unexpected storage version")
	}
	before := a.SDK.LastCommitID()
	state, err := observeWalletKeyPair(ctx, conn, sdk.AccAddress(account[:]), identity, 1)
	if err != nil {
		return result, err
	}
	if state.Registered || state.Version != 0 || state.RegistrationSequence != 0 || state.Height != 1 {
		return result, errors.New("unexpected nonempty fixture observation")
	}
	after := a.SDK.LastCommitID()
	if conn.calls != 3 || before.Version != after.Version || !bytes.Equal(before.Hash, after.Hash) {
		return result, errors.New("fixture read changed storage")
	}
	return LocalObservationResult{"PQC06-LOCAL-EMPTY-STORE-NOT-A-CHAIN", "MAINNET_NO_GO", "1", false, "UNREGISTERED_OBSERVATION_ONLY"}, nil
}
