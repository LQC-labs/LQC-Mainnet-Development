// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"strings"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
)

// These are input resource limits and a format version, not network parameters.
const MaxMainnetGenesisBytes = 16 << 20
const MaxMainnetConfigBytes = 1 << 20
const MainnetGenesisSchemaVersion = 1

// MainnetDocument is the versioned offline SDK envelope, distinct from the
// Devnet and private Testnet formats. The selected network fixes its profile.
type MainnetDocument struct {
	genutiltypes.AppGenesis
	SchemaVersion uint32                    `json:"lqc_schema_version"`
	Profile       chainconfig.RuntimeConfig `json:"lqc_profile"`
}

// LoadedMainnet owns a hash-checked immutable input snapshot. Its constructors
// require an independent expected hash; they never approve or generate one.
type LoadedMainnet struct {
	raw      []byte
	document MainnetDocument
	digest   string
}

func (g *LoadedMainnet) SHA256() string                     { return g.digest }
func (g *LoadedMainnet) Bytes() []byte                      { return bytes.Clone(g.raw) }
func (g *LoadedMainnet) Profile() chainconfig.RuntimeConfig { return g.document.Profile }

type MainnetValidator struct {
	AccountAddress     string `json:"account_address"`
	ConsensusPublicKey string `json:"consensus_public_key"`
	SelfDelegation     string `json:"self_delegation"`
	VotingPower        int64  `json:"voting_power"`
}

// MainnetReport records offline input validation only, never launch approval.
type MainnetReport struct {
	GenesisSHA256    string             `json:"genesis_sha256"`
	AllocationSHA256 string             `json:"allocation_sha256,omitempty"`
	ChainID          string             `json:"chain_id"`
	EVMChainID       uint64             `json:"evm_chain_id"`
	NativeDenom      string             `json:"native_denom"`
	DisplayDenom     string             `json:"display_denom"`
	Decimals         uint32             `json:"decimals"`
	TotalSupply      string             `json:"total_supply"`
	Validators       []MainnetValidator `json:"validators"`
	LaunchApproved   bool               `json:"launch_approved"`
}

// DecodeMainnetConfig rejects incomplete profiles without filling defaults.
func DecodeMainnetConfig(raw []byte) (chainconfig.RuntimeConfig, error) {
	return DecodeSDKGenesisConfig(raw, chainconfig.NetworkMainnet)
}

