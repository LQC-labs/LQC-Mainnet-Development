//go:build pqc05cross

package pqc05

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cosmos/cosmos-sdk/baseapp"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
)

const WalletKeyRotatedEventType = "pqc05_wallet_key_rotated"

type accountReader interface {
	GetAccount(context.Context, sdk.AccAddress) sdk.AccountI
}

type TestEnrollmentService struct {
	chainID  string
	store    EnrollmentStore
	accounts accountReader
}

func NewTestEnrollmentService(chainID string, evmChainID uint64, genesis [32]byte, closesAt uint64, accounts accountReader) *TestEnrollmentService {
	return &TestEnrollmentService{
		chainID: chainID, accounts: accounts,
		store: EnrollmentStore{key: storetypes.NewKVStoreKey("pqc05_enrollment_test"), chainID: evmChainID, genesis: genesis, closesAt: closesAt},
	}
}

func (s *TestEnrollmentService) Mount(app *baseapp.BaseApp, registry codectypes.InterfaceRegistry) {
	app.MountKVStores(map[string]*storetypes.KVStoreKey{s.store.key.Name(): s.store.key})
	RegisterEnrollmentInterfaces(registry)
	RegisterMsgServer(app.MsgServiceRouter(), s)
	RegisterQueryServer(app.GRPCQueryRouter(), s)
}

func RegisterEnrollmentInterfaces(registry codectypes.InterfaceRegistry) {
	msgservice.RegisterMsgServiceDesc(registry, &_Msg_serviceDesc)
}

func (s *TestEnrollmentService) RegisterWalletKey(goCtx context.Context, msg *MsgRegisterWalletKey) (*MsgRegisterWalletKeyResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	if ctx.ChainID() != s.chainID || msg == nil {
		return nil, errors.New("wallet key enrollment requires the configured TEST chain")
	}
	address, err := sdk.AccAddressFromBech32(msg.Submitter)
	if err != nil || len(address) != 20 {
		return nil, errors.New("invalid enrollment submitter address")
	}
	if s.accounts.GetAccount(ctx, address) == nil {
		return nil, errors.New("enrollment requires an existing SDK account")
	}
	if len(msg.NewQuantumKey) != mldsa65.PublicKeySize {
		return nil, errors.New("invalid ML-DSA-65 enrollment public key size")
	}
	request := Enrollment{
		ChainID: s.store.chainID, Genesis: s.store.genesis, Account: [20]byte(address),
		Sequence: msg.Sequence, ExpiryHeight: msg.ExpiryHeight, NewQuantumKey: [mldsa65.PublicKeySize]byte(msg.NewQuantumKey),
	}
	if err := s.store.apply(ctx, request, msg.ClassicalPublicKey, msg.ClassicalSignature, msg.QuantumSignature, true); err != nil {
		return nil, err
	}
	return &MsgRegisterWalletKeyResponse{}, nil
}

func (s *TestEnrollmentService) RotateWalletKey(goCtx context.Context, msg *MsgRotateWalletKey) (*MsgRotateWalletKeyResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	if ctx.ChainID() != s.chainID || msg == nil {
		return nil, errors.New("wallet key rotation requires the configured TEST chain")
	}
	address, err := sdk.AccAddressFromBech32(msg.Submitter)
	if err != nil || len(address) != 20 {
		return nil, errors.New("invalid rotation submitter address")
	}
	if s.accounts.GetAccount(ctx, address) == nil {
		return nil, errors.New("rotation requires an existing SDK account")
	}
	if len(msg.NewQuantumKey) != mldsa65.PublicKeySize {
		return nil, errors.New("invalid ML-DSA-65 replacement public key size")
	}
	request := Rotation{
		ChainID: s.store.chainID, Genesis: s.store.genesis, Account: [20]byte(address),
		Sequence: msg.Sequence, ExpiryHeight: msg.ExpiryHeight, CurrentKeyVersion: msg.CurrentKeyVersion,
		NewQuantumKey: [mldsa65.PublicKeySize]byte(msg.NewQuantumKey),
	}
	state, err := s.store.rotate(ctx, request, msg.CurrentQuantumSignature, msg.NewQuantumSignature)
	if err != nil {
		return nil, err
	}
	fingerprint := sha256.Sum256(state.QuantumKey[:])
	ctx.EventManager().EmitEvent(sdk.NewEvent(WalletKeyRotatedEventType,
		sdk.NewAttribute("account", address.String()),
		sdk.NewAttribute("key_version", strconv.FormatUint(state.KeyVersion, 10)),
		sdk.NewAttribute("registration_sequence", strconv.FormatUint(state.EnrollmentSequence, 10)),
		sdk.NewAttribute("public_key_sha256", hex.EncodeToString(fingerprint[:])),
	))
	return &MsgRotateWalletKeyResponse{}, nil
}

func (s *TestEnrollmentService) Enrollment(ctx sdk.Context, address [20]byte) (AccountState, bool, error) {
	value := ctx.KVStore(s.store.key).Get(s.store.accountKey(address))
	if value == nil {
		return AccountState{}, false, nil
	}
	state, err := s.store.decodeAccount(address, value)
	return state, true, err
}
