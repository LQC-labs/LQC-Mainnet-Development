//go:build pqc04cross

package app_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"

	cmtcfg "github.com/cometbft/cometbft/config"
	cmtstore "github.com/cometbft/cometbft/store"
	cmttypes "github.com/cometbft/cometbft/types"
)

func TestPQC04CommittedReadinessRestart(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	t.Setenv("LQC_QSHIELD_PQC04", "ready-restart")
	TestQShieldCometFourValidators(t)
}

func TestPQC04CommittedReadinessCrashReplay(t *testing.T) {
	if os.Getenv("LQC_RUN_QSHIELD_COMET") != "1" {
		t.Skip("explicit localhost CometBFT test opt-in")
	}
	for _, scenario := range []string{"ready-crash", "ready-crash-ahead"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("LQC_QSHIELD_PQC04", scenario)
			TestQShieldCometFourValidators(t)
		})
	}
}

// Damage only a scratch copy of the stopped node's DB. Keep the block and
// its block ID intact but reduce its stored certificate to two genuine votes.
func checkPQC04CopiedDB(t *testing.T, ctx context.Context, root, stoppedHome string) {
	t.Helper()
	copyHome := t.TempDir()
	if err := os.CopyFS(copyHome, os.DirFS(stoppedHome)); err != nil {
		t.Fatal(err)
	}
	config := cmtcfg.DefaultConfig().SetRoot(copyHome)
	db, err := cmtcfg.DefaultDBProvider(&cmtcfg.DBContext{ID: "blockstore", Config: config})
	if err != nil {
		t.Fatal(err)
	}
	func() {
		store := cmtstore.NewBlockStore(db)
		defer func() {
			if err := store.Close(); err != nil {
				t.Error(err)
			}
		}()
		proof := store.LoadBlockExtendedCommit(qshieldPQC04Activation)
		if proof == nil {
			t.Fatal("activation commit missing from copied database")
		}
		native := 0
		for i, signature := range proof.ExtendedSignatures {
			if signature.BlockIDFlag != cmttypes.BlockIDFlagCommit {
				continue
			}
			native++
			if native > 2 {
				proof.ExtendedSignatures[i] = cmttypes.NewExtendedCommitSigAbsent()
			}
		}
		if native != 3 {
			t.Fatalf("expected three original precommits, got %d", native)
		}
		raw, err := proof.ToProto().Marshal()
		if err != nil {
			t.Fatal(err)
		}
		if err := db.SetSync([]byte(fmt.Sprintf("EC:%d", qshieldPQC04Activation)), raw); err != nil {
			t.Fatal(err)
		}
	}()

	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, program, "-test.run=^TestQShieldCometWorker$", "-test.v")
	command.Env = append(os.Environ(),
		"LQC_COMET_QSHIELD_ROOT="+root,
		"LQC_COMET_QSHIELD_NODE=0",
		"LQC_QSHIELD_AUDIT_HOME="+copyHome,
		"GOMAXPROCS=2")
	output, err := command.CombinedOutput()
	t.Logf("%s", output)
	if err != nil {
		t.Fatal(err)
	}
}
