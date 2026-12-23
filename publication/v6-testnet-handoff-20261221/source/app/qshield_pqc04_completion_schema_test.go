//go:build pqc04cross

package app_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// Exercise schema checks without opening a node, database, or network.
func TestPQC04SnapshotCompletionSchema(t *testing.T) {
	record := snapshotCompletion{
		ChainID:        "lqc-schema-test",
		SnapshotHeight: 8,
		CheckpointHash: strings.Repeat("a", 64),
		AppHash:        strings.Repeat("b", 64),
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range [][]byte{
		encoded,
		append(append([]byte(" \n"), encoded...), '\n', '\t'),
	} {
		got, err := decodePQC04SnapshotCompletion(input)
		if err != nil || got != record {
			t.Fatalf("valid completion record: got %+v, err %v", got, err)
		}
	}

	fieldsForTest := func(t *testing.T, mutate func(map[string]any)) []byte {
		t.Helper()
		fields := map[string]any{}
		if err := json.Unmarshal(encoded, &fields); err != nil {
			t.Fatal(err)
		}
		mutate(fields)
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, key := range []string{"chain_id", "snapshot_height", "checkpoint_hash", "app_hash"} {
		t.Run("missing/"+key, func(t *testing.T) {
			data := fieldsForTest(t, func(fields map[string]any) { delete(fields, key) })
			if _, err := decodePQC04SnapshotCompletion(data); err == nil {
				t.Fatal("incomplete record accepted")
			}
		})
		t.Run("null/"+key, func(t *testing.T) {
			data := fieldsForTest(t, func(fields map[string]any) { fields[key] = nil })
			if _, err := decodePQC04SnapshotCompletion(data); err == nil {
				t.Fatal("null field accepted")
			}
		})
	}

	for _, scenario := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"whitespace", []byte(" \t\n")},
		{"not-object", []byte("[]")},
		{"invalid-json", encoded[:len(encoded)-1]},
		{"unknown-field", fieldsForTest(t, func(fields map[string]any) { fields["metadata"] = "test" })},
		{"incorrect-field-case", fieldsForTest(t, func(fields map[string]any) {
			fields["CHAIN_ID"] = fields["chain_id"]
			delete(fields, "chain_id")
		})},
		{"invalid-height-type", fieldsForTest(t, func(fields map[string]any) { fields["snapshot_height"] = "8" })},
		{"invalid-chain-type", fieldsForTest(t, func(fields map[string]any) { fields["chain_id"] = false })},
		{"duplicate-field", append(append([]byte{}, encoded[:len(encoded)-1]...), []byte(",\"chain_id\":\"lqc-schema-test\"}")...)},
		{"trailing-data", append(append([]byte{}, encoded...), []byte(" {}")...)},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			got, err := decodePQC04SnapshotCompletion(scenario.data)
			if err == nil || got != (snapshotCompletion{}) {
				t.Fatalf("schema rejected record must not return a completion: got %+v, err %v", got, err)
			}
		})
	}
}
