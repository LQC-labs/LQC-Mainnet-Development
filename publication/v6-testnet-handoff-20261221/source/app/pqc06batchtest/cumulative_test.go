//go:build linux && pqc05cross && pqc06cross

// Package pqc06batchtest contains an opt-in local integration/performance harness.
package pqc06batchtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/pqc05wallet"
)

type queryStats struct {
	Count  int     `json:"count"`
	MeanMS float64 `json:"mean_ms"`
	MaxMS  float64 `json:"max_ms"`
	P95MS  float64 `json:"p95_ms"`
}
type workerResult struct {
	Phase            string                      `json:"phase"`
	ProcessMS        float64                     `json:"controller_process_ms,omitempty"`
	OpenMS           float64                     `json:"open_ms"`
	AppendMS         float64                     `json:"append_ms"`
	TransitionMS     float64                     `json:"transition_ms"`
	VerifyMS         float64                     `json:"verify_ms"`
	BackupMS         float64                     `json:"backup_ms"`
	SoakDurationMS   float64                     `json:"soak_duration_ms"`
	SoakQueries      uint64                      `json:"soak_queries"`
	SoakFullScans    uint64                      `json:"soak_full_scans"`
	SoakQueryStats   queryStats                  `json:"soak_query_stats"`
	SoakMaxHeapInuse uint64                      `json:"soak_max_heap_inuse_after_gc_bytes"`
	QueryMS          []float64                   `json:"query_ms"`
	Integrity        app.PQC06TestBatchIntegrity `json:"integrity"`
	HeapAlloc        uint64                      `json:"heap_alloc_bytes"`
	TotalAlloc       uint64                      `json:"total_alloc_bytes"`
	HeapInuse        uint64                      `json:"heap_inuse_bytes"`
	Envelope         json.RawMessage             `json:"envelope,omitempty"`
	Backup           string                      `json:"backup,omitempty"`
	Receipt          string                      `json:"receipt,omitempty"`
}
type stageResult struct {
	Scale                 uint32       `json:"scale"`
	Phase                 string       `json:"phase"`
	ProcessMS             float64      `json:"process_ms"`
	Worker                workerResult `json:"worker"`
	HomeBytes             uint64       `json:"home_bytes"`
	GrowthSinceStartBytes int64        `json:"growth_since_start_bytes"`
	SDKQueryStats         queryStats   `json:"sdk_query_stats"`
}
type finalReport struct {
	Scope                string        `json:"scope"`
	GoVersion            string        `json:"go_version"`
	SingleDatabase       bool          `json:"single_database"`
	Restarted            bool          `json:"process_restart_verified"`
	RestoreMatchesSource bool          `json:"restored_record_digest_matches_source"`
	Stages               []stageResult `json:"stages"`
	Query                queryStats    `json:"sdk_query_stats"`
	BackupMS             float64       `json:"backup_ms"`
	RestoreMS            float64       `json:"restore_ms"`
	BackupBytes          uint64        `json:"backup_bytes"`
	BackupStats          queryStats    `json:"backup_stats"`
	RestoreStats         queryStats    `json:"restore_stats"`
	Soak                 workerResult  `json:"long_run_soak"`
	InitialHomeBytes     uint64        `json:"initial_home_bytes"`
	FinalHomeBytes       uint64        `json:"final_home_bytes"`
	ClientReport         string        `json:"client_report"`
	Notes                []string      `json:"notes"`
}

