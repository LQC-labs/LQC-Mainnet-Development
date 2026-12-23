//go:build pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package pqc06fixture

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const snapshotSchema = "PQC06-TEST-REQUEST-SNAPSHOT-V1"
const snapshotLimit = 4096

// History is an immutable-value fixture history. No account, identity proof,
// key, authorization, or production application state is stored here.
type History struct {
	state  State
	events []recordEvent
}
type recordEvent struct {
	Event Event  `json:"event"`
	Tick  uint32 `json:"tick"`
}
type snapshotRecord struct {
	Schema     string        `json:"schema"`
	Scope      string        `json:"scope"`
	ExpiryTick uint32        `json:"expiryTick"`
	Events     []recordEvent `json:"events"`
	View       View          `json:"view"`
}

func NewHistory(expiry uint32) (History, error) {
	s, e := New(expiry)
	if e != nil {
		return History{}, e
	}
	return History{state: s, events: []recordEvent{}}, nil
}
func (h History) View() (View, error) { return h.state.View() }

// Append returns a new history. The receiver's event slice is never reused for
// writes. Rejected transitions return the unchanged history.
func (h History) Append(event Event, tick uint32) (History, error) {
	if len(h.events) >= 3 {
		return h, errors.New("fixture history complete")
	}
	next, e := h.state.Advance(event, tick)
	if e != nil {
		return h, e
	}
	events := make([]recordEvent, len(h.events)+1)
	copy(events, h.events)
	events[len(h.events)] = recordEvent{event, tick}
	return History{next, events}, nil
}
func (h History) Bytes() ([]byte, error) {
	view, e := h.View()
	if e != nil {
		return nil, e
	}
	if h.events == nil || len(h.events) > 3 {
		return nil, errors.New("invalid history")
	}
	raw, e := json.Marshal(snapshotRecord{snapshotSchema, Scope, h.state.expiry, h.events, view})
	if e != nil {
		return nil, e
	}
	return append(raw, '\n'), nil
}

// DecodeSnapshot replays the inert event history and requires the exact
// canonical representation. This checks consistency, not authenticity.
func DecodeSnapshot(raw []byte) (History, error) {
	if len(raw) == 0 || len(raw) > snapshotLimit {
		return History{}, errors.New("invalid snapshot length")
	}
	var r snapshotRecord
	if e := json.Unmarshal(raw, &r); e != nil {
		return History{}, e
	}
	if r.Schema != snapshotSchema || r.Scope != Scope || r.Events == nil || len(r.Events) > 3 {
		return History{}, errors.New("invalid snapshot envelope")
	}
	h, e := NewHistory(r.ExpiryTick)
	if e != nil {
		return History{}, e
	}
	for _, ev := range r.Events {
		h, e = h.Append(ev.Event, ev.Tick)
		if e != nil {
			return History{}, e
		}
	}
	view, e := h.View()
	if e != nil || view != r.View {
		return History{}, errors.New("snapshot view does not match replay")
	}
	canonical, e := h.Bytes()
	if e != nil || !bytes.Equal(canonical, raw) {
		return History{}, errors.New("noncanonical snapshot")
	}
	return h, nil
}

// ReadSnapshot reads only a bounded regular file in the caller's TEST area.
func ReadSnapshot(path string) (History, error) {
	info, e := os.Lstat(path)
	if e != nil {
		return History{}, e
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > snapshotLimit {
		return History{}, errors.New("invalid snapshot file")
	}
	f, e := os.Open(path)
	if e != nil {
		return History{}, e
	}
	defer f.Close()
	check, e := f.Stat()
	if e != nil || !check.Mode().IsRegular() || !os.SameFile(info, check) {
		return History{}, errors.New("snapshot file changed")
	}
	raw, e := io.ReadAll(io.LimitReader(f, snapshotLimit+1))
	if e != nil {
		return History{}, e
	}
	return DecodeSnapshot(raw)
}

// SaveNewSnapshot publishes a complete local snapshot at a new filename.
// The caller owns the isolated directory. The existing destination is never
// overwritten. A directory-sync error means durability is not confirmed.
func SaveNewSnapshot(path string, h History) error {
	raw, e := h.Bytes()
	if e != nil {
		return e
	}
	if _, e = DecodeSnapshot(raw); e != nil {
		return e
	}
	dir := filepath.Dir(path)
	f, e := os.CreateTemp(dir, ".pqc06-fixture-")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	defer f.Close()
	n, e := f.Write(raw)
	if e != nil {
		return e
	}
	if n != len(raw) {
		return io.ErrShortWrite
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Link(tmp, path); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
