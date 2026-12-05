//go:build linux

// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package genesis_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LQC-labs/LQC-Mainnet-Development/app"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
	"github.com/LQC-labs/LQC-Mainnet-Development/genesis"
	"github.com/LQC-labs/LQC-Mainnet-Development/node"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

func TestPublicTestnetBGenesisValidation(t *testing.T) {
	const child = "LQC_TEST_PUBLIC_GENESIS_B"
	if os.Getenv(child) != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPublicTestnetBGenesisValidation$", "-test.v")
		cmd.Env = append(os.Environ(), child+"=1")
		output, err := cmd.CombinedOutput()
		t.Log(string(output))
		if err != nil {
			t.Fatal(err)
		}
		return
	}

	network := chainconfig.NetworkPublicTestnetB
	cfg := chainconfig.RuntimeConfig{Chain: chainconfig.PublicTestnetBChainConfig(), MinimumGasPrice: "1000000000alqctest"}
	ctx, err := app.NewSDKGenesisValidationContext(cfg, network)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Chain.Validate() == nil || cfg.ValidateMainnetGenesis() == nil {
		t.Fatal("offline B profile accepted by an existing runtime or Mainnet boundary")
	}
	doc := sdkGenesisFixture(t, ctx, 18, cfg.Chain.CosmosChainID, 1000, publicBGentxFixtureFee)
	raw, digest := mainnetBytes(t, doc)
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	writeConfig := func(name string, profile chainconfig.RuntimeConfig) string {
		t.Helper()
		data, err := json.Marshal(profile)
		if err != nil {
			t.Fatal(err)
		}
		return write(name, data)
	}
	path := write("synthetic-public-b.json", raw)
	configPath := writeConfig("public-b-profile.json", cfg)
	loaded, err := genesis.LoadSDKGenesisFile(path, cfg, digest, network)
	if err != nil {
		t.Fatal(err)
	}
	report, err := genesis.ValidateSDKGenesisWithContext(ctx, loaded, network)
	if err != nil {
		t.Fatal(err)
	}
	if report.ChainID != "lqc-public-testnet-1" || report.EVMChainID != 917010 ||
		report.NativeDenom != "alqctest" || report.DisplayDenom != "LQCTEST" || report.Decimals != 18 ||
		report.TotalSupply != "10000000000000000000000alqctest" || report.LaunchApproved || len(report.Validators) != 4 {
		t.Fatalf("unexpected public B report: %+v", report)
	}
	for _, validator := range report.Validators {
		if validator.VotingPower != 1000 || validator.SelfDelegation != "1000000000000000000000alqctest" {
			t.Fatalf("unexpected validator stake or power: %+v", validator)
		}
	}

	records := publicBAllocationRecords(t, ctx, doc, report)
	writeAllocation := func(name string, records [][]string) (string, string) {
		t.Helper()
		var raw bytes.Buffer
		writer := csv.NewWriter(&raw)
		writer.Comma = '\t'
		if err := writer.WriteAll(records); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(raw.Bytes())
		return write(name+".tsv", raw.Bytes()), hex.EncodeToString(digest[:])
	}
	allocationPath, allocationDigest := writeAllocation("synthetic-approved-allocation", records)
	allocation, err := genesis.LoadPublicTestnetBAllocation(allocationPath, allocationDigest)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := genesis.ValidatePublicTestnetBWithAllocation(ctx, loaded, allocation)
	if err != nil || bound.GenesisSHA256 != digest || bound.AllocationSHA256 != allocationDigest {
		t.Fatalf("exact allocation match failed: report=%+v err=%v", bound, err)
	}

	checkPublicBValidatorSlots(t, bound, report, records[1:5], digest, allocationDigest)

	// The same Genesis that passes offline validation must be rejected by
	// the existing single-validator runtime before it looks for keys or DBs.
	home := filepath.Join(dir, "public-b-runtime-boundary")
	for _, path := range []string{home, filepath.Join(home, "config"), filepath.Join(home, "data")} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	runtimeGenesis := filepath.Join(home, "config", "genesis.json")
	if err := os.WriteFile(runtimeGenesis, raw, 0600); err != nil {
		t.Fatal(err)
	}
	checkHome := func() {
		t.Helper()
		for _, d := range []string{"config", "data"} {
			entries, err := os.ReadDir(filepath.Join(home, d))
			if err != nil {
				t.Fatal(err)
			}
			if d == "data" && len(entries) != 0 ||
				d == "config" && (len(entries) != 1 || entries[0].Name() != "genesis.json") {
				t.Fatalf("unexpected files in %s after runtime rejection: %v", d, entries)
			}
		}
		preserved, err := os.ReadFile(runtimeGenesis)
		if err != nil || !bytes.Equal(preserved, raw) {
			t.Fatalf("Genesis changed after runtime rejection: %v", err)
		}
	}
	const runtimeBoundaryError = "fixed Devnet chain identity required"
	n, err := node.Open(home)
	if n != nil {
		_ = n.Close()
		t.Fatal("public B Genesis opened in the single-validator TEST runtime")
	}
	if err == nil || !strings.Contains(err.Error(), runtimeBoundaryError) {
		t.Fatalf("unexpected public B runtime preflight result: %v", err)
	}
	checkHome()
	t.Logf("public-b case=devnet-node-open rejected: %v", err)

	binary := os.Getenv("LQC_STEP2_CLI_BINARY")
	if binary == "" {
		return
	}
	startCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(startCtx, binary, "start", "--test-devnet", "--evm-rpc", "--home", home).CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(string(output), runtimeBoundaryError) {
		t.Fatalf("unexpected public B start result: %v\n%s", err, output)
	}
	checkHome()
	t.Logf("public-b case=devnet-cli-start exit=1: %s", output)

	cliHome := t.TempDir()
	homeBefore := mainnetHomeSnapshot(t, cliHome)
	t.Cleanup(func() {
		if !maps.Equal(homeBefore, mainnetHomeSnapshot(t, cliHome)) {
			t.Error("offline Public Testnet B CLI changed its scratch home")
		}
	})
	runWithAllocation := func(label, selector, configPath, genesisPath, hash, allocationPath, allocationHash string, wantCode int, wantMessage string, extraFlags ...string) []byte {
		t.Helper()
		args := []string{"genesis", "validate-sdk", "--network", selector, "--config", configPath, "--genesis", genesisPath}
		if hash != "" {
			args = append(args, "--expected-genesis-sha256", hash)
		}
		if allocationPath != "" {
			args = append(args, "--approved-allocation-tsv", allocationPath)
		}
		if allocationHash != "" {
			args = append(args, "--expected-allocation-sha256", allocationHash)
		}
		cmd := exec.CommandContext(t.Context(), binary, append(args, extraFlags...)...)
		cmd.Env = append(os.Environ(), "HOME="+cliHome, "XDG_CONFIG_HOME="+cliHome)
		output, err := cmd.CombinedOutput()
		code := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		t.Logf("public-b case=%s exit=%d: %s", label, code, output)
		if code != wantCode || !strings.Contains(string(output), wantMessage) {
			t.Fatalf("case %s: unexpected exit or output", label)
		}
		return output
	}

	run := func(label, selector, configPath, genesisPath, hash string, wantCode int, wantMessage string) []byte {
		t.Helper()
		if selector == string(network) {
			return runWithAllocation(label, selector, configPath, genesisPath, hash, allocationPath, allocationDigest, wantCode, wantMessage)
		}
		return runWithAllocation(label, selector, configPath, genesisPath, hash, "", "", wantCode, wantMessage)
	}

	var actual genesis.MainnetReport
	result := run("valid", string(network), configPath, path, digest, 0, "")
	if err := json.Unmarshal(result, &actual); err != nil || actual.GenesisSHA256 != digest ||
		actual.AllocationSHA256 != allocationDigest || actual.TotalSupply != report.TotalSupply || actual.LaunchApproved {
		t.Fatalf("invalid CLI report: %s", result)
	}
	parentLink := filepath.Join(t.TempDir(), "input-parent-link")
	if err := os.Symlink(dir, parentLink); err != nil {
		t.Fatal(err)
	}
	approvedInputs := [3]string{configPath, path, allocationPath}
	for i, name := range []string{"config", "genesis", "allocation"} {
		realPath := approvedInputs[i]
		leafLink := filepath.Join(t.TempDir(), name+"-leaf-link")
		if err := os.Symlink(realPath, leafLink); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			label, input, want string
		}{
			{"leaf", leafLink, "open input file"},
			{"parent", filepath.Join(parentLink, filepath.Base(realPath)), "open input directory"},
		} {
			inputs := approvedInputs
			inputs[i] = tc.input
			runWithAllocation(name+"-"+tc.label+"-symlink", string(network), inputs[0], inputs[1], digest, inputs[2], allocationDigest, 1, tc.want)
		}
	}

	v1, v2 := records[1], records[2]
	slot, account, key := v1[0], v1[2], v1[10]
	checkSlot := func(label string, code int, message, slot, account, key string) []byte {
		t.Helper()
		return runWithAllocation(label, string(network), configPath, path, digest, allocationPath, allocationDigest, code, message,
			"--validator-slot", slot, "--validator-account", account, "--validator-consensus-public-key", key)
	}
	validators := records[1:5]
	for _, row := range validators {
		slot, address, publicKey := row[0], row[2], row[10]
		result := checkSlot("validator-slot-match-"+slot, 0, "", slot, address, publicKey)
		want := genesis.PublicTestnetBValidatorPreflight{
			Slot: slot, AccountAddress: address, ConsensusPublicKey: publicKey,
			GenesisSHA256: digest, AllocationSHA256: allocationDigest,
		}
		var identity genesis.PublicTestnetBValidatorPreflight
		if err := json.Unmarshal(result, &identity); err != nil || identity != want {
			t.Fatalf("invalid CLI preflight report for %s: %s", slot, result)
		}
		for _, other := range validators {
			if other[0] == slot {
				continue
			}
			checkSlot("validator-key-mismatch-"+slot+"-with-"+other[0], 1, "local consensus public key differs", slot, address, other[10])
		}
	}
	checkSlot("validator-slot-mismatch", 1, "account address differs", v2[0], account, key)
	checkSlot("validator-account-mismatch", 1, "account address differs", slot, v2[2], key)
	checkSlot("validator-key-malformed", 1, "32 bytes encoded as lowercase hex", slot, account, "00")
	runWithAllocation("validator-flags-incomplete", string(network), configPath, path, digest, allocationPath, allocationDigest,
		1, "required together", "--validator-slot", slot)
	runWithAllocation("validator-flags-on-mainnet", "mainnet", configPath, path, digest, "", "",
		1, "validator identity flags require --network public-testnet-b", "--validator-slot", slot)

	run("missing-hash", string(network), configPath, path, "", 1, "--expected-genesis-sha256 required")
	run("wrong-hash", string(network), configPath, path, strings.Repeat("0", 64), 1, "Genesis SHA-256 mismatch")
	wrongExternalPrice := cfg
	wrongExternalPrice.MinimumGasPrice = "999999999alqctest"
	run("wrong-external-node-minimum-gas-price", string(network), writeConfig("wrong-node-price-profile.json", wrongExternalPrice), path, digest, 1, "node MinimumGasPrice must be 1000000000alqctest")
	wrongExternalPrefix := cfg
	wrongExternalPrefix.Chain.Bech32Prefix = "lqc"
	run("wrong-external-prefix", string(network), writeConfig("wrong-prefix-profile.json", wrongExternalPrefix), path, digest, 1, "fixed public Testnet B chain profile required")
	runWithAllocation("missing-allocation-input", string(network), configPath, path, digest, "", "", 1, "--approved-allocation-tsv and --expected-allocation-sha256 required")
	runWithAllocation("missing-allocation-path", string(network), configPath, path, digest, "", allocationDigest, 1, "--approved-allocation-tsv and --expected-allocation-sha256 required")
	runWithAllocation("missing-allocation-hash", string(network), configPath, path, digest, allocationPath, "", 1, "--approved-allocation-tsv and --expected-allocation-sha256 required")
	runWithAllocation("wrong-allocation-hash", string(network), configPath, path, digest, allocationPath, strings.Repeat("0", 64), 1, "allocation TSV SHA-256 mismatch")
	invalid := write("invalid-before-hash-check.tsv", []byte("invalid TSV\n"))
	runWithAllocation("allocation-hash-before-parsing", string(network), configPath, path, digest, invalid, allocationDigest, 1, "allocation TSV SHA-256 mismatch")

	mutateAllocation := func(label string, change func([][]string) [][]string, wantMessage string) {
		t.Helper()
		copyRows := make([][]string, len(records))
		for i, row := range records {
			copyRows[i] = append([]string(nil), row...)
		}
		candidatePath, candidateDigest := writeAllocation(label, change(copyRows))
		runWithAllocation(label, string(network), configPath, path, digest, candidatePath, candidateDigest, 1, wantMessage)
	}
	mutateAllocation("approved-address-not-in-genesis", func(rows [][]string) [][]string {
		rows[5][2] = sdk.AccAddress(bytes.Repeat([]byte{110}, 20)).String()
		return rows
	}, "address missing from Genesis")
	mutateAllocation("validator-key-swap", func(rows [][]string) [][]string {
		rows[1][10], rows[2][10] = rows[2][10], rows[1][10]
		return rows
	}, "consensus public key differs")
	mutateAllocation("approved-stake-mismatch", func(rows [][]string) [][]string {
		rows[1][6] = "999000000000000000000"
		return rows
	}, "self-delegation or voting power differs")
	mutateAllocation("approved-power-mismatch", func(rows [][]string) [][]string {
		rows[1][9] = "999"
		return rows
	}, "self-delegation or voting power differs")
	mutateAllocation("duplicate-allocation-address", func(rows [][]string) [][]string {
		rows[5][2] = rows[6][2]
		return rows
	}, "noncanonical or duplicate account address")
	mutateAllocation("duplicate-allocation-key", func(rows [][]string) [][]string {
		rows[2][10] = rows[1][10]
		return rows
	}, "unique lowercase Ed25519 public key")
	mutateAllocation("missing-validator-key", func(rows [][]string) [][]string {
		rows[1][10] = ""
		return rows
	}, "unique lowercase Ed25519 public key")
	mutateAllocation("wrong-allocation-row-count", func(rows [][]string) [][]string {
		return rows[:9]
	}, "exactly nine account rows")

	mainnet := mainnetFixtureProfile()
	mainnetConfig := writeConfig("mainnet-profile.json", mainnet)
	runWithAllocation("allocation-flags-as-mainnet", "mainnet", mainnetConfig, path, digest, allocationPath, allocationDigest, 1, "allocation flags require --network public-testnet-b")
	run("public-config-as-mainnet", "mainnet", configPath, path, digest, 1, "fixed Mainnet chain profile required")
	run("mainnet-config-as-public", string(network), mainnetConfig, path, digest, 1, "fixed public Testnet B chain profile required")
	run("public-document-as-mainnet", "mainnet", mainnetConfig, path, digest, 1, "schema/profile mismatch")
	private := cfg
	private.Chain.NetworkKind = "public-testnet-candidate"
	privateConfig := writeConfig("private-profile.json", private)
	run("private-profile-same-ids", string(network), privateConfig, path, digest, 1, "fixed public Testnet B chain profile required")

	if privatePath := os.Getenv("LQC_EXISTING_PRIVATE_GENESIS"); privatePath != "" {
		privateBytes, err := os.ReadFile(privatePath)
		if err != nil {
			t.Fatal(err)
		}
		existingHash := sha256.Sum256(privateBytes)
		run("existing-private-document", string(network), configPath, privatePath, hex.EncodeToString(existingHash[:]), 1, "unknown field")
	}

	runModified := func(label string, modified genesis.MainnetDocument, wantMessage string) {
		t.Helper()
		raw, digest := mainnetBytes(t, modified)
		run(label, string(network), configPath, write(label+".json", raw), digest, 1, wantMessage)
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(doc.AppState, &state); err != nil {
		t.Fatal(err)
	}
	var staking stakingtypes.GenesisState
	cdc := ctx.AppCodec()
	cdc.MustUnmarshalJSON(state[stakingtypes.ModuleName], &staking)
	staking.Params.MaxValidators = 3
	state[stakingtypes.ModuleName] = cdc.MustMarshalJSON(&staking)
	tooFewSlots := doc
	tooFewSlots.AppState, err = json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	runModified("staking-capacity-three", tooFewSlots, "nonempty gentx set within explicit max_validators required")
	moniker := strings.Repeat("x", stakingtypes.MaxMonikerLength)
	atLimit := sdkGenesisFixtureWithOptions(t, ctx, 18, cfg.Chain.CosmosChainID, 1000, publicBGentxFixtureFee, sdkGenesisFixtureOptions{firstMoniker: moniker})
	atLimitRaw, atLimitHash := mainnetBytes(t, atLimit)
	run("validator-moniker-at-limit", string(network), configPath, write("validator-moniker-at-limit.json", atLimitRaw), atLimitHash, 0, "")
	overLimit := sdkGenesisFixtureWithOptions(t, ctx, 18, cfg.Chain.CosmosChainID, 1000, publicBGentxFixtureFee, sdkGenesisFixtureOptions{firstMoniker: moniker + "x"})
	runModified("validator-moniker-over-limit", overLimit, "invalid moniker length")
	const character = "가"
	memoLimit := int(authtypes.DefaultMaxMemoCharacters)
	memo := strings.Repeat(character, memoLimit/len(character)) + strings.Repeat("x", memoLimit%len(character))
	memoAtLimit := sdkGenesisFixtureWithOptions(t, ctx, 18, cfg.Chain.CosmosChainID, 1000, publicBGentxFixtureFee, sdkGenesisFixtureOptions{firstMemo: memo})
	memoRaw, memoHash := mainnetBytes(t, memoAtLimit)
	run("gentx-utf8-memo-at-limit", string(network), configPath, write("gentx-utf8-memo-at-limit.json", memoRaw), memoHash, 0, "")
	memoOverLimit := sdkGenesisFixtureWithOptions(t, ctx, 18, cfg.Chain.CosmosChainID, 1000, publicBGentxFixtureFee, sdkGenesisFixtureOptions{firstMemo: memo + "x"})
	runModified("gentx-utf8-memo-over-limit", memoOverLimit, "got 257 bytes, maximum 256")
	// A valid consensus key type is not sufficient if it excludes the
	// Ed25519 keys in the signed registration transactions.
	badKeyType := doc
	consensus := *doc.Consensus
	params := *consensus.Params
	params.Validator.PubKeyTypes = []string{"secp256k1"}
	consensus.Params = &params
	badKeyType.Consensus = &consensus
	runModified("consensus-key-type-excludes-ed25519", badKeyType, "consensus key type not allowed by parameters")
	consensus.Validators = nil
	runModified("gentx-only-key-type-excludes-ed25519", badKeyType, "consensus key type not allowed by parameters")
	for _, tc := range []struct {
		label string
		fee   int64
	}{
		{"gentx-fee-missing", 0},
		{"gentx-fee-below-minimum", publicBGentxFixtureFee - 1},
		{"gentx-fee-above-budget", 1_000_000_000_000_000_001},
	} {
		runModified(tc.label, sdkGenesisFixture(t, ctx, 18, cfg.Chain.CosmosChainID, 1000, tc.fee),
			"gentx fee must meet the global minimum and fit the validator fee budget")
	}
	wrongGenesisPrice := doc
	wrongGenesisPrice.Profile.MinimumGasPrice = "999999999alqctest"
	runModified("wrong-genesis-node-minimum-gas-price", wrongGenesisPrice, "schema/profile mismatch")
	wrongGenesisPrefix := doc
	wrongGenesisPrefix.Profile.Chain.Bech32Prefix = "lqc"
	runModified("wrong-genesis-prefix", wrongGenesisPrefix, "schema/profile mismatch")

	wrongInitialHeight := doc
	wrongInitialHeight.InitialHeight = 2
	runModified("wrong-initial-height", wrongInitialHeight, "initial height 1")

	for _, missing := range []struct {
		path []string
		want string
	}{
		{[]string{"genesis_time"}, "explicit time, initial height 1 and empty app hash required"},
		{[]string{"initial_height"}, "explicit time, initial height 1 and empty app hash required"},
		{[]string{"consensus"}, "explicit consensus parameters required"},
		{[]string{"consensus", "params"}, "explicit consensus parameters required"},
	} {
		label := "missing-" + strings.Join(missing.path, "-")
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatal(err)
		}
		if len(missing.path) == 1 {
			delete(envelope, missing.path[0])
		} else {
			var nested map[string]json.RawMessage
			parent := missing.path[0]
			if err := json.Unmarshal(envelope[parent], &nested); err != nil {
				t.Fatal(err)
			}
			delete(nested, missing.path[1])
			encoded, err := json.Marshal(nested)
			if err != nil {
				t.Fatal(err)
			}
			envelope[parent] = encoded
		}
		modified, err := json.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(modified)
		file := write(label+".json", modified)
		run(label, string(network), configPath, file, hex.EncodeToString(digest[:]), 1, missing.want)
		after, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(after, modified) {
			t.Fatalf("Genesis was not preserved after %s: %v", label, err)
		}
	}

	changeFeeMarket := func(param string, value json.RawMessage) genesis.MainnetDocument {
		t.Helper()
		var modules map[string]json.RawMessage
		if err := json.Unmarshal(doc.AppState, &modules); err != nil {
			t.Fatal(err)
		}
		var market map[string]json.RawMessage
		if err := json.Unmarshal(modules["feemarket"], &market); err != nil {
			t.Fatal(err)
		}
		var params map[string]json.RawMessage
		if err := json.Unmarshal(market["params"], &params); err != nil {
			t.Fatal(err)
		}
		marshal := func(v any) json.RawMessage {
			t.Helper()
			raw, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		if value == nil {
			delete(params, param)
		} else {
			params[param] = value
		}
		market["params"] = marshal(params)
		modules["feemarket"] = marshal(market)
		changed := doc
		changed.AppState = marshal(modules)
		return changed
	}
	runModified("wrong-feemarket-no-base-fee", changeFeeMarket("no_base_fee", json.RawMessage(`true`)), "feemarket.params.no_base_fee must be explicitly false")
	runModified("missing-feemarket-no-base-fee", changeFeeMarket("no_base_fee", nil), "feemarket.params.no_base_fee must be explicitly false")
	runModified("wrong-feemarket-enable-height", changeFeeMarket("enable_height", json.RawMessage(`"2"`)), "feemarket.params.enable_height must be 1")
	runModified("missing-feemarket-enable-height", changeFeeMarket("enable_height", nil), "feemarket.params.enable_height must be 1")
	runModified("wrong-feemarket-min-gas-price", changeFeeMarket("min_gas_price", json.RawMessage(`"999999999"`)), "feemarket.params.min_gas_price must be 1000000000")
	runModified("wrong-evm-initial-base-fee", changeFeeMarket("base_fee", json.RawMessage(`"1000000001"`)), "feemarket.params.base_fee must be 1000000000")
	runModified("missing-feemarket-min-gas-price", changeFeeMarket("min_gas_price", nil), "feemarket.params.min_gas_price must be 1000000000")
	runModified("missing-evm-initial-base-fee", changeFeeMarket("base_fee", nil), "feemarket.params.base_fee must be 1000000000")

	mainnetDocument := doc
	mainnetDocument.Profile = mainnet
	mainnetDocument.ChainID = mainnet.Chain.CosmosChainID
	runModified("mainnet-envelope-as-public", mainnetDocument, "schema/profile mismatch")
	wrongChain := doc
	wrongChain.ChainID = "lqc-1"
	runModified("wrong-cosmos-id", wrongChain, "chain/application identity mismatch")
	wrongEVM := doc
	wrongEVM.Profile.Chain.EVMChainID = 768167
	runModified("wrong-evm-id", wrongEVM, "schema/profile mismatch")
	runModified("wrong-signed-stake", sdkGenesisFixture(t, ctx, 18, cfg.Chain.CosmosChainID, 999, publicBGentxFixtureFee), "requires 1000 LQCTEST self-delegation")
	runModified("wrong-decimals", sdkGenesisFixture(t, ctx, 6, cfg.Chain.CosmosChainID, 1000, publicBGentxFixtureFee), "requires LQCTEST display and symbol with 18 decimals")

	mutateBank := func(update func(*banktypes.GenesisState)) genesis.MainnetDocument {
		t.Helper()
		var state map[string]json.RawMessage
		if err := json.Unmarshal(doc.AppState, &state); err != nil {
			t.Fatal(err)
		}
		var bank banktypes.GenesisState
		ctx.AppCodec().MustUnmarshalJSON(state[banktypes.ModuleName], &bank)
		update(&bank)
		state[banktypes.ModuleName] = ctx.AppCodec().MustMarshalJSON(&bank)
		changed := doc
		changed.AppState, err = json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	runModified("address-balance-swap", mutateBank(func(bank *banktypes.GenesisState) {
		bank.Balances[4].Coins, bank.Balances[8].Coins = bank.Balances[8].Coins, bank.Balances[4].Coins
	}), "balance differs from approved allocation slot")
	denom := cfg.Chain.NativeDenom
	addUnit := sdk.NewCoin(denom, sdk.DefaultPowerReduction)
	runModified("wrong-approved-supply", mutateBank(func(bank *banktypes.GenesisState) {
		bank.Balances[8].Coins = bank.Balances[8].Coins.Add(addUnit)
		bank.Supply = bank.Supply.Add(addUnit)
	}), "initial supply must be 10000")
	runModified("wrong-validator-allocation", mutateBank(func(bank *banktypes.GenesisState) {
		bank.Balances[0].Coins = bank.Balances[0].Coins.Add(addUnit)
		bank.Balances[8].Coins = bank.Balances[8].Coins.Sub(addUnit)
	}), "validator account must have 1001")
	runModified("wrong-test-reserve-allocation", mutateBank(func(bank *banktypes.GenesisState) {
		bank.Balances[4].Coins = bank.Balances[4].Coins.Add(addUnit)
		bank.Balances[8].Coins = bank.Balances[8].Coins.Sub(addUnit)
	}), "unrecognized test or reserve allocation")
	runModified("wrong-display", mutateBank(func(bank *banktypes.GenesisState) {
		bank.DenomMetadata[0].Symbol = "LQC"
	}), "requires LQCTEST display and symbol")
}

func checkPublicBValidatorSlots(t *testing.T, validated, economicOnly *genesis.MainnetReport, validators [][]string, genesisHash, allocationHash string) {
	t.Helper()
	keys := make([]cmted25519.PubKey, len(validators))
	for i, row := range validators {
		rawKey, err := hex.DecodeString(row[10])
		if err != nil {
			t.Fatal(err)
		}
		keys[i] = cmted25519.PubKey(rawKey)
		result, err := genesis.CheckPublicTestnetBValidatorSlot(validated, row[0], row[2], keys[i])
		want := genesis.PublicTestnetBValidatorPreflight{
			Slot: row[0], AccountAddress: row[2], ConsensusPublicKey: row[10],
			GenesisSHA256: genesisHash, AllocationSHA256: allocationHash,
		}
		if err != nil || result == nil || *result != want {
			t.Fatalf("preflight %s: report=%+v err=%v", row[0], result, err)
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("validator-preflight case=match-%s result=%s", row[0], data)
	}

	reject := func(label string, report *genesis.MainnetReport, slot, address string, key cmted25519.PubKey, message string) {
		t.Helper()
		result, err := genesis.CheckPublicTestnetBValidatorSlot(report, slot, address, key)
		if result != nil || err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("preflight %s: report=%+v err=%v", label, result, err)
		}
		t.Logf("validator-preflight case=%s rejected: %s", label, err)
	}
	v1, v2 := validators[0], validators[1]
	reject("unknown-slot", validated, "V5", v1[2], keys[0], "invalid public Testnet B validator slot")
	reject("non-validator-slot", validated, "T1", v1[2], keys[0], "invalid public Testnet B validator slot")
	reject("different-validator-slot", validated, "V2", v1[2], keys[0], "account address differs")
	reject("account-mismatch", validated, "V1", v2[2], keys[0], "account address differs")
	reject("key-mismatch", validated, "V1", v1[2], keys[1], "local consensus public key differs")
	reject("malformed-key", validated, "V1", v1[2], keys[0][:31], "local consensus public key differs")
	reject("missing-report", nil, "V1", v1[2], keys[0], "validated public Testnet B Genesis and allocation required")
	reject("economic-only-report", economicOnly, "V1", v1[2], keys[0], "validated public Testnet B Genesis and allocation required")

	var decoded genesis.MainnetReport
	raw, err := json.Marshal(validated)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	reject("json-display-report", &decoded, "V1", v1[2], keys[0], "validated public Testnet B Genesis and allocation required")

	displayCopy := *validated
	displayCopy.GenesisSHA256 = strings.Repeat("0", 64)
	displayCopy.AllocationSHA256 = strings.Repeat("0", 64)
	displayCopy.Validators = nil
	result, err := genesis.CheckPublicTestnetBValidatorSlot(&displayCopy, "V1", v1[2], keys[0])
	if err != nil || result == nil || result.GenesisSHA256 != genesisHash || result.AllocationSHA256 != allocationHash {
		t.Fatalf("preflight used untrusted display fields: report=%+v err=%v", result, err)
	}
	t.Log("validator-preflight case=verified-input-hashes retained")
}

func publicBAllocationRecords(t *testing.T, ctx *app.GenesisValidationContext, doc genesis.MainnetDocument, report *genesis.MainnetReport) [][]string {
	t.Helper()
	records := [][]string{{
		"slot", "role", "public_account_address", "address_status", "address_evidence",
		"initial_balance_alqctest", "self_delegation_alqctest_included", "fee_budget_alqctest_included",
		"transfer_liquidity_alqctest_included", "initial_voting_power", "validator_consensus_public_key",
		"consensus_public_key_status", "amount_source",
	}}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(doc.AppState, &state); err != nil {
		t.Fatal(err)
	}
	var bank banktypes.GenesisState
	ctx.AppCodec().MustUnmarshalJSON(state[banktypes.ModuleName], &bank)
	for i, balance := range bank.Balances {
		amount := balance.Coins[0].Amount.String()
		switch {
		case i < 4:
			v := report.Validators[i]
			if v.AccountAddress != balance.Address {
				t.Fatal("fixture validator ordering changed")
			}
			records = append(records, []string{fmt.Sprintf("V%d", i+1), "검증자 운영 계정", balance.Address, "합성 확인", "fixture", amount,
				"1000000000000000000000", "1000000000000000000", "0", "1000", v.ConsensusPublicKey, "합성 확인", "fixture"})
		case i < 8:
			records = append(records, []string{fmt.Sprintf("T%d", i-3), "시험 계정", balance.Address, "합성 확인", "fixture", amount,
				"0", "10000000000000000000", "990000000000000000000", "", "", "해당 없음", "fixture"})
		default:
			records = append(records, []string{"준비금 1", "격리 준비금", balance.Address, "합성 확인", "fixture", amount,
				"0", "0", "0", "", "", "해당 없음", "fixture"})
		}
	}
	return records
}
