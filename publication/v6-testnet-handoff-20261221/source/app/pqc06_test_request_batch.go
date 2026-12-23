//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app

// This bounded batch surface is test-only data inside the existing private
// inert request TEST application. It has no chain, wallet, approval or RPC path.
import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
)

const (
	PQC06TestBatchLimit        uint32 = 10000
	pqc06TestBatchMetaKey             = "request-batch-v1/meta"
	pqc06TestBatchRecordPrefix        = "request-batch-v1/record/"
	pqc06TestBatchMetaSchema          = "PQC06-INERT-TEST-BATCH-META-V1"
)

type pqc06TestBatchMeta struct {
	Schema     string `json:"schema"`
	Count      uint32 `json:"count"`
	Generation uint32 `json:"generation"`
}

// PQC06TestBatchObservation identifies one record from the single TEST DB.
// The embedded request remains synthetic fixture metadata, not a wallet request.
type PQC06TestBatchObservation struct {
	Scope          string            `json:"scope"`
	StorageVersion int64             `json:"storageVersion"`
	CommitHash     string            `json:"commitHash"`
	Count          uint32            `json:"count"`
	RecordID       string            `json:"recordId"`
	Request        pqc06fixture.View `json:"request"`
	Authority      string            `json:"authority"`
	RolloutStatus  string            `json:"rolloutStatus"`
}

type PQC06TestBatchIntegrity struct {
	Count          uint32                         `json:"count"`
	Statuses       map[pqc06fixture.Status]uint32 `json:"statuses"`
	CanonicalBytes uint64                         `json:"canonicalBytes"`
	RecordsSHA256  string                         `json:"recordsSha256"`
	StorageVersion int64                          `json:"storageVersion"`
	CommitHash     string                         `json:"commitHash"`
}

// PQC06TestBatchMutation is the cheap result of one atomic batch commit.
// Full per-record replay/hash verification is deliberately a separate method.
type PQC06TestBatchMutation struct {
	Count          uint32 `json:"count"`
	Generation     uint32 `json:"generation"`
	StorageVersion int64  `json:"storageVersion"`
	CommitHash     string `json:"commitHash"`
}

func batchRecordID(index uint32) string { return fmt.Sprintf("pqc06-test-request-%08d", index) }
func batchRecordKey(index uint32) []byte {
	return []byte(pqc06TestBatchRecordPrefix + batchRecordID(index))
}

func (s *PQC06TestRequestStore) batchMetaLocked() (pqc06TestBatchMeta, error) {
	if s == nil || s.app == nil || s.key == nil {
		return pqc06TestBatchMeta{}, errors.New("TEST request store unavailable")
	}
	raw := s.app.SDK.CommitMultiStore().GetKVStore(s.key).Get([]byte(pqc06TestBatchMetaKey))
	if len(raw) == 0 {
		return pqc06TestBatchMeta{Schema: pqc06TestBatchMetaSchema}, nil
	}
	var m pqc06TestBatchMeta
	if err := json.Unmarshal(raw, &m); err != nil || m.Schema != pqc06TestBatchMetaSchema || m.Count > PQC06TestBatchLimit || m.Generation == 0 {
		return pqc06TestBatchMeta{}, errors.New("TEST request batch metadata invalid")
	}
	canonical, err := json.Marshal(m)
	if err != nil || string(canonical) != string(raw) {
		return pqc06TestBatchMeta{}, errors.New("TEST request batch metadata noncanonical")
	}
	return m, nil
}

func (s *PQC06TestRequestStore) writeBatchMetaLocked(m pqc06TestBatchMeta, previousVersion int64) (observation PQC06TestRequestObservation, err error) {
	defer func() {
		if recover() != nil {
			s.unusable = true
			observation = PQC06TestRequestObservation{}
			err = errors.New("TEST request batch storage failed")
		}
	}()
	if m.Count > PQC06TestBatchLimit || m.Generation == 0 {
		return observation, errors.New("TEST request batch bounds invalid")
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return observation, err
	}
	store := s.app.SDK.CommitMultiStore()
	if store.LastCommitID().Version != previousVersion {
		return observation, errors.New("stale TEST request batch checkpoint")
	}
	store.GetKVStore(s.key).Set([]byte(pqc06TestBatchMetaKey), raw)
	id := store.Commit()
	if id.Version != previousVersion+1 {
		s.unusable = true
		return observation, errors.New("TEST request batch commit version mismatch")
	}
	if _, observation, err = s.readLocked(); err != nil {
		s.unusable = true
		return PQC06TestRequestObservation{}, err
	}
	return observation, nil
}

