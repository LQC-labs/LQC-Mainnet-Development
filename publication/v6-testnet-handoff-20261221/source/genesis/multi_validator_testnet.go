// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"time"

	"cosmossdk.io/math"
	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	sdked25519 "github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	evmtypes "github.com/cosmos/evm/x/vm/types"
)

const (
	SyntheticMultiValidatorScope = "LQC-SYNTHETIC-MULTIVALIDATOR-TEST-NOT-A-CHAIN"
	maxSyntheticTestValidators   = 16
)

// syntheticMultiValidatorGenesisTime pins offline TEST output so independently
// generated CLI artifacts bind to the same preflight topology hash.
func syntheticMultiValidatorGenesisTime() time.Time {
	return time.Date(2026, time.December, 20, 10, 7, 15, 403484582, time.UTC)
}

// SyntheticMultiValidatorTestDocument is an offline-only TEST genesis. It has
// no gentx, account signer, node key, validator private key, or signing flow.
type SyntheticMultiValidatorTestDocument struct {
	genutiltypes.AppGenesis
	Profile chainconfig.DevnetConfig `json:"lqc_profile"`
	Scope   string                   `json:"lqc_test_scope"`
}

// SyntheticMultiValidatorPublicKey returns deterministic public bytes derived
// from a public TEST label. It does not create or expose a private key.
func SyntheticMultiValidatorPublicKey(index int) ([]byte, error) {
	if index < 0 || index >= maxSyntheticTestValidators {
		return nil, fmt.Errorf("synthetic TEST validator index must be in [0,%d)", maxSyntheticTestValidators)
	}
	return syntheticMultiValidatorPublicKey(index), nil
}

func syntheticMultiValidatorPublicKey(index int) []byte {
	seed := []byte(fmt.Sprintf("LQC-SYNTHETIC-MULTIVALIDATOR-TEST-NOT-A-CHAIN/v1/%02d", index))
	digest := sha256.Sum256(seed)
	return append([]byte(nil), digest[:]...)
}

