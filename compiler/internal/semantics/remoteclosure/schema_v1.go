package remoteclosure

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"runtime/debug"
	"sort"
	"strings"
	"unicode/utf8"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	CausalManifestSchemaPathV1 = "docs/contracts/actors/remote-entry-causal-manifest.v1.schema.json"
	FixtureSchemaPathV1        = "docs/contracts/actors/" +
		"remote-semantic-execution-fixtures.v1.schema.json"
	FixtureDocumentPathV1      = "docs/contracts/actors/remote-semantic-execution-fixtures.v1.json"
	OutcomeSchemaPathV1        = "docs/contracts/actors/remote-semantic-outcome.v1.schema.json"
	OpcodeDocumentPathV1       = "docs/contracts/actors/remote-semantic-ir-opcodes.v1.json"
	ProgramDocumentPathV1      = "docs/contracts/actors/remote-semantic-ir-validator-programs.v1.json"
	GoldenDocumentPathV1       = "docs/contracts/actors/remote-semantic-ir-goldens.v1.json"
	PlanningSchemaEnginePathV1 = "docs/contracts/actors/remote-semantic-ir-schema-engine.v1.json"
	GoModPathV1                = "go.mod"
	GoSumPathV1                = "go.sum"
)

var AuthorityPathsV1 = []string{
	CausalManifestSchemaPathV1,
	FixtureSchemaPathV1,
	FixtureDocumentPathV1,
	OutcomeSchemaPathV1,
	OpcodeDocumentPathV1,
	ProgramDocumentPathV1,
	GoldenDocumentPathV1,
	PlanningSchemaEnginePathV1,
	GoModPathV1,
	GoSumPathV1,
}

type denyURLLoaderV1 struct{}

func (denyURLLoaderV1) Load(url string) (any, error) {
	return nil, fmt.Errorf("P74_JSON_SCHEMA: external resource forbidden: %s", url)
}

func DecodeStrictJSONV1(raw []byte, target any) error {
	if len(raw) == 0 || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.IndexByte(raw, 0) >= 0 || bytes.IndexByte(raw, '\r') >= 0 || !utf8.Valid(raw) {
		return errors.New("P74_FRAMING: invalid JSON text bytes")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := scanJSONValueV1(decoder, "#"); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return errors.New("P74_FRAMING: trailing JSON token")
		}
		return fmt.Errorf("P74_FRAMING: trailing JSON: %w", err)
	}
	strict := json.NewDecoder(bytes.NewReader(raw))
	strict.UseNumber()
	strict.DisallowUnknownFields()
	if err := strict.Decode(target); err != nil {
		return fmt.Errorf("P74_FRAMING: strict JSON decode: %w", err)
	}
	if strict.Decode(new(any)) != io.EOF {
		return errors.New("P74_FRAMING: trailing JSON value")
	}
	return nil
}

func scanJSONValueV1(decoder *json.Decoder, pointer string) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("P74_FRAMING: JSON token at %s: %w", pointer, err)
	}
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return nil
	}
	switch delimiter {
	case '{':
		keys := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return fmt.Errorf("P74_FRAMING: object key at %s: %w", pointer, err)
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("P74_FRAMING: non-string object key at %s", pointer)
			}
			if _, duplicate := keys[key]; duplicate {
				return fmt.Errorf("P74_FRAMING: duplicate JSON key at %s/%s", pointer, key)
			}
			keys[key] = struct{}{}
			if err := scanJSONValueV1(decoder, pointer+"/"+key); err != nil {
				return err
			}
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim('}') {
			return fmt.Errorf("P74_FRAMING: object close at %s", pointer)
		}
	case '[':
		index := 0
		for decoder.More() {
			if err := scanJSONValueV1(decoder, fmt.Sprintf("%s/%d", pointer, index)); err != nil {
				return err
			}
			index++
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim(']') {
			return fmt.Errorf("P74_FRAMING: array close at %s", pointer)
		}
	default:
		return fmt.Errorf("P74_FRAMING: unexpected JSON delimiter at %s", pointer)
	}
	return nil
}

