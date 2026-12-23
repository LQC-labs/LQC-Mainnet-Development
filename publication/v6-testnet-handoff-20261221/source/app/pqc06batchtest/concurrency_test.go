//go:build linux && pqc05cross && pqc06cross

package pqc06batchtest

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
)

type concurrentCheckpoint struct {
	Home          string `json:"home"`
	Count         uint32 `json:"count"`
	Version       int64  `json:"version"`
	CommitHash    string `json:"commit_hash"`
	RecordsSHA256 string `json:"records_sha256"`
}

// TestPQC06BatchConcurrentConsistency exercises only the existing TEST API.
// Separate child processes perform concurrent mutations and restart recovery,
// respecting the Core test harness's one chain-config initialization per process.
func TestPQC06BatchConcurrentConsistency(t *testing.T) {
	phase := os.Getenv("LQC_PQC06_CONCURRENT_PHASE")
	if phase == "exercise" {
		runConcurrentBatchExercise(t)
		return
	}
	if phase == "verify" {
		runConcurrentBatchRestart(t)
		return
	}

	report, err := os.CreateTemp("", "lqc-pqc06-concurrent-checkpoint-*.json")
	if err != nil {
		t.Fatal(err)
	}
	reportPath := report.Name()
	if err = report.Close(); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(reportPath)

	cmd := exec.Command(os.Args[0], "-test.run=^TestPQC06BatchConcurrentConsistency$", "-test.v")
	cmd.Env = append(os.Environ(), "LQC_PQC06_CONCURRENT_PHASE=exercise", "LQC_PQC06_CONCURRENT_REPORT="+reportPath)
	if output, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("concurrent TEST worker failed: %v\n%s", runErr, output)
	}
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	var checkpoint concurrentCheckpoint
	if err = json.Unmarshal(raw, &checkpoint); err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(checkpoint.Home) || filepath.Dir(checkpoint.Home) != filepath.Clean(os.TempDir()) ||
		!strings.HasPrefix(filepath.Base(checkpoint.Home), "lqc-pqc06-test-request-") {
		t.Fatalf("worker returned unexpected TEST home %q", checkpoint.Home)
	}
	defer func() {
		if err := os.RemoveAll(checkpoint.Home); err != nil {
			t.Errorf("remove test-owned TEST fixture: %v", err)
		}
	}()

	cmd = exec.Command(os.Args[0], "-test.run=^TestPQC06BatchConcurrentConsistency$", "-test.v")
	cmd.Env = append(os.Environ(), "LQC_PQC06_CONCURRENT_PHASE=verify", "LQC_PQC06_CONCURRENT_HOME="+checkpoint.Home,
		"LQC_PQC06_CONCURRENT_COUNT="+fmt.Sprint(checkpoint.Count),
		"LQC_PQC06_CONCURRENT_VERSION="+fmt.Sprint(checkpoint.Version),
		"LQC_PQC06_CONCURRENT_COMMIT="+checkpoint.CommitHash,
		"LQC_PQC06_CONCURRENT_RECORDS="+checkpoint.RecordsSHA256)
	if output, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("restart TEST worker failed: %v\n%s", runErr, output)
	}
}

