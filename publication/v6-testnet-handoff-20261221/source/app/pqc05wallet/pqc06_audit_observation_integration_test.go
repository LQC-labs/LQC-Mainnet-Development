//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
    "bytes"
    "context"
    "crypto/sha256"
    "encoding/json"
    "errors"
    "testing"

    "github.com/cloudflare/circl/sign/mldsa/mldsa65"
    sdk "github.com/cosmos/cosmos-sdk/types"
    pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
    chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
    "github.com/LQC-labs/LQC-Mainnet-Development/qshield"
)

// This record is a synthetic observation for a test harness, NOT a request,
// authorization, signed receipt, policy decision, or persisted wallet state.
// Nothing in this file exists in a non-test build.
type pqc06FixtureAuditObservation struct {
    Schema string `json:"schema"`
    Scope string `json:"scope"`
    Case string `json:"case"`
    Height int64 `json:"height"`
    Version uint64 `json:"version"`
    Sequence uint64 `json:"sequence"`
    Disposition string `json:"disposition"`
}

const pqc06FixtureAuditSchema = "PQC06-FIXTURE-OBSERVATION-V1"
const pqc06FixtureAuditCase = "PQC06-05-SYNTHETIC-CASE"

// comparePQC06FixtureObservation is deliberately test-only; it compares a
// bounded canonical fixture with the existing fixed read-only SDK preview.
// expectedDigest is supplied independently by the test harness. It is not
// an authenticated trust anchor and this comparison is not authorization.
func comparePQC06FixtureObservation(ctx context.Context, conn *pqc06ReadOnlyFixtureConn, raw []byte, expectedDigest [32]byte) (string, error) {
    if len(raw) == 0 || len(raw) > 512 || expectedDigest == ([32]byte{}) || sha256.Sum256(raw) != expectedDigest {
        return "", errors.New("fixture observation digest or size mismatch")
    }
    var audit pqc06FixtureAuditObservation
    if err := json.Unmarshal(raw, &audit); err != nil {
        return "", err
    }
    canonical, err := json.Marshal(audit)
    if err != nil || !bytes.Equal(raw, canonical) {
        return "", errors.New("noncanonical fixture observation")
    }
    if audit.Schema != pqc06FixtureAuditSchema || audit.Scope != pqc06ReadOnlyScope || audit.Case != pqc06FixtureAuditCase || audit.Disposition != "PREVIEW_ONLY" || audit.Height < 1 || audit.Version == 0 || audit.Sequence == 0 {
        return "", errors.New("fixture observation scope or fields mismatch")
    }
    // The test's query expectation is independent of the record contents.
    fixture, genesis := pqc06ReadOnlyFixtureIdentity()
    view, err := QueryPQC06RecoveryPreview(ctx, conn, pqc06ReadOnlyScope, sdk.AccAddress(fixture[:]), genesis, 23, 1, 1)
    if err != nil {
        return "", err
    }
    if view.Disposition != "PREVIEW_ONLY" || audit.Height != view.Height || audit.Version != view.Version || audit.Sequence != view.RegistrationSequence {
        return "", errors.New("fixture observation differs from read-only preview")
    }
    return "OBSERVATION_MATCHED_ONLY", nil
}

