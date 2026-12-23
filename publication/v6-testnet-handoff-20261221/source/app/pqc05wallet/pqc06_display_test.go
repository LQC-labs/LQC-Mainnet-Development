//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

func TestPQC06DisplayDecimalPrecision(t *testing.T) {
	for _, tc := range []struct {
		name    string
		view    PQC06RecoveryQueryView
		h, v, s string
	}{
		{"fixture", PQC06RecoveryQueryView{23, 1, 1, "PREVIEW_ONLY"}, "23", "1", "1"},
		{"javascript_limit", PQC06RecoveryQueryView{9007199254740991, 9007199254740991, 9007199254740991, "PREVIEW_ONLY"}, "9007199254740991", "9007199254740991", "9007199254740991"},
		{"above_javascript_limit", PQC06RecoveryQueryView{9007199254740993, 9007199254740995, 9007199254740997, "PREVIEW_ONLY"}, "9007199254740993", "9007199254740995", "9007199254740997"},
		{"largest_supported", PQC06RecoveryQueryView{math.MaxInt64, math.MaxUint64 - 1, math.MaxUint64 - 2, "PREVIEW_ONLY"}, "9223372036854775807", "18446744073709551614", "18446744073709551613"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := tc.view
			d, err := tc.view.Display()
			if err != nil {
				t.Fatal(err)
			}
			want := PQC06PreviewDisplay{"PQC06-TEST-PREVIEW-DISPLAY-V1", pqc06ReadOnlyScope, tc.h, tc.v, tc.s, "PREVIEW_ONLY"}
			if d != want {
				t.Fatalf("display = %+v", d)
			}
			b, err := tc.view.MarshalDisplayJSON()
			if err != nil {
				t.Fatal(err)
			}
			b2, err := tc.view.MarshalDisplayJSON()
			if err != nil || !bytes.Equal(b, b2) || tc.view != before {
				t.Fatal("non-deterministic display or modified view")
			}
			var fields map[string]interface{}
			if err := json.Unmarshal(b, &fields); err != nil {
				t.Fatal(err)
			}
			wantFields := map[string]interface{}{"schema": want.Schema, "scope": want.Scope, "height": tc.h, "version": tc.v, "registrationSequence": tc.s, "disposition": want.Disposition}
			if !reflect.DeepEqual(fields, wantFields) {
				t.Fatalf("unexpected display fields: %+v", fields)
			}
			t.Logf("DISPLAY_JSON=%s", b)
		})
	}
}

func TestPQC06DisplayUnavailableView(t *testing.T) {
	for _, tc := range []struct {
		name string
		view PQC06RecoveryQueryView
	}{
		{"empty", PQC06RecoveryQueryView{}},
		{"negative_height", PQC06RecoveryQueryView{-1, 1, 1, "PREVIEW_ONLY"}},
		{"zero_height", PQC06RecoveryQueryView{0, 1, 1, "PREVIEW_ONLY"}},
		{"zero_version", PQC06RecoveryQueryView{23, 0, 1, "PREVIEW_ONLY"}},
		{"zero_sequence", PQC06RecoveryQueryView{23, 1, 0, "PREVIEW_ONLY"}},
		{"unsupported_version", PQC06RecoveryQueryView{23, math.MaxUint64, 1, "PREVIEW_ONLY"}},
		{"unsupported_sequence", PQC06RecoveryQueryView{23, 1, math.MaxUint64, "PREVIEW_ONLY"}},
		{"not_preview", PQC06RecoveryQueryView{23, 1, 1, "UNAVAILABLE"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := tc.view.Display()
			if err == nil || d != (PQC06PreviewDisplay{}) {
				t.Fatal("unavailable view produced display")
			}
			b, err := tc.view.MarshalDisplayJSON()
			if err == nil || b != nil {
				t.Fatal("unavailable view produced JSON")
			}
		})
	}
}

func TestPQC06DisplayFromSyntheticQuery(t *testing.T) {
	fixture, genesis := pqc06ReadOnlyFixtureIdentity()
	addr := sdk.AccAddress(fixture[:])
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, addr)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name              string
		height            int64
		version, sequence uint64
		h, v, s           string
	}{
		{"fixture", 23, 1, 1, "23", "1", "1"},
		{"large_counters", 9007199254740993, 9007199254740995, 9007199254740997, "9007199254740993", "9007199254740995", "9007199254740997"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := make([]byte, mldsa65.PublicKeySize)
			key[0] = 1 // existing synthetic observation convention; not a real key.
			c := &pqc06ReadOnlyFixtureConn{response: pqc05.QueryWalletKeyResponse{
				Account: address, GenesisCommitment: append([]byte(nil), genesis[:]...), EvmChainId: qshield.TestEVMChainID,
				Height: tc.height, Registered: true, QuantumKey: key, KeyVersion: tc.version, RegistrationSequence: tc.sequence,
			}}
			view, err := QueryPQC06RecoveryPreview(context.Background(), c, pqc06ReadOnlyScope, addr, genesis, tc.height, tc.version, tc.sequence)
			if err != nil || c.calls != 1 {
				t.Fatalf("fixture query failed: %v", err)
			}
			b, err := view.MarshalDisplayJSON()
			if err != nil {
				t.Fatal(err)
			}
			var d PQC06PreviewDisplay
			if err := json.Unmarshal(b, &d); err != nil {
				t.Fatal(err)
			}
			if d.Height != tc.h || d.Version != tc.v || d.RegistrationSequence != tc.s ||
				d.Disposition != "PREVIEW_ONLY" || d.Scope != pqc06ReadOnlyScope ||
				d.Schema != "PQC06-TEST-PREVIEW-DISPLAY-V1" || c.calls != 1 {
				t.Fatal("query-to-display projection mismatch")
			}
			t.Logf("DISPLAY_JSON=%s", b)
		})
	}
}
