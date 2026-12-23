//go:build pqc05cross

package app_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/syndtr/goleveldb/leveldb/journal"
)

type enrollmentWALAppend struct {
	File   string
	Start  int64
	End    int64
	Target string
	Height int64
}

func TestPQC05SDKEnrollmentPartialWAL(t *testing.T) {
	runPQC05SDKEnrollmentWALCuts(t, "record-wal")
}

func TestPQC05SDKEnrollmentPartialKeyWAL(t *testing.T) {
	runPQC05SDKEnrollmentWALCuts(t, "record-enrollment-wal")
}

func runPQC05SDKEnrollmentWALCuts(t *testing.T, recordPhase string) {
	t.Helper()
	for _, cut := range []string{"mid-batch", "last-byte"} {
		t.Run(cut, func(t *testing.T) {
			runPQC05SDKEnrollmentWALRecovery(t, recordPhase, cut)
		})
	}
}

func TestPQC05SDKEnrollmentWALChecksumMismatch(t *testing.T) {
	t.Run("enrollment-tree", func(t *testing.T) {
		runPQC05SDKEnrollmentWALRecovery(t, "record-enrollment-wal", "checksum-mismatch")
	})
	t.Run("root-metadata", func(t *testing.T) {
		runPQC05SDKEnrollmentWALRecovery(t, "record-wal", "checksum-mismatch")
	})
}

func TestPQC05WalletSDKRotationWALRecovery(t *testing.T) {
	for _, target := range []string{"enrollment-tree", "root-metadata"} {
		t.Run(target, func(t *testing.T) {
			t.Setenv("LQC_PQC05_ROTATION_WAL_TARGET", target)
			for _, mutation := range []string{"mid-batch", "checksum-mismatch"} {
				t.Run(mutation, func(t *testing.T) {
					t.Setenv("LQC_PQC05_WAL_MUTATION", mutation)
					runPQC05SDKEnrollment(t, "original", "prepare", "rotation-record-wal", "edit-wal", "rotation-retry-commit", "verify-rotation-retry")
				})
			}
		})
	}
}

func runPQC05SDKEnrollmentWALRecovery(t *testing.T, recordPhase, mutation string) {
	t.Helper()
	t.Setenv("LQC_PQC05_WAL_MUTATION", mutation)
	runPQC05SDKEnrollment(t, "original", "prepare", recordPhase, "edit-wal", "retry-and-exit-after-commit", "verify-retry")
}

func enrollmentWALSnapshot(t *testing.T, home string) (string, int64) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(home, "application.db", "[0-9]*.log"))
	require.NoError(t, err)
	require.Len(t, matches, 1, "fixture must have a single active LevelDB journal")
	info, err := os.Stat(matches[0])
	require.NoError(t, err)
	return matches[0], info.Size()
}

func captureEnrollmentWALAppend(t *testing.T, home, target string, height int64, write func() error) error {
	t.Helper()
	path, start := enrollmentWALSnapshot(t, home)
	if err := write(); err != nil {
		return err
	}
	after, end := enrollmentWALSnapshot(t, home)
	require.Equal(t, path, after, "WAL must not rotate during the targeted batch")
	require.Greater(t, end-start, int64(32))
	record, err := json.Marshal(enrollmentWALAppend{File: filepath.Base(path), Start: start, End: end, Target: target, Height: height})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(home, "wal-append.json"), record, 0o600))
	t.Logf("captured actual %s WAL append %s offsets [%d,%d)", target, filepath.Base(path), start, end)
	return nil
}

// Count records with a complete checksum-verified payload, including across
// physical journal block boundaries. An incomplete final record is excluded.
func enrollmentWALRecords(t *testing.T, data []byte, dropper journal.Dropper) (int, []byte) {
	t.Helper()
	reader := journal.NewReader(bytes.NewReader(data), dropper, false, true)
	var count int
	var last []byte
	for {
		record, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return count, last
		}
		require.NoError(t, err)
		raw, err := io.ReadAll(record)
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return count, last
		}
		require.NoError(t, err)
		count++
		last = raw
	}
}

type enrollmentWALDropper func(error)

func (d enrollmentWALDropper) Drop(err error) { d(err) }