func runConcurrentBatchExercise(t *testing.T) {
	ctx := context.Background()
	store, err := app.NewPQC06TestRequestStore(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pqc05wallet.AppendPQC06TestRequestBatch(ctx, store, 0, 128); err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}

	const readers = 8
	start := make(chan struct{})
	errs := make(chan error, readers+1)
	var wg sync.WaitGroup
	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func(reader int) {
			defer wg.Done()
			<-start
			var lastVersion int64
			for i := 0; i < 64; i++ {
				index := uint32(1 + ((reader*64+i)*37)%1152)
				id, idErr := app.PQC06TestBatchRecordID(index)
				if idErr != nil {
					errs <- idErr
					return
				}
				view, observeErr := pqc05wallet.ObservePQC06TestBatchRequest(ctx, store, id)
				if observeErr != nil {
					errs <- observeErr
					return
				}
				if view.Core.Count != 128 && view.Core.Count != 1152 {
					errs <- fmt.Errorf("reader saw non-atomic count %d", view.Core.Count)
					return
				}
				if view.Core.StorageVersion < lastVersion || view.WalletRegistered || view.WalletStorageVersion != view.Core.StorageVersion ||
					view.Core.Authority != "NO_AUTHORIZATION" || view.Core.RolloutStatus != "MAINNET_NO_GO" {
					errs <- fmt.Errorf("reader saw inconsistent Core/SDK checkpoint: %+v", view)
					return
				}
				hash, decodeErr := hex.DecodeString(view.Core.CommitHash)
				if decodeErr != nil || len(hash) != 32 {
					errs <- fmt.Errorf("invalid commit hash %q", view.Core.CommitHash)
					return
				}
				lastVersion = view.Core.StorageVersion
			}
		}(r)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		_, appendErr := pqc05wallet.AppendPQC06TestRequestBatch(ctx, store, 128, 1024)
		errs <- appendErr
	}()
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			_ = store.Dispose()
			t.Fatal(err)
		}
	}

	before, err := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, store)
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	if before.Count != 1152 || before.Statuses["DRAFT"] != 1152 || len(before.CommitHash) != 64 {
		_ = store.Dispose()
		t.Fatalf("append checkpoint mismatch: %+v", before)
	}

	start = make(chan struct{})
	results := make(chan error, readers)
	transitionReadErrors := make(chan error, readers)
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func(reader int) {
			defer wg.Done()
			<-start
			var lastVersion int64
			for n := 0; n < 64; n++ {
				index := uint32(1 + ((reader*64+n)*53)%1152)
				id, idErr := app.PQC06TestBatchRecordID(index)
				if idErr != nil {
					transitionReadErrors <- idErr
					return
				}
				view, observeErr := pqc05wallet.ObservePQC06TestBatchRequest(ctx, store, id)
				if observeErr != nil {
					transitionReadErrors <- observeErr
					return
				}
				if view.Core.Count != 1152 || (view.Core.Request.Status != "DRAFT" && view.Core.Request.Status != "SUBMITTED") ||
					view.Core.StorageVersion < lastVersion || view.WalletStorageVersion != view.Core.StorageVersion {
					transitionReadErrors <- fmt.Errorf("reader saw inconsistent transition checkpoint: %+v", view)
					return
				}
				hash, decodeErr := hex.DecodeString(view.Core.CommitHash)
				if decodeErr != nil || len(hash) != 32 {
					transitionReadErrors <- fmt.Errorf("reader saw invalid transition commit hash %q", view.Core.CommitHash)
					return
				}
				lastVersion = view.Core.StorageVersion
			}
		}(i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, transitionErr := pqc05wallet.AdvancePQC06TestRequestBatchRange(ctx, store, 1, 0, app.PQC06TestSubmit, 1)
			results <- transitionErr
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(transitionReadErrors)
	for readErr := range transitionReadErrors {
		if readErr != nil {
			_ = store.Dispose()
			t.Fatal(readErr)
		}
	}
	accepted := 0
	for transitionErr := range results {
		if transitionErr == nil {
			accepted++
		}
	}
	if accepted != 1 {
		_ = store.Dispose()
		t.Fatalf("accepted competing transitions=%d, want 1", accepted)
	}
	after, err := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, store)
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	if after.Count != before.Count || after.Statuses["SUBMITTED"] != before.Count || after.StorageVersion != before.StorageVersion+1 || after.CommitHash == before.CommitHash {
		_ = store.Dispose()
		t.Fatalf("transition commit mismatch: before=%+v after=%+v", before, after)
	}
	home, err := store.TestHome()
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	checkpoint := concurrentCheckpoint{Home: home, Count: after.Count, Version: after.StorageVersion, CommitHash: after.CommitHash, RecordsSHA256: after.RecordsSHA256}
	raw, err := json.Marshal(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(os.Getenv("LQC_PQC06_CONCURRENT_REPORT"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func runConcurrentBatchRestart(t *testing.T) {
	ctx := context.Background()
	store, err := app.OpenExistingPQC06TestRequestStore(ctx, os.Getenv("LQC_PQC06_CONCURRENT_HOME"))
	if err != nil {
		t.Fatal(err)
	}
	got, verifyErr := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, store)
	if verifyErr != nil {
		_ = store.Close()
		t.Fatal(verifyErr)
	}
	if got.Count != 1152 || got.Count != uint32(mustUint(t, "LQC_PQC06_CONCURRENT_COUNT")) ||
		got.StorageVersion != mustInt(t, "LQC_PQC06_CONCURRENT_VERSION") || got.CommitHash != os.Getenv("LQC_PQC06_CONCURRENT_COMMIT") ||
		got.RecordsSHA256 != os.Getenv("LQC_PQC06_CONCURRENT_RECORDS") || got.Statuses["SUBMITTED"] != 1152 {
		_ = store.Close()
		t.Fatalf("restart changed concurrent checkpoint: %+v", got)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
}

func mustUint(t *testing.T, key string) uint64 {
	t.Helper()
	var n uint64
	if _, err := fmt.Sscan(os.Getenv(key), &n); err != nil {
		t.Fatal(err)
	}
	return n
}
func mustInt(t *testing.T, key string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscan(os.Getenv(key), &n); err != nil {
		t.Fatal(err)
	}
	return n
}
