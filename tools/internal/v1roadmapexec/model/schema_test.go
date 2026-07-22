package model

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestVersionedSchemaSuccessorsPreserveHistoricalAuthority(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	for relative, want := range map[string]string{
		"docs/contracts/release/v1-roadmap-execution-kernel.v3.schema.json":   "8690d10a376181d9ba47966a8b12ff91d851224f6d8ee837f17710719c14767e",
		"docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json": "1cac12ebfd2b1865184e503043ea85aa836c5f42628bcbed2c0552fa684aee21",
		"docs/contracts/release/v1-roadmap-execution-receipts.v3.schema.json": "9836c3796fb118c264956f13228454b23ce2103d156090ba619d101346e1ba21",
	} {
		input, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(input)); got != want {
			t.Fatalf("%s sha256 = %s, want %s", relative, got, want)
		}
	}
}

func TestSchemaFamiliesAreClosedAndSemanticU64Bound(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	report, err := ValidateSchemaSet(repoRoot)
	if err != nil {
		t.Fatalf("ValidateSchemaSet: %v", err)
	}
	if report.SchemaCount != 5 {
		t.Fatalf("schema count = %d, want 5", report.SchemaCount)
	}
	if report.ObjectDefinitionCount != 179 || report.SemanticU64FieldCount != 152 {
		t.Fatalf("schema inventory drift: objects=%d semantic-u64=%d, want 179/152", report.ObjectDefinitionCount, report.SemanticU64FieldCount)
	}
	if report.ReceiptDefinitionCount != 39 || len(ReceiptModelNames()) != 39 {
		t.Fatalf("receipt definitions = %d, models = %d, want 39/39", report.ReceiptDefinitionCount, len(ReceiptModelNames()))
	}
	wantOpcodes := []string{
		"A7_AUTHORIZED", "A7_INPUT_LOCATOR_EQUALS", "AGGREGATE_CONTAINS_STEP",
		"AGGREGATE_DESTINATION_SET_EQUALS", "AGGREGATE_INPUT_LOCATOR_EQUALS", "ALL_TRUE",
		"CAPABILITY_SET_VALID", "COMMAND_OUTPUT_BOUND", "EXTERNAL_COMMIT_STATE_EQUALS",
		"EXTERNAL_DESTINATION_VALID", "EXTERNAL_REMOTE_IMMUTABLE", "EXTERNAL_SUBJECTS_MATCH",
		"FIELD_STRING", "FILE_DIGEST_RULE_MATCH", "FILE_REGULAR_NO_SYMLINK",
		"FORBIDDEN_OBSERVATION_ABSENT", "JSON_RESOLUTION_BOUND", "LOAD_INPUT", "LOAD_PARAMETER",
		"LOOKUP_UNIQUE_BY_ID", "OBJECT_JCS_SHA256", "PRIVATE_STAGE_VALID", "RAW_INPUT_SHA256",
		"RAW_RESULT_INPUT_LOCATOR_EQUALS", "REGISTRY_INPUT_LOCATOR_EQUALS", "RETURN",
		"ROLLBACK_POSTCONDITION_VALID", "SHA256_EQUALS", "STATE_DIGEST_UNCHANGED",
		"STEP_INPUT_LOCATOR_EQUALS", "STRICT_JSON_SYNTAX_VALID", "STRING_EQUALS",
		"TASK_AGGREGATE_VALID", "TREE_MERKLE_VALID",
	}
	if !reflect.DeepEqual(report.ProofOpcodes, wantOpcodes) {
		t.Fatalf("proof opcode registry drift:\n got: %v\nwant: %v", report.ProofOpcodes, wantOpcodes)
	}
}

func TestSchemaInspectorRejectsOpenObjectNumericU64AndUnsupportedOpcode(t *testing.T) {
	t.Parallel()
	for name, fixture := range map[string]any{
		"unknown member permitted": map[string]any{"type": "object", "additionalProperties": true},
		"numeric semantic-u64": map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"generation_u64": map[string]any{"type": "integer"},
			},
		},
	} {
		if err := inspectSchemaNode(fixture, "negative/"+name, &SchemaReport{}); err == nil {
			t.Fatalf("%s fixture was accepted", name)
		}
	}

	unsupported := append(append([]string(nil), proofOpcodes...), "EXEC_ARBITRARY_EXPRESSION")
	if err := validateProofOpcodes(unsupported); err == nil {
		t.Fatal("unsupported proof opcode was accepted")
	}
}
