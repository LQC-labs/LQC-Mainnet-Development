//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
)

func assertRecoveryDiagnostic(t *testing.T, d PQC06TestRecoveryDiagnostic, operation, result, stage string, view PQC06TestRequestSDKView) {
	t.Helper()
	if d.Schema != "PQC06-TEST-RECOVERY-DIAGNOSTIC-V1" || d.Scope != "PQC06-LOCAL-RECOVERY-DIAGNOSTIC-NOT-A-CHAIN" ||
		d.Operation != operation || d.Result != result || d.Stage != stage || d.Authority != "NO_AUTHORIZATION" || d.RolloutStatus != "MAINNET_NO_GO" {
		t.Fatalf("unexpected recovery diagnostic: %+v", d)
	}
	if d.StorageVersion != view.Core.StorageVersion || d.CommitHash != view.Core.CommitHash {
		t.Fatalf("diagnostic checkpoint mismatch: %+v", d)
	}
	if result == "FAILED" && (d.StorageVersion != 0 || d.CommitHash != "") {
		t.Fatal("failed operation exposed checkpoint")
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err = json.Unmarshal(raw, &m); err != nil || len(m) != 9 {
		t.Fatal("unexpected diagnostic shape")
	}
	for _, k := range []string{"schema", "scope", "operation", "result", "stage", "storageVersion", "commitHash", "authority", "rolloutStatus"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing diagnostic field %s", k)
		}
	}
}

func TestPQC06RecoveryDiagnosticInputAndContext(t *testing.T) {
	receipt := strings.Repeat("0", 64)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		name, op, stage string
		call            func() (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error)
		cause           error
	}{
		{"nil-context", "RESTORE", "CONTEXT", func() (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
			return RestoreAndDiagnosePQC06TestRequest(nil, "", receipt)
		}, nil},
		{"cancelled", "RESTORE", "CONTEXT", func() (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
			return RestoreAndDiagnosePQC06TestRequest(ctx, "", receipt)
		}, context.Canceled},
		{"missing-receipt", "RESTORE", "RECEIPT", func() (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
			return RestoreAndDiagnosePQC06TestRequest(context.Background(), "", "")
		}, nil},
		{"missing-home", "RESTORE", "TEST_HOME", func() (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
			return RestoreAndDiagnosePQC06TestRequest(context.Background(), "", receipt)
		}, nil},
		{"reopen-cancelled", "REOPEN", "CONTEXT", func() (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
			return ReopenAndDiagnosePQC06TestRequest(ctx, "")
		}, context.Canceled},
		{"reopen-missing-home", "REOPEN", "TEST_HOME", func() (*app.PQC06TestRequestStore, PQC06TestRequestSDKView, PQC06TestRecoveryDiagnostic, error) {
			return ReopenAndDiagnosePQC06TestRequest(context.Background(), "")
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, v, d, err := tc.call()
			if s != nil || v != (PQC06TestRequestSDKView{}) || err == nil || (tc.cause != nil && !errors.Is(err, tc.cause)) {
				t.Fatal("expected failure preserving error identity")
			}
			assertRecoveryDiagnostic(t, d, tc.op, "FAILED", tc.stage, v)
		})
	}
}

func TestPQC06RecoveryDiagnosticObservationFailure(t *testing.T) {
	// Unit-only injection of an unavailable observation, without opening a DB.
	// Real integration tests exercise the separate process and disk paths.
	sentinel := errors.New("cleanup failure")
	called := 0
	s, v, d, err := runPQC06TestRecoveryDiagnostic(context.Background(), "RESTORE",
		func(context.Context) (*app.PQC06TestRequestStore, error) { return nil, nil },
		func(*app.PQC06TestRequestStore) error { called++; return sentinel })
	if s != nil || v != (PQC06TestRequestSDKView{}) || !errors.Is(err, sentinel) || called != 1 {
		t.Fatal("observation failure did not close diagnostic path")
	}
	assertRecoveryDiagnostic(t, d, "RESTORE", "FAILED", "SDK_OBSERVATION", v)
}
