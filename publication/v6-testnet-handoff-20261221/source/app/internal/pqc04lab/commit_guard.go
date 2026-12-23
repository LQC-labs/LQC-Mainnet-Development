//go:build pqc04cross

package pqc04

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/cometbft/cometbft/crypto/ed25519"
	"github.com/cometbft/cometbft/state"
	cmttypes "github.com/cometbft/cometbft/types"
)

const readinessContext = "LQC/PQC-04/activation-readiness/ML-DSA-65/v1"

// Readiness is a signed declaration for the first activation epoch. It attests
// possession of both configured keys, not the executable running on a peer.
type Readiness struct {
	Address   [addressSize]byte
	Classical []byte
	Quantum   []byte
}

func (policy *Policy) readinessBytes(address [addressSize]byte) []byte {
	initial := policy.epochs[0]
	body := []byte("LQC/PQC-04/activation-readiness/v1\x00")
	body = binary.BigEndian.AppendUint64(body, uint64(len(policy.chainID)))
	body = append(body, policy.chainID...)
	body = append(body, policy.genesis[:]...)
	body = binary.BigEndian.AppendUint64(body, uint64(initial.height))
	body = binary.BigEndian.AppendUint64(body, initial.version)
	return append(body, address[:]...)
}

// SignReadiness signs a declaration with the local validator's keys.
func (policy *Policy) SignReadiness(classical ed25519.PrivKey, quantum *mldsa65.PrivateKey) (Readiness, error) {
	var proof Readiness
	if len(classical) != ed25519.PrivateKeySize || quantum == nil {
		return proof, errors.New("missing readiness signing key")
	}
	copy(proof.Address[:], classical.PubKey().Address())
	registered := policy.epochs[0].keys[proof.Address]
	if registered == nil || !quantum.Public().(*mldsa65.PublicKey).Equal(registered) {
		return proof, errors.New("readiness keys do not match activation roster")
	}
	body := policy.readinessBytes(proof.Address)
	var err error
	proof.Classical, err = classical.Sign(body)
	if err != nil {
		return proof, err
	}
	proof.Quantum = make([]byte, mldsa65.SignatureSize)
	err = mldsa65.SignTo(quantum, body, []byte(readinessContext), true, proof.Quantum)
	return proof, err
}

type CommitGuard struct {
	policy     *Policy
	verifier   *Application
	ready      []Readiness
	registered map[[addressSize]byte]bool
}

var _ state.ExtendedVoteGuard = (*CommitGuard)(nil)

func NewCommitGuard(policy *Policy, declared []Readiness) (*CommitGuard, error) {
	verifier, err := NewApplication(policy, nil)
	if err != nil {
		return nil, err
	}
	guard := &CommitGuard{policy: policy, verifier: verifier}
	for _, proof := range declared {
		proof.Classical = bytes.Clone(proof.Classical)
		proof.Quantum = bytes.Clone(proof.Quantum)
		guard.ready = append(guard.ready, proof)
	}
	return guard, nil
}

// NewRegisteredCommitGuard limits counted votes to the verified registrations
// selected by the caller from the committed TEST version.
func NewRegisteredCommitGuard(policy *Policy, declared []Readiness) (*CommitGuard, error) {
	guard, err := NewCommitGuard(policy, declared)
	if err != nil {
		return nil, err
	}
	guard.registered = make(map[[addressSize]byte]bool, len(declared))
	for _, proof := range declared {
		guard.registered[proof.Address] = true
	}
	return guard, nil
}

func (guard *CommitGuard) checkDomain(st state.State, height int64) error {
	if st.ChainID != guard.policy.chainID ||
		!st.ConsensusParams.ABCI.VoteExtensionsEnabled(height) || st.Validators == nil || st.Validators.Size() == 0 {
		return errors.New("PQC guard has no matching chain, active extensions, or validator set")
	}
	return nil
}

func quorumPower(validators *cmttypes.ValidatorSet) int64 {
	return validators.TotalVotingPower()*2/3 + 1
}

