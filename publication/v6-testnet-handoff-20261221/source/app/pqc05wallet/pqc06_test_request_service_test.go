//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
)

func requireRequest(t *testing.T, s *app.PQC06TestRequestStore) PQC06TestRequestSDKView {
	t.Helper()
	out, err := ObservePQC06TestRequest(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	decoded, e := hex.DecodeString(out.Core.CommitHash)
	if e != nil || len(decoded) != 32 || out.Core.StorageVersion != int64(out.Core.Request.Revision)+1 ||
		out.WalletRegistered || out.WalletStorageVersion != out.Core.StorageVersion ||
		out.Core.Scope != "PQC06-LOCAL-REQUEST-PROCESSOR-NOT-A-CHAIN" ||
		out.Core.Authority != "NO_AUTHORIZATION" || out.Core.RolloutStatus != "MAINNET_NO_GO" ||
		out.Relationship != "SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK" {
		t.Fatalf("unexpected committed TEST view %+v", out)
	}
	return out
}

type requestWorkerResult struct {
	PID           int    `json:"pid"`
	Home          string `json:"home"`
	Backup        string `json:"backup,omitempty"`
	Receipt       string `json:"receipt,omitempty"`
	Before, After PQC06TestRequestSDKView
	Diagnostic    *PQC06TestRecoveryDiagnostic `json:"diagnostic,omitempty"`
}

// Each worker constructs Core at most once, preserving its one-configuration
// rule. All processes inherit the local harness's network denial.
func TestPQC06CoreSDKRequestWorker(t *testing.T) {
	phase := os.Getenv("LQC_PQC06_REQUEST_PHASE")
	if phase == "" {
		t.Skip("explicit isolated worker")
	}
	ctx := context.Background()
	if phase == "restore-reject" {
		store, view, diagnostic, err := RestoreAndDiagnosePQC06TestRequest(ctx, os.Getenv("LQC_PQC06_REQUEST_BACKUP"), os.Getenv("LQC_PQC06_REQUEST_RECEIPT"))
		if store != nil || view != (PQC06TestRequestSDKView{}) {
			t.Fatal("failed restore returned an available checkpoint")
		}
		assertRecoveryDiagnostic(t, diagnostic, "RESTORE", "FAILED", os.Getenv("LQC_PQC06_REQUEST_EXPECTED_STAGE"), view)
		raw, marshalErr := json.Marshal(diagnostic)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		t.Logf("PQC06_RECOVERY_DIAGNOSTIC=%s", raw)
		if err == nil || (os.Getenv("LQC_PQC06_REQUEST_REJECT_REASON") != "" && !strings.Contains(err.Error(), os.Getenv("LQC_PQC06_REQUEST_REJECT_REASON"))) {
			t.Fatal("invalid TEST backup was accepted")
		}
		t.Log("PQC06_REQUEST_RESTORE_REJECTED")
		return
	}
	home := os.Getenv("LQC_PQC06_REQUEST_HOME")
	var s *app.PQC06TestRequestStore
	var err error
	var diagnostic *PQC06TestRecoveryDiagnostic
	if phase == "create" {
		s, err = app.NewPQC06TestRequestStore(ctx, 5)
	} else if phase == "restore" {
		var restoredView PQC06TestRequestSDKView
		s, restoredView, err = RestoreAndObservePQC06TestRequestWithReceipt(ctx, os.Getenv("LQC_PQC06_REQUEST_BACKUP"), os.Getenv("LQC_PQC06_REQUEST_RECEIPT"))
		if err == nil && requireRequest(t, s) != restoredView {
			t.Fatal("restore-time SDK observation changed before worker result")
		}
	} else if phase == "restore-diagnostic" {
		var restoredView PQC06TestRequestSDKView
		var report PQC06TestRecoveryDiagnostic
		s, restoredView, report, err = RestoreAndDiagnosePQC06TestRequest(ctx, os.Getenv("LQC_PQC06_REQUEST_BACKUP"), os.Getenv("LQC_PQC06_REQUEST_RECEIPT"))
		if err == nil {
			if requireRequest(t, s) != restoredView {
				t.Fatal("restore-time SDK observation changed before worker result")
			}
			assertRecoveryDiagnostic(t, report, "RESTORE", "COMPLETE", "COMPLETE", restoredView)
			diagnostic = &report
		}
	} else if phase == "observe-diagnostic" {
		var observed PQC06TestRequestSDKView
		var report PQC06TestRecoveryDiagnostic
		s, observed, report, err = ReopenAndDiagnosePQC06TestRequest(ctx, home)
		if err == nil {
			if requireRequest(t, s) != observed {
				t.Fatal("reopen-time SDK observation changed before worker result")
			}
			assertRecoveryDiagnostic(t, report, "REOPEN", "COMPLETE", "COMPLETE", observed)
			diagnostic = &report
		}
	} else {
		s, err = app.OpenExistingPQC06TestRequestStore(ctx, home)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if e := s.Close(); e != nil {
			t.Error(e)
		}
	}()
	home, err = s.TestHome()
	if err != nil {
		t.Fatal(err)
	}
	before := requireRequest(t, s)
	after := before
	switch phase {
	case "create", "observe", "verify-source", "restore", "restore-diagnostic", "observe-diagnostic":
	case "backup":
		if _, e := s.BackupClosed(ctx); e == nil {
			t.Fatal("backup accepted while TEST DB was open")
		}
		if e := s.Close(); e != nil {
			t.Fatal(e)
		}
		backup, receipt, e := s.BackupClosedWithReceipt(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if after != before {
			t.Fatal("backup changed original TEST request state")
		}
		if decoded, decodeErr := hex.DecodeString(receipt); decodeErr != nil || len(decoded) != 32 {
			t.Fatal("invalid TEST backup receipt")
		}
		result := requestWorkerResult{PID: os.Getpid(), Home: home, Backup: backup, Receipt: receipt, Before: before, After: after}
		raw, e := json.Marshal(result)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("PQC06_REQUEST_SERVICE_RESULT=%s", raw)
		return
	case "advance", "reject":
		rev, e := strconv.ParseUint(os.Getenv("LQC_PQC06_REQUEST_REV"), 10, 32)
		if e != nil {
			t.Fatal(e)
		}
		tick, e := strconv.ParseUint(os.Getenv("LQC_PQC06_REQUEST_TICK"), 10, 32)
		if e != nil {
			t.Fatal(e)
		}
		event := PQC06TestRequestEvent(os.Getenv("LQC_PQC06_REQUEST_EVENT"))
		next, e := AdvancePQC06TestRequest(ctx, s, uint32(rev), event, uint32(tick))
		after = requireRequest(t, s)
		if phase == "reject" {
			if e == nil || after != before {
				t.Fatal("rejected transition changed committed state")
			}
		} else if e != nil || next != after.Core || after.Core.StorageVersion != before.Core.StorageVersion+1 || after.Core.CommitHash == before.Core.CommitHash {
			t.Fatalf("committed event mismatch: %v", e)
		}
	case "boundary":
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, e := AdvancePQC06TestRequest(cancelled, s, 0, PQC06TestSubmit, 1); e == nil {
			t.Fatal("cancelled write")
		}
		if _, e := ObservePQC06TestRequest(cancelled, s); e == nil {
			t.Fatal("cancelled read")
		}
		if _, e := s.ReadFixtureWalletKey(ctx, before.Core.StorageVersion+1); e == nil {
			t.Fatal("unavailable checkpoint")
		}
		if e := s.Dispose(); e == nil {
			t.Fatal("resumed handle cannot remove fixture")
		}
		after = requireRequest(t, s)
		if after != before {
			t.Fatal("boundary changed committed state")
		}
		if e := s.Close(); e != nil {
			t.Fatal(e)
		}
		if _, e := ObservePQC06TestRequest(ctx, s); e == nil {
			t.Fatal("closed query")
		}
		if _, e := AdvancePQC06TestRequest(ctx, s, 0, PQC06TestSubmit, 1); e == nil {
			t.Fatal("closed write")
		}
	default:
		t.Fatal("unsupported worker phase")
	}
	raw, err := json.Marshal(requestWorkerResult{PID: os.Getpid(), Home: home, Before: before, After: after, Diagnostic: diagnostic})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("PQC06_REQUEST_SERVICE_RESULT=%s", raw)
}

func requestWorker(t *testing.T, root, home, phase string, rev uint32, event PQC06TestRequestEvent, tick uint32, receipt ...string) requestWorkerResult {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestPQC06CoreSDKRequestWorker$", "-test.v", "-test.timeout=40s")
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "LQC_PQC06_REQUEST_") && !strings.HasPrefix(v, "TMPDIR=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "TMPDIR="+root, "LQC_PQC06_REQUEST_PHASE="+phase, "LQC_PQC06_REQUEST_HOME="+home,
		"LQC_PQC06_REQUEST_REV="+strconv.FormatUint(uint64(rev), 10), "LQC_PQC06_REQUEST_TICK="+strconv.FormatUint(uint64(tick), 10), "LQC_PQC06_REQUEST_EVENT="+string(event))
	if phase == "restore" || phase == "restore-diagnostic" {
		cmd.Env = append(cmd.Env, "LQC_PQC06_REQUEST_BACKUP="+home)
		if len(receipt) != 1 {
			t.Fatal("separate backup receipt required for restore")
		}
		cmd.Env = append(cmd.Env, "LQC_PQC06_REQUEST_RECEIPT="+receipt[0])
		home = ""
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated worker %s: %v\n%s", phase, err, out)
	}
	var got requestWorkerResult
	count := 0
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.Index(line, "PQC06_REQUEST_SERVICE_RESULT="); i >= 0 {
			count++
			if err = json.Unmarshal([]byte(line[i+len("PQC06_REQUEST_SERVICE_RESULT="):]), &got); err != nil {
				t.Fatal(err)
			}
		}
	}
	if count != 1 || got.PID == os.Getpid() || filepath.Dir(got.Home) != root || !strings.HasPrefix(filepath.Base(got.Home), "lqc-pqc06-test-request-") || (home != "" && phase != "restore" && got.Home != home) {
		t.Fatal("worker identity/scope mismatch")
	}
	t.Logf("worker=%s pid=%d checkpoint=%d status=%s hash=%s", phase, got.PID, got.After.Core.StorageVersion, got.After.Core.Request.Status, got.After.Core.CommitHash)
	return got
}