func homeBytes(root string) uint64 {
	var n uint64
	_ = filepath.WalkDir(root, func(_ string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.Type().IsRegular() {
			if i, er := e.Info(); er == nil && i.Size() > 0 {
				n += uint64(i.Size())
			}
		}
		return nil
	})
	return n
}
func observeSamples(ctx context.Context, s *app.PQC06TestRequestStore, count uint32) ([]float64, []byte, error) {
	if count == 0 {
		return nil, nil, errors.New("empty batch")
	}
	samples := make([]float64, 30)
	var envelope []byte
	for i := 0; i < len(samples); i++ {
		index := uint32(1 + (uint64(i)*uint64(count-1))/uint64(len(samples)-1))
		id, _ := app.PQC06TestBatchRecordID(index)
		start := time.Now()
		view, err := pqc05wallet.ObservePQC06TestBatchRequest(ctx, s, id)
		samples[i] = float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			return nil, nil, err
		}
		if view.Core.Count != count || view.WalletRegistered || view.WalletStorageVersion != view.Core.StorageVersion {
			return nil, nil, errors.New("Core/PQC SDK batch observation mismatch")
		}
		if envelope == nil {
			envelope, err = json.Marshal(view)
			if err != nil {
				return nil, nil, err
			}
		}
	}
	return samples, envelope, nil
}

