//go:build pqc05cross && pqc06cross

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
)

func TestPQCWalletObservationCLIValidatesAndPrintsOfflineTESTRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.json")
	raw := `{"scope":"PQC06-CORE-TEST-DB-WALLET-OBSERVATION","rolloutStatus":"MAINNET_NO_GO","storageVersion":3,"registered":true,"keyVersion":2,"registrationSequence":2,"publicKeySha256":"` + strings.Repeat("a", 64) + `","disposition":"OBSERVATION_ONLY"}`
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	root := newRootCommand()
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"pqc-test-wallet-observation", path})
	if err := root.Execute(); err != nil {
		t.Fatalf("offline observation command failed: %v; stderr=%s", err, stderr.String())
	}
	for _, want := range []string{`"storageVersion":3`, `"keyVersion":2`, `"registrationSequence":2`, `"rolloutStatus":"MAINNET_NO_GO"`} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("CLI output missing %s: %s", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "account") || strings.Contains(stdout.String(), "publicKey\":\"") {
		t.Fatalf("CLI leaked wallet identity or key bytes: %s", stdout.String())
	}
	oversizedPath := filepath.Join(t.TempDir(), "oversized-wallet.json")
	if err := os.WriteFile(oversizedPath, []byte(raw+strings.Repeat(" ", 4097)), 0600); err != nil {
		t.Fatal(err)
	}
	root = newRootCommand()
	root.SetArgs([]string{"pqc-test-wallet-observation", oversizedPath})
	if err := root.Execute(); err == nil {
		t.Fatal("oversized TEST observation was accepted by the CLI")
	}
}

func TestPQCContinuityReportCLIValidatesAndPrintsCoreExport(t *testing.T) {
	dir := os.Getenv("LQC_PQC06_REPORT_EXPORT_DIR")
	if dir == "" {
		t.Skip("isolated Core TEST report export directory required")
	}
	path := filepath.Join(dir, "expired.json")
	input, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root := newRootCommand()
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"pqc-test-source-continuity-report", path})
	if err := root.Execute(); err != nil {
		t.Fatalf("actual Core/PQC TEST report CLI failed: %v; stderr=%s", err, stderr.String())
	}
	if !bytes.Equal(stdout.Bytes(), append(append([]byte(nil), input...), '\n')) {
		t.Fatalf("CLI changed or failed to export canonical report")
	}
	if !bytes.Contains(stdout.Bytes(), []byte(`"status":"EXPIRED"`)) || bytes.Contains(stdout.Bytes(), []byte(`"publicKey"`)) {
		t.Fatalf("CLI output missing terminal TEST status or exposed wallet data: %s", stdout.String())
	}
	outputPath := filepath.Join(dir, "expired-cli.json")
	output, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal("create isolated CLI report output:", err)
	}
	if _, err := output.Write(stdout.Bytes()); err != nil {
		_ = output.Close()
		t.Fatal("write isolated CLI report output:", err)
	}
	if err := output.Sync(); err != nil {
		_ = output.Close()
		t.Fatal("sync isolated CLI report output:", err)
	}
	if err := output.Close(); err != nil {
		t.Fatal("close isolated CLI report output:", err)
	}
}

func TestPQCRequestObservationCLIReadsReceiptPinnedCoreTESTBackup(t *testing.T) {
	root := t.TempDir()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	resultDir := os.Getenv("LQC_PQC_REQUEST_CLI_RESULT_DIR")
	if resultDir == "" {
		resultDir = root
	}
	if err := os.MkdirAll(resultDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"IN_REVIEW", "CLOSED_NO_ACTION", "CANCELLED", "EXPIRED"} {
		exportPath := filepath.Join(root, expected+"-export.json")
		create := exec.Command(bin, "-test.run=^TestPQCRequestObservationExportWorker$")
		create.Env = append(os.Environ(), "LQC_PQC_REQUEST_EXPORT_STATUS="+expected, "LQC_PQC_REQUEST_EXPORT_PATH="+exportPath)
		if output, err := create.CombinedOutput(); err != nil {
			t.Fatalf("create %s Core TEST request DB and receipt backup: %v; output=%s", expected, err, output)
		}
		var exported struct {
			Backup  string `json:"backup"`
			Receipt string `json:"receipt"`
		}
		raw, err := os.ReadFile(exportPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &exported); err != nil || exported.Backup == "" || exported.Receipt == "" {
			t.Fatalf("invalid %s TEST backup export %s: %v", expected, raw, err)
		}
		resultPath := filepath.Join(resultDir, "request-"+strings.ToLower(expected)+"-cli.json")
		observe := exec.Command(bin, "-test.run=^TestPQCRequestObservationCLIWorker$")
		observe.Env = append(os.Environ(), "LQC_PQC_REQUEST_CLI_BACKUP="+exported.Backup,
			"LQC_PQC_REQUEST_CLI_RECEIPT="+exported.Receipt, "LQC_PQC_REQUEST_CLI_RESULT_PATH="+resultPath,
			"LQC_PQC_REQUEST_CLI_EXPECTED_STATUS="+expected)
		if output, err := observe.CombinedOutput(); err != nil {
			t.Fatalf("read-only Core TEST %s SDK observation failed: %v; output=%s", expected, err, output)
		}
	}
}