func TestPQC06CoreSDKRequestBackupRestore(t *testing.T) {
	root := t.TempDir()
	created := requestWorker(t, root, "", "create", 0, "", 0)
	submitted := stepWorker(t, root, created, "advance", 0, PQC06TestSubmit, 1, "SUBMITTED", 1)
	review := stepWorker(t, root, submitted, "advance", 1, PQC06TestMarkReview, 2, "IN_REVIEW", 2)

	backed := requestWorker(t, root, review.Home, "backup", 0, "", 0)
	if backed.Before != review.After || backed.After != review.After || backed.Backup == "" ||
		len(backed.Receipt) != 64 ||
		backed.Backup == review.Home || filepath.Dir(backed.Backup) != root ||
		!strings.HasPrefix(filepath.Base(backed.Backup), "lqc-pqc06-test-request-backup-") {
		t.Fatal("closed TEST backup identity or source checkpoint mismatch")
	}

	restored := requestWorker(t, root, backed.Backup, "restore", 0, "", 0, backed.Receipt)
	if restored.Home == review.Home || restored.Home == backed.Backup || restored.After != review.After || restored.Before != review.After || restored.PID == backed.PID {
		t.Fatal("independent restored TEST/Core SDK observation differs from source")
	}
	verifiedSource := requestWorker(t, root, review.Home, "verify-source", 0, "", 0)
	if verifiedSource.After != review.After || verifiedSource.PID == backed.PID || verifiedSource.PID == restored.PID {
		t.Fatal("original TEST request DB changed during backup/restore")
	}
	t.Logf("closed TEST DB backup/restore integrity PASS; version=%d commit=%s status=%s; source, backup, restore homes isolated", restored.After.Core.StorageVersion, restored.After.Core.CommitHash, restored.After.Core.Request.Status)
}

