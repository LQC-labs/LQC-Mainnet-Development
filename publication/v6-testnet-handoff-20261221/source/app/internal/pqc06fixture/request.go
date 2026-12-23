//go:build pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

// Package pqc06fixture models an inert synthetic TEST review queue.
// It has no connection to accounts, keys, funds, consensus, or restoration.
// No event can approve or execute wallet recovery.
package pqc06fixture

import "errors"

const (
	Scope                = "PQC06-SYNTHETIC-REQUEST-QUEUE-NOT-A-CHAIN"
	Schema               = "PQC06-TEST-REQUEST-STATE-V1"
	RolloutStatus        = "MAINNET_NO_GO"
	Authority            = "NO_AUTHORIZATION"
	FixtureID            = "fixture-request-0001"
	MaxTick       uint32 = 1000
)

type Status string

const (
	Draft          Status = "DRAFT"
	Submitted      Status = "SUBMITTED"
	InReview       Status = "IN_REVIEW"
	Cancelled      Status = "CANCELLED"
	Expired        Status = "EXPIRED"
	ClosedNoAction Status = "CLOSED_NO_ACTION"
)

type Event string

const (
	Submit             Event = "SUBMIT"
	MarkReview         Event = "MARK_REVIEW"
	Cancel             Event = "CANCEL"
	Expire             Event = "EXPIRE"
	CloseWithoutAction Event = "CLOSE_NO_ACTION"
)

// State is a small value, not a live account, claim, or authorization.
type State struct {
	status   Status
	revision uint32
	tick     uint32
	expiry   uint32
}

// View is read-only fixture metadata. Its fields never identify a wallet.
type View struct {
	Schema        string `json:"schema"`
	Scope         string `json:"scope"`
	RequestID     string `json:"requestId"`
	Status        Status `json:"status"`
	Revision      uint32 `json:"revision"`
	Tick          uint32 `json:"tick"`
	ExpiryTick    uint32 `json:"expiryTick"`
	Authority     string `json:"authority"`
	RolloutStatus string `json:"rolloutStatus"`
}

func New(expiry uint32) (State, error) {
	if expiry < 2 || expiry > MaxTick {
		return State{}, errors.New("invalid fixture expiry")
	}
	return State{status: Draft, revision: 0, tick: 0, expiry: expiry}, nil
}

func (s State) valid() bool {
	if s.expiry < 2 || s.expiry > MaxTick || s.tick > MaxTick || s.revision > 3 {
		return false
	}
	switch s.status {
	case Draft:
		return s.revision == 0 && s.tick == 0
	case Submitted:
		return s.revision == 1 && s.tick >= 1 && s.tick < s.expiry
	case InReview:
		return s.revision == 2 && s.tick >= 2 && s.tick < s.expiry
	case Cancelled:
		return s.revision >= 1 && s.tick >= s.revision && s.tick < s.expiry
	case Expired:
		return s.revision >= 1 && s.tick >= s.expiry && s.tick >= s.revision
	case ClosedNoAction:
		return s.revision == 3 && s.tick >= 3 && s.tick < s.expiry
	default:
		return false
	}
}

// Advance accepts only fixture events and a strictly increasing synthetic tick.
// A rejected event leaves the original value unchanged.
func (s State) Advance(event Event, tick uint32) (State, error) {
	if !s.valid() || tick <= s.tick || tick > MaxTick {
		return s, errors.New("invalid fixture state or tick")
	}
	if s.status == Cancelled || s.status == Expired || s.status == ClosedNoAction {
		return s, errors.New("terminal fixture state")
	}
	var next Status
	if event == Expire {
		if tick < s.expiry {
			return s, errors.New("not expired")
		}
		next = Expired
	} else {
		if tick >= s.expiry {
			return s, errors.New("fixture request expired")
		}
		switch {
		case s.status == Draft && event == Submit:
			next = Submitted
		case s.status == Submitted && event == MarkReview:
			next = InReview
		case event == Cancel:
			next = Cancelled
		case s.status == InReview && event == CloseWithoutAction:
			next = ClosedNoAction
		default:
			return s, errors.New("unsupported fixture transition")
		}
	}
	out := State{status: next, revision: s.revision + 1, tick: tick, expiry: s.expiry}
	if !out.valid() {
		return s, errors.New("invalid resulting fixture state")
	}
	return out, nil
}

func (s State) View() (View, error) {
	if !s.valid() {
		return View{}, errors.New("invalid fixture state")
	}
	return View{Schema, Scope, FixtureID, s.status, s.revision, s.tick, s.expiry, Authority, RolloutStatus}, nil
}
