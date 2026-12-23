package qshield

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"

	sdkmath "cosmossdk.io/math"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

var (
	ErrUnexpectedSettlement = errors.New("bank transfer did not credit the authorized recipient and amount")
	ErrInvalidDestination   = errors.New("invalid withdrawal destination")
)

type bankTransfer interface {
	BlockedAddr(sdk.AccAddress) bool
	IsSendEnabledCoins(context.Context, ...sdk.Coin) error
	GetBalance(context.Context, sdk.AccAddress, string) sdk.Coin
	SendCoins(context.Context, sdk.AccAddress, sdk.AccAddress, sdk.Coins) error
}

// BankAssetID binds the ledger asset identifier to one SDK native denomination.
func BankAssetID(denom string) [32]byte {
	return sha256.Sum256(append([]byte("LQC/QShield/sdk-native-denom/v1\x00"), denom...))
}

// BankWithdrawal is the isolated SDK execution adapter. Its nonce store must
// be mounted in the same parent MultiStore as the bank and account stores.
type BankWithdrawal struct {
	policy *WithdrawalPolicy
	bank   bankTransfer
	claims *storetypes.KVStoreKey
	denom  string
}

func NewBankWithdrawal(policy *WithdrawalPolicy, bank bankTransfer,
	claims *storetypes.KVStoreKey, denom string,
) (*BankWithdrawal, error) {
	if policy == nil || policy.classical == nil || policy.quantum == nil || claims == nil {
		return nil, errors.New("bank withdrawal requires policy and nonce store")
	}
	if err := sdk.ValidateDenom(denom); err != nil {
		return nil, err
	}
	return &BankWithdrawal{policy: policy, bank: bank, claims: claims, denom: denom}, nil
}

// Withdraw verifies signatures and writes one successful cache into the SDK
// transaction context. The caller owns the enclosing block commit and state.
func (executor *BankWithdrawal) Withdraw(ctx sdk.Context, request Withdrawal, classicalSignature, quantumSignature []byte) error {
	if request.AssetID != BankAssetID(executor.denom) || ctx.BlockTime().Unix() <= 0 {
		return ErrInvalidAuthorization
	}
	if request.Recipient == request.Scope.Vault {
		return ErrInvalidDestination
	}
	cached, write := ctx.CacheContext()
	claims := cached.KVStore(executor.claims)
	claimStore := &NonceStore{claim: func(scope WithdrawalScope, nonce uint64) error {
		key := []byte(nonceMarker(scope, nonce))
		if claims.Has(key) {
			return ErrNonceUsed
		}
		digest := sha256.Sum256(request.SigningBytes())
		claims.Set(key, digest[:])
		return nil
	}}
	if err := executor.policy.ApproveOnce(claimStore, request, uint64(ctx.BlockTime().Unix()), classicalSignature, quantumSignature); err != nil {
		return err
	}

	from, to := sdk.AccAddress(request.Scope.Vault[:]), sdk.AccAddress(request.Recipient[:])
	amount := sdkmath.NewIntFromBigInt(new(big.Int).SetBytes(request.Amount[:]))
	coins := sdk.NewCoins(sdk.NewCoin(executor.denom, amount))
	if executor.bank.BlockedAddr(to) {
		return ErrInvalidDestination
	}
	if err := executor.bank.IsSendEnabledCoins(cached, coins...); err != nil {
		return err
	}
	beforeSource := executor.bank.GetBalance(cached, from, executor.denom).Amount
	beforeRecipient := executor.bank.GetBalance(cached, to, executor.denom).Amount
	expectedSource, err := beforeSource.SafeSub(amount)
	if err != nil {
		return err
	}
	expectedRecipient, err := beforeRecipient.SafeAdd(amount)
	if err != nil {
		return err
	}
	if err := executor.bank.SendCoins(cached, from, to, coins); err != nil {
		return fmt.Errorf("bank settlement: %w", err)
	}
	if !executor.bank.GetBalance(cached, from, executor.denom).Amount.Equal(expectedSource) ||
		!executor.bank.GetBalance(cached, to, executor.denom).Amount.Equal(expectedRecipient) {
		return ErrUnexpectedSettlement
	}
	write()
	return nil
}