// CreateSyntheticMultiValidatorTestGenesis constructs a 2-16 validator TEST
// initial state using public-only synthetic Ed25519 keys and equal power 1.
// It does not sign, write files, start a node, or commit a block.
func CreateSyntheticMultiValidatorTestGenesis(a *app.App, count int) ([]byte, error) {
	if a == nil {
		return nil, fmt.Errorf("disposable TEST app required")
	}
	if count < 2 || count > maxSyntheticTestValidators {
		return nil, fmt.Errorf("synthetic TEST validator count must be in [2,%d]", maxSyntheticTestValidators)
	}
	base, err := New(a)
	if err != nil {
		return nil, err
	}
	var doc Document
	if err = json.Unmarshal(base, &doc); err != nil {
		return nil, err
	}
	doc.GenesisTime = syntheticMultiValidatorGenesisTime()
	var state map[string]json.RawMessage
	if err = json.Unmarshal(doc.AppState, &state); err != nil {
		return nil, err
	}

	type syntheticKey struct {
		bytes []byte
		pub   cryptotypes.PubKey
		addr  sdk.AccAddress
	}
	keys := make([]syntheticKey, count)
	for i := range keys {
		keyBytes := syntheticMultiValidatorPublicKey(i)
		pub := &sdked25519.PubKey{Key: keyBytes}
		keys[i] = syntheticKey{bytes: keyBytes, pub: pub, addr: sdk.AccAddress(pub.Address())}
	}
	sort.Slice(keys, func(i, j int) bool { return bytes.Compare(keys[i].addr, keys[j].addr) < 0 })

	accounts := make(authtypes.GenesisAccounts, count)
	validators := make([]stakingtypes.Validator, count)
	delegations := make([]stakingtypes.Delegation, count)
	lastPowers := make([]stakingtypes.LastValidatorPower, count)
	totalBond := sdkmathZero()
	for i, key := range keys {
		accounts[i] = authtypes.NewBaseAccountWithAddress(key.addr)
		operator := sdk.ValAddress(key.addr).String()
		validator, buildErr := stakingtypes.NewValidator(operator, key.pub, stakingtypes.NewDescription(fmt.Sprintf("synthetic-test-validator-%02d", i), "", "", "", ""))
		if buildErr != nil {
			return nil, buildErr
		}
		bond := sdk.DefaultPowerReduction
		validator.Status = stakingtypes.Bonded
		validator.Tokens = bond
		validator.DelegatorShares = math.LegacyNewDecFromInt(bond)
		validator.Commission = stakingtypes.NewCommission(math.LegacyZeroDec(), math.LegacyZeroDec(), math.LegacyZeroDec())
		validator.MinSelfDelegation = math.OneInt()
		validators[i] = validator
		delegations[i] = stakingtypes.NewDelegation(key.addr.String(), operator, validator.DelegatorShares)
		lastPowers[i] = stakingtypes.LastValidatorPower{Address: operator, Power: 1}
		totalBond = totalBond.Add(bond)
	}

	cdc := a.SDK.AppCodec()
	var auth authtypes.GenesisState
	if err = cdc.UnmarshalJSON(state[authtypes.ModuleName], &auth); err != nil {
		return nil, err
	}
	auth.Accounts, err = authtypes.PackAccounts(accounts)
	if err != nil {
		return nil, err
	}
	state[authtypes.ModuleName] = cdc.MustMarshalJSON(&auth)

	var staking stakingtypes.GenesisState
	if err = cdc.UnmarshalJSON(state[stakingtypes.ModuleName], &staking); err != nil {
		return nil, err
	}
	staking.Validators = validators
	staking.Delegations = delegations
	staking.LastValidatorPowers = lastPowers
	staking.LastTotalPower = math.NewInt(int64(count))
	staking.Params.BondDenom = "atest"
	state[stakingtypes.ModuleName] = cdc.MustMarshalJSON(&staking)

	var bank banktypes.GenesisState
	if err = cdc.UnmarshalJSON(state[banktypes.ModuleName], &bank); err != nil {
		return nil, err
	}
	bank.Balances = []banktypes.Balance{{Address: authtypes.NewModuleAddress(stakingtypes.BondedPoolName).String(), Coins: sdk.NewCoins(sdk.NewCoin("atest", totalBond))}}
	bank.Supply = sdk.NewCoins(sdk.NewCoin("atest", totalBond))
	state[banktypes.ModuleName] = cdc.MustMarshalJSON(&bank)

	var genutil genutiltypes.GenesisState
	if err = cdc.UnmarshalJSON(state[genutiltypes.ModuleName], &genutil); err != nil {
		return nil, err
	}
	genutil.GenTxs = []json.RawMessage{}
	state[genutiltypes.ModuleName] = cdc.MustMarshalJSON(&genutil)

	doc.AppState, err = json.Marshal(state)
	if err != nil {
		return nil, err
	}
	output, err := json.MarshalIndent(SyntheticMultiValidatorTestDocument{AppGenesis: doc.AppGenesis, Profile: doc.Profile, Scope: SyntheticMultiValidatorScope}, "", "  ")
	if err != nil {
		return nil, err
	}
	output = append(output, '\n')
	if err = ValidateSyntheticMultiValidatorTestGenesis(a, output); err != nil {
		return nil, err
	}
	return output, nil
}

