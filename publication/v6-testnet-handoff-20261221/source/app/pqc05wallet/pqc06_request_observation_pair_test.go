//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

func TestPQC06RequestObservationPair(t *testing.T) {
	if path := os.Getenv("LQC_PQC06_PAIR_FILE"); path != "" {
		if !filepath.IsAbs(path) {
			t.Fatal("fixture path must be absolute")
		}
		out, e := ObservePQC06FixturePair(context.Background(), path)
		if e != nil {
			t.Fatal(e)
		}
		raw, e := json.Marshal(out)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("PQC06_PAIR_PID=%d", os.Getpid())
		t.Logf("PQC06_PAIR_RECORD=%s", raw)
		return
	}
	dir := t.TempDir()
	h, e := pqc06fixture.NewHistory(5)
	if e != nil {
		t.Fatal(e)
	}
	type phase struct {
		name  string
		event pqc06fixture.Event
		tick  uint32
		want  pqc06fixture.Status
	}
	phases := []phase{{"submitted", pqc06fixture.Submit, 1, pqc06fixture.Submitted},
		{"review", pqc06fixture.MarkReview, 2, pqc06fixture.InReview},
		{"closed", pqc06fixture.CloseWithoutAction, 3, pqc06fixture.ClosedNoAction}}
	for _, p := range phases {
		h, e = h.Append(p.event, p.tick)
		if e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(dir, p.name+".json")
		if e = pqc06fixture.SaveNewSnapshot(path, h); e != nil {
			t.Fatal(e)
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		t.Run(p.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestPQC06RequestObservationPair$", "-test.v")
			env := []string{}
			for _, v := range os.Environ() {
				if !strings.HasPrefix(v, "LQC_PQC06_PAIR_FILE=") {
					env = append(env, v)
				}
			}
			cmd.Env = append(env, "LQC_PQC06_PAIR_FILE="+path)
			output, e := cmd.CombinedOutput()
			if e != nil {
				t.Fatalf("child: %s %v", output, e)
			}
			t.Logf("%s", output)
			var got RequestObservationPair
			count := 0
			for _, line := range strings.Split(string(output), "\n") {
				if i := strings.Index(line, "PQC06_PAIR_RECORD="); i >= 0 {
					count++
					if e = json.Unmarshal([]byte(line[i+len("PQC06_PAIR_RECORD="):]), &got); e != nil {
						t.Fatal(e)
					}
				}
			}
			if count != 1 || got.RequestRecord.Status != p.want || got.RequestRecord.Revision != p.tick ||
				got.CoreObservation.Registered || got.CoreObservation.StorageVersion != "1" ||
				got.Relationship != "NO_ACCOUNT_OR_AUTHORIZATION_LINK" || got.Authority != "NO_AUTHORIZATION" ||
				got.RolloutStatus != "MAINNET_NO_GO" {
				t.Fatalf("wrong independent records: %+v", got)
			}
			after, e := os.ReadFile(path)
			if e != nil || !bytes.Equal(raw, after) {
				t.Fatal("snapshot changed")
			}
		})
	}
}
func TestPQC06RequestObservationPairUnavailable(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.json")
	invalid := filepath.Join(dir, "invalid.json")
	if e := os.WriteFile(invalid, []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{missing, invalid, dir} {
		if v, e := ObservePQC06FixturePair(context.Background(), path); e == nil || v != (RequestObservationPair{}) {
			t.Fatal("invalid fixture returned a result")
		}
	}
	h, e := pqc06fixture.NewHistory(5)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "valid.json")
	if e = pqc06fixture.SaveNewSnapshot(path, h); e != nil {
		t.Fatal(e)
	}
	if v, e := ObservePQC06FixturePair(nil, path); e == nil || v != (RequestObservationPair{}) {
		t.Fatal("missing context returned a result")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if v, e := ObservePQC06FixturePair(ctx, path); e == nil || v != (RequestObservationPair{}) {
		t.Fatal("cancelled context returned a result")
	}
}