// AppendPQC06TestRequestBatch appends a contiguous range atomically. A replay
// with an old expected count is rejected without writing or committing.
func (s *PQC06TestRequestStore) AppendPQC06TestRequestBatch(ctx context.Context, expectedCount, amount uint32) (PQC06TestBatchMutation, error) {
	var empty PQC06TestBatchMutation
	if err := requestContext(ctx); err != nil {
		return empty, err
	}
	if s == nil {
		return empty, errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, current, err := s.readLocked()
	if err != nil {
		return empty, err
	}
	m, err := s.batchMetaLocked()
	if err != nil {
		return empty, err
	}
	if expectedCount != m.Count {
		return empty, errors.New("stale TEST request batch count")
	}
	if amount == 0 || amount > PQC06TestBatchLimit || m.Count > PQC06TestBatchLimit-amount {
		return empty, errors.New("TEST request batch size outside limit")
	}
	store := s.app.SDK.CommitMultiStore()
	kv := store.GetKVStore(s.key)
	updates := make([][]byte, 0, amount)
	for i := uint32(1); i <= amount; i++ {
		index := m.Count + i
		key := batchRecordKey(index)
		if len(kv.Get(key)) != 0 {
			return empty, errors.New("duplicate TEST request record")
		}
		h, he := pqc06fixture.NewHistory(100)
		if i%256 == 0 {
			if ce := requestContext(ctx); ce != nil {
				return empty, ce
			}
		}
		if he != nil {
			return empty, he
		}
		raw, re := h.Bytes()
		if re != nil {
			return empty, re
		}
		updates = append(updates, raw)
	}
	if err = requestContext(ctx); err != nil {
		return empty, err
	}
	for i, raw := range updates {
		kv.Set(batchRecordKey(m.Count+uint32(i)+1), raw)
	}
	m.Count += amount
	m.Generation++
	committed, err := s.writeBatchMetaLocked(m, current.StorageVersion)
	if err != nil {
		return empty, err
	}
	return PQC06TestBatchMutation{m.Count, m.Generation, committed.StorageVersion, committed.CommitHash}, nil
}

// AdvancePQC06TestRequestBatch advances every current record with one atomic
// Core commit. Any invalid transition aborts the entire batch before writes.
func (s *PQC06TestRequestStore) AdvancePQC06TestRequestBatch(ctx context.Context, event PQC06TestRequestEvent, tick uint32) (PQC06TestBatchMutation, error) {
	return s.AdvancePQC06TestRequestBatchRange(ctx, 1, 0, event, tick)
}

// AppendPQC06TestRequestBatchVerified retains the full-replay contract for
// callers that want record-level verification in the same call as mutation.
func (s *PQC06TestRequestStore) AppendPQC06TestRequestBatchVerified(ctx context.Context, expectedCount, amount uint32) (PQC06TestBatchIntegrity, error) {
	mutation, err := s.AppendPQC06TestRequestBatch(ctx, expectedCount, amount)
	if err != nil {
		return PQC06TestBatchIntegrity{}, err
	}
	return s.verifyMutationCheckpoint(ctx, mutation)
}

// AdvancePQC06TestRequestBatchRangeVerified combines an atomic transition with
// a complete post-commit record replay and canonical SHA-256 scan.
func (s *PQC06TestRequestStore) AdvancePQC06TestRequestBatchRangeVerified(ctx context.Context, start, count uint32, event PQC06TestRequestEvent, tick uint32) (PQC06TestBatchIntegrity, error) {
	mutation, err := s.AdvancePQC06TestRequestBatchRange(ctx, start, count, event, tick)
	if err != nil {
		return PQC06TestBatchIntegrity{}, err
	}
	return s.verifyMutationCheckpoint(ctx, mutation)
}

func (s *PQC06TestRequestStore) verifyMutationCheckpoint(ctx context.Context, mutation PQC06TestBatchMutation) (PQC06TestBatchIntegrity, error) {
	integrity, err := s.VerifyPQC06TestRequestBatch(ctx)
	if err != nil {
		return PQC06TestBatchIntegrity{}, err
	}
	if integrity.Count != mutation.Count || integrity.StorageVersion != mutation.StorageVersion || integrity.CommitHash != mutation.CommitHash {
		return PQC06TestBatchIntegrity{}, errors.New("verified TEST request batch checkpoint mismatch")
	}
	return integrity, nil
}

// AdvancePQC06TestRequestBatchRange atomically advances a contiguous one-based
// record range. count=0 means through the current batch end.
func (s *PQC06TestRequestStore) AdvancePQC06TestRequestBatchRange(ctx context.Context, start, count uint32, event PQC06TestRequestEvent, tick uint32) (PQC06TestBatchMutation, error) {
	var empty PQC06TestBatchMutation
	if err := requestContext(ctx); err != nil {
		return empty, err
	}
	if s == nil {
		return empty, errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, current, err := s.readLocked()
	if err != nil {
		return empty, err
	}
	m, err := s.batchMetaLocked()
	if err != nil {
		return empty, err
	}
	if start == 0 || start > m.Count {
		return empty, errors.New("invalid TEST request batch range")
	}
	if count == 0 {
		count = m.Count - start + 1
	}
	if count == 0 || count > m.Count-start+1 {
		return empty, errors.New("invalid TEST request batch range")
	}
	store := s.app.SDK.CommitMultiStore()
	kv := store.GetKVStore(s.key)
	updates := make([][]byte, count)
	for offset := uint32(0); offset < count; offset++ {
		if offset%256 == 0 {
			if ce := requestContext(ctx); ce != nil {
				return empty, ce
			}
		}
		index := start + offset
		h, he := pqc06fixture.DecodeSnapshot(kv.Get(batchRecordKey(index)))
		if he != nil {
			return empty, errors.New("TEST request batch record integrity failure")
		}
		next, ne := h.Append(pqc06fixture.Event(event), tick)
		if ne != nil {
			return empty, ne
		}
		updates[offset], ne = next.Bytes()
		if ne != nil {
			return empty, ne
		}
	}
	if err = requestContext(ctx); err != nil {
		return empty, err
	}
	for offset, raw := range updates {
		kv.Set(batchRecordKey(start+uint32(offset)), raw)
	}
	m.Generation++
	committed, err := s.writeBatchMetaLocked(m, current.StorageVersion)
	if err != nil {
		return empty, err
	}
	return PQC06TestBatchMutation{m.Count, m.Generation, committed.StorageVersion, committed.CommitHash}, nil
}

// ObservePQC06TestBatchRequest reads one canonical record and the current Core
// checkpoint from the same local TEST database.
func (s *PQC06TestRequestStore) ObservePQC06TestBatchRequest(ctx context.Context, recordID string) (PQC06TestBatchObservation, error) {
	var empty PQC06TestBatchObservation
	if err := requestContext(ctx); err != nil {
		return empty, err
	}
	if s == nil {
		return empty, errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, current, err := s.readLocked()
	if err != nil {
		return empty, err
	}
	m, err := s.batchMetaLocked()
	if err != nil {
		return empty, err
	}
	index, parseErr := ParsePQC06TestBatchRecordOrdinal(recordID)
	if parseErr != nil || index > m.Count {
		return empty, errors.New("TEST batch record not found")
	}
	h, err := pqc06fixture.DecodeSnapshot(s.app.SDK.CommitMultiStore().GetKVStore(s.key).Get(batchRecordKey(index)))
	if err != nil {
		return empty, err
	}
	view, err := h.View()
	if err != nil {
		return empty, err
	}
	return PQC06TestBatchObservation{pqc06RequestStoreScope, current.StorageVersion, current.CommitHash, m.Count, recordID, view, pqc06fixture.Authority, pqc06fixture.RolloutStatus}, nil
}

// VerifyPQC06TestRequestBatch performs a complete ordered replay/size/hash scan.
func (s *PQC06TestRequestStore) VerifyPQC06TestRequestBatch(ctx context.Context) (PQC06TestBatchIntegrity, error) {
	var empty PQC06TestBatchIntegrity
	if err := requestContext(ctx); err != nil {
		return empty, err
	}
	if s == nil {
		return empty, errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, _, err := s.readLocked(); err != nil {
		return empty, err
	}
	m, err := s.batchMetaLocked()
	if err != nil {
		return empty, err
	}
	return s.verifyBatchLocked(m)
}

func (s *PQC06TestRequestStore) verifyBatchLocked(m pqc06TestBatchMeta) (PQC06TestBatchIntegrity, error) {
	if s == nil || s.app == nil {
		return PQC06TestBatchIntegrity{}, errors.New("TEST request store unavailable")
	}
	store := s.app.SDK.CommitMultiStore()
	kv := store.GetKVStore(s.key)
	h := sha256.New()
	statuses := map[pqc06fixture.Status]uint32{}
	var size uint64
	for i := uint32(1); i <= m.Count; i++ {
		key := batchRecordKey(i)
		raw := kv.Get(key)
		history, err := pqc06fixture.DecodeSnapshot(raw)
		if err != nil {
			return PQC06TestBatchIntegrity{}, errors.New("TEST request batch record missing or invalid")
		}
		view, err := history.View()
		if err != nil {
			return PQC06TestBatchIntegrity{}, err
		}
		statuses[view.Status]++
		size += uint64(len(raw))
		_, _ = h.Write(key)
		_, _ = h.Write(raw)
	}
	id := store.LastCommitID()
	return PQC06TestBatchIntegrity{m.Count, statuses, size, hex.EncodeToString(h.Sum(nil)), id.Version, hex.EncodeToString(id.Hash)}, nil
}

// BatchRecordID returns the canonical key label for a one-based batch index.
func PQC06TestBatchRecordID(index uint32) (string, error) {
	if index == 0 || index > PQC06TestBatchLimit {
		return "", errors.New("TEST request batch index invalid")
	}
	return batchRecordID(index), nil
}

// ParsePQC06TestBatchRecordOrdinal accepts only a canonical generated label.
func ParsePQC06TestBatchRecordOrdinal(recordID string) (uint32, error) {
	prefix := "pqc06-test-request-"
	if len(recordID) != len(prefix)+8 || recordID[:len(prefix)] != prefix {
		return 0, errors.New("invalid TEST batch record id")
	}
	n, err := strconv.ParseUint(recordID[len(prefix):], 10, 32)
	if err != nil || n == 0 || n > uint64(PQC06TestBatchLimit) || fmt.Sprintf("%08d", n) != recordID[len(prefix):] {
		return 0, errors.New("invalid TEST batch record id")
	}
	return uint32(n), nil
}