// ValidateSyntheticMultiValidatorTestGenesis verifies the deterministic TEST
// profile, exact synthetic public key set, unique operators, equal voting
// power, bonded-pool supply, and empty gentx set without initializing a node.
func ValidateSyntheticMultiValidatorTestGenesis(a *app.App, data []byte) error {
	if a == nil {
		return fmt.Errorf("disposable TEST app required")
	}
	var doc SyntheticMultiValidatorTestDocument
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing genesis data")
	}
	if doc.Scope != SyntheticMultiValidatorScope {
		return fmt.Errorf("synthetic multi-validator TEST scope required")
	}
	expected := chainconfig.TestOnlyDevnetConfig()
	if err := doc.Profile.Validate(); err != nil || doc.Profile.Chain != expected.Chain || doc.Profile.MinimumGasPrice != expected.MinimumGasPrice || doc.Profile.Chain != a.Profile.Chain || doc.Profile.MinimumGasPrice != a.Profile.MinimumGasPrice {
		return fmt.Errorf("TEST chain configuration mismatch")
	}
	if doc.ChainID != expected.Chain.CosmosChainID {
		return fmt.Errorf("Cosmos chain ID mismatch")
	}
	if err := doc.AppGenesis.ValidateAndComplete(); err != nil {
		return err
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(doc.AppState, &state); err != nil {
		return err
	}
	if err := a.SDK.BasicModuleManager.ValidateGenesis(a.SDK.AppCodec(), a.SDK.GetTxConfig(), state); err != nil {
		return fmt.Errorf("module genesis: %w", err)
	}
	cdc := a.SDK.AppCodec()
	var auth authtypes.GenesisState
	var bank banktypes.GenesisState
	var staking stakingtypes.GenesisState
	var genutil genutiltypes.GenesisState
	var evm evmtypes.GenesisState
	if err := cdc.UnmarshalJSON(state[authtypes.ModuleName], &auth); err != nil {
		return fmt.Errorf("decode auth genesis: %w", err)
	}
	if err := cdc.UnmarshalJSON(state[banktypes.ModuleName], &bank); err != nil {
		return fmt.Errorf("decode bank genesis: %w", err)
	}
	if err := cdc.UnmarshalJSON(state[stakingtypes.ModuleName], &staking); err != nil {
		return fmt.Errorf("decode staking genesis: %w", err)
	}
	if err := cdc.UnmarshalJSON(state[genutiltypes.ModuleName], &genutil); err != nil {
		return fmt.Errorf("decode genutil genesis: %w", err)
	}
	if err := cdc.UnmarshalJSON(state[evmtypes.ModuleName], &evm); err != nil {
		return fmt.Errorf("decode EVM genesis: %w", err)
	}
	if err := staking.UnpackInterfaces(cdc); err != nil {
		return err
	}
	count := len(staking.Validators)
	if count < 2 || count > maxSyntheticTestValidators || len(auth.Accounts) != count || len(staking.Delegations) != count || len(staking.LastValidatorPowers) != count || len(genutil.GenTxs) != 0 {
		return fmt.Errorf("expected 2-16 validators, one account/delegation/power per validator, and no gentx")
	}
	accounts, err := authtypes.UnpackAccounts(auth.Accounts)
	if err != nil || len(accounts) != count {
		return fmt.Errorf("invalid TEST validator accounts")
	}
	accountSet := make(map[string]struct{}, count)
	for _, account := range accounts {
		address := account.GetAddress().String()
		if _, duplicate := accountSet[address]; duplicate {
			return fmt.Errorf("duplicate TEST account address")
		}
		accountSet[address] = struct{}{}
	}

	expectedKeys := make(map[string]struct{}, count)
	expectedOperators := make(map[string]int64, count)
	expectedAccounts := make(map[string]struct{}, count)
	for i := 0; i < count; i++ {
		pub := cmted25519.PubKey(syntheticMultiValidatorPublicKey(i))
		operator := sdk.ValAddress(pub.Address()).String()
		expectedKeys[string(pub)] = struct{}{}
		expectedOperators[operator] = 1
		expectedAccounts[sdk.AccAddress(pub.Address()).String()] = struct{}{}
	}
	if len(accountSet) != len(expectedAccounts) {
		return fmt.Errorf("TEST account set does not match synthetic validators")
	}
	for address := range expectedAccounts {
		if _, exists := accountSet[address]; !exists {
			return fmt.Errorf("synthetic validator account missing")
		}
	}
	seenKeys := make(map[string]struct{}, count)
	seenOperators := make(map[string]struct{}, count)
	sharesByOperator := make(map[string]math.LegacyDec, count)
	totalBond := sdkmathZero()
	for _, validator := range staking.Validators {
		pub, ok := validator.ConsensusPubkey.GetCachedValue().(cryptotypes.PubKey)
		if !ok || pub.Type() != "ed25519" {
			return fmt.Errorf("TEST validator requires Ed25519 public key")
		}
		key := string(pub.Bytes())
		if _, expectedKey := expectedKeys[key]; !expectedKey {
			return fmt.Errorf("non-synthetic consensus public key")
		}
		if _, duplicate := seenKeys[key]; duplicate {
			return fmt.Errorf("duplicate validator consensus public key")
		}
		seenKeys[key] = struct{}{}
		operator := sdk.ValAddress(pub.Address()).String()
		if validator.OperatorAddress != operator {
			return fmt.Errorf("validator operator address/public key mismatch")
		}
		if _, duplicate := seenOperators[operator]; duplicate {
			return fmt.Errorf("duplicate validator operator address")
		}
		seenOperators[operator] = struct{}{}
		if validator.Status != stakingtypes.Bonded || validator.Jailed || validator.Tokens.LTE(math.ZeroInt()) || !validator.Tokens.Mod(sdk.DefaultPowerReduction).IsZero() {
			return fmt.Errorf("validator must be bonded with positive integral TEST power")
		}
		power := validator.Tokens.Quo(sdk.DefaultPowerReduction)
		if !power.IsInt64() || power.Int64() != expectedOperators[operator] {
			return fmt.Errorf("validator voting power mismatch")
		}
		if !validator.DelegatorShares.Equal(math.LegacyNewDecFromInt(validator.Tokens)) || validator.MinSelfDelegation.LTE(math.ZeroInt()) {
			return fmt.Errorf("validator self-delegation state mismatch")
		}
		sharesByOperator[operator] = validator.DelegatorShares
		totalBond = totalBond.Add(validator.Tokens)
	}
	if len(seenKeys) != count || len(seenOperators) != count || !staking.LastTotalPower.Equal(math.NewInt(int64(count))) {
		return fmt.Errorf("validator set membership or total power mismatch")
	}
	lastPowerSet := make(map[string]int64, count)
	for _, last := range staking.LastValidatorPowers {
		if _, duplicate := lastPowerSet[last.Address]; duplicate {
			return fmt.Errorf("duplicate last validator power entry")
		}
		lastPowerSet[last.Address] = last.Power
	}
	for operator, power := range expectedOperators {
		if lastPowerSet[operator] != power {
			return fmt.Errorf("last validator power mismatch")
		}
	}
	seenDelegations := make(map[string]struct{}, count)
	delegatedOperators := make(map[string]struct{}, count)
	for _, delegation := range staking.Delegations {
		if _, exists := accountSet[delegation.DelegatorAddress]; !exists {
			return fmt.Errorf("delegation references unknown TEST account")
		}
		shares, exists := sharesByOperator[delegation.ValidatorAddress]
		if !exists || !delegation.Shares.Equal(shares) {
			return fmt.Errorf("delegation validator or shares mismatch")
		}
		delegatorAddress, delegatorErr := sdk.AccAddressFromBech32(delegation.DelegatorAddress)
		validatorAddress, validatorErr := sdk.ValAddressFromBech32(delegation.ValidatorAddress)
		if delegatorErr != nil || validatorErr != nil || !bytes.Equal(delegatorAddress, validatorAddress) {
			return fmt.Errorf("synthetic TEST validator must self-delegate")
		}
		if _, duplicate := delegatedOperators[delegation.ValidatorAddress]; duplicate {
			return fmt.Errorf("duplicate validator self-delegation")
		}
		delegatedOperators[delegation.ValidatorAddress] = struct{}{}
		key := delegation.DelegatorAddress + "/" + delegation.ValidatorAddress
		if _, duplicate := seenDelegations[key]; duplicate {
			return fmt.Errorf("duplicate TEST delegation")
		}
		seenDelegations[key] = struct{}{}
	}
	if staking.Params.BondDenom != "atest" || evm.Params.EvmDenom != "atest" || bank.Supply.String() != sdk.NewCoins(sdk.NewCoin("atest", totalBond)).String() || len(bank.Balances) != 1 || bank.Balances[0].Address != authtypes.NewModuleAddress(stakingtypes.BondedPoolName).String() || !bank.Balances[0].Coins.Equal(sdk.NewCoins(sdk.NewCoin("atest", totalBond))) {
		return fmt.Errorf("TEST chain denom or bonded initial supply mismatch")
	}
	metadataOK := false
	for _, metadata := range bank.DenomMetadata {
		if metadata.Base == "atest" && metadata.Display == "test" && metadata.Symbol == "TEST" && len(metadata.DenomUnits) == 2 && metadata.DenomUnits[0].Denom == "atest" && metadata.DenomUnits[0].Exponent == 0 && metadata.DenomUnits[1].Denom == "test" && metadata.DenomUnits[1].Exponent == 18 {
			metadataOK = true
		}
	}
	if !metadataOK {
		return fmt.Errorf("TEST denomination metadata mismatch")
	}
	return nil
}

func sdkmathZero() math.Int { return math.ZeroInt() }
