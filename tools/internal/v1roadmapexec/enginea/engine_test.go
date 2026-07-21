package main

import (
	"strings"
	"testing"
)

func TestEngineARejectsDuplicateKeysAndDefaultPassOpcode(t *testing.T) {
	var value any
	if err := strictJSON([]byte(`{"schema":"x","schema":"x"}`), &value); err == nil {
		t.Fatal("duplicate key accepted")
	}
	profile := ProofProfileV1{DeclaredOpcodes: []string{"LOAD_INPUT", "RETURN"}, Programs: [][]string{{"LOAD_INPUT", "DEFAULT_PASS", "RETURN"}}}
	if err := validateClosedProfile(profile); err == nil || !strings.Contains(err.Error(), "CLAIM_OPCODE_FORBIDDEN") {
		t.Fatalf("default-pass error = %v", err)
	}
}

func TestEngineARejectsRawMutationAndCrossWrite(t *testing.T) {
	if err := verifyObjectBytes(RawObjectV1{BytesU64: "3", SHA256: strings.Repeat("0", 64)}, []byte("abc")); err == nil {
		t.Fatal("mutated raw object accepted")
	}
	if err := validateVerdictOutput("/raw", "/raw/engine-b/verdict.json"); err == nil {
		t.Fatal("engine cross-write into raw root accepted")
	}
}
