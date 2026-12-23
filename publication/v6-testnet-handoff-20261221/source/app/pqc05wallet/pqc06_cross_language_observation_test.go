//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
    "bytes"
    "context"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "os"
    "testing"

    "github.com/cloudflare/circl/sign/mldsa/mldsa65"
    sdk "github.com/cosmos/cosmos-sdk/types"
    pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
    chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
    "github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

// Read-only fixed cross-language synthetic fixture. No actual recovery or
// authentication decision, no external endpoint, no key or state mutation.
func TestPQC06CrossLanguageFixtureObservation(t *testing.T) {
    const fixturePath = "testdata/pqc06_06_observation.json"
    const approvedFixtureDigest = "17a380516251eeeb8030449f740f95fa928599bf908e0a05d0da8862ab05a170"
    raw, err := os.ReadFile(fixturePath)
    if err != nil { t.Fatal(err) }
    digestBytes, err := hex.DecodeString(approvedFixtureDigest)
    if err != nil || len(digestBytes)!=32 {t.Fatal("invalid fixed fixture digest")}
    var digest [32]byte; copy(digest[:],digestBytes)
    if sha256.Sum256(raw)!=digest {t.Fatal("Python fixture transfer mismatch")}
    fixture, genesis := pqc06ReadOnlyFixtureIdentity()
    address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, sdk.AccAddress(fixture[:]))
    if err != nil {t.Fatal(err)}
    newConn := func() *pqc06ReadOnlyFixtureConn {
        key := make([]byte, mldsa65.PublicKeySize); key[0]=1 // dummy only
        return &pqc06ReadOnlyFixtureConn{response: pqc05.QueryWalletKeyResponse{
            Account:address, GenesisCommitment:append([]byte(nil),genesis[:]...), EvmChainId:qshield.TestEVMChainID,
            Height:23, Registered:true, QuantumKey:key, KeyVersion:1, RegistrationSequence:1,
        }}
    }
    t.Run("python_fixture_canonical_go_bytes",func(t *testing.T){
        want:=pqc06FixtureAuditObservation{Schema:pqc06FixtureAuditSchema,Scope:pqc06ReadOnlyScope,Case:pqc06FixtureAuditCase,Height:23,Version:1,Sequence:1,Disposition:"PREVIEW_ONLY"}
        canonical,err:=json.Marshal(want)
        if err!=nil || !bytes.Equal(canonical,raw) {t.Fatal("language encodings do not match")}
    })
    t.Run("python_fixture_sdk_preview",func(t *testing.T){
        c:=newConn(); got,err:=comparePQC06FixtureObservation(context.Background(),c,raw,digest)
        if err!=nil || got!="OBSERVATION_MATCHED_ONLY" || c.calls!=1 || c.account!=address || c.height!="23" {t.Fatal("cross-language observation mismatch")}
    })
    t.Run("transferred_fixture_bytes_changed",func(t *testing.T){
        altered:=append([]byte(nil),raw...); altered[len(altered)-1]^=1
        c:=newConn();got,err:=comparePQC06FixtureObservation(context.Background(),c,altered,digest)
        if err==nil || got!="" || c.calls!=0 {t.Fatal("changed artifact reached the reader")}
    })
    t.Run("transferred_fixture_wrong_digest",func(t *testing.T){
        other:=sha256.Sum256([]byte("different synthetic transfer"))
        c:=newConn();got,err:=comparePQC06FixtureObservation(context.Background(),c,raw,other)
        if err==nil || got!="" || c.calls!=0 {t.Fatal("foreign fixture digest was accepted")}
    })
    t.Run("transferred_fixture_disk_unchanged",func(t *testing.T){
        c:=newConn()
        for i:=0;i<2;i++ {got,err:=comparePQC06FixtureObservation(context.Background(),c,raw,digest);if err!=nil || got!="OBSERVATION_MATCHED_ONLY" {t.Fatal("fixture read diverged")}}
        after,err:=os.ReadFile(fixturePath)
        if err!=nil || !bytes.Equal(after,raw) || sha256.Sum256(after)!=digest || c.calls!=2 {t.Fatal("fixture file was changed")}
    })
}
