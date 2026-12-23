//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func expectedReportPair(i, j int, versions []int64) (kind, order string) {
	if i == j {
		return "matched", "EQUAL"
	}
	if versions[i] == versions[j] {
		return "same-version-different", "EQUAL"
	}
	if versions[i] < versions[j] {
		return "different-version", "LEFT_LOWER"
	}
	return "different-version", "LEFT_HIGHER"
}

func TestPQC06CompareContinuityReportPairs(t *testing.T) {
	names := []string{"draft", "submitted", "review", "closed", "cancelled", "expired"}
	states := []string{"DRAFT", "SUBMITTED", "IN_REVIEW", "CLOSED_NO_ACTION", "CANCELLED", "EXPIRED"}
	versions := []int64{1, 2, 3, 4, 4, 4}
	raw := make([][]byte, len(names))
	reports := make([]PQC06TestSourceContinuityReport, len(names))
	for i, name := range names {
		var err error
		raw[i], err = os.ReadFile(filepath.Join("..", "..", "clients", "pqc06-preview", "testdata", "continuity-reports", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		reports[i], err = DecodePQC06TestSourceContinuityReport(raw[i])
		if err != nil {
			t.Fatal(err)
		}
	}
	for i, a := range names {
		for j, b := range names {
			t.Run(a+"/"+b, func(t *testing.T) {
				wantKind, wantOrder := expectedReportPair(i, j, versions)
				got, err := ComparePQC06TestSourceContinuityReports(reports[i], reports[j])
				if err != nil {
					t.Fatal(err)
				}
				decoded, err := DecodeAndComparePQC06TestSourceContinuityReports(raw[i], raw[j])
				if err != nil || decoded != got {
					t.Fatal("typed and decoded comparisons differ", err)
				}
				if got.Kind != wantKind || got.VersionOrder != wantOrder || got.HashEqual != (i == j) || got.RequestEqual != (i == j) {
					t.Fatal("pair classification mismatch")
				}
				if got.Left.Status != states[i] || got.Right.Status != states[j] || got.Left.Version != versions[i] || got.Right.Version != versions[j] ||
					got.Left.Hash != reports[i].Restored.Core.CommitHash || got.Right.Hash != reports[j].Restored.Core.CommitHash ||
					got.Left.Tick != reports[i].Restored.Core.Request.Tick || got.Right.Tick != reports[j].Restored.Core.Request.Tick ||
					got.Left.ExpiryTick != reports[i].Restored.Core.Request.ExpiryTick || got.Right.ExpiryTick != reports[j].Restored.Core.Request.ExpiryTick ||
					got.Left.Revision != reports[i].Restored.Core.Request.Revision || got.Right.Revision != reports[j].Restored.Core.Request.Revision ||
					got.Authority != "NO_AUTHORIZATION" || got.RolloutStatus != "MAINNET_NO_GO" {
					t.Fatal("comparison projection mismatch")
				}
			})
		}
	}
}

func TestPQC06CompareContinuityReportsAllRequestFields(t *testing.T) {
	a := continuityReportFixture(t)
	b := a
	b.Restored.Core.Request.ExpiryTick++
	b.SourceBefore, b.Reopened, b.SourceAfter = b.Restored, b.Restored, b.Restored
	got, err := ComparePQC06TestSourceContinuityReports(a, b)
	if err != nil || got.Kind != "same-version-different" || !got.HashEqual || got.RequestEqual ||
		got.Left.ExpiryTick == got.Right.ExpiryTick || got.VersionOrder != "EQUAL" {
		t.Fatal("same hash/version must not hide other record fields", err)
	}
	raw, err := a.MarshalDisplayJSON()
	if err != nil {
		t.Fatal(err)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err != nil {
		t.Fatal(err)
	}
	got, err = DecodeAndComparePQC06TestSourceContinuityReports(raw, pretty.Bytes())
	if err != nil || got.Kind != "matched" {
		t.Fatal("format-only difference", err)
	}
}

func TestPQC06CompareContinuityReportsRejectsInvalid(t *testing.T) {
	report := continuityReportFixture(t)
	bad := report
	bad.SourceAfter.Core.CommitHash = strings.Repeat("b", 64)
	for _, pair := range [][2]PQC06TestSourceContinuityReport{{report, bad}, {bad, report}, {{}, report}, {report, {}}} {
		got, err := ComparePQC06TestSourceContinuityReports(pair[0], pair[1])
		if err == nil || got != (PQC06TestReportComparison{}) {
			t.Fatal("invalid typed comparison returned data")
		}
	}
	raw, err := report.MarshalDisplayJSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "{", string(raw) + "{}", string(raw) + strings.Repeat(" ", pqc06ContinuityMaxBytes),
		strings.Replace(string(raw), `"revision":0`, `"revision":0,"revision":0`, 1),
		strings.Replace(string(raw), `"walletRegistered":false`, `"walletRegistered":null`, 1)} {
		for _, pair := range [][2][]byte{{raw, []byte(invalid)}, {[]byte(invalid), raw}} {
			got, err := DecodeAndComparePQC06TestSourceContinuityReports(pair[0], pair[1])
			if err == nil || got != (PQC06TestReportComparison{}) {
				t.Fatal("invalid input returned a partial comparison")
			}
		}
	}
}