func DecodeSDKGenesisConfig(raw []byte, network chainconfig.NetworkKind) (chainconfig.RuntimeConfig, error) {
	var cfg chainconfig.RuntimeConfig
	if len(raw) > MaxMainnetConfigBytes {
		return cfg, fmt.Errorf("runtime config exceeds size limit")
	}
	if err := decodeMainnetJSON(raw, &cfg); err != nil {
		return cfg, err
	}
	if err := cfg.ValidateSDKGenesis(network); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func LoadMainnet(reader io.Reader, cfg chainconfig.RuntimeConfig, expectedSHA256 string) (*LoadedMainnet, error) {
	return loadSDKGenesis(reader, cfg, expectedSHA256, chainconfig.NetworkMainnet)
}

func loadSDKGenesis(reader io.Reader, cfg chainconfig.RuntimeConfig, expectedSHA256 string, network chainconfig.NetworkKind) (*LoadedMainnet, error) {
	if reader == nil {
		return nil, fmt.Errorf("Genesis reader required")
	}
	if err := cfg.ValidateSDKGenesis(network); err != nil {
		return nil, err
	}
	h, err := hex.DecodeString(expectedSHA256)
	if err != nil || len(h) != sha256.Size || hex.EncodeToString(h) != expectedSHA256 {
		return nil, fmt.Errorf("explicit lowercase Genesis SHA-256 required")
	}
	raw, err := io.ReadAll(io.LimitReader(reader, MaxMainnetGenesisBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read Genesis: %w", err)
	}
	if len(raw) > MaxMainnetGenesisBytes {
		return nil, fmt.Errorf("Genesis exceeds size limit")
	}
	digest := sha256.Sum256(raw)
	if !bytes.Equal(digest[:], h) {
		return nil, fmt.Errorf("Genesis SHA-256 mismatch")
	}
	var document MainnetDocument
	if err := decodeMainnetJSON(raw, &document); err != nil {
		return nil, err
	}
	if document.SchemaVersion != MainnetGenesisSchemaVersion || document.Profile != cfg {
		return nil, fmt.Errorf("Genesis schema/profile mismatch")
	}
	if document.ChainID != cfg.Chain.CosmosChainID || len(document.ChainID) > genutiltypes.MaxChainIDLen || document.AppName != app.Name || document.AppVersion != app.Version {
		return nil, fmt.Errorf("Genesis chain/application identity mismatch")
	}
	if network == chainconfig.NetworkMainnet {
		if document.InitialHeight != 1 || document.GenesisTime.IsZero() || len(document.AppHash) != 0 {
			return nil, fmt.Errorf("explicit time, initial height 1 and empty app hash required")
		}
	} else if document.InitialHeight < 1 || document.GenesisTime.IsZero() || len(document.AppHash) != 0 {
		return nil, fmt.Errorf("explicit time, positive initial height and empty app hash required")
	}
	if document.Consensus == nil || document.Consensus.Params == nil {
		return nil, fmt.Errorf("explicit consensus parameters required")
	}
	if err := document.Consensus.Params.ValidateBasic(); err != nil {
		return nil, fmt.Errorf("consensus parameters: %w", err)
	}
	// ConsensusGenesis has a custom decoder. Check its keys separately rather
	// than silently accepting fields ignored by that upstream decoder.
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if err := checkMainnetJSONFields(envelope["consensus"], reflect.TypeOf(genutiltypes.ConsensusGenesis{})); err != nil {
		return nil, err
	}
	// Never call ValidateAndComplete: it can insert a time/height/parameters.
	return &LoadedMainnet{raw: raw, document: document, digest: expectedSHA256}, nil
}

// MainnetInputReport confirms only hash-bound envelope/schema checks.
// It does NOT validate SDK modules, allocations, gentx signatures, or launch readiness.
type MainnetInputReport struct {
	GenesisSHA256     string `json:"genesis_sha256"`
	ChainID           string `json:"chain_id"`
	EVMChainID        uint64 `json:"evm_chain_id"`
	InputValidated    bool   `json:"input_validated"`
	SemanticValidated bool   `json:"semantic_validated"`
	LaunchApproved    bool   `json:"launch_approved"`
}

// ValidateMainnetInput is safe without constructing an app or opening a DB.
// A successful result must never be treated as full ValidateMainnet approval.
func ValidateMainnetInput(g *LoadedMainnet) (*MainnetInputReport, error) {
	return validateSDKGenesisInput(g, chainconfig.NetworkMainnet)
}

func validateSDKGenesisInput(g *LoadedMainnet, network chainconfig.NetworkKind) (*MainnetInputReport, error) {
	if g == nil || len(g.raw) == 0 || g.document.Profile.Chain.NetworkKind != network {
		return nil, fmt.Errorf("hash-bound %s input required", network)
	}
	// Re-parse the hash-bound bytes rather than trusting the cached document.
	// This prevents stale or mutated in-memory fields from producing a positive
	// validation report for a different Genesis payload.
	reloaded, err := loadSDKGenesis(bytes.NewReader(g.raw), g.document.Profile, g.digest, network)
	if err != nil {
		return nil, fmt.Errorf("revalidate mainnet input: %w", err)
	}
	if !reflect.DeepEqual(reloaded.document, g.document) {
		return nil, fmt.Errorf("cached Genesis document differs from hash-bound input")
	}
	return &MainnetInputReport{
		GenesisSHA256: reloaded.digest, ChainID: reloaded.document.ChainID,
		EVMChainID:     reloaded.document.Profile.Chain.EVMChainID,
		InputValidated: true, SemanticValidated: false, LaunchApproved: false,
	}, nil
}

func LoadMainnetFile(path string, cfg chainconfig.RuntimeConfig, expectedSHA256 string) (*LoadedMainnet, error) {
	return LoadSDKGenesisFile(path, cfg, expectedSHA256, chainconfig.NetworkMainnet)
}

func LoadSDKGenesisFile(path string, cfg chainconfig.RuntimeConfig, expectedSHA256 string, network chainconfig.NetworkKind) (*LoadedMainnet, error) {
	raw, err := ReadMainnetInputFile(path, MaxMainnetGenesisBytes)
	if err != nil {
		return nil, err
	}
	return loadSDKGenesis(bytes.NewReader(raw), cfg, expectedSHA256, network)
}

// ValidateMainnetModuleEnvelope checks the hash-bound module JSON without
// constructing an application. It is a structural check only: it does not
// validate module schemas, allocations, validator signatures, or launch safety.
func ValidateMainnetModuleEnvelope(g *LoadedMainnet) error {
	if _, err := ValidateMainnetInput(g); err != nil {
		return fmt.Errorf("mainnet module envelope input: %w", err)
	}
	return validateMainnetModuleEnvelopeJSON(g.document.AppState)
}

func validateMainnetModuleEnvelopeJSON(raw []byte) error {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("explicit module Genesis object required")
	}
	var state map[string]json.RawMessage
	if err := decodeMainnetJSON(raw, &state); err != nil {
		return fmt.Errorf("module Genesis JSON: %w", err)
	}
	if len(state) == 0 {
		return fmt.Errorf("nonempty module Genesis required")
	}
	for name, value := range state {
		if name == "" || len(bytes.TrimSpace(value)) == 0 || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("invalid module Genesis entry %q", name)
		}
		var object map[string]json.RawMessage
		if err := decodeMainnetJSON(value, &object); err != nil || object == nil {
			return fmt.Errorf("module %q requires a JSON object: %v", name, err)
		}
	}
	return nil
}