func TestPQC06CoreSDKRequestFourIndependentDBsRestoreAndCancel(t *testing.T) {
	root := t.TempDir()
	type checkpoints struct {
		submitted PQC06TestRequestSDKView
		review    PQC06TestRequestSDKView
		cancelled PQC06TestRequestSDKView
	}
	results := make([]checkpoints, 4)
	for i := range results {
		participantRoot := filepath.Join(root, "request-db-"+strconv.Itoa(i))
		if err := os.Mkdir(participantRoot, 0700); err != nil {
			t.Fatal(err)
		}
		created := requestWorker(t, participantRoot, "", "create", 0, "", 0)
		submitted := stepWorker(t, participantRoot, created, "advance", 0, PQC06TestSubmit, 1, "SUBMITTED", 1)
		review := stepWorker(t, participantRoot, submitted, "advance", 1, PQC06TestMarkReview, 2, "IN_REVIEW", 2)
		backed := requestWorker(t, participantRoot, review.Home, "backup", 0, "", 0)
		if backed.After != review.After || backed.Backup == "" || backed.Receipt == "" {
			t.Fatalf("request DB %d backup differs from review checkpoint", i)
		}
		restored := requestWorker(t, participantRoot, backed.Backup, "restore", 0, "", 0, backed.Receipt)
		if restored.After != review.After {
			t.Fatalf("request DB %d restored SDK view differs from saved review state", i)
		}
		cancelled := stepWorker(t, participantRoot, restored, "advance", 2, PQC06TestCancel, 3, "CANCELLED", 3)
		original := requestWorker(t, participantRoot, review.Home, "verify-source", 0, "", 0)
		if original.After != review.After {
			t.Fatalf("request DB %d source changed after independent restore transition", i)
		}
		results[i] = checkpoints{submitted: submitted.After, review: review.After, cancelled: cancelled.After}
	}
	for i := 1; i < len(results); i++ {
		if !reflect.DeepEqual(results[0], results[i]) {
			t.Fatalf("four Core TEST request DB state transitions differ: db0=%+v db%d=%+v", results[0], i, results[i])
		}
	}
	t.Logf("PQC06_REQUEST_DB_FOURWAY submitted_version=%d submitted_hash=%s review_version=%d review_hash=%s cancelled_version=%d cancelled_hash=%s sdk_db_query=true restore_then_transition=true account_link=false", results[0].submitted.Core.StorageVersion, results[0].submitted.Core.CommitHash, results[0].review.Core.StorageVersion, results[0].review.Core.CommitHash, results[0].cancelled.Core.StorageVersion, results[0].cancelled.Core.CommitHash)
}