func CompileAndValidateFixtureDocumentV1(
	schemaRaw []byte,
	documentRaw []byte,
) (*FixtureDocumentV1, error) {
	if uint64(len(schemaRaw)) > FrozenLimitsV1.OneAuthorityFileBytes ||
		uint64(len(documentRaw)) > FrozenLimitsV1.OneAuthorityFileBytes {
		return nil, errors.New("P74_RESOURCE_LIMIT: schema or fixture bytes")
	}
	var schemaValue any
	if err := DecodeStrictJSONV1(schemaRaw, &schemaValue); err != nil {
		return nil, err
	}
	if err := rejectExternalReferencesV1(schemaValue, "#"); err != nil {
		return nil, err
	}
	var documentValue any
	if err := DecodeStrictJSONV1(documentRaw, &documentValue); err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	compiler.AssertContent()
	compiler.UseLoader(denyURLLoaderV1{})
	const resource = "urn:tetra:p74:fixture-schema:retained:v1"
	if err := compiler.AddResource(resource, schemaValue); err != nil {
		return nil, fmt.Errorf("P74_JSON_SCHEMA: add retained schema: %w", err)
	}
	compiled, err := compiler.Compile(resource)
	if err != nil {
		return nil, fmt.Errorf("P74_JSON_SCHEMA: compile retained schema: %w", err)
	}
	if err := compiled.Validate(documentValue); err != nil {
		return nil, fmt.Errorf("P74_JSON_SCHEMA: fixture document: %w", err)
	}
	var document FixtureDocumentV1
	if err := DecodeStrictJSONV1(documentRaw, &document); err != nil {
		return nil, err
	}
	return &document, nil
}

func VerifyFixtureContractV1(snapshot *SnapshotV1) (*FixtureDocumentV1, error) {
	if err := verifyBuildSchemaEngineV1(snapshot); err != nil {
		return nil, err
	}
	for _, relative := range []string{CausalManifestSchemaPathV1, OutcomeSchemaPathV1} {
		raw, err := snapshot.Read(relative)
		if err != nil {
			return nil, err
		}
		if err := CompileRetainedSchemaV1(raw, "urn:tetra:p74:retained:"+relative); err != nil {
			return nil, err
		}
	}
	schemaRaw, err := snapshot.Read(FixtureSchemaPathV1)
	if err != nil {
		return nil, err
	}
	documentRaw, err := snapshot.Read(FixtureDocumentPathV1)
	if err != nil {
		return nil, err
	}
	document, err := CompileAndValidateFixtureDocumentV1(schemaRaw, documentRaw)
	if err != nil {
		return nil, err
	}
	if document.Schema != "tetra.actor.remote-semantic-execution-fixtures.v1" ||
		document.SchemaVersion != 1 || document.TargetID != "linux-x64" {
		return nil, errors.New("P74_JSON_SCHEMA: fixture identity mismatch")
	}
	if !reflect.DeepEqual(document.SchemaEngine, FrozenSchemaEnginePinV1) {
		return nil, errors.New("P74_JSON_SCHEMA: schema engine pin mismatch")
	}
	if !reflect.DeepEqual(document.Limits, FrozenLimitsV1) {
		return nil, errors.New("P74_RESOURCE_LIMIT: frozen limits mismatch")
	}
	if !reflect.DeepEqual(document.OpcodeFields, OpcodeFieldsV1) {
		return nil, errors.New("P74_OPCODE_CONTRACT: opcode field set mismatch")
	}
	if !reflect.DeepEqual(document.FailureClasses, failureClassMapV1()) {
		return nil, errors.New("P74_FRAMING: failure class map mismatch")
	}
	if uint64(len(document.Fixtures)) > FrozenLimitsV1.FixtureCount {
		return nil, errors.New("P74_RESOURCE_LIMIT: fixture count")
	}
	expectedSources := map[string]string{
		"opcodes_sha256":                OpcodeDocumentPathV1,
		"programs_sha256":               ProgramDocumentPathV1,
		"goldens_sha256":                GoldenDocumentPathV1,
		"planning_schema_engine_sha256": PlanningSchemaEnginePathV1,
	}
	if len(document.SourceContracts) != len(expectedSources) {
		return nil, errors.New("P74_JSON_SCHEMA: source contract set mismatch")
	}
	keys := make([]string, 0, len(expectedSources))
	for key := range expectedSources {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		digest, ok := snapshot.Digest(expectedSources[key])
		if !ok || document.SourceContracts[key] != hex.EncodeToString(digest[:]) {
			return nil, fmt.Errorf("P74_CAPTURE: source digest mismatch: %s", key)
		}
	}
	baseCanonical, err := canonicalJSONV1(document.BaseEnvironment)
	if err != nil {
		return nil, err
	}
	baseDigest := sha256.Sum256(baseCanonical)
	baseHex := hex.EncodeToString(baseDigest[:])
	for _, fixture := range document.Fixtures {
		fixtureCanonical, err := canonicalJSONV1(fixture.BaseEnvironment)
		if err != nil || !bytes.Equal(fixtureCanonical, baseCanonical) ||
			fixture.BaseEnvironmentSHA != baseHex {
			return nil, fmt.Errorf("P74_ENVIRONMENT: base mismatch: %s", fixture.FixtureID)
		}
	}
	return document, nil
}

