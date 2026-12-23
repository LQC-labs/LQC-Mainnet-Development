//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"context"
	"errors"
	"reflect"
	"testing"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	gogogrpc "github.com/cosmos/gogoproto/grpc"
	ggrpc "google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// pqc09CompatibilityConn records only the request surface needed to compare
// the legacy wallet query and the new read-only preview. It opens no network.
type pqc09CompatibilityConn struct {
	gogogrpc.ClientConn
	response pqc05.QueryWalletKeyResponse
	calls    int
	methods  []string
	accounts []string
	metadata []metadata.MD
}

func (c *pqc09CompatibilityConn) Invoke(ctx context.Context, method string, in, out interface{}, _ ...ggrpc.CallOption) error {
	c.calls++
	c.methods = append(c.methods, method)
	request, ok := in.(*pqc05.QueryWalletKeyRequest)
	response, outOK := out.(*pqc05.QueryWalletKeyResponse)
	if !ok || !outOK || method != "/lqc.pqc05.v1.Query/WalletKey" {
		return errors.New("unexpected wallet compatibility RPC")
	}
	c.accounts = append(c.accounts, request.Account)
	md, _ := metadata.FromOutgoingContext(ctx)
	c.metadata = append(c.metadata, md.Copy())
	*response = c.response
	return nil
}

func TestPQC06CompatibilityPreservesPQC05WalletQueryContract(t *testing.T) {
	fixture, genesis := pqc06ReadOnlyFixtureIdentity()
	account := sdk.AccAddress(fixture[:])
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, account)
	if err != nil {
		t.Fatal(err)
	}

	key := make([]byte, mldsa65.PublicKeySize)
	for i := range key {
		key[i] = byte(i%251 + 1) // synthetic observation bytes, never a real wallet key.
	}
	version, sequence := uint64(4), uint64(17)
	conn := &pqc09CompatibilityConn{response: pqc05.QueryWalletKeyResponse{
		Account: address, GenesisCommitment: append([]byte(nil), genesis[:]...),
		EvmChainId: qshield.TestEVMChainID, Height: 23, Registered: true,
		QuantumKey: key, KeyVersion: version, RegistrationSequence: sequence,
	}}

	callerMD := metadata.Pairs("x-wallet-client", "pqc05-sdk/1", "x-request-id", "pqc06-09-compat")
	ctx := metadata.NewOutgoingContext(context.Background(), callerMD)

	t.Run("legacy_query_return_and_request_are_unchanged", func(t *testing.T) {
		state, err := QueryWalletKey(ctx, conn, account, genesis)
		if err != nil {
			t.Fatal(err)
		}
		want := WalletKeyState{
			Height: 23, Registered: true, PublicKey: [mldsa65.PublicKeySize]byte(key),
			Version: version, RegistrationSequence: sequence,
		}
		if state != want {
			t.Fatalf("legacy query result changed: got height=%d registered=%t version=%d sequence=%d", state.Height, state.Registered, state.Version, state.RegistrationSequence)
		}
		if conn.calls != 1 || conn.methods[0] != "/lqc.pqc05.v1.Query/WalletKey" || conn.accounts[0] != address {
			t.Fatal("legacy SDK query method or account encoding changed")
		}
		if got := conn.metadata[0].Get("x-wallet-client"); !reflect.DeepEqual(got, []string{"pqc05-sdk/1"}) {
			t.Fatalf("legacy client metadata changed: %v", got)
		}
		if got := conn.metadata[0].Get("x-request-id"); !reflect.DeepEqual(got, []string{"pqc06-09-compat"}) {
			t.Fatalf("legacy request metadata changed: %v", got)
		}
		if got := conn.metadata[0].Get(grpctypes.GRPCBlockHeightHeader); len(got) != 0 {
			t.Fatalf("legacy query unexpectedly added a block-height header: %v", got)
		}
	})

	t.Run("preview_preserves_wallet_metadata_and_exposes_only_observation", func(t *testing.T) {
		view, err := QueryPQC06RecoveryPreview(ctx, conn, pqc06ReadOnlyScope, account, genesis, 23, version, sequence)
		if err != nil {
			t.Fatal(err)
		}
		want := PQC06RecoveryQueryView{Height: 23, Version: version, RegistrationSequence: sequence, Disposition: "PREVIEW_ONLY"}
		if view != want {
			t.Fatalf("preview return contract changed: got %+v", view)
		}
		if conn.calls != 2 || conn.methods[1] != "/lqc.pqc05.v1.Query/WalletKey" || conn.accounts[1] != address {
			t.Fatal("preview did not reuse the existing wallet query RPC")
		}
		md := conn.metadata[1]
		if got := md.Get("x-wallet-client"); !reflect.DeepEqual(got, []string{"pqc05-sdk/1"}) {
			t.Fatalf("preview dropped existing wallet-client metadata: %v", got)
		}
		if got := md.Get("x-request-id"); !reflect.DeepEqual(got, []string{"pqc06-09-compat"}) {
			t.Fatalf("preview dropped existing request metadata: %v", got)
		}
		if got := md.Get(grpctypes.GRPCBlockHeightHeader); !reflect.DeepEqual(got, []string{"23"}) {
			t.Fatalf("preview block-height request changed: %v", got)
		}

		// The caller's context stays unchanged; the preview's height selector
		// belongs only to its derived query context.
		original, _ := metadata.FromOutgoingContext(ctx)
		if got := original.Get("x-wallet-client"); !reflect.DeepEqual(got, []string{"pqc05-sdk/1"}) {
			t.Fatalf("caller wallet-client metadata mutated: %v", got)
		}
		if got := original.Get("x-request-id"); !reflect.DeepEqual(got, []string{"pqc06-09-compat"}) {
			t.Fatalf("caller request metadata mutated: %v", got)
		}
		if got := original.Get(grpctypes.GRPCBlockHeightHeader); len(got) != 0 {
			t.Fatalf("preview mutated caller block-height metadata: %v", got)
		}
		fields := reflect.TypeOf(view)
		wantFields := []string{"Height", "Version", "RegistrationSequence", "Disposition"}
		gotFields := make([]string, fields.NumField())
		for i := range gotFields {
			gotFields[i] = fields.Field(i).Name
		}
		if !reflect.DeepEqual(gotFields, wantFields) {
			t.Fatalf("preview data shape changed: %v", gotFields)
		}
	})
}
