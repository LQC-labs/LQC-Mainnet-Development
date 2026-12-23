//go:build pqc04cross

// Package pqc04 provides an isolated CometBFT ABCI vote-extension prototype.
package pqc04

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/cometbft/cometbft/crypto/ed25519"
)

const (
	addressSize   = 20
	hashSize      = 32
	headerSize    = 9
	ExtensionSize = headerSize + mldsa65.SignatureSize

	wireVersion byte = 1
	contextID        = "LQC/PQC-04/precommit/ML-DSA-65/v1"
	domain           = "LQC/PQC-04/non-nil-precommit/v1\x00"
)

// ValidatorKey binds the CometBFT validator address to a trusted ML-DSA key.
type ValidatorKey struct {
	Address   [addressSize]byte
	PublicKey []byte
}

type Epoch struct {
	Height     int64
	Version    uint64
	Validators []ValidatorKey
}

type epoch struct {
	height  int64
	version uint64
	keys    map[[addressSize]byte]*mldsa65.PublicKey
}

// Policy is an immutable fixture. Production would derive it from chain state.
type Policy struct {
	chainID string
	genesis [hashSize]byte
	epochs  []epoch
}

func NewPolicy(chainID string, genesis [hashSize]byte, activationHeight int64, epochs []Epoch) (*Policy, error) {
	if chainID == "" || genesis == ([hashSize]byte{}) ||
		activationHeight <= 0 || len(epochs) == 0 || epochs[0].Height != activationHeight {
		return nil, errors.New("invalid consensus domain or ABCI activation height")
	}
	policy := &Policy{chainID: chainID, genesis: genesis}
	var priorHeight int64
	var priorVersion uint64
	for _, config := range epochs {
		if config.Height <= priorHeight || config.Version <= priorVersion || len(config.Validators) == 0 {
			return nil, errors.New("validator epochs must have increasing heights, versions and nonempty rosters")
		}
		active := epoch{height: config.Height, version: config.Version, keys: make(map[[addressSize]byte]*mldsa65.PublicKey)}
		seen := make(map[string]bool)
		for _, validator := range config.Validators {
			if validator.Address == ([addressSize]byte{}) || active.keys[validator.Address] != nil ||
				seen[string(validator.PublicKey)] {
				return nil, errors.New("validator roster contains an empty address, duplicate address or reused key")
			}
			key := new(mldsa65.PublicKey)
			if err := key.UnmarshalBinary(validator.PublicKey); err != nil {
				return nil, fmt.Errorf("parse validator ML-DSA key: %w", err)
			}
			active.keys[validator.Address] = key
			seen[string(validator.PublicKey)] = true
		}
		policy.epochs = append(policy.epochs, active)
		priorHeight, priorVersion = config.Height, config.Version
	}
	return policy, nil
}

func (policy *Policy) epochAt(height int64) *epoch {
	index := sort.Search(len(policy.epochs), func(i int) bool { return policy.epochs[i].height > height })
	if index == 0 {
		return nil
	}
	return &policy.epochs[index-1]
}

func (policy *Policy) signingBytes(height int64, blockHash []byte, address [addressSize]byte, version uint64) []byte {
	body := []byte(domain)
	body = binary.BigEndian.AppendUint64(body, uint64(len(policy.chainID)))
	body = append(body, policy.chainID...)
	body = append(body, policy.genesis[:]...)
	body = binary.BigEndian.AppendUint64(body, uint64(height))
	body = append(body, blockHash...)
	body = append(body, address[:]...)
	return binary.BigEndian.AppendUint64(body, version)
}

// LocalSigner holds only this ABCI instance's own test-validator keys.
type LocalSigner struct {
	ClassicalPublicKey ed25519.PubKey
	KeysByVersion      map[uint64]*mldsa65.PrivateKey
}

type Application struct {
	abci.BaseApplication
	policy  *Policy
	address [addressSize]byte
	local   map[uint64]*mldsa65.PrivateKey
}

var _ abci.Application = (*Application)(nil)

// NewApplication with no signer builds a verifier-only ABCI instance.
func NewApplication(policy *Policy, signer *LocalSigner) (*Application, error) {
	if policy == nil || len(policy.epochs) == 0 {
		return nil, errors.New("consensus policy is required")
	}
	app := &Application{policy: policy}
	if signer == nil {
		return app, nil
	}
	if len(signer.ClassicalPublicKey) != ed25519.PubKeySize {
		return nil, errors.New("invalid Ed25519 validator key")
	}
	copy(app.address[:], signer.ClassicalPublicKey.Address())
	app.local = make(map[uint64]*mldsa65.PrivateKey)
	for _, active := range policy.epochs {
		public := active.keys[app.address]
		if public == nil {
			continue
		}
		key := signer.KeysByVersion[active.version]
		if key == nil || !key.Public().(*mldsa65.PublicKey).Equal(public) {
			return nil, fmt.Errorf("missing or mismatched local key in validator epoch %d", active.version)
		}
		// The pinned CIRCL private-key type contains only value fields.
		keyCopy := *key
		app.local[active.version] = &keyCopy
	}
	if len(app.local) == 0 {
		return nil, errors.New("local validator is absent from all configured epochs")
	}
	return app, nil
}

func (app *Application) ExtendVote(_ context.Context, request *abci.RequestExtendVote) (*abci.ResponseExtendVote, error) {
	response := &abci.ResponseExtendVote{}
	if request == nil || request.Height <= 0 || len(request.Hash) != hashSize {
		return response, nil
	}
	active := app.policy.epochAt(request.Height)
	if active == nil || app.local[active.version] == nil {
		return response, nil
	}
	extension := make([]byte, ExtensionSize)
	extension[0] = wireVersion
	binary.BigEndian.PutUint64(extension[1:headerSize], active.version)
	body := app.policy.signingBytes(request.Height, request.Hash, app.address, active.version)
	if err := mldsa65.SignTo(app.local[active.version], body, []byte(contextID), true, extension[headerSize:]); err == nil {
		response.VoteExtension = extension
	}
	return response, nil
}

func (app *Application) VerifyVoteExtension(_ context.Context, request *abci.RequestVerifyVoteExtension) (*abci.ResponseVerifyVoteExtension, error) {
	response := &abci.ResponseVerifyVoteExtension{Status: abci.ResponseVerifyVoteExtension_REJECT}
	if request == nil || request.Height <= 0 || len(request.Hash) != hashSize ||
		len(request.ValidatorAddress) != addressSize {
		return response, nil
	}
	var address [addressSize]byte
	copy(address[:], request.ValidatorAddress)
	if address == ([addressSize]byte{}) {
		return response, nil
	}
	active := app.policy.epochAt(request.Height)
	extension := request.VoteExtension
	if active == nil {
		if len(extension) == 0 {
			response.Status = abci.ResponseVerifyVoteExtension_ACCEPT
		}
		return response, nil
	}
	if len(extension) != ExtensionSize || extension[0] != wireVersion ||
		binary.BigEndian.Uint64(extension[1:headerSize]) != active.version {
		return response, nil
	}
	key := active.keys[address]
	if key == nil {
		return response, nil
	}
	body := app.policy.signingBytes(request.Height, request.Hash, address, active.version)
	if mldsa65.Verify(key, body, []byte(contextID), extension[headerSize:]) {
		response.Status = abci.ResponseVerifyVoteExtension_ACCEPT
	}
	return response, nil
}
