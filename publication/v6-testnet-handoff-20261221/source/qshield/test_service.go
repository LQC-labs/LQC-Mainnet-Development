package qshield

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"

	abci "github.com/cometbft/cometbft/abci/types"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
)

const (
	TestChainID    = "lqc-devnet-test-1"
	TestEVMChainID = 917001
	TestDenom      = "atest"
	TestVaultName  = "qshield_test_vault"
)

const TestGenesisPolicyKey = "qshield_test"

var policyKey = []byte{0}

type TestConfig struct {
	// GenesisCommitment binds the complete TEST InitChain request.
	GenesisCommitment  [32]byte
	KeyVersion         uint64
	ClassicalPublicKey []byte
	QuantumPublicKey   []byte
}

// TestVaultAddress is a derived module address with no signing account key.
func TestVaultAddress() sdk.AccAddress { return authtypes.NewModuleAddress(TestVaultName) }

type TestGenesisPolicy struct {
	KeyVersion         uint64 `json:"key_version"`
	ClassicalPublicKey []byte `json:"ecdsa_public_key"`
	QuantumPublicKey   []byte `json:"mldsa_public_key"`
}

type TestService struct {
	executor      *BankWithdrawal
	claims        *storetypes.KVStoreKey
	policyDigest  [32]byte
	genesisPolicy TestGenesisPolicy
}

func NewTestService(config TestConfig, bank bankTransfer, claims *storetypes.KVStoreKey) (*TestService, error) {
	scope := WithdrawalScope{EVMChainID: TestEVMChainID, Genesis: config.GenesisCommitment, Vault: [20]byte(TestVaultAddress())}
	policy, err := NewWithdrawalPolicy(scope, config.KeyVersion, config.ClassicalPublicKey, config.QuantumPublicKey)
	if err != nil {
		return nil, err
	}
	executor, err := NewBankWithdrawal(policy, bank, claims, TestDenom)
	if err != nil {
		return nil, err
	}
	pin := append([]byte("LQC/QShield/test-policy/v1\x00"), config.GenesisCommitment[:]...)
	pin = binary.BigEndian.AppendUint64(pin, config.KeyVersion)
	pin = append(pin, config.ClassicalPublicKey...)
	pin = append(pin, config.QuantumPublicKey...)
	genesisPolicy := TestGenesisPolicy{
		KeyVersion:         config.KeyVersion,
		ClassicalPublicKey: bytes.Clone(config.ClassicalPublicKey),
		QuantumPublicKey:   bytes.Clone(config.QuantumPublicKey),
	}
	return &TestService{executor: executor, claims: claims, policyDigest: sha256.Sum256(pin), genesisPolicy: genesisPolicy}, nil
}

func RegisterInterfaces(registry codectypes.InterfaceRegistry) {
	msgservice.RegisterMsgServiceDesc(registry, &_Msg_serviceDesc)
}

// TestGenesisCommitment hashes the chain ID, consensus genesis metadata and
// app state together, so another TEST initialization cannot reuse a request.
func TestGenesisCommitment(req *abci.RequestInitChain) ([32]byte, error) {
	data, err := req.Marshal()
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(append([]byte("LQC/QShield/test-init-chain/v1\x00"), data...)), nil
}

func (service *TestService) ValidateGenesis(req *abci.RequestInitChain) error {
	digest, err := TestGenesisCommitment(req)
	if err != nil || req.ChainId != TestChainID || digest != service.executor.policy.scope.Genesis {
		return errors.New("QShield TEST policy does not match the genesis commitment")
	}
	var modules map[string]json.RawMessage
	if err := json.Unmarshal(req.AppStateBytes, &modules); err != nil {
		return err
	}
	var genesisPolicy TestGenesisPolicy
	if err := json.Unmarshal(modules[TestGenesisPolicyKey], &genesisPolicy); err != nil ||
		genesisPolicy.KeyVersion != service.genesisPolicy.KeyVersion ||
		!bytes.Equal(genesisPolicy.ClassicalPublicKey, service.genesisPolicy.ClassicalPublicKey) ||
		!bytes.Equal(genesisPolicy.QuantumPublicKey, service.genesisPolicy.QuantumPublicKey) {
		return errors.New("QShield TEST policy keys do not match genesis")
	}
	return nil
}

func (service *TestService) Initialize(ctx sdk.Context) {
	ctx.KVStore(service.claims).Set(policyKey, service.policyDigest[:])
}

// CheckPolicy also rejects attaching the route to an existing database created
// without QShield or reopening it with different public keys.
func (service *TestService) CheckPolicy(store storetypes.KVStore) error {
	if !bytes.Equal(store.Get(policyKey), service.policyDigest[:]) {
		return errors.New("QShield TEST policy does not match persisted state")
	}
	return nil
}

func (service *TestService) Withdraw(goCtx context.Context, msg *MsgWithdraw) (*MsgWithdrawResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	if ctx.ChainID() != TestChainID || msg == nil || len(msg.Recipient) != 20 || len(msg.Amount) != 32 ||
		len(msg.EcdsaSignature) < 8 || len(msg.EcdsaSignature) > 72 {
		return nil, ErrInvalidAuthorization
	}
	if err := service.CheckPolicy(ctx.KVStore(service.claims)); err != nil {
		return nil, err
	}
	// The SDK ante handler authenticates the fee-paying submitter. The two
	// QShield signatures authorize the debit from the fixed module address.
	request := Withdrawal{
		Scope:      service.executor.policy.scope,
		KeyVersion: msg.KeyVersion,
		AssetID:    BankAssetID(TestDenom),
		Recipient:  [20]byte(msg.Recipient),
		Amount:     [32]byte(msg.Amount),
		Nonce:      msg.Nonce,
		ExpiresAt:  msg.ExpiresAt,
	}
	if err := service.executor.Withdraw(ctx, request, msg.EcdsaSignature, msg.MldsaSignature); err != nil {
		return nil, err
	}
	return &MsgWithdrawResponse{}, nil
}