func editEnrollmentWAL(t *testing.T, home, mutation string) {
	t.Helper()
	encoded, err := os.ReadFile(filepath.Join(home, "wal-append.json"))
	require.NoError(t, err)
	var appendInfo enrollmentWALAppend
	require.NoError(t, json.Unmarshal(encoded, &appendInfo))
	path, size := enrollmentWALSnapshot(t, home)
	require.Equal(t, appendInfo.File, filepath.Base(path))
	require.Equal(t, appendInfo.End, size)
	require.Less(t, appendInfo.Start, appendInfo.End)
	require.Positive(t, appendInfo.Start)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	prefixRecords, _ := enrollmentWALRecords(t, data[:appendInfo.Start], nil)
	fullRecords, payload := enrollmentWALRecords(t, data, nil)
	require.Equal(t, prefixRecords+1, fullRecords, "the observed append is exactly one complete WAL record")
	switch appendInfo.Target {
	case "root-metadata":
		require.Contains(t, string(payload), "s/latest")
		require.Contains(t, string(payload), fmt.Sprintf("s/%d", appendInfo.Height))
	case "enrollment-tree":
		require.Contains(t, string(payload), "s/k:pqc05_enrollment_test/")
		require.NotContains(t, string(payload), "s/latest")
	default:
		t.Fatalf("unknown WAL record target %q", appendInfo.Target)
	}
	if mutation == "checksum-mismatch" {
		changeEnrollmentWALChecksum(t, path, data, prefixRecords, appendInfo)
		return
	}
	var offset int64
	switch mutation {
	case "mid-batch":
		offset = appendInfo.Start + (appendInfo.End-appendInfo.Start)/2
	case "last-byte":
		offset = appendInfo.End - 1
	default:
		t.Fatalf("unknown WAL mutation %q", mutation)
	}
	require.Greater(t, offset, appendInfo.Start)
	require.Less(t, offset, appendInfo.End)
	require.NoError(t, os.Truncate(path, offset))
	torn, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, data[:offset], torn, "only a WAL suffix should be removed")
	tornRecords, _ := enrollmentWALRecords(t, torn, nil)
	require.Equal(t, prefixRecords, tornRecords, "truncated WAL must retain prior records and lose only the final complete record")
	t.Logf("WAL %s cut at %d of %d bytes; %d prior valid records, height-%d %s record incomplete", appendInfo.File, offset, size, tornRecords, appendInfo.Height, appendInfo.Target)
}

func changeEnrollmentWALChecksum(t *testing.T, path string, original []byte, prefixRecords int, appendInfo enrollmentWALAppend) {
	t.Helper()
	// Flip one bit in the final payload byte. Keep record length and its
	// stored checksum intact, so LevelDB sees a complete record with bad CRC.
	offset := appendInfo.End - 1
	wal, err := os.OpenFile(path, os.O_WRONLY, 0)
	require.NoError(t, err)
	n, writeErr := wal.WriteAt([]byte{original[offset] ^ 1}, offset)
	syncErr := wal.Sync()
	closeErr := wal.Close()
	require.NoError(t, writeErr)
	require.Equal(t, 1, n)
	require.NoError(t, syncErr)
	require.NoError(t, closeErr)
	corrupt, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Len(t, corrupt, len(original))
	require.Equal(t, original[:offset], corrupt[:offset])
	require.Equal(t, byte(1), original[offset]^corrupt[offset])
	var mismatches int
	dropper := enrollmentWALDropper(func(err error) {
		var corruption *journal.ErrCorrupted
		require.ErrorAs(t, err, &corruption)
		if corruption.Reason == "checksum mismatch" {
			mismatches++
		}
	})
	recoveredRecords, _ := enrollmentWALRecords(t, corrupt, dropper)
	require.Equal(t, 1, mismatches, "the journal reader must detect a single CRC mismatch")
	require.Equal(t, prefixRecords, recoveredRecords)
	t.Logf("WAL %s kept %d bytes; one checksum mismatch in height-%d %s record, %d prior valid records",
		appendInfo.File, len(corrupt), appendInfo.Height, appendInfo.Target, recoveredRecords)
}