// Worker runs one Core application in this process only. The controller starts
// a fresh test-binary process for each phase to honor global chain-config rules.
func TestPQC06BatchWorker(t *testing.T) {
	if os.Getenv("LQC_PQC06_BATCH_WORKER") != "1" {
		t.Skip("private TEST worker")
	}
	ctx := context.Background()
	phase := os.Getenv("LQC_PQC06_BATCH_PHASE")
	home := os.Getenv("LQC_PQC06_BATCH_HOME")
	if phase == "restore" {
		start := time.Now()
		s, err := app.RestorePQC06TestRequestBackupWithReceipt(ctx, os.Getenv("LQC_PQC06_BATCH_BACKUP"), os.Getenv("LQC_PQC06_BATCH_RECEIPT"))
		if err != nil {
			t.Fatal(err)
		}
		verifyStart := time.Now()
		integrity, err := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
		if err != nil {
			_ = s.Dispose()
			t.Fatal(err)
		}
		queries, envelope, err := observeSamples(ctx, s, integrity.Count)
		if err != nil {
			_ = s.Dispose()
			t.Fatal(err)
		}
		if integrity.Count != 10000 || integrity.Statuses["CLOSED_NO_ACTION"] != 10000 {
			_ = s.Dispose()
			t.Fatalf("restored status counts invalid: %+v", integrity.Statuses)
		}
		result := workerResult{Phase: phase, OpenMS: float64(time.Since(start)) / float64(time.Millisecond), VerifyMS: float64(time.Since(verifyStart)) / float64(time.Millisecond), QueryMS: queries, Integrity: integrity, Envelope: envelope}
		if err = s.Dispose(); err != nil {
			t.Fatal(err)
		}
		emit(result)
		return
	}
	openStart := time.Now()
	s, err := app.OpenExistingPQC06TestRequestStore(ctx, home)
	if err != nil {
		t.Fatal(err)
	}
	openMS := float64(time.Since(openStart)) / float64(time.Millisecond)
	result := workerResult{Phase: phase, OpenMS: openMS}
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	switch phase {
	case "stage100":
		start := time.Now()
		_, err = pqc05wallet.AppendPQC06TestRequestBatch(ctx, s, 0, 100)
		result.AppendMS = float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			_ = s.Close()
			t.Fatal(err)
		}
		start = time.Now()
		result.Integrity, err = pqc05wallet.AdvancePQC06TestRequestBatchRangeVerified(ctx, s, 1, 100, app.PQC06TestSubmit, 1)
		result.TransitionMS = float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			_ = s.Close()
			t.Fatal(err)
		}
	case "crash1000", "crash10000":
		want, add := uint32(100), uint32(900)
		if phase == "crash10000" {
			want, add = 1000, 9000
		}
		start := time.Now()
		_, err = pqc05wallet.AppendPQC06TestRequestBatch(ctx, s, want, add)
		result.AppendMS = float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			_ = s.Close()
			t.Fatal(err)
		}
		runtime.GC()
		runtime.ReadMemStats(&m1)
		result.HeapAlloc = m1.HeapAlloc
		result.TotalAlloc = m1.TotalAlloc - m0.TotalAlloc
		result.HeapInuse = m1.HeapInuse
		raw, _ := json.Marshal(result)
		if out := os.Getenv("LQC_PQC06_BATCH_CRASH_RESULT"); out != "" {
			if er := os.WriteFile(out, raw, 0600); er != nil {
				t.Fatal(er)
			}
		}
		os.Exit(23)
	case "transition1000", "transition10000":
		start, count := uint32(101), uint32(900)
		if phase == "transition10000" {
			start, count = 1001, 9000
		}
		before, err := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
		if err != nil {
			_ = s.Close()
			t.Fatal(err)
		}
		started := time.Now()
		_, err = pqc05wallet.AdvancePQC06TestRequestBatchRange(ctx, s, start, count, app.PQC06TestSubmit, 1)
		result.TransitionMS = float64(time.Since(started)) / float64(time.Millisecond)
		if err != nil {
			_ = s.Close()
			t.Fatal(err)
		}
		if phase == "transition10000" {
			stable, er := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
			if er != nil {
				_ = s.Close()
				t.Fatal(er)
			}
			height := stable.StorageVersion
			if _, er = pqc05wallet.AppendPQC06TestRequestBatch(ctx, s, 1000, 9000); er == nil {
				_ = s.Close()
				t.Fatal("stale duplicate batch append accepted")
			}
			if _, er = pqc05wallet.AdvancePQC06TestRequestBatchRange(ctx, s, start, count, app.PQC06TestSubmit, 1); er == nil {
				_ = s.Close()
				t.Fatal("duplicate state transition accepted")
			}
			after, er := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
			if er != nil || after.StorageVersion != height || after.RecordsSHA256 != stable.RecordsSHA256 || after.RecordsSHA256 == before.RecordsSHA256 {
				_ = s.Close()
				t.Fatalf("duplicate processing changed the committed batch: %v", er)
			}
		}
	case "crashReview10000":
		start := time.Now()
		_, err = pqc05wallet.AdvancePQC06TestRequestBatch(ctx, s, app.PQC06TestMarkReview, 2)
		result.TransitionMS = float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			_ = s.Close()
			t.Fatal(err)
		}
		runtime.GC()
		runtime.ReadMemStats(&m1)
		result.HeapAlloc = m1.HeapAlloc
		result.TotalAlloc = m1.TotalAlloc - m0.TotalAlloc
		result.HeapInuse = m1.HeapInuse
		raw, _ := json.Marshal(result)
		if out := os.Getenv("LQC_PQC06_BATCH_CRASH_RESULT"); out != "" {
			if er := os.WriteFile(out, raw, 0600); er != nil {
				t.Fatal(er)
			}
		}
		os.Exit(23)
	case "close10000":
		before, er := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
		if er != nil {
			_ = s.Close()
			t.Fatal(er)
		}
		start := time.Now()
		_, err = pqc05wallet.AdvancePQC06TestRequestBatch(ctx, s, app.PQC06TestCloseWithoutAction, 3)
		result.TransitionMS = float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			_ = s.Close()
			t.Fatal(err)
		}
		stable, er := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
		if er != nil {
			_ = s.Close()
			t.Fatal(er)
		}
		height := stable.StorageVersion
		if _, er = pqc05wallet.AdvancePQC06TestRequestBatch(ctx, s, app.PQC06TestCloseWithoutAction, 3); er == nil {
			_ = s.Close()
			t.Fatal("terminal duplicate transition accepted")
		}
		after, er := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
		if er != nil || after.StorageVersion != height || after.RecordsSHA256 != stable.RecordsSHA256 || after.RecordsSHA256 == before.RecordsSHA256 {
			_ = s.Close()
			t.Fatalf("terminal duplicate changed batch: %v", er)
		}
	case "soak":
		base, er := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
		if er != nil {
			_ = s.Close()
			t.Fatal(er)
		}
		seconds := 60
		if raw := os.Getenv("LQC_PQC06_BATCH_SOAK_SECONDS"); raw != "" {
			if n, e := strconv.Atoi(raw); e == nil && n >= 1 && n <= 1800 {
				seconds = n
			}
		}
		deadline := time.Now().Add(time.Duration(seconds) * time.Second)
		start := time.Now()
		latencies := make([]float64, 0, seconds*2000)
		var queries, scans uint64
		maxHeap := uint64(0)
		for time.Now().Before(deadline) {
			index := uint32(queries%uint64(base.Count) + 1)
			id, _ := app.PQC06TestBatchRecordID(index)
			qstart := time.Now()
			view, qe := pqc05wallet.ObservePQC06TestBatchRequest(ctx, s, id)
			latencies = append(latencies, float64(time.Since(qstart))/float64(time.Millisecond))
			if qe != nil || view.Core.Count != 10000 || view.Core.Request.Status != "CLOSED_NO_ACTION" || view.Core.StorageVersion != base.StorageVersion || view.Core.CommitHash != base.CommitHash || view.WalletRegistered {
				_ = s.Close()
				t.Fatalf("soak Core/SDK mismatch at query %d: %v", queries, qe)
			}
			queries++
			if queries%5000 == 0 {
				check, ve := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
				if ve != nil || check.RecordsSHA256 != base.RecordsSHA256 || check.StorageVersion != base.StorageVersion {
					_ = s.Close()
					t.Fatalf("soak integrity mismatch at %d: %v", queries, ve)
				}
				scans++
				runtime.GC()
				var mem runtime.MemStats
				runtime.ReadMemStats(&mem)
				if mem.HeapInuse > maxHeap {
					maxHeap = mem.HeapInuse
				}
			}
		}
		final, ve := pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
		if ve != nil || final.RecordsSHA256 != base.RecordsSHA256 || final.StorageVersion != base.StorageVersion {
			_ = s.Close()
			t.Fatalf("soak final integrity mismatch: %v", ve)
		}
		result.SoakDurationMS = float64(time.Since(start)) / float64(time.Millisecond)
		result.SoakQueries = queries
		result.SoakFullScans = scans + 1
		result.SoakQueryStats = sampleStats(latencies)
		result.SoakMaxHeapInuse = maxHeap
	case "verify", "backup":
	default:
		_ = s.Close()
		t.Fatalf("unsupported phase %q", phase)
	}
	if phase != "crash1000" && phase != "crash10000" {
		start := time.Now()
		result.Integrity, err = pqc05wallet.VerifyPQC06TestRequestBatch(ctx, s)
		result.VerifyMS = float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			_ = s.Close()
			t.Fatal(err)
		}
		if result.Integrity.Count >= 100 {
			result.QueryMS, result.Envelope, err = observeSamples(ctx, s, result.Integrity.Count)
			if err != nil {
				_ = s.Close()
				t.Fatal(err)
			}
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&m1)
	result.HeapAlloc = m1.HeapAlloc
	result.TotalAlloc = m1.TotalAlloc - m0.TotalAlloc
	result.HeapInuse = m1.HeapInuse
	if phase == "backup" {
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		result.Backup, result.Receipt, err = s.BackupClosedWithReceipt(ctx)
		result.BackupMS = float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
	} else if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	emit(result)
}

