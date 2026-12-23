//go:build linux && pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestPQC06SourceContinuityImportRoundTrip(t *testing.T) {
	for _, name := range []string{"draft", "submitted", "review", "closed", "cancelled", "expired"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("..", "..", "clients", "pqc06-preview", "testdata", "continuity-reports", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			report, err := DecodePQC06TestSourceContinuityReport(raw)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err = report.WriteDisplayJSON(&out); err != nil || !bytes.Equal(out.Bytes(), raw) {
				t.Fatal("canonical export changed", err)
			}
			reread, err := ReadPQC06TestSourceContinuityReport(iotest.OneByteReader(bytes.NewReader(raw)))
			if err != nil || reread != report {
				t.Fatal("stream round trip", err)
			}
			var reordered map[string]any
			if err := json.Unmarshal(raw, &reordered); err != nil {
				t.Fatal(err)
			}
			pretty, err := json.MarshalIndent(reordered, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := DecodePQC06TestSourceContinuityReport(pretty)
			if err != nil || decoded != report {
				t.Fatal("member order or whitespace changed result", err)
			}
		})
	}
}

func TestPQC06SourceContinuityImportRejectsInvalid(t *testing.T) {
	r := continuityReportFixture(t)
	raw, err := r.MarshalDisplayJSON()
	if err != nil {
		t.Fatal(err)
	}
	base := string(raw)
	replace := func(old, new string) string {
		t.Helper()
		if !strings.Contains(base, old) {
			t.Fatalf("missing fixture member: %s", old)
		}
		return strings.Replace(base, old, new, 1)
	}
	cases := []struct{ name, input string }{
		{"empty", ""},
		{"array root", "[" + base + "]"},
		{"null root", "null"},
		{"trailing object", base + "{}"},
		{"trailing token", base + "false"},
		{"truncated", base[:len(base)-1]},
		{"invalid utf8", replace("NO_AUTHORIZATION", "\xff")},
		{"byte limit", base + strings.Repeat(" ", pqc06ContinuityMaxBytes-len(base)+1)},
		{"duplicate top", replace(`"schema":`, `"schema":"ignored","schema":`)},
		{"escaped duplicate", replace(`"schema":`, `"\u0073chema":"ignored","schema":`)},
		{"unknown field", replace(`"schema":`, `"extra":null,"schema":`)},
		{"wrong key case", replace(`"sourceBefore":`, `"SourceBefore":`)},
		{"duplicate core", replace(`"core":`, `"core":{},"core":`)},
		{"duplicate request member", replace(`"revision":0`, `"revision":0,"revision":0`)},
		{"missing false", replace(`"walletRegistered":false,`, "")},
		{"null false", replace(`"walletRegistered":false`, `"walletRegistered":null`)},
		{"numeric false", replace(`"walletRegistered":false`, `"walletRegistered":0`)},
		{"missing zero", replace(`"revision":0,`, "")},
		{"null zero", replace(`"revision":0`, `"revision":null`)},
		{"quoted zero", replace(`"revision":0`, `"revision":"0"`)},
		{"fractional zero", replace(`"revision":0`, `"revision":0.0`)},
		{"exponent zero", replace(`"revision":0`, `"revision":0e0`)},
		{"integer overflow", replace(`"storageVersion":1`, `"storageVersion":9223372036854775808`)},
		{"nested unknown", replace(`"revision":0`, `"revision":0,"unknown":true`)},
		{"nested array", replace(`"revision":0`, `"revision":[]`)},
		{"wrong scope", replace("PQC06-SUPPLIED-LOCAL-TEST-OBSERVATIONS-NOT-A-CHAIN", "OTHER")},
		{"wrong schema", replace("PQC06-TEST-SOURCE-CONTINUITY-REPORT-V1", "OTHER")},
		{"wrong authority", replace("NO_AUTHORIZATION", "OTHER")},
		{"wrong rollout", replace("MAINNET_NO_GO", "OTHER")},
		{"mismatched hash", replace(strings.Repeat("a", 64), strings.Repeat("b", 64))},
		{"mismatched request", replace(`"expiryTick":5`, `"expiryTick":6`)},
		{"wrong diagnostic result", replace(`"result":"COMPLETE"`, `"result":"FAILED"`)},
		{"wrong diagnostic operation", replace(`"operation":"RESTORE"`, `"operation":"REOPEN"`)},
		{"duplicate diagnostic field", replace(`"operation":"RESTORE"`, `"operation":"RESTORE","operation":"RESTORE"`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodePQC06TestSourceContinuityReport([]byte(tc.input))
			if err == nil || got != (PQC06TestSourceContinuityReport{}) {
				t.Fatal("invalid report returned a result")
			}
		})
	}
}

func TestPQC06SourceContinuityImportBoundedReader(t *testing.T) {
	report := continuityReportFixture(t)
	b, err := report.MarshalDisplayJSON()
	if err != nil {
		t.Fatal(err)
	}
	raw := string(b) + strings.Repeat(" ", pqc06ContinuityMaxBytes-len(b))
	got, err := ReadPQC06TestSourceContinuityReport(strings.NewReader(raw))
	if err != nil || got != report {
		t.Fatal("exact byte limit", err)
	}
	over := strings.NewReader(raw + strings.Repeat(" ", 8192))
	got, err = ReadPQC06TestSourceContinuityReport(over)
	if err == nil || got != (PQC06TestSourceContinuityReport{}) || over.Len() != 8191 {
		t.Fatal("reader byte bound or empty rejection result")
	}
	if got, err := ReadPQC06TestSourceContinuityReport(nil); err == nil || got != (PQC06TestSourceContinuityReport{}) {
		t.Fatal("nil reader")
	}
	cause := errors.New("stopped")
	partial := io.MultiReader(bytes.NewReader(b), iotest.ErrReader(cause))
	if got, err := ReadPQC06TestSourceContinuityReport(partial); !errors.Is(err, cause) || got != (PQC06TestSourceContinuityReport{}) {
		t.Fatal("read error not preserved or partial report returned")
	}
}
