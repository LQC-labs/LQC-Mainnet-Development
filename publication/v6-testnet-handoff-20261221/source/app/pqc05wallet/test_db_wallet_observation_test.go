//go:build pqc05cross

package pqc05wallet

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTestDBWalletObservationRegisteredAndUnregistered(t *testing.T) {
	registered := WalletKeyState{Height: 7, Registered: true, Version: 2, RegistrationSequence: 1}
	registered.PublicKey[0] = 0x5a
	got, err := NewTestDBWalletObservation(registered)
	if err != nil || got.Scope != "PQC06-CORE-TEST-DB-WALLET-OBSERVATION" || !got.Registered || got.KeyVersion != 2 || got.RegistrationSequence != 1 || len(got.PublicKeySHA256) != 64 {
		t.Fatalf("registered SDK state did not produce a sanitized observation: %+v err=%v", got, err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ValidateTestDBWalletObservation(raw); err != nil || parsed != got {
		t.Fatalf("registered observation did not round-trip: %+v err=%v", parsed, err)
	}
	empty, err := NewTestDBWalletObservation(WalletKeyState{Height: 8})
	if err != nil || empty.Registered || empty.KeyVersion != 0 || empty.PublicKeySHA256 != "" {
		t.Fatalf("unregistered SDK state leaked registration data: %+v err=%v", empty, err)
	}
	if _, err := NewTestDBWalletObservation(WalletKeyState{Height: 8, Version: 1}); err == nil {
		t.Fatal("inconsistent unregistered SDK result accepted")
	}
}

func TestTestDBWalletObservationRejectsUnsafeOrMalformedState(t *testing.T) {
	raw := `{"scope":"PQC06-CORE-TEST-DB-WALLET-OBSERVATION","rolloutStatus":"MAINNET_NO_GO","storageVersion":7,"registered":true,"keyVersion":2,"registrationSequence":1,"publicKeySha256":"` + strings.Repeat("a", 64) + `","disposition":"OBSERVATION_ONLY"}`
	if _, err := ValidateTestDBWalletObservation([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(raw, `"registered":true`, `"registered":false`, 1),
		strings.Replace(raw, `"rolloutStatus":"MAINNET_NO_GO"`, `"rolloutStatus":"GO"`, 1),
		raw[:len(raw)-1] + `,"account":"leak"}`,
		raw[:len(raw)-1] + `,"registered":false}`,
		`{}`,
	} {
		if _, err := ValidateTestDBWalletObservation([]byte(bad)); err == nil {
			t.Fatalf("unsafe or malformed observation accepted: %s", bad)
		}
	}
}