func emit(r workerResult) { b, _ := json.Marshal(r); fmt.Printf("PQC06_BATCH_WORKER=%s\n", b) }
func runWorker(t *testing.T, phase, home, backup, receipt, crashOut string) (workerResult, time.Duration, error) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		return workerResult{}, 0, err
	}
	cmd := exec.Command(exe, "-test.run=^TestPQC06BatchWorker$", "-test.count=1")
	cmd.Env = append(os.Environ(), "LQC_PQC06_BATCH_WORKER=1", "LQC_PQC06_BATCH_PHASE="+phase, "LQC_PQC06_BATCH_HOME="+home, "LQC_PQC06_BATCH_BACKUP="+backup, "LQC_PQC06_BATCH_RECEIPT="+receipt, "LQC_PQC06_BATCH_CRASH_RESULT="+crashOut)
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	start := time.Now()
	err = cmd.Run()
	elapsed := time.Since(start)
	if strings.HasPrefix(phase, "crash") {
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 23 {
			return workerResult{}, elapsed, fmt.Errorf("expected committed abrupt worker exit 23, got %v: %s", err, out.String())
		}
		raw, re := os.ReadFile(crashOut)
		if re != nil {
			return workerResult{}, elapsed, re
		}
		var r workerResult
		re = json.Unmarshal(raw, &r)
		return r, elapsed, re
	}
	if err != nil {
		return workerResult{}, elapsed, fmt.Errorf("isolated %s worker failed: %w: %s", phase, err, out.String())
	}
	line := ""
	for _, x := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(x, "PQC06_BATCH_WORKER=") {
			line = strings.TrimPrefix(x, "PQC06_BATCH_WORKER=")
		}
	}
	var r workerResult
	if line == "" {
		return r, elapsed, errors.New("batch worker output missing")
	}
	err = json.Unmarshal([]byte(line), &r)
	return r, elapsed, err
}
func sampleStats(v []float64) queryStats {
	x := append([]float64(nil), v...)
	sort.Float64s(x)
	var sum float64
	for _, n := range x {
		sum += n
	}
	if len(x) == 0 {
		return queryStats{}
	}
	p := (95*len(x)+99)/100 - 1
	return queryStats{len(x), sum / float64(len(x)), x[len(x)-1], x[p]}
}

