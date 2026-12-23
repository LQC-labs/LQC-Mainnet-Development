// Copyright 2026 MMXlabs & LQC LLC
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestNativeAssetCanonicalProfiles(t *testing.T) {
	test, err := NativeAssetForChain(TestOnlyDevnetConfig().Chain)
	if err != nil || test != (NativeAssetProfile{"atest", "test", 18, "TEST", "LQC Devnet Test", "LQC isolated test Devnet native token"}) {
		t.Fatalf("unexpected TEST profile: %+v, %v", test, err)
	}
	main, err := NativeAssetForChain(MainnetChainConfig())
	if err != nil || main != (NativeAssetProfile{"alqc", "LQC", 18, "LQC", "LQC", "LQC native token"}) {
		t.Fatalf("unexpected development Mainnet profile: %+v, %v", main, err)
	}
	// Compare the pinned config documents rather than a second implementation.
	var testRegistry struct {
		Base           string `json:"baseDenom"`
		Display        string `json:"displayDenom"`
		Decimals       uint32 `json:"decimals"`
		NativeCurrency struct {
			Name, Symbol string
			Decimals     uint32
		} `json:"nativeCurrency"`
	}
	raw, err := os.ReadFile("../../config/flow/lqc-devnet.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &testRegistry); err != nil {
		t.Fatal(err)
	}
	if test.BaseDenom != testRegistry.Base || test.DisplayDenom != testRegistry.Display ||
		test.Decimals != testRegistry.Decimals || test.Symbol != testRegistry.NativeCurrency.Symbol ||
		test.Name != testRegistry.NativeCurrency.Name || test.Decimals != testRegistry.NativeCurrency.Decimals {
		t.Fatal("TEST registry differs")
	}
	var mainRegistry struct {
		Mainnet struct {
			Base     string `json:"nativeDenom"`
			Display  string `json:"displayDenom"`
			Decimals uint32 `json:"decimals"`
		} `json:"lqcMainnet"`
	}
	raw, err = os.ReadFile("../../config/networks.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &mainRegistry); err != nil {
		t.Fatal(err)
	}
	if main.BaseDenom != mainRegistry.Mainnet.Base || main.DisplayDenom != mainRegistry.Mainnet.Display ||
		main.Decimals != mainRegistry.Mainnet.Decimals {
		t.Fatal("development Mainnet registry differs")
	}
}

func TestNativeAmountPresentation(t *testing.T) {
	for _, tc := range []struct{ name, base, display string }{
		{"zero", "0", "0"},
		{"smallest_unit", "1", "0.000000000000000001"},
		{"fraction", "123450000000000000", "0.12345"},
		{"one", "1000000000000000000", "1"},
		{"mixed", "1234567890123456789", "1.234567890123456789"},
		{"large_exact", "9007199254740993000000000000000001", "9007199254740993.000000000000000001"},
		{"uint256_max", maxNativeBaseUnits, "115792089237316195423570985008687907853269984665640564039457.584007913129639935"},
	} {
		for _, chain := range []ChainConfig{TestOnlyDevnetConfig().Chain, MainnetChainConfig()} {
			t.Run(string(chain.NetworkKind)+"/"+tc.name, func(t *testing.T) {
				got, err := PresentNativeAmount(chain, chain.NativeDenom, tc.base)
				symbol := "TEST"
				if chain.NetworkKind == NetworkMainnet {
					symbol = "LQC"
				}
				want := NativeAmountDisplay{tc.base, chain.NativeDenom, tc.display, symbol, 18}
				if err != nil || got != want {
					t.Fatalf("got %+v, %v; want %+v", got, err, want)
				}
				raw, err := json.Marshal(got)
				if err != nil {
					t.Fatal(err)
				}
				var back NativeAmountDisplay
				if json.Unmarshal(raw, &back) != nil || back != want {
					t.Fatal("JSON exactness lost")
				}
			})
		}
	}
}

func TestNativeAmountUnsupportedInput(t *testing.T) {
	chain := TestOnlyDevnetConfig().Chain
	for _, raw := range []string{"", "-1", "1.0", "01", "1e18", " 1", "١", "115792089237316195423570985008687907853269984665640564039457584007913129639936", strings.Repeat("9", 79)} {
		t.Run("input_"+raw, func(t *testing.T) {
			if got, err := PresentNativeAmount(chain, chain.NativeDenom, raw); err == nil || got != (NativeAmountDisplay{}) {
				t.Fatal("unsupported amount displayed")
			}
		})
	}
	t.Run("different_asset", func(t *testing.T) {
		if got, err := PresentNativeAmount(chain, "alqc", "1"); err == nil || got != (NativeAmountDisplay{}) {
			t.Fatal("unexpected asset displayed")
		}
	})
	t.Run("unrecognized_profile", func(t *testing.T) {
		other := chain
		other.CosmosChainID = "other-1"
		if got, err := PresentNativeAmount(other, other.NativeDenom, "1"); err == nil || got != (NativeAmountDisplay{}) {
			t.Fatal("unknown profile displayed")
		}
	})
}
