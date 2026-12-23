//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

type displayTestWriter func(p []byte) (int, error)

func (f displayTestWriter) Write(p []byte) (int, error) { return f(p) }

func TestPQC06WriteDisplayJSON(t *testing.T) {
	view := PQC06RecoveryQueryView{Height: 23, Version: 1, RegistrationSequence: 1, Disposition: "PREVIEW_ONLY"}
	t.Run("complete_record", func(t *testing.T) {
		var buf bytes.Buffer
		before := view
		if err := view.WriteDisplayJSON(&buf); err != nil {
			t.Fatal(err)
		}
		want, err := view.MarshalDisplayJSON()
		if err != nil || !bytes.Equal(buf.Bytes(), append(want, '\n')) || before != view {
			t.Fatal("incorrect display output")
		}
	})
	t.Run("unsupported_view_has_no_output", func(t *testing.T) {
		var buf bytes.Buffer
		if err := (PQC06RecoveryQueryView{}).WriteDisplayJSON(&buf); err == nil || buf.Len() != 0 {
			t.Fatal("unsupported view output")
		}
	})
	t.Run("nil_writer", func(t *testing.T) {
		if err := view.WriteDisplayJSON(nil); err == nil {
			t.Fatal("nil output accepted")
		}
	})
	t.Run("write_error", func(t *testing.T) {
		want := errors.New("fixture output unavailable")
		w := displayTestWriter(func(p []byte) (int, error) { return 0, want })
		if err := view.WriteDisplayJSON(w); !errors.Is(err, want) {
			t.Fatal("writer error not propagated")
		}
	})
	t.Run("short_write", func(t *testing.T) {
		w := displayTestWriter(func(p []byte) (int, error) { return len(p) - 1, nil })
		if err := view.WriteDisplayJSON(w); !errors.Is(err, io.ErrShortWrite) {
			t.Fatal("short write not reported")
		}
	})
}

// Directly exports actual results of the existing synthetic in-memory SDK
// query to caller-provided temporary files, not to the project or a chain.
func TestPQC06ExportQueryViewFiles(t *testing.T) {
	fixture, genesis := pqc06ReadOnlyFixtureIdentity()
	addr := sdk.AccAddress(fixture[:])
	address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, addr)
	if err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("LQC_PQC06_EXPORT_TEST_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	for _, tc := range []struct {
		name              string
		height            int64
		version, sequence uint64
	}{
		{"normal", 23, 1, 1},
		{"large", math.MaxInt64, math.MaxUint64 - 1, math.MaxUint64 - 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := make([]byte, mldsa65.PublicKeySize)
			key[0] = 1 // synthetic observation, not a real key.
			c := &pqc06ReadOnlyFixtureConn{response: pqc05.QueryWalletKeyResponse{
				Account: address, GenesisCommitment: append([]byte(nil), genesis[:]...), EvmChainId: qshield.TestEVMChainID,
				Height: tc.height, Registered: true, QuantumKey: key, KeyVersion: tc.version, RegistrationSequence: tc.sequence,
			}}
			view, err := QueryPQC06RecoveryPreview(context.Background(), c, pqc06ReadOnlyScope, addr, genesis, tc.height, tc.version, tc.sequence)
			if err != nil || c.calls != 1 {
				t.Fatalf("fixture query: %v", err)
			}
			path := filepath.Join(dir, tc.name+".json")
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				t.Fatal(err)
			}
			writeErr := view.WriteDisplayJSON(f)
			closeErr := f.Close()
			if writeErr != nil || closeErr != nil {
				t.Fatalf("export: %v; close: %v", writeErr, closeErr)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want, err := view.MarshalDisplayJSON()
			if err != nil || !bytes.Equal(got, append(want, '\n')) || c.calls != 1 {
				t.Fatal("file export did not match SDK display")
			}
			t.Logf("EXPORTED_TEST_RECORD=%s bytes=%d", tc.name, len(got))
		})
	}
}
