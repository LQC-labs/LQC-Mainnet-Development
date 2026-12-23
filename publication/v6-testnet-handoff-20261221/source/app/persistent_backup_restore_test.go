//go:build linux

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"
)

// This is a closed, empty TEST app DB fixture. It never initializes a chain,
// signs, submits a transaction, starts a node or backs up a live database.
func TestClosedPersistentFixtureBackupRestore(t *testing.T) {
	if home := os.Getenv("LQC_CLOSED_BACKUP_TEST_CHILD"); home != "" {
		a, err := OpenPersistent(log.NewNopLogger(), home)
		if err != nil {
			t.Fatal(err)
		}
		if a.SDK.LastBlockHeight() != 0 || a.SDK.ChainID() != "lqc-devnet-test-1" {
			t.Fatal("unexpected fixture identity or height")
		}
		if err := a.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	parent := t.TempDir()
	source := filepath.Join(parent, "source")
	restored := filepath.Join(parent, "restored")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(source, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	open := func(home string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestClosedPersistentFixtureBackupRestore$", "-test.v")
		cmd.Env = append(os.Environ(), "LQC_CLOSED_BACKUP_TEST_CHILD="+home)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("isolated app open/close: %v\n%s", err, out)
		}
		t.Logf("isolated app open/close %s: PASS", filepath.Base(home))
	}
	open(source)
	// Storage marker only, following the existing persistent reconnect test.
	// It is not a bank balance, SDK commit or wallet registration.
	key := []byte("lqc-closed-backup-test-marker")
	value := []byte("CLOSED_TEST_DB_FIXTURE_ONLY")
	d, err := dbm.NewDB("application", dbm.GoLevelDBBackend, filepath.Join(source, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSync(key, value); err != nil {
		_ = d.Close()
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	before := closedFixtureManifest(t, source)
	if len(before) == 0 {
		t.Fatal("empty snapshot")
	}
	if err := copyClosedFixture(source, restored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, closedFixtureManifest(t, restored)) {
		t.Fatal("copy digest differs")
	}
	t.Logf("closed fixture file digests matched: %d", len(before))
	open(restored)
	read, err := dbm.NewDB("application", dbm.GoLevelDBBackend, filepath.Join(restored, "data"))
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := read.Get(key)
	closeErr := read.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(got, value) {
		t.Fatal("restored storage marker differs")
	}
	for _, home := range []string{source, restored} {
		for _, path := range []string{"config/genesis.json", "config/node_key.json", "config/priv_validator_key.json"} {
			if _, err := os.Lstat(filepath.Join(home, path)); !os.IsNotExist(err) {
				t.Fatalf("unexpected fixture artifact: %s", path)
			}
		}
	}
	identityRel := "data/application.identity.json"
	if before[identityRel] == "" || closedFixtureManifest(t, restored)[identityRel] != before[identityRel] {
		t.Fatal("restored TEST identity differs")
	}
	if !reflect.DeepEqual(before, closedFixtureManifest(t, source)) {
		t.Fatal("source changed after backup and restore")
	}
	t.Log("closed TEST DB copy, independent app reopen, marker equality, original digest preservation: PASS; height=0")
}

func closedFixtureManifest(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("nonregular fixture entry")
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = fmt.Sprintf("%x", sha256.Sum256(raw))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Copy only this test's closed temporary fixture. This is not a production
// backup utility and deliberately has no CLI, remote or live-store inputs.
func copyClosedFixture(source, dest string) error {
	return filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.Mkdir(target, 0700)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("nonregular fixture entry")
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		syncErr := out.Sync()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if syncErr != nil {
			return syncErr
		}
		return closeErr
	})
}
