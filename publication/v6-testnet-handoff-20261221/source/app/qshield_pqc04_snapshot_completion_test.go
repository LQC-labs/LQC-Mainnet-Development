//go:build pqc04cross

package app_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	cmtstate "github.com/cometbft/cometbft/state"
)

const snapshotCompletionName = "pqc04-snapshot-completion.json"

type snapshotCompletion struct {
	ChainID        string `json:"chain_id"`
	SnapshotHeight int64  `json:"snapshot_height"`
	CheckpointHash string `json:"checkpoint_hash"`
	AppHash        string `json:"app_hash"`
}

func (g p2pSnapshotGuard) RecordStagedStateSyncCompletion(state cmtstate.State) error {
	appCommit := g.application.SDK.LastCommitID()
	if state.LastBlockHeight != g.pin.Height || state.LastBlockHeight != appCommit.Version ||
		!bytes.Equal(state.AppHash, appCommit.Hash) || len(state.AppHash) != 32 {
		return fmt.Errorf("staged completion state differs from the pinned application commitment")
	}
	receipt := snapshotCompletion{
		ChainID: state.ChainID, SnapshotHeight: state.LastBlockHeight,
		CheckpointHash: hex.EncodeToString(g.pin.HeaderHash[:]),
		AppHash:        hex.EncodeToString(state.AppHash),
	}
	return writeSnapshotCompletion(g.home, receipt)
}

func writeSnapshotCompletion(home string, receipt snapshotCompletion) error {
	file, err := os.CreateTemp(home, ".pqc04-snapshot-completion-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if err := json.NewEncoder(file).Encode(receipt); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	// Publish atomically and refuse to overwrite an existing completion record.
	if err := os.Link(file.Name(), filepath.Join(home, snapshotCompletionName)); err != nil {
		return err
	}
	dir, err := os.Open(home)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func requirePQC04SnapshotCompletion(t *testing.T, home string, expected snapshotCompletion) {
	t.Helper()
	receipt, err := decodePQC04SnapshotCompletion(qshieldRead(t, filepath.Join(home, snapshotCompletionName)))
	if err != nil {
		t.Fatal(err)
	}
	if receipt != expected {
		t.Fatalf("completion record differs from verified snapshot: got %+v want %+v", receipt, expected)
	}
}

func decodePQC04SnapshotCompletion(data []byte) (snapshotCompletion, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return snapshotCompletion{}, fmt.Errorf("snapshot completion record is empty")
	}
	var fields struct {
		ChainID        *string `json:"chain_id"`
		SnapshotHeight *int64  `json:"snapshot_height"`
		CheckpointHash *string `json:"checkpoint_hash"`
		AppHash        *string `json:"app_hash"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	opening, err := decoder.Token()
	if err != nil {
		return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: %w", err)
	}
	if opening != json.Delim('{') {
		return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: expected object")
	}

	// Use the exact schema names, not the case-insensitive struct matching
	// performed by json.Unmarshal. Each required field may appear only once.
	seen := make(map[string]struct{}, 4)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: %w", err)
		}
		name, ok := token.(string)
		if !ok {
			return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: expected field name")
		}
		if _, exists := seen[name]; exists {
			return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: duplicate field %q", name)
		}
		seen[name] = struct{}{}

		var target any
		switch name {
		case "chain_id":
			target = &fields.ChainID
		case "snapshot_height":
			target = &fields.SnapshotHeight
		case "checkpoint_hash":
			target = &fields.CheckpointHash
		case "app_hash":
			target = &fields.AppHash
		default:
			return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: unknown field %q", name)
		}
		if err := decoder.Decode(target); err != nil {
			return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: field %q: %w", name, err)
		}
	}

	closing, err := decoder.Token()
	if err != nil {
		return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: %w", err)
	}
	if closing != json.Delim('}') {
		return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: expected end of object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: trailing content: %w", err)
		}
		return snapshotCompletion{}, fmt.Errorf("decode snapshot completion record: trailing JSON content")
	}
	switch {
	case fields.ChainID == nil:
		return snapshotCompletion{}, fmt.Errorf("snapshot completion record requires chain_id")
	case fields.SnapshotHeight == nil:
		return snapshotCompletion{}, fmt.Errorf("snapshot completion record requires snapshot_height")
	case fields.CheckpointHash == nil:
		return snapshotCompletion{}, fmt.Errorf("snapshot completion record requires checkpoint_hash")
	case fields.AppHash == nil:
		return snapshotCompletion{}, fmt.Errorf("snapshot completion record requires app_hash")
	}
	return snapshotCompletion{
		ChainID: *fields.ChainID, SnapshotHeight: *fields.SnapshotHeight,
		CheckpointHash: *fields.CheckpointHash, AppHash: *fields.AppHash,
	}, nil
}

func checkReopenedPQC04SnapshotCompletion(home string, expected snapshotCompletion, appHeight int64, appHash []byte) error {
	data, err := os.ReadFile(filepath.Join(home, snapshotCompletionName))
	if os.IsNotExist(err) {
		return fmt.Errorf("snapshot completion record is missing: %w", err)
	}
	if err != nil {
		return fmt.Errorf("read snapshot completion record: %w", err)
	}
	receipt, err := decodePQC04SnapshotCompletion(data)
	if err != nil {
		return err
	}
	if receipt.AppHash != hex.EncodeToString(appHash) {
		return fmt.Errorf("snapshot completion app hash differs from reopened app DB")
	}
	if receipt.SnapshotHeight != appHeight || receipt.SnapshotHeight != expected.SnapshotHeight {
		return fmt.Errorf("snapshot completion height differs from the reopened app DB or trusted snapshot height")
	}
	if receipt.ChainID != expected.ChainID {
		return fmt.Errorf("snapshot completion chain ID differs from trusted chain")
	}
	if receipt.CheckpointHash != expected.CheckpointHash {
		return fmt.Errorf("snapshot completion checkpoint hash differs from trusted checkpoint")
	}
	if receipt.AppHash != expected.AppHash {
		return fmt.Errorf("snapshot completion app hash differs from trusted app hash")
	}
	return nil
}

func requireNoPQC04SnapshotCompletion(t *testing.T, home string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(home, snapshotCompletionName)); !os.IsNotExist(err) {
		t.Fatalf("completion record present or inaccessible before native verification: %v", err)
	}
}

func TestPQC04SnapshotCompletionDoesNotOverwrite(t *testing.T) {
	home := t.TempDir()
	first := snapshotCompletion{ChainID: "lqc-test", SnapshotHeight: 8}
	if err := writeSnapshotCompletion(home, first); err != nil {
		t.Fatal(err)
	}
	second := first
	second.SnapshotHeight++
	if err := writeSnapshotCompletion(home, second); !os.IsExist(err) {
		t.Fatalf("second completion publication: %v", err)
	}
	requirePQC04SnapshotCompletion(t, home, first)
}