func TestPQC06CoreSDKRequestTerminalBackupRestore(t *testing.T) {
	for _, terminal := range []struct {
		name   string
		event  PQC06TestRequestEvent
		tick   uint32
		status string
	}{
		{name: "closed", event: PQC06TestCloseWithoutAction, tick: 3, status: "CLOSED_NO_ACTION"},
		{name: "cancelled", event: PQC06TestCancel, tick: 3, status: "CANCELLED"},
		{name: "expired", event: PQC06TestExpire, tick: 5, status: "EXPIRED"},
	} {
		t.Run(terminal.name, func(t *testing.T) {
			root := t.TempDir()
			r := requestWorker(t, root, "", "create", 0, "", 0)
			r = stepWorker(t, root, r, "advance", 0, PQC06TestSubmit, 1, "SUBMITTED", 1)
			r = stepWorker(t, root, r, "advance", 1, PQC06TestMarkReview, 2, "IN_REVIEW", 2)
			r = stepWorker(t, root, r, "advance", 2, terminal.event, terminal.tick, terminal.status, 3)
			backed := requestWorker(t, root, r.Home, "backup", 0, "", 0)
			if backed.After != r.After || backed.Backup == "" || len(backed.Receipt) != 64 {
				t.Fatal("terminal TEST backup did not preserve source checkpoint")
			}
			restored := requestWorker(t, root, backed.Backup, "restore", 0, "", 0, backed.Receipt)
			if restored.After != r.After || restored.Home == r.Home || restored.Home == backed.Backup {
				t.Fatal("terminal TEST restore differs from source")
			}
			// Terminal statuses stay immutable in the restored copy and never
			// affect the original database.
			rejected := stepWorker(t, root, restored, "reject", 3, PQC06TestSubmit, terminal.tick+1, terminal.status, 3)
			if rejected.After != r.After {
				t.Fatal("terminal restore accepted another state transition")
			}
			original := requestWorker(t, root, r.Home, "verify-source", 0, "", 0)
			if original.After != r.After {
				t.Fatal("terminal original TEST DB changed during backup/restore")
			}
			t.Logf("terminal backup/restore PASS status=%s version=%d commit=%s", terminal.status, r.After.Core.StorageVersion, r.After.Core.CommitHash)
		})
	}
}

