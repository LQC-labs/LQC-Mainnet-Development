//go:build pqc05cross && pqc06cross

package pqc06fixture

import (
	"encoding/json"
	"testing"
)

func start(t *testing.T) State {
	t.Helper()
	s, e := New(5)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func step(t *testing.T, s State, event Event, tick uint32, want Status) State {
	t.Helper()
	n, e := s.Advance(event, tick)
	if e != nil {
		t.Fatal(e)
	}
	v, e := n.View()
	if e != nil || v.Status != want || v.Tick != tick || v.Revision != s.revision+1 || v.Authority != Authority || v.RolloutStatus != RolloutStatus {
		t.Fatalf("unexpected state: %+v %v", v, e)
	}
	return n
}
func reject(t *testing.T, s State, event Event, tick uint32) {
	t.Helper()
	n, e := s.Advance(event, tick)
	if e == nil || n != s {
		t.Fatalf("invalid event changed fixture: %s", event)
	}
}
func TestRequestStateLifecycle(t *testing.T) {
	s := start(t)
	a := step(t, s, Submit, 1, Submitted)
	b := step(t, a, MarkReview, 2, InReview)
	c := step(t, b, CloseWithoutAction, 3, ClosedNoAction)
	if s.status != Draft || a.status != Submitted || b.status != InReview || c.status != ClosedNoAction {
		t.Fatal("prior value mutated")
	}
}
func TestRequestStateCancellation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status State
		tick   uint32
	}{
		{"draft", start(t), 1},
		{"submitted", step(t, start(t), Submit, 1, Submitted), 2},
		{"in_review", step(t, step(t, start(t), Submit, 1, Submitted), MarkReview, 2, InReview), 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := step(t, tc.status, Cancel, tc.tick, Cancelled)
			reject(t, s, Submit, tc.tick+1)
		})
	}
}
func TestRequestStateExpiry(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status State
	}{
		{"draft", start(t)},
		{"submitted", step(t, start(t), Submit, 1, Submitted)},
		{"in_review", step(t, step(t, start(t), Submit, 1, Submitted), MarkReview, 2, InReview)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reject(t, tc.status, Expire, 4)
			reject(t, tc.status, Cancel, 5)
			s := step(t, tc.status, Expire, 5, Expired)
			reject(t, s, Cancel, 6)
		})
	}
}
func TestRequestStateBadTick(t *testing.T) {
	s := step(t, start(t), Submit, 1, Submitted)
	for _, n := range []uint32{0, 1, MaxTick + 1, ^uint32(0)} {
		reject(t, s, MarkReview, n)
	}
}
func TestRequestStateUnsupportedTransitions(t *testing.T) {
	s := start(t)
	reject(t, s, MarkReview, 1)
	reject(t, s, CloseWithoutAction, 1)
	a := step(t, s, Submit, 1, Submitted)
	reject(t, a, Submit, 2)
	reject(t, a, CloseWithoutAction, 2)
	b := step(t, a, MarkReview, 2, InReview)
	reject(t, b, Submit, 3)
	reject(t, b, MarkReview, 3)
}
func TestRequestStateNoAuthorization(t *testing.T) {
	s := step(t, step(t, start(t), Submit, 1, Submitted), MarkReview, 2, InReview)
	for _, e := range []Event{"APPROVE", "EXECUTE", "RECOVER", "ROTATE_KEY", "", "OTHER"} {
		reject(t, s, e, 3)
	}
	c := step(t, s, CloseWithoutAction, 3, ClosedNoAction)
	for _, e := range []Event{Submit, MarkReview, CloseWithoutAction, Cancel, Expire, "APPROVE", "EXECUTE"} {
		reject(t, c, e, 6)
	}
}
func TestRequestStateInvalidConstructor(t *testing.T) {
	for _, n := range []uint32{0, 1, MaxTick + 1, ^uint32(0)} {
		if _, e := New(n); e == nil {
			t.Fatal("invalid expiry accepted")
		}
	}
	if _, e := (State{}).View(); e == nil {
		t.Fatal("zero state accepted")
	}
	if _, e := New(MaxTick); e != nil {
		t.Fatal(e)
	}
}
func TestRequestStateViewSchema(t *testing.T) {
	s := start(t)
	v, e := s.View()
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var data map[string]any
	if e = json.Unmarshal(b, &data); e != nil {
		t.Fatal(e)
	}
	if len(data) != 9 || data["scope"] != Scope || data["schema"] != Schema || data["requestId"] != FixtureID || data["authority"] != Authority || data["rolloutStatus"] != RolloutStatus {
		t.Fatal("unexpected schema")
	}
}
func TestRequestStateExport(t *testing.T) {
	d := start(t)
	s := step(t, d, Submit, 1, Submitted)
	r := step(t, s, MarkReview, 2, InReview)
	c := step(t, r, CloseWithoutAction, 3, ClosedNoAction)
	x := step(t, s, Cancel, 2, Cancelled)
	y := step(t, r, Expire, 5, Expired)
	var views []View
	for _, state := range []State{d, s, r, c, x, y} {
		v, e := state.View()
		if e != nil {
			t.Fatal(e)
		}
		views = append(views, v)
	}
	raw, e := json.Marshal(views)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("PQC06_REQUEST_FIXTURE_VIEWS=%s", raw)
}
