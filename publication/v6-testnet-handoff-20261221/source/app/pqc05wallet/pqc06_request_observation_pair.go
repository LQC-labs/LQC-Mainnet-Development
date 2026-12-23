//go:build pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package pqc05wallet

import (
	"bytes"
	"context"
	"errors"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

// RequestObservationPair is an explicitly independent pair of TEST observations.
// The two entries do not identify the same wallet, nor establish recovery,
// authorization, chain state, a proof, or a link to an account.
type RequestObservationPair struct {
	Scope           string                 `json:"scope"`
	RequestRecord   pqc06fixture.View      `json:"requestRecord"`
	CoreObservation LocalObservationResult `json:"coreObservation"`
	Relationship    string                 `json:"relationship"`
	Authority       string                 `json:"authority"`
	RolloutStatus   string                 `json:"rolloutStatus"`
}

// ObservePQC06FixturePair reads one canonical synthetic TEST snapshot, calls the
// existing local empty TEST SDK query, then re-reads the fixture. It is confined
// to trusted test-owned files and a fresh in-memory TEST app. No node, listener,
// account mutation, wallet recovery operation or message handler is introduced.
func ObservePQC06FixturePair(ctx context.Context, snapshotPath string) (RequestObservationPair, error) {
	if ctx == nil {
		return RequestObservationPair{}, errors.New("context required")
	}
	if err := ctx.Err(); err != nil {
		return RequestObservationPair{}, err
	}
	record, err := pqc06fixture.ReadSnapshot(snapshotPath)
	if err != nil {
		return RequestObservationPair{}, err
	}
	before, err := record.Bytes()
	if err != nil {
		return RequestObservationPair{}, err
	}
	view, err := record.View()
	if err != nil {
		return RequestObservationPair{}, err
	}
	if view.Authority != pqc06fixture.Authority || view.RolloutStatus != pqc06fixture.RolloutStatus {
		return RequestObservationPair{}, errors.New("unexpected fixture metadata")
	}
	observation, err := RunPQC06LocalObservation(ctx)
	if err != nil {
		return RequestObservationPair{}, err
	}
	if observation.Scope != "PQC06-LOCAL-EMPTY-STORE-NOT-A-CHAIN" || observation.RolloutStatus != "MAINNET_NO_GO" ||
		observation.StorageVersion != "1" || observation.Registered || observation.Disposition != "UNREGISTERED_OBSERVATION_ONLY" {
		return RequestObservationPair{}, errors.New("unexpected Core observation")
	}
	if err = ctx.Err(); err != nil {
		return RequestObservationPair{}, err
	}
	reopened, err := pqc06fixture.ReadSnapshot(snapshotPath)
	if err != nil {
		return RequestObservationPair{}, err
	}
	after, err := reopened.Bytes()
	if err != nil {
		return RequestObservationPair{}, err
	}
	if !bytes.Equal(before, after) {
		return RequestObservationPair{}, errors.New("fixture record changed")
	}
	return RequestObservationPair{
		Scope:         "PQC06-INDEPENDENT-LOCAL-TEST-OBSERVATIONS",
		RequestRecord: view, CoreObservation: observation,
		Relationship: "NO_ACCOUNT_OR_AUTHORIZATION_LINK",
		Authority:    "NO_AUTHORIZATION", RolloutStatus: "MAINNET_NO_GO",
	}, nil
}
