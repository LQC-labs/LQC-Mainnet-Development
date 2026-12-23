//go:build linux && pqc05cross && pqc06cross

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0
package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"cosmossdk.io/log/v2"
	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	"github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc06fixture"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/qshield"
	abci "github.com/cometbft/cometbft/abci/types"
	dbm "github.com/cosmos/cosmos-db"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/evm/evmd"
)

const pqc06RequestStoreScope = "PQC06-LOCAL-REQUEST-PROCESSOR-NOT-A-CHAIN"
const pqc06RequestStoreRoute = "/lqc.pqc05.v1.Query/WalletKey"
const pqc06RequestHomePrefix = "lqc-pqc06-test-request-"
const pqc06RequestHomeMarker = "LQC-PQC06-INERT-REQUEST-PROCESSOR-TEST\n"
const pqc06RequestBackupIntegrityFile = "backup-integrity.json"

// PQC06TestRequestEvent is a TEST review-queue event, never a wallet action.
type PQC06TestRequestEvent string

const (
	PQC06TestSubmit             PQC06TestRequestEvent = "SUBMIT"
	PQC06TestMarkReview         PQC06TestRequestEvent = "MARK_REVIEW"
	PQC06TestCancel             PQC06TestRequestEvent = "CANCEL"
	PQC06TestExpire             PQC06TestRequestEvent = "EXPIRE"
	PQC06TestCloseWithoutAction PQC06TestRequestEvent = "CLOSE_NO_ACTION"
)

// PQC06TestRequestObservation reports a committed storage checkpoint, not a
// chain block, authentication result, wallet permission, or recovery receipt.
type PQC06TestRequestObservation struct {
	Scope          string            `json:"scope"`
	StorageVersion int64             `json:"storageVersion"`
	CommitHash     string            `json:"commitHash"`
	Request        pqc06fixture.View `json:"request"`
	Authority      string            `json:"authority"`
	RolloutStatus  string            `json:"rolloutStatus"`
}

// PQC06TestRequestStore owns a new private, local LevelDB and an isolated TEST
// application. Only a marked private TEST home may be reopened. No account, signing key, message route,
// real recovery authorization or network transport is supported.
type PQC06TestRequestStore struct {
	mu          sync.Mutex
	app         *App
	key         *storetypes.KVStoreKey
	home        string
	homeInfo    os.FileInfo
	createdHere bool
	unusable    bool
	disposed    bool
}

func requestContext(ctx context.Context) error {
	if ctx == nil {
		return errors.New("TEST request context required")
	}
	return ctx.Err()
}

func NewPQC06TestRequestStore(ctx context.Context, expiry uint32) (*PQC06TestRequestStore, error) {
	if err := requestContext(ctx); err != nil {
		return nil, err
	}
	history, err := pqc06fixture.NewHistory(expiry)
	if err != nil {
		return nil, err
	}
	home, err := os.MkdirTemp("", pqc06RequestHomePrefix)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(home)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, errors.New("private TEST request home required")
	}
	s := &PQC06TestRequestStore{home: home, homeInfo: info, createdHere: true}
	if err = os.WriteFile(filepath.Join(home, "fixture-only.marker"), []byte(pqc06RequestHomeMarker), 0600); err != nil {
		return nil, err
	}
	// The directory is newly allocated by this constructor, never passed in.
	if err = s.openLocked(); err != nil {
		if s.ownedHome() == nil {
			_ = os.RemoveAll(home)
		}
		return nil, err
	}
	if s.app.SDK.CommitMultiStore().LastCommitID().Version != 0 {
		_ = s.Dispose()
		return nil, errors.New("new TEST request store was not empty")
	}
	if err = requestContext(ctx); err != nil {
		_ = s.Dispose()
		return nil, err
	}
	if _, err = s.commitLocked(history, 0); err != nil {
		_ = s.Dispose()
		return nil, err
	}
	return s, nil
}

