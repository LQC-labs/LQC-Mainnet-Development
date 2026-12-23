//go:build pqc04cross

package app_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPQC04SnapshotCompletionRestart(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_PQC04_MULTICHUNK", "1")
	t.Setenv("LQC_PQC04_COMPLETION_RESTART", "1")
	TestPQC04GuardedP2PSnapshot(t)
}

func auditPQC04CompletionRestart(t *testing.T, home string, cmd *exec.Cmd, expected snapshotCompletion) {
	t.Helper()
	record := filepath.Join(home, snapshotCompletionName)
	before := qshieldRead(t, record)
	cmd.Env = append(cmd.Env, "PQC_P2P_AUDIT_COMPLETION_RESTART=1", "PQC_P2P_TRUSTED_APPHASH="+expected.AppHash)
	output, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte("PQC_P2P_COMPLETION_REOPEN_VERIFIED")) {
		t.Fatalf("could not verify completion and app state after receiver restart: %v\n%s", err, output)
	}
	if !bytes.Equal(before, qshieldRead(t, record)) {
		t.Fatal("completion record changed during receiver restart")
	}
	t.Logf("receiver reopened with unchanged completion SHA-256=%x; %s", sha256.Sum256(before), bytes.TrimSpace(output))
}

// Each negative check uses a copy of the genuinely restored node directory.
func checkPQC04CompletionRestartDenials(t *testing.T, home string, newWorker func() *exec.Cmd, expected snapshotCompletion) {
	t.Helper()
	recordPath := filepath.Join(home, snapshotCompletionName)
	original := qshieldRead(t, recordPath)
	wrongAppHash := differentPQC04CompletionHash(t, expected.AppHash)
	wrongCheckpointHash := differentPQC04CompletionHash(t, expected.CheckpointHash)
	changeRecord := func(change func(*snapshotCompletion)) func() []byte {
		return func() []byte {
			record := expected
			change(&record)
			return marshalPQC04CompletionFixture(t, record)
		}
	}
	removeField := func(name string) func() []byte {
		return func() []byte {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(original, &fields); err != nil {
				t.Fatal(err)
			}
			if _, exists := fields[name]; !exists {
				t.Fatalf("normal completion record missing field %q", name)
			}
			delete(fields, name)
			return marshalPQC04CompletionFixture(t, fields)
		}
	}
	for _, scenario := range []struct {
		name   string
		reason string
		data   func() []byte
	}{
		{"missing-record", "snapshot completion record is missing", nil},
		{"empty-record", "snapshot completion record is empty", func() []byte { return nil }},
		{"whitespace-record", "snapshot completion record is empty", func() []byte { return []byte(" \n\t") }},
		{"malformed-json", "decode snapshot completion record", func() []byte {
			data := bytes.TrimSpace(original)
			return data[:len(data)-1]
		}},
		{"missing-chain-id", "snapshot completion record requires chain_id", removeField("chain_id")},
		{"missing-snapshot-height", "snapshot completion record requires snapshot_height", removeField("snapshot_height")},
		{"missing-checkpoint-hash", "snapshot completion record requires checkpoint_hash", removeField("checkpoint_hash")},
		{"missing-app-hash", "snapshot completion record requires app_hash", removeField("app_hash")},
		{"app-hash-mismatch", "snapshot completion app hash differs from reopened app DB",
			changeRecord(func(record *snapshotCompletion) { record.AppHash = wrongAppHash })},
		{"chain-id-mismatch", "snapshot completion chain ID differs from trusted chain",
			changeRecord(func(record *snapshotCompletion) { record.ChainID += "-other-test" })},
		{"snapshot-height-mismatch", "snapshot completion height differs from the reopened app DB or trusted snapshot height",
			changeRecord(func(record *snapshotCompletion) { record.SnapshotHeight++ })},
		{"checkpoint-hash-mismatch", "snapshot completion checkpoint hash differs from trusted checkpoint",
			changeRecord(func(record *snapshotCompletion) { record.CheckpointHash = wrongCheckpointHash })},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			copyHome := t.TempDir()
			if err := os.CopyFS(copyHome, os.DirFS(home)); err != nil {
				t.Fatal(err)
			}
			copyRecord := filepath.Join(copyHome, snapshotCompletionName)
			if scenario.data == nil {
				if err := os.Remove(copyRecord); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(copyRecord, scenario.data(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			worker := newWorker()
			worker.Env = append(worker.Env, "PQC_P2P_HOME="+copyHome,
				"PQC_P2P_AUDIT_COMPLETION_RESTART=1", "PQC_P2P_TRUSTED_APPHASH="+expected.AppHash)
			output, err := worker.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 ||
				!bytes.Contains(output, []byte(scenario.reason)) ||
				!bytes.Contains(output, []byte("PQC_P2P_COMPLETION_REOPEN_DENIED height=8 consensus=0 blockstore=0")) ||
				bytes.Contains(output, []byte("PQC_P2P_COMPLETION_REOPEN_VERIFIED")) ||
				bytes.Contains(output, []byte("PQC_P2P_OFFER")) {
				t.Fatalf("receiver audit did not fail closed: %v\n%s", err, output)
			}
			t.Logf("%s rejected; app height=8 consensus=0 blockstore=0; no completion verdict: %s", scenario.name, scenario.reason)
		})
	}
	if !bytes.Equal(original, qshieldRead(t, recordPath)) {
		t.Fatal("negative checks changed the original completion record")
	}
}

func marshalPQC04CompletionFixture(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Make a valid-length, different hash for the isolated comparison fixture.
func differentPQC04CompletionHash(t *testing.T, value string) string {
	t.Helper()
	hash, err := hex.DecodeString(value)
	if err != nil || len(hash) != sha256.Size {
		t.Fatal("invalid reference hash in completion fixture")
	}
	hash[0] ^= 1
	return hex.EncodeToString(hash)
}
