//go:build pqc04cross

package app_test

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cmtcfg "github.com/cometbft/cometbft/config"
)

func TestPQC04FreshStageRetry(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_PQC04_MULTICHUNK", "1")
	t.Setenv("LQC_PQC04_FRESH_STAGE_RETRY", "1")
	TestPQC04GuardedP2PSnapshot(t)
}

func preparePQC04SnapshotHome(t *testing.T, identityHome string) string {
	t.Helper()
	home := t.TempDir()
	config := cmtcfg.DefaultConfig().SetRoot(home)
	cmtcfg.EnsureRoot(home)
	base := cmtcfg.DefaultConfig().SetRoot(identityHome)
	for _, pair := range [][2]string{
		{base.NodeKeyFile(), config.NodeKeyFile()},
		{base.PrivValidatorKeyFile(), config.PrivValidatorKeyFile()},
		{base.PrivValidatorStateFile(), config.PrivValidatorStateFile()},
	} {
		if err := os.WriteFile(pair[1], qshieldRead(t, pair[0]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func stageFiles(t *testing.T, home string) map[string][sha256.Size]byte {
	t.Helper()
	files := make(map[string][sha256.Size]byte)
	for _, dir := range []string{"data", "snapshots"} {
		if err := fs.WalkDir(os.DirFS(home), dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("unexpected staging file type: %s", path)
			}
			file, err := os.Open(filepath.Join(home, path))
			if err != nil {
				return err
			}
			defer file.Close()
			digest := sha256.New()
			if _, err := io.Copy(digest, file); err != nil {
				return err
			}
			files[path] = [sha256.Size]byte(digest.Sum(nil))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(files) == 0 {
		t.Fatal("no staged app, consensus, or snapshot files to audit")
	}
	return files
}

func checkPQC04StagePreserved(t *testing.T, home string, before map[string][sha256.Size]byte) {
	t.Helper()
	if after := stageFiles(t, home); !maps.Equal(before, after) {
		t.Fatal("fresh staging retry changed files in the previous staging home")
	}
	t.Logf("previous staging preserved: %d app, consensus, and snapshot file SHA-256 hashes match", len(before))
}

func requirePQC04DownloadedChunks(t *testing.T, log, sender string, chunks uint32) {
	t.Helper()
	last := strings.Index(log, "PQC_P2P_OFFER")
	for index := uint32(0); index < chunks; index++ {
		current := strings.Index(log, fmt.Sprintf("PQC_P2P_CHUNK_ACCEPT sender=%s index=%d\n", sender, index))
		if current <= last {
			t.Fatalf("restart did not download chunk %d again in order", index)
		}
		last = current
	}
	payload := fmt.Sprintf("PQC_P2P_MULTICHUNK_PAYLOAD_VERIFIED bytes=%d ", multiChunkPayloadBytes*multiChunkPayloadCount)
	if !strings.Contains(log, payload) {
		t.Fatal("missing restored extension verification")
	}
}
