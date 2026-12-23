//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

import "testing"

// Local synthetic TEST report comparisons, with no database, transport,
// blockchain consensus, wallet, account, or authorization measurements.
func BenchmarkPQC06ReportPair(b *testing.B) {
	left := continuityReportFixture(b)
	right := left
	right.Restored.Core.Request.ExpiryTick++
	right.SourceBefore, right.Reopened, right.SourceAfter = right.Restored, right.Restored, right.Restored
	a, err := left.MarshalDisplayJSON()
	if err != nil {
		b.Fatal(err)
	}
	c, err := right.MarshalDisplayJSON()
	if err != nil {
		b.Fatal(err)
	}
	b.Run("typed_equal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := ComparePQC06TestSourceContinuityReports(left, left)
			if err != nil || got.Kind != "matched" {
				b.Fatal("unexpected comparison")
			}
		}
	})
	b.Run("typed_different", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := ComparePQC06TestSourceContinuityReports(left, right)
			if err != nil || got.Kind != "same-version-different" || got.RequestEqual {
				b.Fatal("unexpected comparison")
			}
		}
	})
	b.Run("decode_and_compare", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(a) + len(c)))
		for b.Loop() {
			got, err := DecodeAndComparePQC06TestSourceContinuityReports(a, c)
			if err != nil || got.Kind != "same-version-different" || got.RequestEqual {
				b.Fatal("unexpected comparison")
			}
		}
	})
}