func checkedRequestHome(home string) (os.FileInfo, error) {
	if !filepath.IsAbs(home) || filepath.Clean(home) != home || filepath.Dir(home) != filepath.Clean(os.TempDir()) ||
		!strings.HasPrefix(filepath.Base(home), pqc06RequestHomePrefix) {
		return nil, errors.New("dedicated TEST request home required")
	}
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil || resolved != home {
		return nil, errors.New("TEST request directory unavailable")
	}
	info, err := os.Lstat(home)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, errors.New("private TEST request home required")
	}
	markerPath := filepath.Join(home, "fixture-only.marker")
	mi, err := os.Lstat(markerPath)
	if err != nil || !mi.Mode().IsRegular() || mi.Mode().Perm() != 0600 || mi.Size() != int64(len(pqc06RequestHomeMarker)) {
		return nil, errors.New("TEST request marker required")
	}
	marker, err := os.ReadFile(markerPath)
	if err != nil || string(marker) != pqc06RequestHomeMarker {
		return nil, errors.New("TEST request marker mismatch")
	}
	for _, name := range []string{"config/genesis.json", "config/node_key.json", "config/priv_validator_key.json"} {
		if _, err := os.Lstat(filepath.Join(home, name)); !os.IsNotExist(err) {
			return nil, errors.New("unexpected chain artifact")
		}
	}
	return info, nil
}

func (s *PQC06TestRequestStore) ownedHome() error {
	if s.home == "" || s.homeInfo == nil {
		return errors.New("TEST request home unavailable")
	}
	current, err := checkedRequestHome(s.home)
	if err != nil || !current.IsDir() || current.Mode().Perm() != 0700 || !os.SameFile(s.homeInfo, current) {
		return errors.New("TEST request home identity changed")
	}
	return nil
}

func (s *PQC06TestRequestStore) openLocked() error {
	if s.home == "" || s.disposed || s.unusable || s.app != nil {
		return errors.New("TEST request store cannot open")
	}
	if err := s.ownedHome(); err != nil {
		return err
	}
	key := storetypes.NewKVStoreKey("pqc06_local_request_processor_test")
	_, identity := PQC06LocalObservationIdentity()
	db, err := dbm.NewDB("pqc06-request-service-test", dbm.GoLevelDBBackend, filepath.Join(s.home, "data"))
	if err != nil {
		return err
	}
	a, err := newWithOptions(log.NewNopLogger(), db, s.home, nil, func(e *evmd.EVMD, _ options) error {
		e.MountKVStores(map[string]*storetypes.KVStoreKey{key.Name(): key})
		pqc05.NewTestEnrollmentService(qshield.TestChainID, qshield.TestEVMChainID, identity, 0, nil).MountReadOnlyFixture(e.BaseApp)
		return nil
	})
	if err != nil {
		_ = db.Close()
		return err
	}
	if a.Profile.Chain != chainconfig.TestOnlyDevnetConfig().Chain ||
		a.SDK.GRPCQueryRouter().Route(pqc06RequestStoreRoute) == nil ||
		a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRegisterWalletKey{}) != nil ||
		a.SDK.MsgServiceRouter().Handler(&pqc05.MsgRotateWalletKey{}) != nil {
		_ = a.Close()
		return errors.New("TEST request route boundary")
	}
	s.app, s.key = a, key
	return nil
}

func (s *PQC06TestRequestStore) readLocked() (pqc06fixture.History, PQC06TestRequestObservation, error) {
	var empty PQC06TestRequestObservation
	if s.app == nil || s.unusable || s.disposed {
		return pqc06fixture.History{}, empty, errors.New("TEST request store unavailable")
	}
	store := s.app.SDK.CommitMultiStore()
	id := store.LastCommitID()
	raw := store.GetKVStore(s.key).Get([]byte("history-v1"))
	history, err := pqc06fixture.DecodeSnapshot(raw)
	if err != nil {
		return pqc06fixture.History{}, empty, err
	}
	v, err := history.View()
	batchMeta, batchErr := s.batchMetaLocked()
	if err != nil || batchErr != nil || id.Version != int64(v.Revision)+1+int64(batchMeta.Generation) || len(id.Hash) != 32 ||
		v.Authority != pqc06fixture.Authority || v.RolloutStatus != pqc06fixture.RolloutStatus {
		return pqc06fixture.History{}, empty, errors.New("TEST request history/checkpoint mismatch")
	}
	return history, PQC06TestRequestObservation{pqc06RequestStoreScope, id.Version, hex.EncodeToString(id.Hash), v, pqc06fixture.Authority, pqc06fixture.RolloutStatus}, nil
}

