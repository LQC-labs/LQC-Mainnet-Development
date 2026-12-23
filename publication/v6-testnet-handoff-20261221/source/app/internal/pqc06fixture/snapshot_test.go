//go:build pqc05cross && pqc06cross

package pqc06fixture

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func newHistory(t *testing.T) History {
	t.Helper()
	h, e := NewHistory(5)
	if e != nil {
		t.Fatal(e)
	}
	return h
}
func appendHistory(t *testing.T, h History, e Event, tick uint32) History {
	t.Helper()
	n, err := h.Append(e, tick)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
func historyBytes(t *testing.T, h History) []byte {
	t.Helper()
	raw, e := h.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func readHistory(t *testing.T, p string) History {
	t.Helper()
	h, e := ReadSnapshot(p)
	if e != nil {
		t.Fatal(e)
	}
	return h
}
func saveHistory(t *testing.T, p string, h History) {
	t.Helper()
	if e := SaveNewSnapshot(p, h); e != nil {
		t.Fatal(e)
	}
}
func readRaw(t *testing.T, p string) []byte {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestSnapshotAllStates(t *testing.T) {
	d := newHistory(t)
	s := appendHistory(t, d, Submit, 1)
	r := appendHistory(t, s, MarkReview, 2)
	states := []History{d, s, r, appendHistory(t, r, CloseWithoutAction, 3), appendHistory(t, s, Cancel, 2), appendHistory(t, r, Expire, 5)}
	for _, h := range states {
		v, _ := h.View()
		t.Run(string(v.Status), func(t *testing.T) {
			raw := historyBytes(t, h)
			restored, e := DecodeSnapshot(raw)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(raw, historyBytes(t, restored)) {
				t.Fatal("round trip differs")
			}
			got, _ := restored.View()
			if got != v || got.Authority != Authority || got.RolloutStatus != RolloutStatus {
				t.Fatal("view differs")
			}
		})
	}
}
func TestSnapshotImmutableBranch(t *testing.T) {
	h := appendHistory(t, newHistory(t), Submit, 1)
	before := historyBytes(t, h)
	a := appendHistory(t, h, MarkReview, 2)
	b := appendHistory(t, h, Cancel, 2)
	if !bytes.Equal(before, historyBytes(t, h)) || bytes.Equal(historyBytes(t, a), historyBytes(t, b)) {
		t.Fatal("branch changed original")
	}
	if bad, e := h.Append("APPROVE", 2); e == nil || !bytes.Equal(historyBytes(t, bad), before) {
		t.Fatal("invalid event changed history")
	}
}
func TestSnapshotInconsistentRecords(t *testing.T) {
	h := appendHistory(t, newHistory(t), Submit, 1)
	raw := historyBytes(t, h)
	for name, b := range map[string][]byte{
		"truncated": raw[:len(raw)-8], "missing-newline": raw[:len(raw)-1],
		"oversized":       bytes.Repeat([]byte{'x'}, snapshotLimit+1),
		"wrong-view":      bytes.Replace(raw, []byte(`"status":"SUBMITTED"`), []byte(`"status":"IN_REVIEW"`), 1),
		"wrong-scope":     bytes.Replace(raw, []byte(Scope), []byte("OTHER"), 1),
		"wrong-tick":      bytes.Replace(raw, []byte(`"tick":1`), []byte(`"tick":0`), 1),
		"wrong-authority": bytes.Replace(raw, []byte(Authority), []byte("APPROVED"), 1),
		"duplicate":       bytes.Replace(raw, []byte(`"schema":`), []byte(`"schema":"OTHER","schema":`), 1),
		"unknown":         append([]byte(`{"extra":false,`), raw[1:]...),
		"trailing":        append(append([]byte{}, raw...), []byte("{}")...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, e := DecodeSnapshot(b); e == nil {
				t.Fatal("inconsistent snapshot accepted")
			}
		})
	}
}
func TestSnapshotNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "snapshot.json")
	h := newHistory(t)
	saveHistory(t, p, h)
	before := readRaw(t, p)
	if e := SaveNewSnapshot(p, appendHistory(t, h, Submit, 1)); e == nil {
		t.Fatal("overwrote existing snapshot")
	}
	if !bytes.Equal(before, readRaw(t, p)) {
		t.Fatal("existing bytes changed")
	}
	paths, e := os.ReadDir(dir)
	if e != nil || len(paths) != 1 {
		t.Fatalf("temporary file retained: %v", e)
	}
}
func TestSnapshotFileBoundary(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "snapshot.json")
	if _, e := ReadSnapshot(p); e == nil {
		t.Fatal("missing file accepted")
	}
	if _, e := ReadSnapshot(dir); e == nil {
		t.Fatal("directory accepted")
	}
	if e := os.WriteFile(p, bytes.Repeat([]byte("x"), snapshotLimit+1), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := ReadSnapshot(p); e == nil {
		t.Fatal("oversize accepted")
	}
	symlink := filepath.Join(dir, "link")
	if e := os.Symlink(p, symlink); e != nil {
		t.Fatal(e)
	}
	if _, e := ReadSnapshot(symlink); e == nil {
		t.Fatal("symlink accepted")
	}
}
func TestSnapshotTerminalAfterReload(t *testing.T) {
	d := newHistory(t)
	s := appendHistory(t, d, Submit, 1)
	r := appendHistory(t, s, MarkReview, 2)
	for _, h := range []History{appendHistory(t, r, CloseWithoutAction, 3), appendHistory(t, s, Cancel, 2), appendHistory(t, r, Expire, 5)} {
		raw := historyBytes(t, h)
		x, e := DecodeSnapshot(raw)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = x.Append(Submit, 6); e == nil {
			t.Fatal("terminal fixture reopened")
		}
	}
}

