//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	gogogrpc "github.com/cosmos/gogoproto/grpc"
	ggrpc "google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

// In-memory connection: no sockets, no RPC endpoint, no production data.
type pqc06ReadOnlyFixtureConn struct {
	gogogrpc.ClientConn
	response pqc05.QueryWalletKeyResponse
	err      error
	calls    int
	method   string
	account  string
	height   string
}

func (c *pqc06ReadOnlyFixtureConn) Invoke(ctx context.Context, method string, in, out interface{}, _ ...ggrpc.CallOption) error {
	c.calls++
	c.method = method
	req, ok := in.(*pqc05.QueryWalletKeyRequest)
	dst, outOK := out.(*pqc05.QueryWalletKeyResponse)
	if !ok || !outOK || method != "/lqc.pqc05.v1.Query/WalletKey" {
		return errors.New("unexpected fixture query")
	}
	c.account = req.Account
	md, _ := metadata.FromOutgoingContext(ctx)
	values := md.Get(grpctypes.GRPCBlockHeightHeader)
	if len(values) != 1 {
		return errors.New("fixture height missing")
	}
	c.height = values[0]
	if c.err != nil {
		return c.err
	}
	*dst = c.response
	return nil
}

func TestPQC06ReadOnlySDKQueryBoundary(t *testing.T) {
	fixture, genesis := pqc06ReadOnlyFixtureIdentity()
	addr := sdk.AccAddress(fixture[:])
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, addr)
	if err != nil {
		t.Fatal(err)
	}
	type args struct {
		scope string
		account sdk.AccAddress
		genesis [32]byte
		height int64
		version uint64
		sequence uint64
	}
	valid := args{pqc06ReadOnlyScope,addr,genesis,23,1,1}
	type edit func(*args,*pqc06ReadOnlyFixtureConn)
	cases := []struct{
		name string
		modify edit
		wantOK bool
		calls int
	}{
		{"valid",func(a *args,c *pqc06ReadOnlyFixtureConn){},true,1},
		{"wrong_scope",func(a *args,c *pqc06ReadOnlyFixtureConn){a.scope="OTHER"},false,0},
		{"wrong_fixture_account",func(a *args,c *pqc06ReadOnlyFixtureConn){a.account=sdk.AccAddress(make([]byte,20))},false,0},
		{"wrong_fixture_genesis",func(a *args,c *pqc06ReadOnlyFixtureConn){a.genesis=[32]byte{}},false,0},
		{"zero_expected_height",func(a *args,c *pqc06ReadOnlyFixtureConn){a.height=0},false,0},
		{"zero_expected_version",func(a *args,c *pqc06ReadOnlyFixtureConn){a.version=0},false,0},
		{"zero_expected_sequence",func(a *args,c *pqc06ReadOnlyFixtureConn){a.sequence=0},false,0},
		{"exhausted_version",func(a *args,c *pqc06ReadOnlyFixtureConn){a.version=^uint64(0)},false,0},
		{"exhausted_sequence",func(a *args,c *pqc06ReadOnlyFixtureConn){a.sequence=^uint64(0)},false,0},
		{"query_error",func(a *args,c *pqc06ReadOnlyFixtureConn){c.err=errors.New("fixture query unavailable")},false,1},
		{"response_account",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.Account="OTHER"},false,1},
		{"response_genesis",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.GenesisCommitment=make([]byte,32)},false,1},
		{"response_chain",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.EvmChainId=0},false,1},
		{"response_height",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.Height=22},false,1},
		{"unregistered",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.Registered=false;c.response.QuantumKey=nil;c.response.KeyVersion=0;c.response.RegistrationSequence=0},false,1},
		{"response_version",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.KeyVersion=2},false,1},
		{"response_sequence",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.RegistrationSequence=2},false,1},
		{"empty_key_observation",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.QuantumKey[0]=0},false,1},
		{"wrong_key_length",func(a *args,c *pqc06ReadOnlyFixtureConn){c.response.QuantumKey=[]byte{1}},false,1},
	}
	for _,tc:=range cases {
		t.Run(tc.name,func(t *testing.T){
			a:=valid
			key:=make([]byte,mldsa65.PublicKeySize)
			key[0]=1 // deliberately not a real ML-DSA key
			c:= &pqc06ReadOnlyFixtureConn{response:pqc05.QueryWalletKeyResponse{
				Account:address,GenesisCommitment:append([]byte(nil),genesis[:]...),EvmChainId:qshield.TestEVMChainID,
				Height:23,Registered:true,QuantumKey:key,KeyVersion:1,RegistrationSequence:1,
			}}
			tc.modify(&a,c)
			got,err:=QueryPQC06RecoveryPreview(context.Background(),c,a.scope,a.account,a.genesis,a.height,a.version,a.sequence)
			if c.calls!=tc.calls { t.Fatalf("unexpected fixture calls: %d",c.calls) }
			if tc.calls==1 && (c.method!="/lqc.pqc05.v1.Query/WalletKey" || c.account!=address || c.height!="23"){
				t.Fatal("existing SDK query target or committed height mismatch")
			}
			if !tc.wantOK {
				if err==nil || got!=(PQC06RecoveryQueryView{}) {t.Fatal("fixture denial returned a view")}
				return
			}
			if err!=nil || got!=(PQC06RecoveryQueryView{Height:23,Version:1,RegistrationSequence:1,Disposition:"PREVIEW_ONLY"}){
				t.Fatal("read-only fixture view mismatch")
			}
		})
	}
	t.Run("nil_connection",func(t *testing.T){
		got,err:=QueryPQC06RecoveryPreview(context.Background(),nil,valid.scope,valid.account,valid.genesis,23,1,1)
		if err==nil || got!=(PQC06RecoveryQueryView{}){t.Fatal("nil connection not denied")}
	})
	t.Run("cancelled_context",func(t *testing.T){
		ctx,cancel:=context.WithCancel(context.Background());cancel()
		conn:=&pqc06ReadOnlyFixtureConn{}
		got,err:=QueryPQC06RecoveryPreview(ctx,conn,valid.scope,valid.account,valid.genesis,23,1,1)
		if err==nil || got!=(PQC06RecoveryQueryView{}) || conn.calls!=0{t.Fatal("cancelled query not denied")}
	})
}