func TestPQC06CoreSDKRequestRestoredCopyAdvancesIndependently(t *testing.T) {
	root := t.TempDir()
	r := requestWorker(t, root, "", "create", 0, "", 0)
	r = stepWorker(t, root, r, "advance", 0, PQC06TestSubmit, 1, "SUBMITTED", 1)
	r = stepWorker(t, root, r, "advance", 1, PQC06TestMarkReview, 2, "IN_REVIEW", 2)
	backed := requestWorker(t, root, r.Home, "backup", 0, "", 0)
	restored := requestWorker(t, root, backed.Backup, "restore", 0, "", 0, backed.Receipt)
	if restored.After != r.After {
		t.Fatal("independent restored copy does not match backed-up state")
	}
	branched := stepWorker(t, root, restored, "advance", 2, PQC06TestCloseWithoutAction, 3, "CLOSED_NO_ACTION", 3)
	if branched.Home == r.Home || branched.After.Core.CommitHash == r.After.Core.CommitHash {
		t.Fatal("restored TEST copy did not advance independently")
	}
	original := requestWorker(t, root, r.Home, "verify-source", 0, "", 0)
	if original.After != r.After || string(original.After.Core.Request.Status) == string(branched.After.Core.Request.Status) {
		t.Fatal("independent restored-copy transition changed source TEST DB")
	}
	t.Log("restored TEST copy advanced independently; original remained IN_REVIEW: PASS")
}

