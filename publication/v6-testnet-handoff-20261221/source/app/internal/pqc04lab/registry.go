//go:build pqc04cross

package pqc04

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/cosmos/cosmos-sdk/baseapp"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/store/v2/rootmulti"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
)

const ReadinessStoreName = "pqc04_readiness_test"
const readinessKey = "registered"

type TestRegistry struct {
	key        *storetypes.KVStoreKey
	policy     *Policy
	validators *cmttypes.ValidatorSet
}

func NewTestRegistry(policy *Policy, validators *cmttypes.ValidatorSet) *TestRegistry {
	return &TestRegistry{key: storetypes.NewKVStoreKey(ReadinessStoreName), policy: policy, validators: validators.Copy()}
}

func (r *TestRegistry) Mount(a *baseapp.BaseApp, registry codectypes.InterfaceRegistry) {
	a.MountKVStores(map[string]*storetypes.KVStoreKey{r.key.Name(): r.key})
	msgservice.RegisterMsgServiceDesc(registry, &_Msg_serviceDesc)
	RegisterMsgServer(a.MsgServiceRouter(), r)
}

func (r *TestRegistry) RegisterReadiness(goCtx context.Context, msg *MsgRegisterReadiness) (*MsgRegisterReadinessResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	store := ctx.KVStore(r.key)
	if ctx.ChainID() != r.policy.chainID || ctx.BlockHeight() != 2 || store.Has([]byte(readinessKey)) {
		return nil, errors.New("PQC readiness registration only allowed once at TEST height 2")
	}
	if err := r.validate(msg); err != nil {
		return nil, err
	}
	raw, err := msg.Marshal()
	if err != nil {
		return nil, err
	}
	store.Set([]byte(readinessKey), raw)
	return &MsgRegisterReadinessResponse{}, nil
}

func (r *TestRegistry) validate(msg *MsgRegisterReadiness) error {
	proofs, err := ParseReadiness(msg, r.validators.Size())
	if err != nil {
		return err
	}
	guard, err := NewCommitGuard(r.policy, proofs)
	if err != nil {
		return err
	}
	var expected int64
	for _, proof := range proofs {
		_, validator := r.validators.GetByAddress(proof.Address[:])
		if validator == nil {
			return errors.New("readiness proof validator absent from fixture")
		}
		expected += validator.VotingPower
	}
	if guard.readinessPower(r.validators, proofs) != expected {
		return errors.New("invalid Ed25519 or ML-DSA readiness proof")
	}
	return nil
}

func ParseReadiness(msg *MsgRegisterReadiness, max int) ([]Readiness, error) {
	if msg == nil || len(msg.Proofs) == 0 || len(msg.Proofs) > max {
		return nil, errors.New("invalid readiness proof count")
	}
	out := make([]Readiness, 0, len(msg.Proofs))
	for _, proof := range msg.Proofs {
		if proof == nil || len(proof.Validator) != addressSize {
			return nil, errors.New("invalid readiness validator address")
		}
		if len(out) > 0 && bytes.Compare(out[len(out)-1].Address[:], proof.Validator) >= 0 {
			return nil, errors.New("readiness proofs require unique addresses in ascending order")
		}
		out = append(out, Readiness{Address: [addressSize]byte(proof.Validator), Classical: proof.Ed25519Signature, Quantum: proof.MlDsaSignature})
	}
	return out, nil
}

// Committed reads only the application version authenticated by CometBFT's
// previous AppHash. A successful proposal or an uncommitted cache is insufficient.
func (r *TestRegistry) Committed(a *baseapp.BaseApp, height int64, appHash []byte, validators *cmttypes.ValidatorSet) ([]Readiness, error) {
	if validators == nil || !bytes.Equal(validators.Hash(), r.validators.Hash()) || height < 1 {
		return nil, errors.New("readiness requires matching validators and a committed height")
	}
	root, ok := a.CommitMultiStore().(*rootmulti.Store)
	if !ok {
		return nil, errors.New("readiness requires the TEST versioned root store")
	}
	info, err := root.GetCommitInfo(height)
	if err != nil {
		return nil, fmt.Errorf("read readiness commit info: %w", err)
	}
	if height > a.LastBlockHeight() || !bytes.Equal(info.Hash(), appHash) {
		return nil, errors.New("readiness store does not match prior committed AppHash")
	}
	version, err := root.CacheMultiStoreWithVersion(height)
	if err != nil {
		return nil, fmt.Errorf("load readiness committed version: %w", err)
	}
	raw := version.GetKVStore(r.key).Get([]byte(readinessKey))
	if len(raw) == 0 {
		return nil, nil
	}
	var msg MsgRegisterReadiness
	if err := msg.Unmarshal(raw); err != nil {
		return nil, err
	}
	if err := r.validate(&msg); err != nil {
		return nil, err
	}
	return ParseReadiness(&msg, r.validators.Size())
}