// ValidateMainnetBankSupply checks the offline bank balance/supply arithmetic.
// It is not a replacement for the SDK bank module's semantic validation.
func ValidateMainnetBankSupply(g *LoadedMainnet) error {
	if err := ValidateMainnetModuleEnvelope(g); err != nil {
		return err
	}
	return validateSDKBankSupply(g)
}

func validateSDKBankSupply(g *LoadedMainnet) error {
	var state map[string]json.RawMessage
	if err := decodeMainnetJSON(g.document.AppState, &state); err != nil {
		return err
	}
	raw, ok := state["bank"]
	if !ok {
		return fmt.Errorf("bank Genesis module required")
	}
	return validateMainnetNativeBankSupplyJSON(raw, g.document.Profile.Chain.NativeDenom)
}

// validateMainnetBankSupplyJSON is pure and does not construct a node or app.
func validateMainnetBankSupplyJSON(raw []byte) error {
	var bank struct {
		Balances []struct {
			Address string `json:"address"`
			Coins   []struct {
				Denom  string `json:"denom"`
				Amount string `json:"amount"`
			} `json:"coins"`
		} `json:"balances"`
		Supply []struct {
			Denom  string `json:"denom"`
			Amount string `json:"amount"`
		} `json:"supply"`
	}
	// Preserve the SDK bank module's additional fields while requiring unique
	// JSON keys and an explicit bank object. A strict decode into the limited
	// arithmetic projection would incorrectly reject valid SDK bank fields.
	var bankFields map[string]json.RawMessage
	if err := decodeMainnetJSON(raw, &bankFields); err != nil {
		return fmt.Errorf("bank Genesis: %w", err)
	}
	if bankFields == nil {
		return fmt.Errorf("bank Genesis object required")
	}
	if _, ok := bankFields["balances"]; !ok {
		return fmt.Errorf("explicit bank balances required")
	}
	if _, ok := bankFields["supply"]; !ok {
		return fmt.Errorf("explicit bank supply required")
	}
	if err := json.Unmarshal(raw, &bank); err != nil {
		return fmt.Errorf("bank Genesis: %w", err)
	}
	if bank.Balances == nil || bank.Supply == nil {
		return fmt.Errorf("explicit bank balances and supply required")
	}
	totals := map[string]*big.Int{}
	addresses := map[string]bool{}
	for _, account := range bank.Balances {
		if account.Address == "" || addresses[account.Address] {
			return fmt.Errorf("missing or duplicate bank account")
		}
		addresses[account.Address] = true
		if account.Coins == nil {
			return fmt.Errorf("explicit bank account coins required")
		}
		seen := map[string]bool{}
		for _, coin := range account.Coins {
			if seen[coin.Denom] {
				return fmt.Errorf("duplicate bank balance denomination")
			}
			seen[coin.Denom] = true
			amount, err := parseMainnetBankAmount(coin.Denom, coin.Amount)
			if err != nil {
				return err
			}
			if totals[coin.Denom] == nil {
				totals[coin.Denom] = new(big.Int)
			}
			totals[coin.Denom].Add(totals[coin.Denom], amount)
		}
	}
	supplied := map[string]*big.Int{}
	for _, coin := range bank.Supply {
		if _, exists := supplied[coin.Denom]; exists {
			return fmt.Errorf("duplicate bank supply denomination")
		}
		amount, err := parseMainnetBankAmount(coin.Denom, coin.Amount)
		if err != nil {
			return err
		}
		supplied[coin.Denom] = amount
	}
	for denom, total := range totals {
		if supplied[denom] == nil || total.Cmp(supplied[denom]) != 0 {
			return fmt.Errorf("bank supply mismatch for %s", denom)
		}
	}
	for denom := range supplied {
		if totals[denom] == nil {
			return fmt.Errorf("bank supply without balances for %s", denom)
		}
	}
	return nil
}

// validateMainnetNativeBankSupplyJSON adds the new-chain native-only policy to
// the generic arithmetic boundary. SDK decoding and account ownership checks
// remain mandatory in validateMainnetState.
func validateMainnetNativeBankSupplyJSON(raw []byte, nativeDenom string) error {
	if err := validateMainnetBankSupplyJSON(raw); err != nil {
		return err
	}
	if nativeDenom == "" {
		return fmt.Errorf("native bank denomination required")
	}
	var bank struct {
		Balances []struct {
			Coins []struct {
				Denom string `json:"denom"`
			} `json:"coins"`
		} `json:"balances"`
		Supply []struct {
			Denom string `json:"denom"`
		} `json:"supply"`
	}
	if err := json.Unmarshal(raw, &bank); err != nil {
		return fmt.Errorf("bank native denomination: %w", err)
	}
	if len(bank.Supply) != 1 || bank.Supply[0].Denom != nativeDenom {
		return fmt.Errorf("exactly one native bank supply denomination required")
	}
	for _, account := range bank.Balances {
		if len(account.Coins) != 1 || account.Coins[0].Denom != nativeDenom {
			return fmt.Errorf("exactly one native bank balance per account required")
		}
	}
	return nil
}

