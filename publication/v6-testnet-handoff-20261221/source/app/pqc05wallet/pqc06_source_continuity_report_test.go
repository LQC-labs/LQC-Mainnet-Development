//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

func continuityReportFixture(t testing.TB) PQC06TestSourceContinuityReport {
	t.Helper()
	s, err := pqc06fixture.New(5)
	if err != nil {
		t.Fatal(err)
	}
	req, err := s.View()
	if err != nil {
		t.Fatal(err)
	}
	v := PQC06TestRequestSDKView{Core: app.PQC06TestRequestObservation{Scope: "PQC06-LOCAL-REQUEST-PROCESSOR-NOT-A-CHAIN", StorageVersion: 1, CommitHash: strings.Repeat("a", 64), Request: req, Authority: pqc06fixture.Authority, RolloutStatus: pqc06fixture.RolloutStatus}, WalletStorageVersion: 1, Relationship: "SAME_TEST_CHECKPOINT_NO_ACCOUNT_OR_AUTHORIZATION_LINK"}
	d := PQC06TestRecoveryDiagnostic{Schema: "PQC06-TEST-RECOVERY-DIAGNOSTIC-V1", Scope: "PQC06-LOCAL-RECOVERY-DIAGNOSTIC-NOT-A-CHAIN", Operation: "RESTORE", Result: "COMPLETE", Stage: "COMPLETE", StorageVersion: 1, CommitHash: v.Core.CommitHash, Authority: pqc06fixture.Authority, RolloutStatus: pqc06fixture.RolloutStatus}
	e := d
	e.Operation = "REOPEN"
	r, err := NewPQC06TestSourceContinuityReport(v, v, v, v, d, e)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPQC06SourceContinuityReportWriter(t *testing.T) {
	r := continuityReportFixture(t)
	raw, err := r.MarshalDisplayJSON()
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err = json.Unmarshal(raw, &m); err != nil || len(m) != 11 {
		t.Fatal("report schema fields")
	}
	var out bytes.Buffer
	if err = r.WriteDisplayJSON(&out); err != nil || !bytes.Equal(out.Bytes(), append(append([]byte(nil), raw...), '\n')) {
		t.Fatal("deterministic report export")
	}
	if err = r.WriteDisplayJSON(nil); err == nil {
		t.Fatal("nil writer")
	}
	if err = r.WriteDisplayJSON(displayTestWriter(func(p []byte) (int, error) { return len(p) - 1, nil })); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal("short write not reported")
	}
	cause := errors.New("writer stopped")
	if err = r.WriteDisplayJSON(displayTestWriter(func([]byte) (int, error) { return 0, cause })); !errors.Is(err, cause) {
		t.Fatal("writer failure not returned")
	}
}

func TestPQC06SourceContinuityReportRejectsInvalid(t *testing.T) {
	cases := []struct {
		name   string
		change func(*PQC06TestSourceContinuityReport)
	}{
		{"schema", func(r *PQC06TestSourceContinuityReport) { r.Schema = "OTHER" }},
		{"scope", func(r *PQC06TestSourceContinuityReport) { r.Scope = "OTHER" }},
		{"authority", func(r *PQC06TestSourceContinuityReport) { r.Authority = "OTHER" }},
		{"rollout", func(r *PQC06TestSourceContinuityReport) { r.RolloutStatus = "OTHER" }},
		{"claim", func(r *PQC06TestSourceContinuityReport) { r.Consistency = "OTHER" }},
		{"original hash", func(r *PQC06TestSourceContinuityReport) { r.SourceBefore.Core.CommitHash = strings.Repeat("b", 64) }},
		{"reopen version", func(r *PQC06TestSourceContinuityReport) { r.Reopened.Core.StorageVersion = 2 }},
		{"after request fields", func(r *PQC06TestSourceContinuityReport) { r.SourceAfter.Core.Request.ExpiryTick = 6 }},
		{"failed restore", func(r *PQC06TestSourceContinuityReport) {
			r.RestoreDiagnostic.Result = "FAILED"
			r.RestoreDiagnostic.Stage = "INTEGRITY"
		}},
		{"swapped operations", func(r *PQC06TestSourceContinuityReport) {
			r.RestoreDiagnostic, r.ReopenDiagnostic = r.ReopenDiagnostic, r.RestoreDiagnostic
		}},
		{"diagnostic mismatch", func(r *PQC06TestSourceContinuityReport) { r.ReopenDiagnostic.CommitHash = strings.Repeat("b", 64) }},
		{"all matching but invalid modeled state", func(r *PQC06TestSourceContinuityReport) {
			r.Restored.Core.Request.Tick = 1
			r.SourceBefore = r.Restored
			r.Reopened = r.Restored
			r.SourceAfter = r.Restored
		}},
		{"all matching but invalid hash", func(r *PQC06TestSourceContinuityReport) {
			r.Restored.Core.CommitHash = strings.Repeat("A", 64)
			r.SourceBefore = r.Restored
			r.Reopened = r.Restored
			r.SourceAfter = r.Restored
			r.RestoreDiagnostic.CommitHash = r.Restored.Core.CommitHash
			r.ReopenDiagnostic.CommitHash = r.Restored.Core.CommitHash
		}},
		{"all matching but wallet registered", func(r *PQC06TestSourceContinuityReport) {
			r.Restored.WalletRegistered = true
			r.SourceBefore = r.Restored
			r.Reopened = r.Restored
			r.SourceAfter = r.Restored
		}},
		{"all matching but invalid wallet version", func(r *PQC06TestSourceContinuityReport) {
			r.Restored.WalletStorageVersion = 2
			r.SourceBefore = r.Restored
			r.Reopened = r.Restored
			r.SourceAfter = r.Restored
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := continuityReportFixture(t)
			tc.change(&r)
			var out bytes.Buffer
			b, err := r.MarshalDisplayJSON()
			if err == nil || len(b) != 0 {
				t.Fatal("invalid report exported")
			}
			if err = r.WriteDisplayJSON(&out); err == nil || out.Len() != 0 {
				t.Fatal("invalid writer output")
			}
		})
	}
	r := continuityReportFixture(t)
	r.SourceBefore.Core.CommitHash = strings.Repeat("b", 64)
	got, err := NewPQC06TestSourceContinuityReport(r.SourceBefore, r.Restored, r.Reopened, r.SourceAfter, r.RestoreDiagnostic, r.ReopenDiagnostic)
	if err == nil || got != (PQC06TestSourceContinuityReport{}) {
		t.Fatal("mismatched report constructor returned output")
	}
}