func TestPQC06ReadOnlyAuditObservationIntegration(t *testing.T) {
    fixture, genesis := pqc06ReadOnlyFixtureIdentity()
    address, err := sdk.Bech32ifyAddressBytes(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix, sdk.AccAddress(fixture[:]))
    if err != nil { t.Fatal(err) }
    newConn := func() *pqc06ReadOnlyFixtureConn {
        key := make([]byte, mldsa65.PublicKeySize)
        key[0] = 1 // dummy observation; not a real key.
        return &pqc06ReadOnlyFixtureConn{response: pqc05.QueryWalletKeyResponse{
            Account: address, GenesisCommitment: append([]byte(nil), genesis[:]...), EvmChainId: qshield.TestEVMChainID,
            Height: 23, Registered: true, QuantumKey: key, KeyVersion: 1, RegistrationSequence: 1,
        }}
    }
    valid := pqc06FixtureAuditObservation{Schema: pqc06FixtureAuditSchema, Scope: pqc06ReadOnlyScope, Case: pqc06FixtureAuditCase, Height: 23, Version: 1, Sequence: 1, Disposition: "PREVIEW_ONLY"}
    encode := func(a pqc06FixtureAuditObservation) []byte {
        b, err := json.Marshal(a); if err != nil { t.Fatal(err) }; return b
    }
    raw := encode(valid)
    digest := sha256.Sum256(raw)
    t.Run("matching_observation", func(t *testing.T) {
        c := newConn(); got, err := comparePQC06FixtureObservation(context.Background(), c, raw, digest)
        if err != nil || got != "OBSERVATION_MATCHED_ONLY" || c.calls != 1 { t.Fatal("fixture comparison mismatch") }
    })
    // Independently encoded fixture edits are supplied directly to the harness.
    for _, tc := range []struct { name string; modify func(*pqc06FixtureAuditObservation); calls int }{
        {"wrong_schema",func(a *pqc06FixtureAuditObservation){a.Schema="OTHER"},0},
        {"wrong_case",func(a *pqc06FixtureAuditObservation){a.Case="OTHER"},0},
        {"wrong_audit_scope",func(a *pqc06FixtureAuditObservation){a.Scope="OTHER"},0},
        {"nonpreview_disposition",func(a *pqc06FixtureAuditObservation){a.Disposition="REVIEW_ONLY"},0},
        {"audit_height_mismatch",func(a *pqc06FixtureAuditObservation){a.Height=22},1},
        {"audit_version_mismatch",func(a *pqc06FixtureAuditObservation){a.Version=2},1},
        {"audit_sequence_mismatch",func(a *pqc06FixtureAuditObservation){a.Sequence=2},1},
    } {
        t.Run(tc.name,func(t *testing.T){
            a:=valid; tc.modify(&a); b:=encode(a); c:=newConn()
            got,err:=comparePQC06FixtureObservation(context.Background(),c,b,sha256.Sum256(b))
            if err==nil || got!="" || c.calls!=tc.calls {t.Fatal("audit mismatch was not denied")}
        })
    }
    for _, tc := range []struct { name string; data []byte; digest [32]byte }{
        {"missing_anchor",raw,[32]byte{}},
        {"digest_mismatch",raw,sha256.Sum256([]byte("different synthetic artifact"))},
        {"malformed_record",[]byte("{"),sha256.Sum256([]byte("{"))},
        {"oversize_record",make([]byte,513),sha256.Sum256(make([]byte,513))},
        {"noncanonical_whitespace",append([]byte(" "),raw...),sha256.Sum256(append([]byte(" "),raw...))},
    } {
        t.Run(tc.name,func(t *testing.T){
            c:=newConn(); got,err:=comparePQC06FixtureObservation(context.Background(),c,tc.data,tc.digest)
            if err==nil || got!="" || c.calls!=0 {t.Fatal("invalid audit fixture reached the reader")}
        })
    }
    t.Run("unknown_record_field",func(t *testing.T){
        b:=append(append([]byte(nil),raw[:len(raw)-1]...),[]byte(`,"extra":true}`)...)
        c:=newConn(); got,err:=comparePQC06FixtureObservation(context.Background(),c,b,sha256.Sum256(b))
        if err==nil || got!="" || c.calls!=0 {t.Fatal("unknown audit field was accepted")}
    })
    t.Run("duplicate_record_field",func(t *testing.T){
        b:=append(append([]byte(nil),raw[:len(raw)-1]...),[]byte(`,"height":23}`)...)
        c:=newConn(); got,err:=comparePQC06FixtureObservation(context.Background(),c,b,sha256.Sum256(b))
        if err==nil || got!="" || c.calls!=0 {t.Fatal("duplicate audit field was accepted")}
    })
    t.Run("valid_record_unavailable_query",func(t *testing.T){
        c:=newConn(); c.err=errors.New("synthetic query unavailable")
        got,err:=comparePQC06FixtureObservation(context.Background(),c,raw,digest)
        if err==nil || got!="" || c.calls!=1 {t.Fatal("audit record replaced query evidence")}
    })
    t.Run("repeat_observation_no_mutation",func(t *testing.T){
        c:=newConn(); before:=append([]byte(nil),raw...)
        for i:=0;i<2;i++ {got,err:=comparePQC06FixtureObservation(context.Background(),c,raw,digest);if err!=nil || got!="OBSERVATION_MATCHED_ONLY" {t.Fatal("fixture replay diverged")}}
        if c.calls!=2 || !bytes.Equal(raw,before) || sha256.Sum256(raw)!=digest {t.Fatal("read-only record mutated")}
    })
}