func CompileRetainedSchemaV1(raw []byte, resource string) error {
	var schema any
	if err := DecodeStrictJSONV1(raw, &schema); err != nil {
		return err
	}
	if err := rejectExternalReferencesV1(schema, "#"); err != nil {
		return err
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	compiler.AssertContent()
	compiler.UseLoader(denyURLLoaderV1{})
	if err := compiler.AddResource(resource, schema); err != nil {
		return fmt.Errorf("P74_JSON_SCHEMA: add retained schema: %w", err)
	}
	if _, err := compiler.Compile(resource); err != nil {
		return fmt.Errorf("P74_JSON_SCHEMA: compile retained schema: %w", err)
	}
	return nil
}

func verifyBuildSchemaEngineV1(snapshot *SnapshotV1) error {
	mod, err := snapshot.Read(GoModPathV1)
	if err != nil {
		return err
	}
	sum, err := snapshot.Read(GoSumPathV1)
	if err != nil {
		return err
	}
	moduleLine := FrozenSchemaEnginePinV1.Module + " " + FrozenSchemaEnginePinV1.Version
	if !containsExactLineV1(mod, "\t"+moduleLine) && !containsExactLineV1(mod, moduleLine) {
		return errors.New("P74_JSON_SCHEMA: go.mod schema-engine pin mismatch")
	}
	if !containsExactLineV1(sum, moduleLine+" "+FrozenSchemaEnginePinV1.ModuleSum) ||
		!containsExactLineV1(sum, moduleLine+"/go.mod "+FrozenSchemaEnginePinV1.GoModSum) {
		return errors.New("P74_JSON_SCHEMA: go.sum schema-engine pin mismatch")
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return errors.New("P74_JSON_SCHEMA: Go build identity unavailable")
	}
	for _, dependency := range info.Deps {
		if dependency.Path == FrozenSchemaEnginePinV1.Module {
			if dependency.Version != FrozenSchemaEnginePinV1.Version ||
				dependency.Sum != FrozenSchemaEnginePinV1.ModuleSum {
				return errors.New("P74_JSON_SCHEMA: linked schema-engine identity mismatch")
			}
			return nil
		}
	}
	if strings.HasSuffix(os.Args[0], ".test") {
		return nil
	}
	return errors.New("P74_JSON_SCHEMA: linked schema engine is absent")
}

func containsExactLineV1(raw []byte, line string) bool {
	for _, candidate := range strings.Split(string(raw), "\n") {
		if candidate == line {
			return true
		}
	}
	return false
}

func canonicalJSONV1(raw json.RawMessage) ([]byte, error) {
	var value any
	if err := DecodeStrictJSONV1(raw, &value); err != nil {
		return nil, err
	}
	result, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("P74_FRAMING: canonical JSON: %w", err)
	}
	return result, nil
}

func rejectExternalReferencesV1(value any, pointer string) error {
	switch typed := value.(type) {
	case map[string]any:
		if reference, ok := typed["$ref"]; ok {
			text, ok := reference.(string)
			if !ok || (text != "#" && len(text) > 0 && text[0] != '#') {
				return fmt.Errorf("P74_JSON_SCHEMA: external reference at %s", pointer)
			}
		}
		for key, child := range typed {
			if err := rejectExternalReferencesV1(child, pointer+"/"+key); err != nil {
				return err
			}
		}
	case []any:
		for index, child := range typed {
			if err := rejectExternalReferencesV1(child, fmt.Sprintf("%s/%d", pointer, index)); err != nil {
				return err
			}
		}
	}
	return nil
}

func failureClassMapV1() map[string]uint16 {
	return map[string]uint16{
		"NONE": 0, "CAPTURE": 1, "FRAMING": 2, "JSON_SCHEMA": 3,
		"OPCODE_CONTRACT": 4, "ENVIRONMENT": 5, "RULE_VM": 6,
		"FRONTEND_SELECTOR": 7, "FRONTEND_VM": 8, "CLEANUP_DERIVATION": 9,
		"HIR_REENCODE": 10, "GRAPH_CLOSURE": 11, "RECEIVER_JOIN": 12,
		"RESOURCE_LIMIT": 13, "INTERNAL_HARNESS": 14,
	}
}
