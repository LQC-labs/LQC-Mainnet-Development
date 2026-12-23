//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Exercise the receipt-pinned SDK restore API against every local TEST request state.
// No real account, signer, chain, or authorization is involved.
func TestPQC06RestoredSDKAllStates(t *testing.T) {
	cases := []struct {
		name, status string
		events       []PQC06TestRequestEvent
		ticks        []uint32
	}{
		{"draft", "DRAFT", nil, nil},
		{"submitted", "SUBMITTED", []PQC06TestRequestEvent{PQC06TestSubmit}, []uint32{1}},
		{"review", "IN_REVIEW", []PQC06TestRequestEvent{PQC06TestSubmit, PQC06TestMarkReview}, []uint32{1, 2}},
		{"closed", "CLOSED_NO_ACTION", []PQC06TestRequestEvent{PQC06TestSubmit, PQC06TestMarkReview, PQC06TestCloseWithoutAction}, []uint32{1, 2, 3}},
		{"cancelled", "CANCELLED", []PQC06TestRequestEvent{PQC06TestSubmit, PQC06TestMarkReview, PQC06TestCancel}, []uint32{1, 2, 3}},
		{"expired", "EXPIRED", []PQC06TestRequestEvent{PQC06TestSubmit, PQC06TestMarkReview, PQC06TestExpire}, []uint32{1, 2, 5}},
	}
	reports := make([]PQC06TestSourceContinuityReport, 0, len(cases))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			source := requestWorker(t, root, "", "create", 0, "", 0)
			for i, event := range tc.events {
				source = requestWorker(t, root, source.Home, "advance", uint32(i), event, tc.ticks[i])
			}
			expectRequest(t, source, tc.status, uint32(len(tc.events)))
			// Read the original DB in an independent process before the backup.
			preBackup := requestWorker(t, root, source.Home, "verify-source", 0, "", 0)
			if preBackup.Before != source.After || preBackup.After != source.After {
				t.Fatal("pre-backup SDK checkpoint mismatch")
			}
			backed := requestWorker(t, root, source.Home, "backup", 0, "", 0)
			if backed.Before != source.After || backed.After != source.After || backed.Backup == "" || len(backed.Receipt) != 64 {
				t.Fatal("source checkpoint changed")
			}
			restored := requestWorker(t, root, backed.Backup, "restore-diagnostic", 0, "", 0, backed.Receipt)
			if restored.Home == source.Home || restored.Home == backed.Backup || restored.Before != source.After || restored.After != source.After {
				t.Fatal("restored checkpoint mismatch")
			}
			reopened := requestWorker(t, root, restored.Home, "observe-diagnostic", 0, "", 0)
			if restored.Diagnostic == nil || reopened.Diagnostic == nil {
				t.Fatal("missing recovery diagnostic")
			}
			assertRecoveryDiagnostic(t, *restored.Diagnostic, "RESTORE", "COMPLETE", "COMPLETE", restored.After)
			assertRecoveryDiagnostic(t, *reopened.Diagnostic, "REOPEN", "COMPLETE", "COMPLETE", reopened.After)
			for _, report := range []*PQC06TestRecoveryDiagnostic{restored.Diagnostic, reopened.Diagnostic} {
				raw, err := json.Marshal(report)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("PQC06_RECOVERY_DIAGNOSTIC=%s", raw)
			}
			original := requestWorker(t, root, source.Home, "verify-source", 0, "", 0)
			if reopened.After != restored.After || original.After != source.After {
				t.Fatal("reopened or original changed")
			}
			continuityReport, err := NewPQC06TestSourceContinuityReport(preBackup.After, restored.After, reopened.After, original.After, *restored.Diagnostic, *reopened.Diagnostic)
			if err != nil {
				t.Fatal(err)
			}
			reportJSON, err := continuityReport.MarshalDisplayJSON()
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := DecodePQC06TestSourceContinuityReport(reportJSON)
			if err != nil || decoded != continuityReport {
				t.Fatal("actual TEST report decode mismatch", err)
			}
			var reportStream bytes.Buffer
			if err := continuityReport.WriteDisplayJSON(&reportStream); err != nil {
				t.Fatal(err)
			}
			readBack, err := ReadPQC06TestSourceContinuityReport(&reportStream)
			if err != nil || readBack != continuityReport {
				t.Fatal("actual TEST report read mismatch", err)
			}
			reports = append(reports, readBack)
			if exportDir := os.Getenv("LQC_PQC06_REPORT_EXPORT_DIR"); exportDir != "" {
				path := filepath.Join(exportDir, tc.name+".json")
				file, openErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if openErr != nil {
					t.Fatal("create fresh isolated report export:", openErr)
				}
				if _, writeErr := file.Write(reportJSON); writeErr != nil {
					_ = file.Close()
					t.Fatal("write TEST report export:", writeErr)
				}
				if syncErr := file.Sync(); syncErr != nil {
					_ = file.Close()
					t.Fatal("sync TEST report export:", syncErr)
				}
				if closeErr := file.Close(); closeErr != nil {
					t.Fatal("close TEST report export:", closeErr)
				}
			}
			t.Log("PQC06_SOURCE_CONTINUITY_ROUNDTRIP=PASS")
			t.Logf("PQC06_SOURCE_CONTINUITY_REPORT=%s", reportJSON)
			// Export only typed TEST observations; no paths, receipts, keys or permissions.
			for _, observation := range []struct {
				label string
				view  PQC06TestRequestSDKView
			}{
				{"PQC06_SOURCE_BEFORE_SDK_VIEW", preBackup.After},
				{"PQC06_RESTORED_SDK_VIEW", restored.After},
				{"PQC06_REOPENED_SDK_VIEW", reopened.After},
				{"PQC06_SOURCE_AFTER_SDK_VIEW", original.After},
			} {
				raw, err := json.Marshal(observation.view)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("%s=%s", observation.label, raw)
			}
		})
	}
	if len(reports) != len(cases) {
		t.Fatal("actual report set incomplete")
	}
	versions := []int64{1, 2, 3, 4, 4, 4}
	for i, a := range reports {
		for j, b := range reports {
			result, err := ComparePQC06TestSourceContinuityReports(a, b)
			kind, order := expectedReportPair(i, j, versions)
			if err != nil || result.Kind != kind || result.VersionOrder != order || result.HashEqual != (i == j) || result.RequestEqual != (i == j) {
				t.Fatal("actual TEST report pair mismatch", err)
			}
			raw, err := json.Marshal(struct {
				Left   string                    `json:"leftCase"`
				Right  string                    `json:"rightCase"`
				Result PQC06TestReportComparison `json:"result"`
			}{cases[i].name, cases[j].name, result})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("PQC06_ACTUAL_REPORT_PAIR=%s", raw)
		}
	}
}