func parseMainnetBankAmount(denom, amount string) (*big.Int, error) {
	if denom == "" || amount == "" {
		return nil, fmt.Errorf("empty bank denom or amount")
	}
	for _, digit := range amount {
		if digit < '0' || digit > '9' {
			return nil, fmt.Errorf("nondecimal bank amount")
		}
	}
	value, ok := new(big.Int).SetString(amount, 10)
	if !ok || value.Sign() <= 0 {
		return nil, fmt.Errorf("invalid bank amount")
	}
	return value, nil
}

// validateMainnetModuleSet compares a supplied Genesis module set against
// the application-derived module defaults. It is pure and safe to test without
// starting an application. The caller remains responsible for obtaining the
// expected defaults from a trusted, version-pinned application.
func validateMainnetModuleSet(state, expected map[string]json.RawMessage) error {
	if len(expected) == 0 {
		return fmt.Errorf("trusted module defaults required")
	}
	if len(state) != len(expected) {
		return fmt.Errorf("unexpected or missing Genesis modules")
	}
	for name, defaults := range expected {
		raw, ok := state[name]
		if !ok || len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("missing Genesis module %s", name)
		}
		var template, supplied map[string]json.RawMessage
		if err := decodeMainnetJSON(defaults, &template); err != nil || template == nil {
			return fmt.Errorf("invalid trusted module defaults %s: %v", name, err)
		}
		if err := decodeMainnetJSON(raw, &supplied); err != nil || supplied == nil {
			return fmt.Errorf("invalid Genesis module %s: %v", name, err)
		}
		if _, hasParams := template["params"]; hasParams {
			params, ok := supplied["params"]
			if !ok || len(bytes.TrimSpace(params)) == 0 || bytes.Equal(bytes.TrimSpace(params), []byte("null")) {
				return fmt.Errorf("explicit %s params required", name)
			}
			// A module that declares object-shaped params must not accept a
			// scalar or array in place of the parameter object. SDK semantic
			// validation remains mandatory after this structural boundary.
			var expectedParams map[string]json.RawMessage
			if err := decodeMainnetJSON(template["params"], &expectedParams); err != nil || expectedParams == nil {
				return fmt.Errorf("invalid trusted %s params template: %v", name, err)
			}
			var suppliedParams map[string]json.RawMessage
			if err := decodeMainnetJSON(params, &suppliedParams); err != nil || suppliedParams == nil {
				return fmt.Errorf("invalid %s params object: %v", name, err)
			}
		}
	}
	return nil
}

func decodeMainnetJSON(raw []byte, dst interface{}) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := uniqueMainnetJSON(dec, 0); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	dec = json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.Decode(new(interface{})) != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	return nil
}

func uniqueMainnetJSON(dec *json.Decoder, depth int) error {
	if depth > 64 {
		return fmt.Errorf("JSON nesting exceeds limit")
	}
	token, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' && delim != '[' {
		return fmt.Errorf("invalid JSON delimiter")
	}
	seen := map[string]bool{}
	for dec.More() {
		if delim == '{' {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[strings.ToLower(name)] {
				return fmt.Errorf("duplicate or invalid JSON object key")
			}
			seen[strings.ToLower(name)] = true
		}
		if err := uniqueMainnetJSON(dec, depth+1); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

// Check field names without replacing Comet's string-number JSON semantics.
func checkMainnetJSONFields(raw []byte, typ reflect.Type) error {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() == reflect.Slice {
		// Comet HexBytes are JSON strings, not arrays. Its decoder validates them.
		if typ.Elem().Kind() == reflect.Uint8 {
			return nil
		}
		var array []json.RawMessage
		if err := json.Unmarshal(raw, &array); err != nil {
			return err
		}
		for _, value := range array {
			if err := checkMainnetJSONFields(value, typ.Elem()); err != nil {
				return err
			}
		}
		return nil
	}
	if typ.Kind() != reflect.Struct || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	fields := map[string]reflect.Type{}
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		fields[name] = field.Type
	}
	for name, value := range object {
		fieldType, ok := fields[name]
		if !ok {
			return fmt.Errorf("unknown consensus field %q", name)
		}
		if err := checkMainnetJSONFields(value, fieldType); err != nil {
			return err
		}
	}
	return nil
}
