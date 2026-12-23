//go:build pqc04cross

package pqc04

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtstate "github.com/cometbft/cometbft/state"
	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/cosmos/cosmos-sdk/store/v2/rootmulti"
	snapshottypes "github.com/cosmos/cosmos-sdk/store/v2/snapshots/types"
)

// SnapshotCheckpoint is supplied by the TEST operator before contacting a
// snapshot provider. The header is at H+1 and commits to app state at H.
// The registry itself holds the separately configured chain and key policy.
type SnapshotCheckpoint struct {
	Height     int64
	HeaderHash [sha256.Size]byte
}

type SnapshotCandidate struct {
	Header    cmttypes.Header
	Commit    *cmttypes.ExtendedCommit
	Readiness abci.ResponseQuery
	Metadata  abci.Snapshot
	Chunks    [][]byte
}

// VerifySnapshotCandidate authenticates the checkpoint and readiness proof,
// validates its PQC commit and checks transport checksums. A subsequent
// isolated restore must still compare the resulting app root to the checkpoint.
func (r *TestRegistry) VerifySnapshotCandidate(trusted SnapshotCheckpoint, params cmttypes.ConsensusParams, c SnapshotCandidate) error {
	if err := r.VerifySnapshotAuthorization(trusted, params, c); err != nil {
		return err
	}
	return verifySnapshotChunks(trusted, c)
}

// VerifySnapshotAuthorization checks the independent checkpoint and registered
// PQC commit before the native reactor offers the snapshot to the application.
func (r *TestRegistry) VerifySnapshotAuthorization(trusted SnapshotCheckpoint, params cmttypes.ConsensusParams, c SnapshotCandidate) error {
	if trusted.Height < r.policy.epochs[0].height || trusted.Height == math.MaxInt64 || trusted.HeaderHash == ([sha256.Size]byte{}) {
		return errors.New("independent snapshot checkpoint required")
	}
	if c.Header.ChainID != r.policy.chainID || c.Header.Height != trusted.Height+1 ||
		!bytes.Equal(trusted.HeaderHash[:], c.Header.Hash()) ||
		!bytes.Equal(r.validators.Hash(), c.Header.ValidatorsHash) || len(c.Header.AppHash) != sha256.Size {
		return errors.New("snapshot header does not match the independent checkpoint")
	}
	if c.Commit == nil || !bytes.Equal(c.Commit.BlockID.Hash, trusted.HeaderHash[:]) {
		return errors.New("snapshot extended commit does not match the checkpoint")
	}
	if c.Readiness.Code != 0 || c.Readiness.Height != trusted.Height || !bytes.Equal(c.Readiness.Key, []byte(readinessKey)) ||
		c.Readiness.ProofOps == nil || len(c.Readiness.Value) == 0 {
		return errors.New("snapshot readiness proof has the wrong height or key")
	}
	if err := rootmulti.DefaultProofRuntime().VerifyValue(c.Readiness.ProofOps, c.Header.AppHash,
		"/"+ReadinessStoreName+"/"+readinessKey, c.Readiness.Value); err != nil {
		return fmt.Errorf("readiness proof does not match trusted AppHash: %w", err)
	}
	var msg MsgRegisterReadiness
	if err := msg.Unmarshal(c.Readiness.Value); err != nil {
		return err
	}
	if err := r.validate(&msg); err != nil {
		return err
	}
	proofs, err := ParseReadiness(&msg, r.validators.Size())
	if err != nil {
		return err
	}
	guard, err := NewRegisteredCommitGuard(r.policy, proofs)
	if err != nil {
		return err
	}
	state := cmtstate.State{ChainID: r.policy.chainID, AppHash: c.Header.AppHash, Validators: r.validators, ConsensusParams: params}
	if err := guard.CheckCommit(state, c.Commit.BlockID, c.Header.Height, c.Commit); err != nil {
		return fmt.Errorf("snapshot commit rejected: %w", err)
	}

	return nil
}

func verifySnapshotChunks(trusted SnapshotCheckpoint, c SnapshotCandidate) error {
	if c.Metadata.Height != uint64(trusted.Height) || c.Metadata.Format != snapshottypes.CurrentFormat || c.Metadata.Chunks == 0 || uint64(c.Metadata.Chunks) != uint64(len(c.Chunks)) {
		return errors.New("snapshot manifest does not match checkpoint height or chunks")
	}
	meta, err := snapshottypes.SnapshotFromABCI(&c.Metadata)
	if err != nil || len(meta.Metadata.ChunkHashes) != len(c.Chunks) {
		return errors.New("snapshot chunk manifest is invalid")
	}
	aggregate := sha256.New()
	for i, chunk := range c.Chunks {
		digest := sha256.Sum256(chunk)
		if len(chunk) == 0 || !bytes.Equal(digest[:], meta.Metadata.ChunkHashes[i]) {
			return fmt.Errorf("snapshot chunk %d checksum mismatch", i)
		}
		aggregate.Write(chunk)
	}
	if !bytes.Equal(aggregate.Sum(nil), meta.Hash) {
		return errors.New("snapshot payload checksum mismatch")
	}
	return nil
}
