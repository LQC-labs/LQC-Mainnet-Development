//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"context"
	"cosmossdk.io/log/v2"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	dbm "github.com/cosmos/cosmos-db"
	"os"
	"os/exec"
	"testing"
)

// Each application construction needs a fresh process. Do not reset Cosmos
// EVM's global chain configuration to permit multiple app instances.
func runObservationChild(t *testing.T, name string, repeat int) bool {
	t.Helper()
	if os.Getenv("LQC_PQC06_LOCAL_TEST_CHILD") == name {
		return true
	}
	for i := 0; i < repeat; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^"+name+"$", "-test.v")
		cmd.Env = append(os.Environ(), "LQC_PQC06_LOCAL_TEST_CHILD="+name)
		raw, err := cmd.CombinedOutput()
		t.Log(string(raw))
		if err != nil {
			t.Fatalf("separate observation process: %v", err)
		}
	}
	return false
}

func TestPQC06LocalApplicationObservation(t *testing.T) {
	if !runObservationChild(t, "TestPQC06LocalApplicationObservation", 2) {
		return
	}
	got, err := RunPQC06LocalObservation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := LocalObservationResult{"PQC06-LOCAL-EMPTY-STORE-NOT-A-CHAIN", "MAINNET_NO_GO", "1", false, "UNREGISTERED_OBSERVATION_ONLY"}
	if got != want {
		t.Fatalf("observation mismatch: %+v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := RunPQC06LocalObservation(ctx); err == nil || got != (LocalObservationResult{}) {
		t.Fatal("cancelled observation returned a result")
	}
}

func TestPQC06LocalObservationOrdinaryAppHasNoRoute(t *testing.T) {
	if !runObservationChild(t, "TestPQC06LocalObservationOrdinaryAppHasNoRoute", 1) {
		return
	}
	a, err := app.New(log.NewNopLogger(), dbm.NewMemDB(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	}()
	if a.SDK.GRPCQueryRouter().Route(observationRoute) != nil {
		t.Fatal("ordinary app unexpectedly exposes fixture query")
	}
}
