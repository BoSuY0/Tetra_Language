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

func TestEngineAProofParserBindsSnakeCaseClaims(t *testing.T) {
	payload := []byte(`{"proof_profile":{"opcode_signatures":[{"opcode":"RETURN"}],"predicate_modules":[{"opcode_program":[{"opcode":"RETURN"}]}]},"proof_contracts":[{"task_id":"WK-EXE-01","done_claims":[{"claim_id":"C1","claim_kind":"DECLARED_OUTPUT","output_locator_ids":["x"],"predicate_parameters":{}}]}]}`)
	profile, contracts, err := parseProofAuthority(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(profile.DeclaredOpcodes) != 1 || len(contracts["WK-EXE-01"].Claims) != 1 || contracts["WK-EXE-01"].Claims[0].ID != "C1" {
		t.Fatalf("profile/contracts = %+v/%+v", profile, contracts)
	}
}

func TestEngineAAcceptsBootstrapProofTaskRange(t *testing.T) {
	for _, task := range []string{"WK-EXE-03", "WK-EXE-04", "WK-EXE-05", "WK-EXE-06"} {
		if err := validateTaskID(task); err != nil {
			t.Fatalf("%s rejected: %v", task, err)
		}
	}
	for _, task := range []string{"WK-EXE-02", "WK-EXE-07", "wk-exe-04"} {
		if err := validateTaskID(task); err == nil {
			t.Fatalf("%s accepted", task)
		}
	}
}
