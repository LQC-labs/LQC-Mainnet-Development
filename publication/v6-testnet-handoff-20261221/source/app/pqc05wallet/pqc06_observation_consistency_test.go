//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
	ggrpc "google.golang.org/grpc"
)

// In-memory static fixture reader; no real wallet, registration, private key,
// external endpoint or stored chain state is created.
type pairedFixtureConn struct {
	pqc06ReadOnlyFixtureConn
	second    pqc05.QueryWalletKeyResponse
	secondErr error
}

func (c *pairedFixtureConn) Invoke(ctx context.Context, method string, in, out interface{}, opts ...ggrpc.CallOption) error {
	if c.calls == 1 {
		c.response = c.second
		c.err = c.secondErr
	}
	return c.pqc06ReadOnlyFixtureConn.Invoke(ctx, method, in, out, opts...)
}

func TestPQC06SyntheticWalletObservationConsistency(t *testing.T) {
	fixture, identity := pqc06ReadOnlyFixtureIdentity()
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, sdk.AccAddress(fixture[:]))
	if err != nil {
		t.Fatal(err)
	}
	const height int64 = 9007199254740993
	empty := pqc05.QueryWalletKeyResponse{Account: address, GenesisCommitment: identity[:], EvmChainId: qshield.TestEVMChainID, Height: height}
	filled := empty
	filled.Registered = true
	filled.KeyVersion = 9007199254740995
	filled.RegistrationSequence = 9007199254740997
	filled.QuantumKey = make([]byte, mldsa65.PublicKeySize)
	filled.QuantumKey[0] = 1
	cases := []struct {
		name                      string
		first, second             pqc05.QueryWalletKeyResponse
		secondErr                 error
		valid                     bool
		wantVersion, wantSequence string
	}{
		{"unregistered", empty, empty, nil, true, "0", "0"},
		{"registered-metadata", filled, filled, nil, true, "9007199254740995", "9007199254740997"},
		{"reader-unavailable", empty, empty, errors.New("fixture reader unavailable"), false, "", ""},
		{"inconsistent-observations", empty, filled, nil, false, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &pairedFixtureConn{pqc06ReadOnlyFixtureConn: pqc06ReadOnlyFixtureConn{response: tc.first}, second: tc.second, secondErr: tc.secondErr}
			got, err := QueryPQC06SyntheticWalletObservation(context.Background(), c, height)
			if c.calls != 2 {
				t.Fatalf("want two reads, got %d", c.calls)
			}
			if !tc.valid {
				if err == nil || got != (PQC06SyntheticWalletObservation{}) {
					t.Fatal("inconsistent read returned display")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := PQC06SyntheticWalletObservation{Schema: "PQC06-SYNTHETIC-WALLET-OBSERVATION-V1", Scope: pqc06ReadOnlyScope, FixtureHeight: "9007199254740993", Registered: tc.first.Registered, Version: tc.wantVersion, RegistrationSequence: tc.wantSequence, Consistency: "MATCHED_READS_ONLY", RolloutStatus: "MAINNET_NO_GO"}
			if got != want {
				t.Fatalf("display mismatch: %+v", got)
			}
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			if len(fields) != 8 {
				t.Fatalf("unexpected metadata fields: %d", len(fields))
			}
			t.Logf("synthetic observation %s: %s", tc.name, raw)
		})
	}
	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		c := &pairedFixtureConn{}
		got, err := QueryPQC06SyntheticWalletObservation(ctx, c, height)
		if err == nil || c.calls != 0 || got != (PQC06SyntheticWalletObservation{}) {
			t.Fatal("cancelled observation produced a result")
		}
	})
}
