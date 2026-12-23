//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

// Opt-in local TEST benchmark. A child process owns exactly one Core app so
// the existing process-global chain configuration is never reset or bypassed.
import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
)

type perfStats struct {
	Count  int     `json:"count"`
	MeanMS float64 `json:"mean_ms"`
	MaxMS  float64 `json:"max_ms"`
	P95MS  float64 `json:"p95_ms"`
}
type perfSample struct {
	Scale            int     `json:"independent_request_databases_per_batch"`
	Repeat           int     `json:"repeat"`
	BatchMS          float64 `json:"batch_ms"`
	RequestProcessMS float64 `json:"request_process_ms"`
	PersistCommitMS  float64 `json:"persist_commit_ms"`
	SDKQueryMS       float64 `json:"sdk_query_ms"`
	BackupMS         float64 `json:"backup_ms"`
	RestoreAndSDKMS  float64 `json:"restore_and_sdk_ms"`
	JSONEncodeMS     float64 `json:"client_envelope_encode_ms"`
}
type perfReport struct {
	Scope             string                          `json:"scope"`
	GoVersion         string                          `json:"go_version"`
	SamplesPerScale   int                             `json:"samples_per_scale"`
	Scales            []int                           `json:"scales"`
	MetricDefinitions map[string]string               `json:"metric_definitions"`
	PhaseStats        map[string]perfStats            `json:"phase_stats"`
	ScaleStats        map[string]map[string]perfStats `json:"scale_stats"`
	Samples           []perfSample                    `json:"samples"`
	Memory            map[string]uint64               `json:"memory"`
	ClientNote        string                          `json:"client_note"`
}
type perfWorker struct {
	ProcessMS        float64         `json:"process_ms"`
	RequestProcessMS float64         `json:"request_process_ms"`
	PersistCommitMS  float64         `json:"persist_commit_ms"`
	SDKQueryMS       float64         `json:"sdk_query_ms"`
	BackupMS         float64         `json:"backup_ms"`
	RestoreAndSDKMS  float64         `json:"restore_and_sdk_ms"`
	JSONEncodeMS     float64         `json:"client_envelope_encode_ms"`
	Envelope         json.RawMessage `json:"envelope"`
	Backup           string          `json:"backup,omitempty"`
	Receipt          string          `json:"receipt,omitempty"`
	RestoredHash     string          `json:"restored_hash,omitempty"`
	HeapAlloc        uint64          `json:"heap_alloc_bytes"`
	TotalAlloc       uint64          `json:"total_allocated_bytes"`
	HeapInuse        uint64          `json:"heap_inuse_bytes"`
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
func statsOf(v []float64) perfStats {
	x := append([]float64(nil), v...)
	sort.Float64s(x)
	var sum, max float64
	for _, n := range x {
		sum += n
		if n > max {
			max = n
		}
	}
	p := 0
	if len(x) > 0 {
		p = (95*len(x)+99)/100 - 1
		if p < 0 {
			p = 0
		}
		if p >= len(x) {
			p = len(x) - 1
		}
	}
	return perfStats{len(x), sum / float64(len(x)), max, x[p]}
}

func TestPQC06IntegratedPerformanceWorker(t *testing.T) {
	if os.Getenv("LQC_PQC06_PERF_WORKER") != "1" {
		t.Skip("private child worker")
	}
	ctx := context.Background()
	if os.Getenv("LQC_PQC06_PERF_PHASE") == "restore" {
		var w perfWorker
		started := time.Now()
		restored, view, err := RestoreAndObservePQC06TestRequestWithReceipt(ctx, os.Getenv("LQC_PQC06_PERF_BACKUP"), os.Getenv("LQC_PQC06_PERF_RECEIPT"))
		if err != nil {
			t.Fatal(err)
		}
		w.RestoreAndSDKMS, w.RestoredHash = ms(time.Since(started)), view.Core.CommitHash
		if err = restored.Dispose(); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(w)
		fmt.Printf("PQC06_PERF_WORKER_RESULT=%s\n", raw)
		return
	}
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	s := time.Now()
	store, err := app.NewPQC06TestRequestStore(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	w := perfWorker{PersistCommitMS: ms(time.Since(s))}
	obs, err := store.Observe(ctx)
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	proc := time.Now()
	c := time.Now()
	obs, err = AdvancePQC06TestRequest(ctx, store, obs.Request.Revision, app.PQC06TestSubmit, 1)
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	w.PersistCommitMS += ms(time.Since(c))
	c = time.Now()
	obs, err = AdvancePQC06TestRequest(ctx, store, obs.Request.Revision, app.PQC06TestMarkReview, 2)
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	w.PersistCommitMS += ms(time.Since(c))
	w.RequestProcessMS = ms(time.Since(proc))
	s = time.Now()
	view, err := ObservePQC06TestRequest(ctx, store)
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	w.SDKQueryMS = ms(time.Since(s))
	s = time.Now()
	w.Envelope, err = json.Marshal(view)
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	var check PQC06TestRequestSDKView
	if err = json.Unmarshal(w.Envelope, &check); err != nil || check.Core.CommitHash != view.Core.CommitHash {
		_ = store.Dispose()
		t.Fatalf("SDK envelope JSON integrity: %v", err)
	}
	w.JSONEncodeMS = ms(time.Since(s))
	if err = store.Close(); err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	s = time.Now()
	backup, receipt, err := store.BackupClosedWithReceipt(ctx)
	if err != nil {
		_ = store.Dispose()
		t.Fatal(err)
	}
	w.BackupMS = ms(time.Since(s))
	w.Backup, w.Receipt = backup, receipt
	if err = store.Dispose(); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&m1)
	w.HeapAlloc = m1.HeapAlloc
	w.TotalAlloc = m1.TotalAlloc - m0.TotalAlloc
	w.HeapInuse = m1.HeapInuse
	raw, _ := json.Marshal(w)
	fmt.Printf("PQC06_PERF_WORKER_RESULT=%s\n", raw)
}

func runPerfWorker(t *testing.T, phase, backup, receipt string) perfWorker {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestPQC06IntegratedPerformanceWorker$", "-test.count=1")
	cmd.Env = append(os.Environ(), "LQC_PQC06_PERF_WORKER=1", "LQC_PQC06_PERF_PHASE="+phase, "LQC_PQC06_PERF_BACKUP="+backup, "LQC_PQC06_PERF_RECEIPT="+receipt)
	var stdout strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stdout
	if err = cmd.Run(); err != nil {
		t.Fatalf("isolated %s worker failed: %v: %s", phase, err, stdout.String())
	}
	line := ""
	for _, x := range strings.Split(stdout.String(), "\n") {
		if strings.HasPrefix(x, "PQC06_PERF_WORKER_RESULT=") {
			line = strings.TrimPrefix(x, "PQC06_PERF_WORKER_RESULT=")
		}
	}
	var w perfWorker
	if line == "" || json.Unmarshal([]byte(line), &w) != nil {
		t.Fatalf("invalid worker result: %s", stdout.String())
	}
	return w
}

func TestPQC06IntegratedPerformanceProfile(t *testing.T) {
	out, clientOut := os.Getenv("LQC_PQC06_PERF_OUT"), os.Getenv("LQC_PQC06_PERF_CLIENT_ENVELOPE_OUT")
	if out == "" || clientOut == "" {
		t.Skip("set both benchmark output paths to run local TEST profile")
	}
	scales, repeats := []int{1, 4, 16}, 7
	r := perfReport{Scope: "LOCAL_TEST_ONLY; fresh isolated Core TEST process per database; no network", GoVersion: runtime.Version(), SamplesPerScale: repeats, Scales: scales,
		MetricDefinitions: map[string]string{"scale": "independent Core TEST request databases in one batch; each isolated in a fresh process", "request_process": "SUBMIT plus MARK_REVIEW transitions", "persist_commit": "initial DB commit plus two request checkpoint commits", "sdk_query": "typed PQC SDK observation of Core checkpoint", "backup": "closed TEST database verified copy plus SHA-256 receipt", "restore_and_sdk": "receipt-pinned restore and typed SDK observation", "p95": "nearest-rank 95th percentile"}, PhaseStats: map[string]perfStats{}}
	phases := map[string][]float64{"batch": {}, "request_process": {}, "persist_commit": {}, "sdk_query": {}, "backup": {}, "restore_and_sdk": {}, "client_envelope_encode": {}}
	byScale := map[string]map[string][]float64{}
	var clientEnvelope []byte
	var heapSum, totalAlloc, maxHeap uint64
	processes := 0
	for _, scale := range scales {
		for rep := 1; rep <= repeats; rep++ {
			batch := time.Now()
			sm := perfSample{Scale: scale, Repeat: rep}
			for i := 0; i < scale; i++ {
				pstart := time.Now()
				w := runPerfWorker(t, "create", "", "")
				restored := runPerfWorker(t, "restore", w.Backup, w.Receipt)
				if restored.RestoredHash == "" {
					t.Fatal("restore worker returned no SDK checkpoint")
				}
				if err := os.RemoveAll(w.Backup); err != nil {
					t.Fatal(err)
				}
				w.ProcessMS = ms(time.Since(pstart))
				sm.RequestProcessMS += w.RequestProcessMS
				sm.PersistCommitMS += w.PersistCommitMS
				sm.SDKQueryMS += w.SDKQueryMS
				sm.BackupMS += w.BackupMS
				sm.RestoreAndSDKMS += restored.RestoreAndSDKMS
				sm.JSONEncodeMS += w.JSONEncodeMS
				if clientEnvelope == nil {
					clientEnvelope = append([]byte(nil), w.Envelope...)
				}
				heapSum += w.HeapAlloc
				totalAlloc += w.TotalAlloc
				if w.HeapInuse > maxHeap {
					maxHeap = w.HeapInuse
				}
				processes++
			}
			sm.BatchMS = ms(time.Since(batch))
			r.Samples = append(r.Samples, sm)
			phases["batch"] = append(phases["batch"], sm.BatchMS)
			phases["request_process"] = append(phases["request_process"], sm.RequestProcessMS/float64(scale))
			phases["persist_commit"] = append(phases["persist_commit"], sm.PersistCommitMS/float64(scale))
			phases["sdk_query"] = append(phases["sdk_query"], sm.SDKQueryMS/float64(scale))
			phases["backup"] = append(phases["backup"], sm.BackupMS/float64(scale))
			phases["restore_and_sdk"] = append(phases["restore_and_sdk"], sm.RestoreAndSDKMS/float64(scale))
			phases["client_envelope_encode"] = append(phases["client_envelope_encode"], sm.JSONEncodeMS/float64(scale))
		}
		key := fmt.Sprint(scale)
		byScale[key] = map[string][]float64{}
		for _, sm := range r.Samples[len(r.Samples)-repeats:] {
			if sm.Scale != scale {
				continue
			}
			values := map[string]float64{"batch": sm.BatchMS, "request_process": sm.RequestProcessMS / float64(scale), "persist_commit": sm.PersistCommitMS / float64(scale), "sdk_query": sm.SDKQueryMS / float64(scale), "backup": sm.BackupMS / float64(scale), "restore_and_sdk": sm.RestoreAndSDKMS / float64(scale), "client_envelope_encode": sm.JSONEncodeMS / float64(scale)}
			for n, v := range values {
				byScale[key][n] = append(byScale[key][n], v)
			}
		}
	}
	for n, v := range phases {
		r.PhaseStats[n] = statsOf(v)
	}
	r.ScaleStats = map[string]map[string]perfStats{}
	for scale, metrics := range byScale {
		r.ScaleStats[scale] = map[string]perfStats{}
		for n, v := range metrics {
			r.ScaleStats[scale][n] = statsOf(v)
		}
	}
	r.Memory = map[string]uint64{"request_database_count": uint64(processes), "process_count_including_restore": uint64(processes*2), "mean_heap_alloc_after_gc_bytes": heapSum / uint64(processes), "max_heap_inuse_after_gc_bytes": maxHeap, "total_allocated_sum_bytes": totalAlloc}
	r.ClientNote = "Actual Core/PQC SDK view JSON envelope from the isolated worker is passed to clients/pqc06-preview/perf-test.mjs for JavaScript parser timing."
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(out, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(clientOut, clientEnvelope, 0600); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("PQC06 local TEST benchmark report: %s (%d isolated workers)\n", out, processes)
}
