//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

import (
	"io"
	"testing"
)

// Local TEST-only microbenchmark: typed report validation and JSON export.
// No DB, network, consensus, wallet, account, or authorization measurements.
func BenchmarkPQC06SourceContinuityReport(b *testing.B) {
	report := continuityReportFixture(b)
	encoded, err := report.MarshalDisplayJSON()
	if err != nil {
		b.Fatal(err)
	}
	b.Run("construct", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := NewPQC06TestSourceContinuityReport(report.SourceBefore, report.Restored, report.Reopened, report.SourceAfter, report.RestoreDiagnostic, report.ReopenDiagnostic); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("marshal", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(encoded)))
		for b.Loop() {
			if _, err := report.MarshalDisplayJSON(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("write", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(encoded) + 1))
		for b.Loop() {
			if err := report.WriteDisplayJSON(io.Discard); err != nil {
				b.Fatal(err)
			}
		}
	})
}
