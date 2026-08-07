package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

var schemaPaths = []string{
	"docs/contracts/release/v1-roadmap-bootstrap-trust-bundle.v1.schema.json",
	"docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json",
	"docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json",
	"docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json",
	"docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json",
}

type SchemaReport struct {
	SchemaCount            int
	ObjectDefinitionCount  int
	SemanticU64FieldCount  int
	ReceiptDefinitionCount int
	ProofOpcodes           []string
	CanonicalSHA256        map[string]string
}

var proofOpcodes = []string{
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

func ValidateSchemaSet(repoRoot string) (SchemaReport, error) {
	report := SchemaReport{CanonicalSHA256: make(map[string]string)}
	var receiptDefinitions []string
	for _, relative := range schemaPaths {
		input, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(relative)))
		if err != nil {
			return SchemaReport{}, fmt.Errorf("read %s: %w", relative, err)
		}
		jcs, err := canonical.Canonicalize(input)
		if err != nil {
			return SchemaReport{}, fmt.Errorf("canonicalize %s: %w", relative, err)
		}
		digest := sha256.Sum256(jcs)
		report.CanonicalSHA256[relative] = hex.EncodeToString(digest[:])
		var root map[string]any
		if err := json.Unmarshal(input, &root); err != nil {
			return SchemaReport{}, fmt.Errorf("decode %s: %w", relative, err)
		}
		if root["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
			return SchemaReport{}, fmt.Errorf("%s is not Draft 2020-12", relative)
		}
		if err := inspectSchemaNode(root, relative, &report); err != nil {
			return SchemaReport{}, err
		}
		if strings.HasSuffix(relative, "execution-receipts.v2.schema.json") {
			oneOf, ok := root["oneOf"].([]any)
			if !ok {
				return SchemaReport{}, fmt.Errorf("%s lacks receipt oneOf", relative)
			}
			for _, raw := range oneOf {
				entry, _ := raw.(map[string]any)
				ref, _ := entry["$ref"].(string)
				if strings.HasPrefix(ref, "#/$defs/") {
					receiptDefinitions = append(receiptDefinitions, strings.TrimPrefix(ref, "#/$defs/"))
				}
			}
		}
		if strings.HasSuffix(relative, "proof-registry.v2.schema.json") {
			definitions, _ := root["$defs"].(map[string]any)
			opcodeDefinition, _ := definitions["ProofOpcode"].(map[string]any)
			rawOpcodes, _ := opcodeDefinition["enum"].([]any)
			var schemaOpcodes []string
			for _, raw := range rawOpcodes {
				opcode, ok := raw.(string)
				if !ok {
					return SchemaReport{}, fmt.Errorf("%s has a non-string proof opcode", relative)
				}
				schemaOpcodes = append(schemaOpcodes, opcode)
			}
			if err := validateProofOpcodes(schemaOpcodes); err != nil {
				return SchemaReport{}, fmt.Errorf("%s: %w", relative, err)
			}
			report.ProofOpcodes = append([]string(nil), schemaOpcodes...)
		}
		report.SchemaCount++
	}
	sort.Strings(receiptDefinitions)
	models := ReceiptModelNames()
	if !reflect.DeepEqual(receiptDefinitions, models) {
		return SchemaReport{}, fmt.Errorf("receipt model set differs: schema=%v models=%v", receiptDefinitions, models)
	}
	report.ReceiptDefinitionCount = len(receiptDefinitions)
	return report, nil
}

func validateProofOpcodes(opcodes []string) error {
	if !reflect.DeepEqual(opcodes, proofOpcodes) {
		return errors.New("proof opcode set differs from the active model")
	}
	return nil
}

func inspectSchemaNode(node any, path string, report *SchemaReport) error {
	switch node := node.(type) {
	case []any:
		for index, child := range node {
			if err := inspectSchemaNode(child, fmt.Sprintf("%s/%d", path, index), report); err != nil {
				return err
			}
		}
	case map[string]any:
		if node["type"] == "object" {
			closed, ok := node["additionalProperties"].(bool)
			if !ok || closed {
				return fmt.Errorf("object schema is not closed at %s", path)
			}
			report.ObjectDefinitionCount++
		}
		if properties, ok := node["properties"].(map[string]any); ok {
			for name, child := range properties {
				if strings.HasSuffix(name, "_u64") {
					if !semanticU64Schema(child) {
						return fmt.Errorf("semantic-u64 field is not string-bound at %s/properties/%s", path, name)
					}
					report.SemanticU64FieldCount++
				}
			}
		}
		for name, child := range node {
			if err := inspectSchemaNode(child, path+"/"+name, report); err != nil {
				return err
			}
		}
	}
	return nil
}

func semanticU64Schema(node any) bool {
	value, ok := node.(map[string]any)
	if !ok {
		return false
	}
	if ref, ok := value["$ref"].(string); ok && strings.HasSuffix(ref, "/SemanticU64") {
		return true
	}
	if constant, ok := value["const"].(string); ok {
		_, err := ParseSemanticU64(constant)
		return err == nil
	}
	if oneOf, ok := value["oneOf"].([]any); ok {
		seenSemantic := false
		for _, arm := range oneOf {
			armValue, ok := arm.(map[string]any)
			if !ok {
				return false
			}
			if armValue["type"] == "null" {
				continue
			}
			if !semanticU64Schema(armValue) {
				return false
			}
			seenSemantic = true
		}
		return seenSemantic
	}
	return false
}