// TestPQC06CumulativeBatchProfile is opt-in because it writes a temporary TEST
// database and performs the requested 10k accumulation/backup/restore workload.
func TestPQC06CumulativeBatchProfile(t *testing.T) {
	output := os.Getenv("LQC_PQC06_BATCH_REPORT")
	envelopeOut := os.Getenv("LQC_PQC06_BATCH_ENVELOPE")
	clientReport := os.Getenv("LQC_PQC06_BATCH_CLIENT_REPORT")
	if os.Getenv("LQC_PQC06_BATCH_RUN") != "1" || output == "" || envelopeOut == "" || clientReport == "" {
		t.Skip("set TEST batch output paths to run the opt-in cumulative benchmark")
	}
	ctx := context.Background()
	creator, err := app.NewPQC06TestRequestStore(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	home, err := creator.TestHome()
	if err != nil {
		_ = creator.Dispose()
		t.Fatal(err)
	}
	if err = creator.Close(); err != nil {
		_ = creator.Dispose()
		t.Fatal(err)
	}
	defer func() {
		if e := creator.Dispose(); e != nil {
			t.Error(e)
		}
	}()
	initialHomeBytes := homeBytes(home)
	r := finalReport{Scope: "single isolated local TEST Core DB; no network", GoVersion: runtime.Version(), SingleDatabase: true, Restarted: true, Notes: []string{"Cumulative records are one-based synthetic request fixtures under a dedicated TEST key prefix in one Core database.", "Three workers exit with code 23 after committed appends or state transition, without Close; new processes replay and verify durable records.", "The completed 10k batch is reopened ten times, backed up/restored three times, then held in a timed typed-SDK read soak with periodic full record hash scans.", "Latency P95 is nearest-rank across actual typed SDK queries; mutation timing and explicit full verification are reported separately."}}
	addStage := func(scale uint32, phase string, w workerResult, d time.Duration) {
		size := homeBytes(home)
		delta := int64(size) - int64(initialHomeBytes)
		r.Stages = append(r.Stages, stageResult{Scale: scale, Phase: phase, ProcessMS: float64(d) / float64(time.Millisecond), Worker: w, HomeBytes: size, GrowthSinceStartBytes: delta, SDKQueryStats: sampleStats(w.QueryMS)})
	}
	worker, d, err := runWorker(t, "stage100", home, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	addStage(100, "append + transition + restart observation", worker, d)
	crashFile := filepath.Join(os.TempDir(), fmt.Sprintf("pqc06-batch-crash-%d.json", os.Getpid()))
	worker, d, err = runWorker(t, "crash1000", home, "", "", crashFile)
	if err != nil {
		t.Fatal(err)
	}
	addStage(1000, "append then abrupt process exit", worker, d)
	_ = os.Remove(crashFile)
	worker, d, err = runWorker(t, "verify", home, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if worker.Integrity.Count != 1000 || worker.Integrity.Statuses["SUBMITTED"] != 100 || worker.Integrity.Statuses["DRAFT"] != 900 {
		t.Fatalf("restart at 1000 inconsistent: %+v", worker.Integrity)
	}
	addStage(1000, "restart verification", worker, d)
	worker, d, err = runWorker(t, "transition1000", home, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if worker.Integrity.Statuses["SUBMITTED"] != 1000 {
		t.Fatalf("1000 state transitions inconsistent: %+v", worker.Integrity.Statuses)
	}
	addStage(1000, "transition after restart", worker, d)
	crashFile = filepath.Join(os.TempDir(), fmt.Sprintf("pqc06-batch-crash-final-%d.json", os.Getpid()))
	worker, d, err = runWorker(t, "crash10000", home, "", "", crashFile)
	if err != nil {
		t.Fatal(err)
	}
	addStage(10000, "append then abrupt process exit", worker, d)
	_ = os.Remove(crashFile)
	worker, d, err = runWorker(t, "verify", home, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if worker.Integrity.Count != 10000 || worker.Integrity.Statuses["SUBMITTED"] != 1000 || worker.Integrity.Statuses["DRAFT"] != 9000 {
		t.Fatalf("restart at 10000 inconsistent: %+v", worker.Integrity)
	}
	addStage(10000, "restart verification", worker, d)
	worker, d, err = runWorker(t, "transition10000", home, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if worker.Integrity.Statuses["SUBMITTED"] != 10000 {
		t.Fatalf("10000 state transitions inconsistent: %+v", worker.Integrity.Statuses)
	}
	sourceDigest := worker.Integrity.RecordsSHA256
	addStage(10000, "transition + duplicate rejection", worker, d)
	crashFile = filepath.Join(os.TempDir(), fmt.Sprintf("pqc06-batch-review-crash-%d.json", os.Getpid()))
	worker, d, err = runWorker(t, "crashReview10000", home, "", "", crashFile)
	if err != nil {
		t.Fatal(err)
	}
	addStage(10000, "mark review commit then abrupt process exit", worker, d)
	_ = os.Remove(crashFile)
	worker, d, err = runWorker(t, "verify", home, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if worker.Integrity.Count != 10000 || worker.Integrity.Statuses["IN_REVIEW"] != 10000 {
		t.Fatalf("restart after repeated state transition inconsistent: %+v", worker.Integrity.Statuses)
	}
	reviewDigest := worker.Integrity.RecordsSHA256
	addStage(10000, "restart verification after IN_REVIEW", worker, d)
	worker, d, err = runWorker(t, "close10000", home, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if worker.Integrity.Statuses["CLOSED_NO_ACTION"] != 10000 {
		t.Fatalf("terminal state transition inconsistent: %+v", worker.Integrity.Statuses)
	}
	sourceDigest = worker.Integrity.RecordsSHA256
	addStage(10000, "terminal transition + duplicate rejection", worker, d)
	if sourceDigest == reviewDigest {
		t.Fatal("state transition did not change canonical record digest")
	}
	for i := 1; i <= 10; i++ {
		worker, d, err = runWorker(t, "verify", home, "", "", "")
		if err != nil {
			t.Fatalf("restart cycle %d: %v", i, err)
		}
		if worker.Integrity.Count != 10000 || worker.Integrity.Statuses["CLOSED_NO_ACTION"] != 10000 || worker.Integrity.RecordsSHA256 != sourceDigest {
			t.Fatalf("restart cycle %d lost or changed records", i)
		}
		addStage(10000, fmt.Sprintf("clean process restart cycle %d", i), worker, d)
	}
	backupSamples, restoreSamples := make([]float64, 0, 3), make([]float64, 0, 3)
	var restore workerResult
	for cycle := 1; cycle <= 3; cycle++ {
		backupWorker, _, be := runWorker(t, "backup", home, "", "", "")
		if be != nil {
			t.Fatalf("backup cycle %d: %v", cycle, be)
		}
		if backupWorker.Integrity.RecordsSHA256 != sourceDigest {
			_ = os.RemoveAll(backupWorker.Backup)
			t.Fatalf("backup cycle %d source digest mismatch", cycle)
		}
		backupSamples = append(backupSamples, backupWorker.BackupMS)
		r.BackupBytes = homeBytes(backupWorker.Backup)
		var rd time.Duration
		restore, rd, err = runWorker(t, "restore", home, backupWorker.Backup, backupWorker.Receipt, "")
		if err != nil {
			_ = os.RemoveAll(backupWorker.Backup)
			t.Fatalf("restore cycle %d: %v", cycle, err)
		}
		if restore.Integrity.Count != 10000 || restore.Integrity.Statuses["CLOSED_NO_ACTION"] != 10000 || restore.Integrity.RecordsSHA256 != sourceDigest {
			_ = os.RemoveAll(backupWorker.Backup)
			t.Fatalf("restore cycle %d lost or changed records", cycle)
		}
		restoreSamples = append(restoreSamples, float64(rd)/float64(time.Millisecond))
		if er := os.RemoveAll(backupWorker.Backup); er != nil {
			t.Fatal(er)
		}
	}
	r.BackupStats = sampleStats(backupSamples)
	r.RestoreStats = sampleStats(restoreSamples)
	r.BackupMS = r.BackupStats.MeanMS
	r.RestoreMS = r.RestoreStats.MeanMS
	r.Query = sampleStats(restore.QueryMS)
	r.RestoreMatchesSource = restore.Integrity.RecordsSHA256 == sourceDigest
	r.InitialHomeBytes = initialHomeBytes
	r.FinalHomeBytes = homeBytes(home)
	if err = os.WriteFile(envelopeOut, restore.Envelope, 0600); err != nil {
		t.Fatal(err)
	}
	if r.Query.Count != 30 || !r.RestoreMatchesSource || restore.Integrity.Count != 10000 {
		t.Fatalf("restored batch result incomplete: %+v", restore.Integrity)
	}
	worker, d, err = runWorker(t, "soak", home, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if worker.Integrity.Count != 10000 || worker.Integrity.Statuses["CLOSED_NO_ACTION"] != 10000 || worker.Integrity.RecordsSHA256 != sourceDigest || worker.SoakQueries == 0 || worker.SoakFullScans < 2 {
		t.Fatalf("long-run soak stability failed: %+v", worker)
	}
	worker.ProcessMS = float64(d) / float64(time.Millisecond)
	r.Soak = worker
	node := os.Getenv("LQC_NODE_BIN")
	script := os.Getenv("LQC_BATCH_CLIENT_SCRIPT")
	if node == "" {
		node = "/opt/node-v22.16.0/bin/node"
	}
	if script == "" {
		script = filepath.Join("..", "clients", "pqc06-preview", "batch-perf.mjs")
	}
	cmd := exec.Command(node, script, envelopeOut, clientReport)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("offline client performance parser failed: %v: %s", e, out)
	}
	r.ClientReport = clientReport
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(output, raw, 0600); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("PQC06 cumulative TEST benchmark: %s; one DB, 100/1000/10000 records\n", output)
}
