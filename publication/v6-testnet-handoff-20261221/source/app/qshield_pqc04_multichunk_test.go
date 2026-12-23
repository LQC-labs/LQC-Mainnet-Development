//go:build pqc04cross

package app_test

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha3"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"

	snapshottypes "github.com/cosmos/cosmos-sdk/store/v2/snapshots/types"
)

const (
	multiChunkPayloadBytes = 1 << 20
	multiChunkPayloadCount = 21
	multiChunkLoopbackRate = 64 << 20
)

func TestPQC04MultiChunkFailover(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_PQC04_MULTICHUNK", "1")
	TestPQC04GuardedP2PSnapshot(t)
}

// A deterministic, TEST-only snapshot extension forces multiple SDK chunks
// without changing committed app state or the SDK's normal chunk size.
type multiChunkFixture struct{}

func (multiChunkFixture) SnapshotName() string       { return "lqc-test-chunk-fixture" }
func (multiChunkFixture) SnapshotFormat() uint32     { return 1 }
func (multiChunkFixture) SupportedFormats() []uint32 { return []uint32{1} }

func (multiChunkFixture) SnapshotExtension(height uint64, write snapshottypes.ExtensionPayloadWriter) error {
	reader := newMultiChunkReader(height)
	payload := make([]byte, multiChunkPayloadBytes)
	for range multiChunkPayloadCount {
		if _, err := io.ReadFull(reader, payload); err != nil {
			return err
		}
		if err := write(payload); err != nil {
			return err
		}
	}
	return nil
}

func (multiChunkFixture) RestoreExtension(height uint64, format uint32, read snapshottypes.ExtensionPayloadReader) error {
	if format != 1 {
		return fmt.Errorf("unexpected fixture format %d", format)
	}
	reader := newMultiChunkReader(height)
	expected := make([]byte, multiChunkPayloadBytes)
	digest := sha256.New()
	for index := range multiChunkPayloadCount {
		payload, err := read()
		if err != nil {
			return fmt.Errorf("fixture payload %d: %w", index, err)
		}
		if _, err := io.ReadFull(reader, expected); err != nil {
			return err
		}
		if !bytes.Equal(payload, expected) {
			return fmt.Errorf("fixture payload %d differs from source", index)
		}
		digest.Write(payload)
	}
	if _, err := read(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("expected fixture EOF, got %v", err)
	}
	fmt.Printf("PQC_P2P_MULTICHUNK_PAYLOAD_VERIFIED bytes=%d sha256=%x\n", multiChunkPayloadBytes*multiChunkPayloadCount, digest.Sum(nil))
	return nil
}

func newMultiChunkReader(height uint64) io.Reader {
	stream := sha3.NewSHAKE256()
	fmt.Fprintf(stream, "LQC offline snapshot fixture height %d", height)
	return stream
}