func TestPQC06CoreSDKRequestRejectsIncompleteAndChangedBackups(t *testing.T) {
	for _, tc := range []struct {
		name         string
		rejectReason string
		stage        string
		mutate       func(*testing.T, string)
	}{
		{name: "missing_manifest", stage: "MANIFEST", mutate: func(t *testing.T, backup string) {
			t.Helper()
			if err := os.Remove(filepath.Join(backup, "backup-integrity.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "incomplete", stage: "INTEGRITY", mutate: func(t *testing.T, backup string) {
			t.Helper()
			if err := os.RemoveAll(filepath.Join(backup, "data", "pqc06-request-service-test.db")); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "changed_database_file", stage: "INTEGRITY", mutate: func(t *testing.T, backup string) {
			t.Helper()
			var target string
			err := filepath.WalkDir(filepath.Join(backup, "data", "pqc06-request-service-test.db"), func(path string, entry os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !entry.IsDir() && entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".ldb") {
					target = path
					return filepath.SkipAll
				}
				return nil
			})
			if err != nil || target == "" {
				t.Fatalf("TEST backup data file unavailable: %v", err)
			}
			f, err := os.OpenFile(target, os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			var b [1]byte
			if _, err = f.ReadAt(b[:], 0); err == nil {
				b[0] ^= 0xff
				_, err = f.WriteAt(b[:], 0)
			}
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("mutate closed TEST backup for integrity test: %v %v", err, closeErr)
			}
		}},
		{name: "replaced_manifest_receipt", stage: "RECEIPT", rejectReason: "manifest receipt mismatch", mutate: func(t *testing.T, backup string) {
			t.Helper()
			path := filepath.Join(backup, "backup-integrity.json")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			start := strings.Index(string(raw), `"files":{`)
			if start < 0 {
				t.Fatal("canonical manifest files map unavailable")
			}
			for i := start + len(`"files":{"`); i < len(raw); i++ {
				if (raw[i] >= '0' && raw[i] <= '9') || (raw[i] >= 'a' && raw[i] <= 'f') {
					if raw[i] == '0' {
						raw[i] = '1'
					} else {
						raw[i] = '0'
					}
					break
				}
			}
			if err = os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			r := requestWorker(t, root, "", "create", 0, "", 0)
			r = stepWorker(t, root, r, "advance", 0, PQC06TestSubmit, 1, "SUBMITTED", 1)
			backed := requestWorker(t, root, r.Home, "backup", 0, "", 0)
			tc.mutate(t, backed.Backup)
			cmd := exec.Command(os.Args[0], "-test.run=^TestPQC06CoreSDKRequestWorker$", "-test.v", "-test.timeout=40s")
			for _, value := range os.Environ() {
				if !strings.HasPrefix(value, "LQC_PQC06_REQUEST_") && !strings.HasPrefix(value, "TMPDIR=") {
					cmd.Env = append(cmd.Env, value)
				}
			}
			cmd.Env = append(cmd.Env, "TMPDIR="+root, "LQC_PQC06_REQUEST_PHASE=restore-reject", "LQC_PQC06_REQUEST_BACKUP="+backed.Backup, "LQC_PQC06_REQUEST_RECEIPT="+backed.Receipt)
			cmd.Env = append(cmd.Env, "LQC_PQC06_REQUEST_EXPECTED_STAGE="+tc.stage)
			if tc.rejectReason != "" {
				cmd.Env = append(cmd.Env, "LQC_PQC06_REQUEST_REJECT_REASON="+tc.rejectReason)
			}
			out, err := cmd.CombinedOutput()
			if err != nil || strings.Count(string(out), "PQC06_REQUEST_RESTORE_REJECTED") != 1 {
				t.Fatalf("isolated restore worker did not reject %s backup: %v\n%s", tc.name, err, out)
			}
			t.Logf("diagnostic rejection: %s", strings.TrimSpace(string(out)))
			original := requestWorker(t, root, r.Home, "verify-source", 0, "", 0)
			if original.After != r.After {
				t.Fatal("invalid-backup restore changed original TEST DB")
			}
		})
	}
}
func expectRequest(t *testing.T, r requestWorkerResult, status string, revision uint32) {
	t.Helper()
	if string(r.After.Core.Request.Status) != status || r.After.Core.Request.Revision != revision {
		t.Fatalf("unexpected request status %+v", r.After)
	}
}
func stepWorker(t *testing.T, root string, previous requestWorkerResult, phase string, rev uint32, event PQC06TestRequestEvent, tick uint32, status string, wantRev uint32) requestWorkerResult {
	t.Helper()
	got := requestWorker(t, root, previous.Home, phase, rev, event, tick)
	if got.Before != previous.After || got.PID == previous.PID {
		t.Fatal("fresh-process committed checkpoint mismatch")
	}
	expectRequest(t, got, status, wantRev)
	return got
}
func TestPQC06CoreSDKRequestLifecycle(t *testing.T) {
	root := t.TempDir()
	r := requestWorker(t, root, "", "create", 0, "", 0)
	expectRequest(t, r, "DRAFT", 0)
	t.Run("invalid_before_submission", func(t *testing.T) { r = stepWorker(t, root, r, "reject", 0, PQC06TestMarkReview, 1, "DRAFT", 0) })
	r = stepWorker(t, root, r, "advance", 0, PQC06TestSubmit, 1, "SUBMITTED", 1)
	t.Run("stale_expected_revision", func(t *testing.T) { r = stepWorker(t, root, r, "reject", 0, PQC06TestMarkReview, 2, "SUBMITTED", 1) })
	t.Run("restart_submitted", func(t *testing.T) { r = stepWorker(t, root, r, "observe", 0, "", 0, "SUBMITTED", 1) })
	r = stepWorker(t, root, r, "advance", 1, PQC06TestMarkReview, 2, "IN_REVIEW", 2)
	t.Run("restart_review", func(t *testing.T) { r = stepWorker(t, root, r, "observe", 0, "", 0, "IN_REVIEW", 2) })
	r = stepWorker(t, root, r, "advance", 2, PQC06TestCloseWithoutAction, 3, "CLOSED_NO_ACTION", 3)
	t.Run("terminal_rejection", func(t *testing.T) { r = stepWorker(t, root, r, "reject", 3, PQC06TestSubmit, 4, "CLOSED_NO_ACTION", 3) })
	t.Run("restart_closed", func(t *testing.T) { r = stepWorker(t, root, r, "observe", 0, "", 0, "CLOSED_NO_ACTION", 3) })
}
func TestPQC06CoreSDKRequestTerminalBranches(t *testing.T) {
	for _, branch := range []struct {
		name   string
		event  PQC06TestRequestEvent
		tick   uint32
		status string
	}{
		{"cancelled", PQC06TestCancel, 3, "CANCELLED"}, {"expired", PQC06TestExpire, 5, "EXPIRED"},
	} {
		t.Run(branch.name, func(t *testing.T) {
			root := t.TempDir()
			r := requestWorker(t, root, "", "create", 0, "", 0)
			expectRequest(t, r, "DRAFT", 0)
			r = stepWorker(t, root, r, "advance", 0, PQC06TestSubmit, 1, "SUBMITTED", 1)
			r = stepWorker(t, root, r, "advance", 1, PQC06TestMarkReview, 2, "IN_REVIEW", 2)
			r = stepWorker(t, root, r, "advance", 2, branch.event, branch.tick, branch.status, 3)
			r = stepWorker(t, root, r, "reject", 3, PQC06TestMarkReview, branch.tick+1, branch.status, 3)
			_ = stepWorker(t, root, r, "observe", 0, "", 0, branch.status, 3)
		})
	}
}
func TestPQC06CoreSDKRequestBoundaries(t *testing.T) {
	ctx := context.Background()
	t.Run("nil_and_invalid_context", func(t *testing.T) {
		if _, err := app.NewPQC06TestRequestStore(nil, 5); err == nil {
			t.Fatal("nil context")
		}
		if _, err := app.NewPQC06TestRequestStore(ctx, 1); err == nil {
			t.Fatal("invalid expiry")
		}
		if _, err := ObservePQC06TestRequest(ctx, nil); err == nil {
			t.Fatal("nil store")
		}
		if _, err := AdvancePQC06TestRequest(ctx, nil, 0, PQC06TestSubmit, 1); err == nil {
			t.Fatal("nil store write")
		}
	})
	t.Run("unmarked_home", func(t *testing.T) {
		if _, err := app.OpenExistingPQC06TestRequestStore(ctx, t.TempDir()); err == nil {
			t.Fatal("unmarked home")
		}
	})
	t.Run("closed_and_cancelled_boundary", func(t *testing.T) {
		root := t.TempDir()
		r := requestWorker(t, root, "", "create", 0, "", 0)
		expectRequest(t, r, "DRAFT", 0)
		r = stepWorker(t, root, r, "boundary", 0, "", 0, "DRAFT", 0)
		_ = stepWorker(t, root, r, "observe", 0, "", 0, "DRAFT", 0)
	})
}
