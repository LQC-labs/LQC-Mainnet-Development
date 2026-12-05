//go:build linux

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"
)

func TestPersistentDBReconnect(t *testing.T) {
	if home := os.Getenv("LQC_PERSISTENT_APP_HOME"); home != "" {
		a, err := OpenPersistent(log.NewNopLogger(), home)
		if err != nil {
			t.Fatal(err)
		}
		if a.SDK.LastBlockHeight() != 0 || a.SDK.ChainID() != "lqc-devnet-test-1" {
			t.Fatal("unexpected unstarted persistent app")
		}
		if err = a.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	home := filepath.Join(t.TempDir(), "home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(home, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	invoke := func() {
		command := exec.Command(os.Args[0], "-test.run=^TestPersistentDBReconnect$", "-test.v")
		command.Env = append(os.Environ(), "LQC_PERSISTENT_APP_HOME="+home)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("persistent child: %v\n%s", err, output)
		}
	}
	invoke()
	// A raw DB marker verifies actual storage survives process/app closure,
	// without manufacturing an SDK commit or generating any block.
	database, err := dbm.NewDB("application", dbm.GoLevelDBBackend, filepath.Join(home, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if err = database.SetSync([]byte("lqc-reconnect-test"), []byte("preserved")); err != nil {
		t.Fatal(err)
	}
	if err = database.Close(); err != nil {
		t.Fatal(err)
	}
	invoke()
	database, err = dbm.NewDB("application", dbm.GoLevelDBBackend, filepath.Join(home, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	value, err := database.Get([]byte("lqc-reconnect-test"))
	if err != nil || string(value) != "preserved" {
		t.Fatal("persistent DB data lost")
	}
}

func TestPersistentRejectsUntrustedPaths(t *testing.T) {
	for _, mode := range []string{"missing-home", "symlink-home", "identity-mismatch", "unidentified-db", "identity-symlink"} {
		t.Run(mode, func(t *testing.T) {
			parent := t.TempDir()
			home := filepath.Join(parent, "home")
			if mode != "missing-home" {
				if err := os.Mkdir(home, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(home, "data"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "symlink-home":
				linked := filepath.Join(parent, "link")
				if err := os.Symlink(home, linked); err != nil {
					t.Fatal(err)
				}
				home = linked
			case "identity-mismatch":
				if err := os.WriteFile(filepath.Join(home, "data/application.identity.json"), []byte(`{"Chain":{"CosmosChainID":"wrong"}}`), 0600); err != nil {
					t.Fatal(err)
				}
			case "unidentified-db":
				if err := os.Mkdir(filepath.Join(home, "data/application.db"), 0700); err != nil {
					t.Fatal(err)
				}
			case "identity-symlink":
				target := filepath.Join(parent, "identity")
				if err := os.WriteFile(target, []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, filepath.Join(home, "data/application.identity.json")); err != nil {
					t.Fatal(err)
				}
			}
			if a, err := OpenPersistent(log.NewNopLogger(), home); err == nil {
				a.Close()
				t.Fatal("untrusted home accepted")
			}
		})
	}
}

func TestCheckPersistentIdentityJSON(t *testing.T) {
	// This is the on-disk form emitted by the original TEST identity writer.
	const legacy = `{"Chain":{"NetworkKind":"devnet","CosmosChainID":"lqc-devnet-test-1","EVMChainID":917001,"Bech32Prefix":"lqctest","NativeDenom":"atest"},"MinimumGasPrice":"0atest"}`
	const reordered = `{
		"MinimumGasPrice": "0atest",
		"Chain": {
			"NativeDenom": "atest",
			"Bech32Prefix": "lqctest",
			"EVMChainID": 917001,
			"CosmosChainID": "lqc-devnet-test-1",
			"NetworkKind": "devnet"
		}
	}`
	for _, tc := range []struct {
		name, content, wantError string
	}{
		{"legacy", legacy, ""},
		{"reordered-and-whitespace", reordered + "\n\t", ""},
		{"second-json-value", legacy + ` {}`, "multiple JSON values"},
		{"invalid-trailing-data", legacy + " extra", "trailing data"},
		{"unknown-chain-field", strings.Replace(legacy, `"Chain":{`, `"Chain":{"UnexpectedIdentityField":true,`, 1), `unknown field "UnexpectedIdentityField"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "home")
			if err := os.Mkdir(home, 0700); err != nil {
				t.Fatal(err)
			}
			data := filepath.Join(home, "data")
			if err := os.Mkdir(data, 0700); err != nil {
				t.Fatal(err)
			}
			identity := filepath.Join(data, "application.identity.json")
			if err := os.WriteFile(identity, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			err := CheckPersistentIdentity(home)
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("expected %q, got %v", tc.wantError, err)
			}
			after, err := os.ReadFile(identity)
			if err != nil || string(after) != tc.content {
				t.Fatalf("identity file changed: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(data, "application.db")); !os.IsNotExist(err) {
				t.Fatalf("identity check created an application DB: %v", err)
			}
		})
	}
}