func TestPQCRequestObservationExportWorker(t *testing.T) {
	expected, exportPath := os.Getenv("LQC_PQC_REQUEST_EXPORT_STATUS"), os.Getenv("LQC_PQC_REQUEST_EXPORT_PATH")
	if expected == "" || exportPath == "" {
		t.Skip("isolated Core TEST request state exporter")
	}
	ctx := context.Background()
	store, err := app.NewPQC06TestRequestStore(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	disposed := false
	defer func() {
		if !disposed {
			_ = store.Dispose()
		}
	}()
	if _, err := store.Advance(ctx, 0, app.PQC06TestSubmit, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Advance(ctx, 1, app.PQC06TestMarkReview, 2); err != nil {
		t.Fatal(err)
	}
	switch expected {
	case "IN_REVIEW":
	case "CLOSED_NO_ACTION":
		if _, err := store.Advance(ctx, 2, app.PQC06TestCloseWithoutAction, 3); err != nil {
			t.Fatal(err)
		}
	case "CANCELLED":
		if _, err := store.Advance(ctx, 2, app.PQC06TestCancel, 3); err != nil {
			t.Fatal(err)
		}
	case "EXPIRED":
		if _, err := store.Advance(ctx, 2, app.PQC06TestExpire, 5); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unsupported TEST state %q", expected)
	}
	observed, err := store.Observe(ctx)
	if err != nil || string(observed.Request.Status) != expected {
		t.Fatalf("TEST request store state=%s expected=%s err=%v", observed.Request.Status, expected, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	backup, receipt, err := store.BackupClosedWithReceipt(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Dispose(); err != nil {
		t.Fatal(err)
	}
	disposed = true
	result, err := json.Marshal(struct {
		Backup  string `json:"backup"`
		Receipt string `json:"receipt"`
	}{backup, receipt})
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(exportPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(result); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPQCRequestObservationCLIWorker(t *testing.T) {
	backup, receipt := os.Getenv("LQC_PQC_REQUEST_CLI_BACKUP"), os.Getenv("LQC_PQC_REQUEST_CLI_RECEIPT")
	if backup == "" || receipt == "" {
		t.Skip("isolated CLI worker")
	}
	root := newRootCommand()
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"pqc-test-request-observation", backup, receipt})
	if err := root.Execute(); err != nil {
		t.Fatalf("read-only Core TEST request SDK observation failed: %v; stderr=%s", err, stderr.String())
	}
	if resultPath := os.Getenv("LQC_PQC_REQUEST_CLI_RESULT_PATH"); resultPath != "" {
		file, err := os.OpenFile(resultPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(stdout.Bytes()); err != nil {
			_ = file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	var got struct {
		Core struct {
			Request struct {
				Status   string `json:"status"`
				Revision uint32 `json:"revision"`
			} `json:"request"`
			RolloutStatus string `json:"rolloutStatus"`
		} `json:"core"`
		WalletRegistered bool   `json:"walletRegistered"`
		Relationship     string `json:"relationship"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Core.Request.Status != os.Getenv("LQC_PQC_REQUEST_CLI_EXPECTED_STATUS") || got.Core.RolloutStatus != "MAINNET_NO_GO" || got.WalletRegistered || got.Relationship != "SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK" {
		t.Fatalf("CLI did not preserve independent request and wallet boundary: %+v", got)
	}
}