// A single test runs four separate, freshly launched local test processes.
// The only shared run-specific data is a private TEMP fixture directory.
func TestSnapshotProcessContinuity(t *testing.T) {
	if phase := os.Getenv("LQC_PQC06_SNAPSHOT_PHASE"); phase != "" {
		dir := os.Getenv("LQC_PQC06_SNAPSHOT_DIR")
		if !filepath.IsAbs(dir) {
			t.Fatal("fixture dir required")
		}
		switch phase {
		case "create":
			saveHistory(t, filepath.Join(dir, "01.json"), appendHistory(t, newHistory(t), Submit, 1))
		case "review":
			h := readHistory(t, filepath.Join(dir, "01.json"))
			saveHistory(t, filepath.Join(dir, "02.json"), appendHistory(t, h, MarkReview, 2))
		case "close":
			h := readHistory(t, filepath.Join(dir, "02.json"))
			saveHistory(t, filepath.Join(dir, "03.json"), appendHistory(t, h, CloseWithoutAction, 3))
		case "restore":
			h := readHistory(t, filepath.Join(dir, "restored", "input.json"))
			saveHistory(t, filepath.Join(dir, "restored", "output.json"), h)
		default:
			t.Fatal("unsupported child phase")
		}
		t.Logf("PQC06_FIXTURE_PROCESS phase=%s pid=%d", phase, os.Getpid())
		return
	}
	dir := t.TempDir()
	program, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	run := func(phase string) {
		t.Helper()
		cmd := exec.Command(program, "-test.run=^TestSnapshotProcessContinuity$", "-test.v")
		env := []string{}
		for _, v := range os.Environ() {
			if !strings.HasPrefix(v, "LQC_PQC06_SNAPSHOT_PHASE=") && !strings.HasPrefix(v, "LQC_PQC06_SNAPSHOT_DIR=") {
				env = append(env, v)
			}
		}
		cmd.Env = append(env, "LQC_PQC06_SNAPSHOT_PHASE="+phase, "LQC_PQC06_SNAPSHOT_DIR="+dir)
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("child %s: %s %v", phase, b, e)
		}
		t.Logf("%s", b)
		if !bytes.Contains(b, []byte("PQC06_FIXTURE_PROCESS phase="+phase)) {
			t.Fatal("missing child evidence")
		}
	}
	run("create")
	a := readRaw(t, filepath.Join(dir, "01.json"))
	run("review")
	b := readRaw(t, filepath.Join(dir, "02.json"))
	run("close")
	c := readRaw(t, filepath.Join(dir, "03.json"))
	if !bytes.Equal(a, readRaw(t, filepath.Join(dir, "01.json"))) || !bytes.Equal(b, readRaw(t, filepath.Join(dir, "02.json"))) {
		t.Fatal("past snapshot changed")
	}
	restore := filepath.Join(dir, "restored")
	if e = os.Mkdir(restore, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(restore, "input.json"), c, 0600); e != nil {
		t.Fatal(e)
	}
	run("restore")
	d := readRaw(t, filepath.Join(restore, "output.json"))
	if !bytes.Equal(c, d) || !bytes.Equal(c, readRaw(t, filepath.Join(dir, "03.json"))) {
		t.Fatal("restored snapshot differs")
	}
	for i, raw := range [][]byte{a, b, c, d} {
		h, e := DecodeSnapshot(raw)
		if e != nil {
			t.Fatal(e)
		}
		v, _ := h.View()
		want := []Status{Submitted, InReview, ClosedNoAction, ClosedNoAction}[i]
		if v.Status != want {
			t.Fatal("wrong stage")
		}
		sum := sha256.Sum256(raw)
		evidence, _ := json.Marshal(struct {
			Stage  int    `json:"stage"`
			SHA    string `json:"sha256"`
			Record string `json:"record"`
		}{i + 1, hex.EncodeToString(sum[:]), string(raw)})
		t.Logf("PQC06_FIXTURE_SNAPSHOT=%s", evidence)
	}
}