func (s *PQC06TestRequestStore) commitLocked(history pqc06fixture.History, previous int64) (out PQC06TestRequestObservation, err error) {
	// A storage panic must not leave this handle queryable or permit further writes.
	defer func() {
		if recover() != nil {
			s.unusable = true
			out = PQC06TestRequestObservation{}
			err = errors.New("TEST request storage failed")
		}
	}()
	raw, err := history.Bytes()
	if err != nil {
		return out, err
	}
	v, err := history.View()
	meta, metaErr := s.batchMetaLocked()
	if err != nil || metaErr != nil || previous != int64(v.Revision)+int64(meta.Generation) {
		return out, errors.New("TEST request history invalid")
	}
	store := s.app.SDK.CommitMultiStore()
	if store.LastCommitID().Version != previous {
		return out, errors.New("TEST request checkpoint changed")
	}
	store.GetKVStore(s.key).Set([]byte("history-v1"), raw)
	id := store.Commit()
	if id.Version != previous+1 {
		s.unusable = true
		return out, errors.New("TEST request commit version mismatch")
	}
	_, out, err = s.readLocked()
	if err != nil {
		s.unusable = true
		return PQC06TestRequestObservation{}, err
	}
	return out, nil
}

// Advance applies only the existing inert request state machine at the current
// expected revision. Rejections do not write or commit a new checkpoint.
func (s *PQC06TestRequestStore) Advance(ctx context.Context, expectedRevision uint32, event PQC06TestRequestEvent, tick uint32) (PQC06TestRequestObservation, error) {
	if err := requestContext(ctx); err != nil {
		return PQC06TestRequestObservation{}, err
	}
	if s == nil {
		return PQC06TestRequestObservation{}, errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	history, current, err := s.readLocked()
	if err != nil {
		return PQC06TestRequestObservation{}, err
	}
	if current.Request.Revision != expectedRevision {
		return PQC06TestRequestObservation{}, errors.New("stale TEST request revision")
	}
	next, err := history.Append(pqc06fixture.Event(event), tick)
	if err != nil {
		return PQC06TestRequestObservation{}, err
	}
	if err = requestContext(ctx); err != nil {
		return PQC06TestRequestObservation{}, err
	}
	return s.commitLocked(next, current.StorageVersion)
}

func (s *PQC06TestRequestStore) Observe(ctx context.Context) (PQC06TestRequestObservation, error) {
	if err := requestContext(ctx); err != nil {
		return PQC06TestRequestObservation{}, err
	}
	if s == nil {
		return PQC06TestRequestObservation{}, errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, out, err := s.readLocked()
	if err == nil {
		err = requestContext(ctx)
	}
	if err != nil {
		return PQC06TestRequestObservation{}, err
	}
	return out, nil
}

// ReadFixtureWalletKey uses the existing Core read-only route for the fixed,
// empty TEST identity at precisely the current request storage version.
func (s *PQC06TestRequestStore) ReadFixtureWalletKey(ctx context.Context, version int64) ([]byte, error) {
	if err := requestContext(ctx); err != nil {
		return nil, err
	}
	if s == nil {
		return nil, errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, obs, err := s.readLocked()
	if err != nil || obs.StorageVersion != version {
		return nil, errors.New("TEST request storage version unavailable")
	}
	account, _ := PQC06LocalObservationIdentity()
	address, err := sdk.Bech32ifyAddressBytes(s.app.Profile.Chain.Bech32Prefix, sdk.AccAddress(account[:]))
	if err != nil {
		return nil, err
	}
	raw, err := (&pqc05.QueryWalletKeyRequest{Account: address}).Marshal()
	if err != nil {
		return nil, err
	}
	resp, err := s.app.SDK.Query(ctx, &abci.RequestQuery{Path: pqc06RequestStoreRoute, Data: raw, Height: version})
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Code != 0 || resp.Height != version {
		return nil, errors.New("TEST wallet observation unavailable")
	}
	if err = requestContext(ctx); err != nil {
		return nil, err
	}
	return append([]byte(nil), resp.Value...), nil
}

// Close releases this TEST application without removing its directory.
// A fresh process may reopen only the marked TEST fixture. Dispose is creator-only.
func (s *PQC06TestRequestStore) Close() error {
	if s == nil {
		return errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeLocked()
}
func (s *PQC06TestRequestStore) closeLocked() error {
	if s.app == nil {
		return nil
	}
	err := s.app.Close()
	s.app = nil
	s.key = nil
	if err != nil {
		s.unusable = true
	}
	return err
}

// TestHome identifies only the newly allocated synthetic TEST directory.
// A test harness may give this path to a fresh child process.
func (s *PQC06TestRequestStore) TestHome() (string, error) {
	if s == nil {
		return "", errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ownedHome(); err != nil {
		return "", err
	}
	return s.home, nil
}

// BackupClosed creates an immutable-by-convention copy of this marked TEST
// request database after its application has been closed. The copy is placed
// under the current temporary directory with exclusive file creation; this
// method cannot select or overwrite an existing destination.
func (s *PQC06TestRequestStore) BackupClosed(ctx context.Context) (string, error) {
	home, _, err := s.BackupClosedWithReceipt(ctx)
	return home, err
}

// BackupClosedWithReceipt returns a SHA-256 receipt for the canonical backup
// manifest. Keep the receipt separately from the backup when it will be used
// to detect later manifest replacement; it is an integrity pin, not a signature.
func (s *PQC06TestRequestStore) BackupClosedWithReceipt(ctx context.Context) (string, string, error) {
	if err := requestContext(ctx); err != nil {
		return "", "", err
	}
	if s == nil {
		return "", "", errors.New("TEST request store required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.app != nil || s.disposed || s.unusable {
		return "", "", errors.New("closed TEST request store required")
	}
	if err := s.ownedHome(); err != nil {
		return "", "", err
	}
	before, err := requestHomeManifest(s.home)
	if err != nil || len(before) == 0 {
		return "", "", errors.New("TEST request database integrity unavailable")
	}
	dest, err := os.MkdirTemp(os.TempDir(), pqc06RequestHomePrefix+"backup-")
	if err != nil {
		return "", "", err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(dest)
		}
	}()
	if err = os.Chmod(dest, 0700); err != nil {
		return "", "", err
	}
	if err = copyRequestHome(s.home, dest); err != nil {
		return "", "", err
	}
	if _, err = os.Lstat(filepath.Join(s.home, pqc06RequestBackupIntegrityFile)); err == nil || !os.IsNotExist(err) {
		return "", "", errors.New("reserved TEST request backup metadata path")
	}
	if err = writeRequestBackupManifest(dest, before); err != nil {
		return "", "", err
	}
	sealed, err := readRequestBackupManifest(dest)
	if err != nil || !equalRequestManifest(before, sealed) {
		return "", "", errors.New("TEST request backup manifest verification failed")
	}
	afterSource, sourceErr := requestHomeManifest(s.home)
	afterBackup, backupErr := requestHomeManifest(dest)
	if sourceErr != nil || backupErr != nil || !equalRequestManifest(before, afterSource) || !equalRequestManifest(before, afterBackup) {
		return "", "", errors.New("TEST request backup integrity mismatch")
	}
	receipt, err := requestBackupManifestSHA256(dest)
	if err != nil {
		return "", "", errors.New("TEST request backup receipt unavailable")
	}
	if err = requestContext(ctx); err != nil {
		return "", "", err
	}
	cleanup = false
	return dest, receipt, nil
}

// RestorePQC06TestRequestBackup clones a verified marked TEST backup to a
// fresh private TEST home, then opens it as a separate request store. The
// backup is read-only input and is never adopted for deletion or modified.
func RestorePQC06TestRequestBackup(ctx context.Context, backupHome string) (*PQC06TestRequestStore, error) {
	return restorePQC06TestRequestBackup(ctx, backupHome, "")
}

// RestorePQC06TestRequestBackupWithReceipt requires the backup manifest to
// match a separately retained SHA-256 receipt before and after copying it.
// The receipt detects accidental or unpinned replacement; it does not
// authenticate who created the backup.
func RestorePQC06TestRequestBackupWithReceipt(ctx context.Context, backupHome, expectedManifestSHA256 string) (*PQC06TestRequestStore, error) {
	if len(expectedManifestSHA256) != sha256.Size*2 {
		return nil, pqc06RecoveryFailure(PQC06RecoveryReceipt, errors.New("TEST request backup receipt required"))
	}
	if _, err := hex.DecodeString(expectedManifestSHA256); err != nil || strings.ToLower(expectedManifestSHA256) != expectedManifestSHA256 {
		return nil, pqc06RecoveryFailure(PQC06RecoveryReceipt, errors.New("TEST request backup receipt invalid"))
	}
	return restorePQC06TestRequestBackup(ctx, backupHome, expectedManifestSHA256)
}

func restorePQC06TestRequestBackup(ctx context.Context, backupHome, expectedManifestSHA256 string) (result *PQC06TestRequestStore, err error) {
	stage := PQC06RecoveryContext
	defer func() { err = pqc06RecoveryFailure(stage, err) }()
	if err := requestContext(ctx); err != nil {
		return nil, err
	}
	stage = PQC06RecoveryHome
	if _, err := checkedRequestHome(backupHome); err != nil {
		return nil, err
	}
	stage = PQC06RecoveryManifest
	trusted, err := readRequestBackupManifest(backupHome)
	if err != nil {
		return nil, errors.New("TEST request backup manifest invalid")
	}
	stage = PQC06RecoveryReceipt
	if expectedManifestSHA256 != "" {
		actual, digestErr := requestBackupManifestSHA256(backupHome)
		if digestErr != nil || actual != expectedManifestSHA256 {
			return nil, errors.New("TEST request backup manifest receipt mismatch")
		}
	}
	stage = PQC06RecoveryIntegrity
	before, err := requestHomeManifest(backupHome)
	if err != nil || len(before) == 0 || !equalRequestManifest(trusted, before) {
		return nil, errors.New("TEST request backup integrity unavailable")
	}
	stage = PQC06RecoveryCopy
	dest, err := os.MkdirTemp(os.TempDir(), pqc06RequestHomePrefix+"restore-")
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(dest, 0700); err != nil {
		_ = os.RemoveAll(dest)
		return nil, err
	}
	if err = copyRequestHome(backupHome, dest); err != nil {
		_ = os.RemoveAll(dest)
		return nil, err
	}
	afterBackup, backupErr := requestHomeManifest(backupHome)
	afterRestore, restoreErr := requestHomeManifest(dest)
	manifestStable := true
	if expectedManifestSHA256 != "" {
		actual, digestErr := requestBackupManifestSHA256(backupHome)
		manifestStable = digestErr == nil && actual == expectedManifestSHA256
	}
	if backupErr != nil || restoreErr != nil || !manifestStable || !equalRequestManifest(before, afterBackup) || !equalRequestManifest(before, afterRestore) {
		_ = os.RemoveAll(dest)
		return nil, errors.New("TEST request restore integrity mismatch")
	}
	stage = PQC06RecoveryContext
	if err = requestContext(ctx); err != nil {
		_ = os.RemoveAll(dest)
		return nil, err
	}
	stage = PQC06RecoveryReopen
	store, err := OpenExistingPQC06TestRequestStore(ctx, dest)
	if err != nil {
		_ = os.RemoveAll(dest)
		return nil, err
	}
	store.createdHere = true
	return store, nil
}

func requestBackupManifestSHA256(root string) (string, error) {
	path := filepath.Join(root, pqc06RequestBackupIntegrityFile)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return "", errors.New("TEST request backup manifest file required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}

func requestHomeManifest(root string) (map[string][32]byte, error) {
	manifest := make(map[string][32]byte)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == pqc06RequestBackupIntegrityFile {
			return nil
		}
		if !entry.Type().IsRegular() {
			return errors.New("nonregular TEST request database entry")
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		var digest [32]byte
		copy(digest[:], h.Sum(nil))
		manifest[filepath.ToSlash(rel)] = digest
		return nil
	})
	return manifest, err
}

type pqc06RequestBackupManifest struct {
	Format string            `json:"format"`
	Files  map[string]string `json:"files"`
}

func writeRequestBackupManifest(root string, files map[string][32]byte) error {
	manifest := pqc06RequestBackupManifest{Format: "LQC-PQC06-TEST-REQUEST-BACKUP-SHA256-V1", Files: make(map[string]string, len(files))}
	for path, digest := range files {
		manifest.Files[path] = hex.EncodeToString(digest[:])
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(root, pqc06RequestBackupIntegrityFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	content := append(raw, '\n')
	n, writeErr := f.Write(content)
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil || n != len(content) {
		if writeErr != nil {
			return writeErr
		}
		return io.ErrShortWrite
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func readRequestBackupManifest(root string) (map[string][32]byte, error) {
	var manifest pqc06RequestBackupManifest
	path := filepath.Join(root, pqc06RequestBackupIntegrityFile)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return nil, errors.New("TEST request backup manifest file required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&manifest); err != nil || manifest.Format != "LQC-PQC06-TEST-REQUEST-BACKUP-SHA256-V1" || len(manifest.Files) == 0 {
		return nil, errors.New("TEST request backup manifest format invalid")
	}
	var extra interface{}
	if err = decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("TEST request backup manifest trailing data")
	}
	canonical, err := json.Marshal(manifest)
	if err != nil || !bytes.Equal(raw, append(canonical, '\n')) {
		return nil, errors.New("TEST request backup manifest is not canonical")
	}
	files := make(map[string][32]byte, len(manifest.Files))
	for path, encoded := range manifest.Files {
		if filepath.IsAbs(path) || filepath.Clean(path) != path || strings.HasPrefix(path, "..") || strings.Contains(path, "\\") {
			return nil, errors.New("TEST request backup manifest path invalid")
		}
		digest, decodeErr := hex.DecodeString(encoded)
		if decodeErr != nil || len(digest) != sha256.Size {
			return nil, errors.New("TEST request backup manifest digest invalid")
		}
		var value [32]byte
		copy(value[:], digest)
		files[filepath.ToSlash(path)] = value
	}
	return files, nil
}

func equalRequestManifest(a, b map[string][32]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for path, digest := range a {
		if b[path] != digest {
			return false
		}
	}
	return true
}

func copyRequestHome(source, dest string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if rel == pqc06RequestBackupIntegrityFile {
			return nil
		}
		target := filepath.Join(dest, rel)
		if entry.IsDir() {
			return os.Mkdir(target, 0700)
		}
		if !entry.Type().IsRegular() {
			return errors.New("nonregular TEST request database entry")
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		syncErr := out.Sync()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if syncErr != nil {
			return syncErr
		}
		return closeErr
	})
}

// OpenExistingPQC06TestRequestStore reopens an explicitly marked TEST-only
// fixture in a fresh process. It does not reset global chain configuration,
// create a new request, or confer ownership for deleting an existing directory.
func OpenExistingPQC06TestRequestStore(ctx context.Context, home string) (result *PQC06TestRequestStore, err error) {
	stage := PQC06RecoveryContext
	defer func() { err = pqc06RecoveryFailure(stage, err) }()
	if err := requestContext(ctx); err != nil {
		return nil, err
	}
	stage = PQC06RecoveryHome
	info, err := checkedRequestHome(home)
	if err != nil {
		return nil, err
	}
	stage = PQC06RecoveryReopen
	data := filepath.Join(home, "data")
	for _, p := range []string{data, filepath.Join(data, "pqc06-request-service-test.db")} {
		i, e := os.Lstat(p)
		if e != nil || !i.IsDir() {
			return nil, errors.New("existing TEST database required")
		}
	}
	s := &PQC06TestRequestStore{home: home, homeInfo: info}
	if err = s.openLocked(); err != nil {
		return nil, err
	}
	if _, _, err = s.readLocked(); err != nil {
		_ = s.closeLocked()
		return nil, err
	}
	return s, nil
}

func (s *PQC06TestRequestStore) Dispose() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.disposed {
		return nil
	}
	if !s.createdHere {
		return errors.New("existing TEST fixture is not owned for deletion")
	}
	if err := s.closeLocked(); err != nil {
		return err
	}
	if err := s.ownedHome(); err != nil {
		return err
	}
	if err := os.RemoveAll(s.home); err != nil {
		return err
	}
	s.disposed = true
	s.home = ""
	s.homeInfo = nil
	return nil
}