func (guard *CommitGuard) readinessPower(validators *cmttypes.ValidatorSet, proofs []Readiness) int64 {
	var power int64
	seen := make(map[[addressSize]byte]bool)
	initial := guard.policy.epochs[0]
	for _, proof := range proofs {
		if seen[proof.Address] || len(proof.Quantum) != mldsa65.SignatureSize {
			continue
		}
		_, validator := validators.GetByAddress(proof.Address[:])
		key := initial.keys[proof.Address]
		if validator == nil || key == nil {
			continue
		}
		body := guard.policy.readinessBytes(proof.Address)
		if validator.PubKey.VerifySignature(body, proof.Classical) &&
			mldsa65.Verify(key, body, []byte(readinessContext), proof.Quantum) {
			seen[proof.Address] = true
			power += validator.VotingPower
		}
	}
	return power
}

func (guard *CommitGuard) acceptsVote(vote *cmttypes.Vote) bool {
	response, err := guard.verifier.VerifyVoteExtension(context.Background(), &abci.RequestVerifyVoteExtension{
		Height: vote.Height, Hash: vote.BlockID.Hash,
		ValidatorAddress: vote.ValidatorAddress, VoteExtension: vote.Extension,
	})
	return err == nil && response.IsAccepted()
}

func (guard *CommitGuard) checkReadiness(st state.State) error {
	if power, required := guard.readinessPower(st.Validators, guard.ready), quorumPower(st.Validators); power < required {
		return fmt.Errorf("PQC readiness power %d below quorum %d", power, required)
	}
	return nil
}

func (guard *CommitGuard) CheckLocalVote(st state.State, vote *cmttypes.Vote) error {
	if vote.Height < guard.policy.epochs[0].height {
		return nil
	}
	if err := guard.checkDomain(st, vote.Height); err != nil {
		return err
	}
	if err := guard.checkReadiness(st); err != nil {
		return err
	}
	if guard.registered != nil && !guard.registered[[addressSize]byte(vote.ValidatorAddress)] {
		return errors.New("validator has no committed PQC readiness registration")
	}
	if !guard.acceptsVote(vote) {
		return errors.New("local ML-DSA precommit extension failed verification")
	}
	return nil
}

// CheckCommit is shared by the live consensus and historical blocksync paths.
func (guard *CommitGuard) CheckCommit(st state.State, blockID cmttypes.BlockID, height int64, commit *cmttypes.ExtendedCommit) error {
	if height < guard.policy.epochs[0].height {
		return nil
	}
	if err := guard.checkDomain(st, height); err != nil {
		return err
	}
	if commit == nil || commit.Height != height || !commit.BlockID.Equals(blockID) ||
		len(commit.ExtendedSignatures) != st.Validators.Size() {
		return errors.New("missing or mismatched PQC extended commit")
	}
	if err := commit.ValidateBasic(); err != nil {
		return fmt.Errorf("invalid PQC extended commit: %w", err)
	}
	var power int64
	seen := make(map[string]bool)
	for i, signature := range commit.ExtendedSignatures {
		if signature.BlockIDFlag == cmttypes.BlockIDFlagAbsent {
			continue
		}
		address, validator := st.Validators.GetByIndex(int32(i))
		if validator == nil || !bytes.Equal(address, signature.ValidatorAddress) || seen[string(address)] {
			return errors.New("invalid or duplicate extended commit validator")
		}
		seen[string(address)] = true
		vote := commit.GetExtendedVote(int32(i))
		if err := vote.ValidateBasic(); err != nil {
			return fmt.Errorf("invalid native extended vote: %w", err)
		}
		if err := vote.VerifyVoteAndExtension(st.ChainID, validator.PubKey); err != nil {
			return fmt.Errorf("invalid native extended vote signature: %w", err)
		}
		if signature.BlockIDFlag == cmttypes.BlockIDFlagCommit &&
			(guard.registered == nil || guard.registered[[addressSize]byte(address)]) && guard.acceptsVote(vote) {
			power += validator.VotingPower
		}
	}
	if required := quorumPower(st.Validators); power < required {
		return fmt.Errorf("ML-DSA voting power %d below quorum %d", power, required)
	}
	return guard.checkReadiness(st)
}
