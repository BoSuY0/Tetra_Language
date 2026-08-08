package roadmapschemastore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	currentSchema          = "tetra.v1.roadmap.current-schema-store.v1"
	currentMode            = "CURRENT_V2"
	maxJSONBytes           = 32 << 20
	maxJSONDepth           = 128
	draft202012Dialect     = "https://json-schema.org/draft/2020-12/schema"
	maxDraftSchemaDepth    = 64
	maxDraftEvaluationStep = 2_000_000
)

var currentMemberPaths = [...]string{
	"docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json",
	"docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json",
	"docs/contracts/release/v1-roadmap-json-resolution.v2.schema.json",
	"docs/contracts/release/v1-roadmap-output-content-registry.v2.schema.json",
	"docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json",
	"docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json",
}

const currentSemanticPath = "docs/contracts/release/v1-roadmap-json-resolution.v2.json"

// MemberV2 is the closed eight-field current-store member ABI.
type MemberV2 struct {
	Path                    string `json:"path"`
	SchemaID                string `json:"schema_id"`
	RootSchemaIdentity      string `json:"root_schema_identity"`
	BytesU64                uint64 `json:"bytes_u64"`
	SHA256                  string `json:"sha256"`
	ResolvedRefSetID        string `json:"resolved_ref_set_id"`
	RetainedDefinitionSetID string `json:"retained_definition_set_id"`
	AdvancedDefinitionSetID string `json:"advanced_definition_set_id"`
}

type semanticInputV2 struct {
	Path           string `json:"path"`
	SchemaIdentity string `json:"schema_identity"`
	BytesU64       uint64 `json:"bytes_u64"`
	SHA256         string `json:"sha256"`
	SemanticID     string `json:"semantic_id"`
}

type currentManifest struct {
	Schema                       string          `json:"schema"`
	Mode                         string          `json:"mode"`
	Generation                   uint64          `json:"generation"`
	MemberCount                  uint64          `json:"member_count"`
	Members                      []MemberV2      `json:"members"`
	JSONResolutionSemanticInput  semanticInputV2 `json:"json_resolution_semantic_input"`
	RetainedDefinitionManifestID string          `json:"retained_definition_manifest_id"`
	AdvancedDefinitionManifestID string          `json:"advanced_definition_manifest_id"`
	SourceManifestID             string          `json:"source_manifest_id"`
	Nonclaims                    []string        `json:"nonclaims"`
	StoreID                      string          `json:"store_id"`
}

// CurrentV2 has no historical conversion or generic mode surface.
type CurrentV2 struct {
	root     *os.File
	manifest currentManifest
	mu       sync.RWMutex
}

// CurrentV2Authority is supplied by the authority publication consumer; it is
// never derived from candidate manifest bytes by the store constructor.
type CurrentV2Authority struct {
	ManifestSHA256 string
	StoreID        string
}

// CurrentV2ValidationResult is the closed promotable PASS receipt ABI.
type CurrentV2ValidationResult struct {
	Schema              string `json:"schema"`
	CurrentStoreID      string `json:"current_store_id"`
	AggregateSchemaID   string `json:"aggregate_schema_id"`
	InstancePath        string `json:"instance_path"`
	InstanceSHA256      string `json:"instance_sha256"`
	ValidatedSemanticID string `json:"validated_semantic_id"`
	Result              string `json:"result"`
	PromotionEligible   bool   `json:"promotion_eligible"`
	SealEligible        bool   `json:"seal_eligible"`
	ResultID            string `json:"result_id"`
}

// DraftValidationError is the stable fail-closed rejection type emitted by the
// bounded Draft 2020-12 compiler and instance evaluator.
type DraftValidationError struct {
	Code     string
	Location string
	Detail   string
}

func (failure *DraftValidationError) Error() string {
	return fmt.Sprintf("%s at %s: %s", failure.Code, failure.Location, failure.Detail)
}

// StoreID returns the independently reconstructed current store identity.
func (store *CurrentV2) StoreID() string { return store.manifest.StoreID }

// Validate accepts only the frozen aggregate and semantic-input pair.
func (store *CurrentV2) Validate(
	aggregateSchemaID string,
	instancePath string,
) (CurrentV2ValidationResult, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	member := store.manifest.Members[2]
	semantic := store.manifest.JSONResolutionSemanticInput
	if aggregateSchemaID != member.SchemaID || instancePath != semantic.Path {
		return CurrentV2ValidationResult{}, errors.New(
			"current validation pair is outside the frozen semantic input",
		)
	}
	schemaRaw, err := readRegularAt(store.root, member.Path, 0644)
	if err != nil {
		return CurrentV2ValidationResult{}, err
	}
	instanceRaw, err := readRegularAt(store.root, semantic.Path, 0644)
	if err != nil {
		return CurrentV2ValidationResult{}, err
	}
	if uint64(len(schemaRaw)) != member.BytesU64 || shaHex(schemaRaw) != member.SHA256 ||
		uint64(len(instanceRaw)) != semantic.BytesU64 || shaHex(instanceRaw) != semantic.SHA256 {
		return CurrentV2ValidationResult{}, errors.New("current validation input drift")
	}
	schemaValue, err := parseStrictJSON(schemaRaw)
	if err != nil {
		return CurrentV2ValidationResult{}, err
	}
	schema, ok := schemaValue.(jsonObject)
	if !ok {
		return CurrentV2ValidationResult{}, errors.New("current aggregate schema is not an object")
	}
	instance, err := parseStrictJSON(instanceRaw)
	if err != nil {
		return CurrentV2ValidationResult{}, err
	}
	if schemaID, ok := schema.values["$id"].(string); !ok ||
		schemaID != member.SchemaID || schemaID != member.RootSchemaIdentity {
		return CurrentV2ValidationResult{}, errors.New("current aggregate schema identity drift")
	}
	resolved, retained, advanced, err := closureIDs(schema, "v2")
	if err != nil || resolved != member.ResolvedRefSetID ||
		retained != member.RetainedDefinitionSetID ||
		advanced != member.AdvancedDefinitionSetID {
		return CurrentV2ValidationResult{}, errors.New("current aggregate closure drift")
	}
	semanticID, err := objectID(
		"tetra.roadmap.json-resolution-semantic-input.v2", instance,
	)
	if err != nil || semanticID != semantic.SemanticID {
		return CurrentV2ValidationResult{}, errors.New("current semantic identity drift")
	}
	if err := validateExactDraft202012(schema, instance); err != nil {
		return CurrentV2ValidationResult{}, err
	}
	return buildCurrentValidationResult(store.manifest, instance)
}

func buildCurrentValidationResult(
	manifest currentManifest,
	semanticValue any,
) (CurrentV2ValidationResult, error) {
	semantic := manifest.JSONResolutionSemanticInput
	aggregate := manifest.Members[2]
	validatedSemanticID, err := objectID(
		"tetra.v1.roadmap.validated-semantic-instance.v1", semanticValue,
	)
	if err != nil {
		return CurrentV2ValidationResult{}, err
	}
	result := CurrentV2ValidationResult{
		Schema:              "tetra.v1.roadmap.current-validation-result.v1",
		CurrentStoreID:      manifest.StoreID,
		AggregateSchemaID:   aggregate.SchemaID,
		InstancePath:        semantic.Path,
		InstanceSHA256:      semantic.SHA256,
		ValidatedSemanticID: validatedSemanticID,
		Result:              "PASS",
		PromotionEligible:   true,
		SealEligible:        true,
	}
	preimage := objectValuePairs(
		"schema", result.Schema,
		"current_store_id", result.CurrentStoreID,
		"aggregate_schema_id", result.AggregateSchemaID,
		"instance_path", result.InstancePath,
		"instance_sha256", result.InstanceSHA256,
		"validated_semantic_id", result.ValidatedSemanticID,
		"result", result.Result,
		"promotion_eligible", result.PromotionEligible,
		"seal_eligible", result.SealEligible,
	)
	result.ResultID, err = objectID(
		"tetra.v1.roadmap.current-validation-result.v1", preimage,
	)
	if err != nil {
		return CurrentV2ValidationResult{}, err
	}
	return result, nil
}

var draft202012Keywords = map[string]struct{}{
	"$defs": {}, "$id": {}, "$ref": {}, "$schema": {},
	"additionalProperties": {}, "const": {}, "enum": {}, "items": {},
	"maxItems": {}, "maxLength": {}, "maximum": {}, "minItems": {},
	"minimum": {}, "minLength": {}, "oneOf": {}, "pattern": {},
	"properties": {}, "required": {}, "title": {}, "type": {},
	"uniqueItems": {},
}

var draft202012Types = map[string]struct{}{
	"array": {}, "boolean": {}, "integer": {}, "null": {}, "number": {},
	"object": {}, "string": {},
}

type draft202012Engine struct {
	root  jsonObject
	steps uint64
}

func draftFailure(code, location, format string, arguments ...any) error {
	return &DraftValidationError{
		Code: code, Location: location, Detail: fmt.Sprintf(format, arguments...),
	}
}

func (engine *draft202012Engine) step(location string) error {
	engine.steps++
	if engine.steps > maxDraftEvaluationStep {
		return draftFailure(
			"DRAFT_EVALUATION_LIMIT", location, "evaluation step limit exceeded",
		)
	}
	return nil
}

func validateExactDraft202012(schema jsonObject, instance any) error {
	if dialect, ok := schema.values["$schema"].(string); !ok || dialect != draft202012Dialect {
		return draftFailure(
			"DRAFT_SCHEMA_REJECTED", "#", "root is not the exact Draft 2020-12 schema",
		)
	}
	engine := &draft202012Engine{root: schema}
	if err := engine.compile(schema, "#", 0); err != nil {
		return err
	}
	return engine.validate(schema, instance, "#", "$", 0)
}

func (engine *draft202012Engine) resolve(reference string) (any, error) {
	if reference == "#" {
		return engine.root, nil
	}
	if !strings.HasPrefix(reference, "#/") {
		return nil, draftFailure(
			"DRAFT_SCHEMA_REJECTED", reference,
			"external or non-pointer schema reference is forbidden",
		)
	}
	var current any = engine.root
	for _, raw := range strings.Split(reference[2:], "/") {
		token := strings.ReplaceAll(strings.ReplaceAll(raw, "~1", "/"), "~0", "~")
		switch typed := current.(type) {
		case jsonObject:
			value, exists := typed.values[token]
			if !exists {
				return nil, draftFailure(
					"DRAFT_SCHEMA_REJECTED", reference, "unresolved local schema reference",
				)
			}
			current = value
		case []any:
			if token == "" || strings.Trim(token, "0123456789") != "" {
				return nil, draftFailure(
					"DRAFT_SCHEMA_REJECTED", reference, "unresolved local schema reference",
				)
			}
			index, err := strconv.ParseUint(token, 10, 63)
			if err != nil || index >= uint64(len(typed)) {
				return nil, draftFailure(
					"DRAFT_SCHEMA_REJECTED", reference, "unresolved local schema reference",
				)
			}
			current = typed[index]
		default:
			return nil, draftFailure(
				"DRAFT_SCHEMA_REJECTED", reference, "unresolved local schema reference",
			)
		}
	}
	switch current.(type) {
	case jsonObject, bool:
		return current, nil
	default:
		return nil, draftFailure(
			"DRAFT_SCHEMA_REJECTED", reference, "reference does not name a schema",
		)
	}
}

func (engine *draft202012Engine) compile(schema any, location string, depth int) error {
	if err := engine.step(location); err != nil {
		return err
	}
	if depth > maxDraftSchemaDepth {
		return draftFailure("DRAFT_SCHEMA_REJECTED", location, "schema depth exceeds limit")
	}
	if _, ok := schema.(bool); ok {
		return nil
	}
	object, ok := schema.(jsonObject)
	if !ok {
		return draftFailure(
			"DRAFT_SCHEMA_REJECTED", location, "schema is not an object or boolean",
		)
	}
	for _, keyword := range object.keys {
		if _, allowed := draft202012Keywords[keyword]; !allowed {
			return draftFailure(
				"DRAFT_SCHEMA_REJECTED", location, "unsupported schema keyword %q", keyword,
			)
		}
	}
	if dialect, exists := object.values["$schema"]; exists {
		if dialect != draft202012Dialect {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "wrong schema dialect")
		}
	}
	for _, keyword := range []string{"$id", "title"} {
		if value, exists := object.values[keyword]; exists {
			if _, ok := value.(string); !ok {
				return draftFailure(
					"DRAFT_SCHEMA_REJECTED", location, "non-string %s", keyword,
				)
			}
		}
	}
	if value, exists := object.values["$ref"]; exists {
		reference, ok := value.(string)
		if !ok {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "non-string $ref")
		}
		if _, err := engine.resolve(reference); err != nil {
			return err
		}
	}
	if value, exists := object.values["type"]; exists {
		typeName, ok := value.(string)
		if !ok {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "unsupported type")
		}
		if _, allowed := draft202012Types[typeName]; !allowed {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "unsupported type")
		}
	}
	if value, exists := object.values["required"]; exists {
		required, ok := value.([]any)
		if !ok {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "invalid required list")
		}
		seen := make(map[string]struct{}, len(required))
		for _, item := range required {
			key, ok := item.(string)
			if !ok {
				return draftFailure("DRAFT_SCHEMA_REJECTED", location, "invalid required list")
			}
			if _, duplicate := seen[key]; duplicate {
				return draftFailure("DRAFT_SCHEMA_REJECTED", location, "invalid required list")
			}
			seen[key] = struct{}{}
		}
	}
	for _, keyword := range []string{"properties", "$defs"} {
		value, exists := object.values[keyword]
		if !exists {
			continue
		}
		children, ok := value.(jsonObject)
		if !ok {
			return draftFailure(
				"DRAFT_SCHEMA_REJECTED", location, "invalid %s", keyword,
			)
		}
		for _, key := range children.keys {
			if err := engine.compile(
				children.values[key], location+"/"+keyword+"/"+escapePointer(key), depth+1,
			); err != nil {
				return err
			}
		}
	}
	if value, exists := object.values["additionalProperties"]; exists {
		switch typed := value.(type) {
		case bool:
		case jsonObject:
			if err := engine.compile(typed, location+"/additionalProperties", depth+1); err != nil {
				return err
			}
		default:
			return draftFailure(
				"DRAFT_SCHEMA_REJECTED", location, "invalid additionalProperties",
			)
		}
	}
	if value, exists := object.values["items"]; exists {
		if err := engine.compile(value, location+"/items", depth+1); err != nil {
			return err
		}
	}
	if value, exists := object.values["oneOf"]; exists {
		alternatives, ok := value.([]any)
		if !ok || len(alternatives) == 0 {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "empty or invalid oneOf")
		}
		for index, alternative := range alternatives {
			if err := engine.compile(
				alternative, location+"/oneOf/"+strconv.Itoa(index), depth+1,
			); err != nil {
				return err
			}
		}
	}
	if value, exists := object.values["enum"]; exists {
		values, ok := value.([]any)
		if !ok || len(values) == 0 {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "empty or invalid enum")
		}
		seen := make(map[string]struct{}, len(values))
		for _, candidate := range values {
			marker, err := jcs(candidate)
			if err != nil {
				return draftFailure("DRAFT_SCHEMA_REJECTED", location, "invalid enum member")
			}
			if _, duplicate := seen[string(marker)]; duplicate {
				return draftFailure("DRAFT_SCHEMA_REJECTED", location, "duplicate enum member")
			}
			seen[string(marker)] = struct{}{}
		}
	}
	for _, keyword := range []string{"minItems", "maxItems", "minLength", "maxLength"} {
		if value, exists := object.values[keyword]; exists {
			integer, ok := value.(int64)
			if !ok || integer < 0 {
				return draftFailure("DRAFT_SCHEMA_REJECTED", location, "invalid %s", keyword)
			}
		}
	}
	if boundsInverted(object, "minItems", "maxItems") {
		return draftFailure("DRAFT_SCHEMA_REJECTED", location, "inverted item bounds")
	}
	if boundsInverted(object, "minLength", "maxLength") {
		return draftFailure("DRAFT_SCHEMA_REJECTED", location, "inverted string bounds")
	}
	for _, keyword := range []string{"minimum", "maximum"} {
		if value, exists := object.values[keyword]; exists {
			if _, ok := value.(int64); !ok {
				return draftFailure("DRAFT_SCHEMA_REJECTED", location, "invalid %s", keyword)
			}
		}
	}
	if boundsInverted(object, "minimum", "maximum") {
		return draftFailure("DRAFT_SCHEMA_REJECTED", location, "inverted numeric bounds")
	}
	if value, exists := object.values["uniqueItems"]; exists {
		if _, ok := value.(bool); !ok {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "invalid uniqueItems")
		}
	}
	if value, exists := object.values["pattern"]; exists {
		pattern, ok := value.(string)
		if !ok {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "non-string pattern")
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return draftFailure("DRAFT_SCHEMA_REJECTED", location, "invalid pattern: %v", err)
		}
	}
	return nil
}

func boundsInverted(schema jsonObject, minimumKey, maximumKey string) bool {
	minimum, hasMinimum := schema.values[minimumKey].(int64)
	maximum, hasMaximum := schema.values[maximumKey].(int64)
	return hasMinimum && hasMaximum && minimum > maximum
}

func (engine *draft202012Engine) validate(
	schema any,
	instance any,
	schemaLocation string,
	instanceLocation string,
	depth int,
) error {
	if err := engine.step(schemaLocation + " for " + instanceLocation); err != nil {
		return err
	}
	if depth > maxDraftSchemaDepth {
		return draftFailure(
			"DRAFT_INSTANCE_REJECTED", instanceLocation, "instance validation depth exceeds limit",
		)
	}
	if allowed, ok := schema.(bool); ok {
		if allowed {
			return nil
		}
		return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "false schema rejects")
	}
	object, ok := schema.(jsonObject)
	if !ok {
		return draftFailure("DRAFT_SCHEMA_REJECTED", schemaLocation, "invalid compiled schema")
	}
	if reference, exists := object.values["$ref"].(string); exists {
		target, err := engine.resolve(reference)
		if err != nil {
			return err
		}
		if err := engine.validate(target, instance, reference, instanceLocation, depth+1); err != nil {
			return err
		}
	}
	if typeName, exists := object.values["type"].(string); exists &&
		!draftTypeMatches(typeName, instance) {
		return draftFailure(
			"DRAFT_INSTANCE_REJECTED", instanceLocation, "type mismatch: want %s", typeName,
		)
	}
	if constant, exists := object.values["const"]; exists && !jsonSemanticEqual(constant, instance) {
		return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "const mismatch")
	}
	if raw, exists := object.values["enum"]; exists {
		matched := false
		for _, candidate := range raw.([]any) {
			matched = matched || jsonSemanticEqual(candidate, instance)
		}
		if !matched {
			return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "enum mismatch")
		}
	}
	if raw, exists := object.values["oneOf"]; exists {
		matches := 0
		for index, alternative := range raw.([]any) {
			err := engine.validate(
				alternative, instance,
				schemaLocation+"/oneOf/"+strconv.Itoa(index), instanceLocation, depth+1,
			)
			if err == nil {
				matches++
				continue
			}
			var rejection *DraftValidationError
			if !errors.As(err, &rejection) || rejection.Code == "DRAFT_EVALUATION_LIMIT" {
				return err
			}
		}
		if matches != 1 {
			return draftFailure(
				"DRAFT_INSTANCE_REJECTED", instanceLocation,
				"oneOf matched %d alternatives", matches,
			)
		}
	}
	if value, ok := instance.(jsonObject); ok {
		if raw, exists := object.values["required"]; exists {
			for _, item := range raw.([]any) {
				key := item.(string)
				if _, present := value.values[key]; !present {
					return draftFailure(
						"DRAFT_INSTANCE_REJECTED", instanceLocation,
						"missing required key %q", key,
					)
				}
			}
		}
		properties, _ := object.values["properties"].(jsonObject)
		additional, hasAdditional := object.values["additionalProperties"]
		for _, key := range value.keys {
			if property, exists := properties.values[key]; exists {
				if err := engine.validate(
					property, value.values[key], schemaLocation+"/properties/"+escapePointer(key),
					instanceLocation+"/"+escapePointer(key), depth+1,
				); err != nil {
					return err
				}
				continue
			}
			if !hasAdditional {
				continue
			}
			switch typed := additional.(type) {
			case bool:
				if !typed {
					return draftFailure(
						"DRAFT_INSTANCE_REJECTED", instanceLocation,
						"additional property %q", key,
					)
				}
			case jsonObject:
				if err := engine.validate(
					typed, value.values[key], schemaLocation+"/additionalProperties",
					instanceLocation+"/"+escapePointer(key), depth+1,
				); err != nil {
					return err
				}
			}
		}
	}
	if value, ok := instance.([]any); ok {
		if minimum, exists := object.values["minItems"].(int64); exists &&
			int64(len(value)) < minimum {
			return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "minItems mismatch")
		}
		if maximum, exists := object.values["maxItems"].(int64); exists &&
			int64(len(value)) > maximum {
			return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "maxItems mismatch")
		}
		if unique, _ := object.values["uniqueItems"].(bool); unique {
			seen := make(map[string]struct{}, len(value))
			for _, item := range value {
				marker, err := jcs(item)
				if err != nil {
					return err
				}
				if _, duplicate := seen[string(marker)]; duplicate {
					return draftFailure(
						"DRAFT_INSTANCE_REJECTED", instanceLocation, "uniqueItems mismatch",
					)
				}
				seen[string(marker)] = struct{}{}
			}
		}
		if itemSchema, exists := object.values["items"]; exists {
			for index, item := range value {
				if err := engine.validate(
					itemSchema, item, schemaLocation+"/items",
					instanceLocation+"/"+strconv.Itoa(index), depth+1,
				); err != nil {
					return err
				}
			}
		}
	}
	if value, ok := instance.(string); ok {
		length := int64(utf8.RuneCountInString(value))
		if minimum, exists := object.values["minLength"].(int64); exists && length < minimum {
			return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "minLength mismatch")
		}
		if maximum, exists := object.values["maxLength"].(int64); exists && length > maximum {
			return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "maxLength mismatch")
		}
		if pattern, exists := object.values["pattern"].(string); exists {
			if matched, _ := regexp.MatchString(pattern, value); !matched {
				return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "pattern mismatch")
			}
		}
	}
	if value, ok := instance.(int64); ok {
		if minimum, exists := object.values["minimum"].(int64); exists && value < minimum {
			return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "minimum mismatch")
		}
		if maximum, exists := object.values["maximum"].(int64); exists && value > maximum {
			return draftFailure("DRAFT_INSTANCE_REJECTED", instanceLocation, "maximum mismatch")
		}
	}
	return nil
}

func draftTypeMatches(expected string, value any) bool {
	switch expected {
	case "array":
		_, ok := value.([]any)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "integer", "number":
		_, ok := value.(int64)
		return ok
	case "null":
		return value == nil
	case "object":
		_, ok := value.(jsonObject)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	default:
		return false
	}
}

func jsonSemanticEqual(left, right any) bool {
	leftJCS, leftErr := jcs(left)
	rightJCS, rightErr := jcs(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJCS, rightJCS)
}

// Close releases the root descriptor owned by the typed store.
func (store *CurrentV2) Close() error {
	if store == nil {
		return nil
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.root == nil {
		return nil
	}
	err := store.root.Close()
	store.root = nil
	return err
}

// Resolve reads exactly one current schema through the retained root descriptor.
func (store *CurrentV2) Resolve(schemaID string) ([]byte, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	for _, member := range store.manifest.Members {
		if member.SchemaID == schemaID {
			raw, err := readRegularAt(store.root, member.Path, 0644)
			if err != nil {
				return nil, err
			}
			if uint64(len(raw)) != member.BytesU64 || shaHex(raw) != member.SHA256 {
				return nil, errors.New("current schema changed after store construction")
			}
			return raw, nil
		}
	}
	return nil, fmt.Errorf("current schema identity is absent: %s", schemaID)
}

type jsonObject struct {
	keys   []string
	values map[string]any
}

func parseStrictJSON(raw []byte) (any, error) {
	if len(raw) > maxJSONBytes {
		return nil, errors.New("JSON exceeds 32 MiB")
	}
	if bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return nil, errors.New("JSON BOM is forbidden")
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("JSON is not valid UTF-8")
	}
	if err := validateJSONStringEscapes(raw); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := parseJSONValue(decoder, 0)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("trailing JSON token")
		}
		return nil, fmt.Errorf("trailing JSON data: %w", err)
	}
	return value, nil
}

func validateJSONStringEscapes(raw []byte) error {
	inString := false
	for index := 0; index < len(raw); index++ {
		character := raw[index]
		if !inString {
			if character == '"' {
				inString = true
			}
			continue
		}
		if character == '"' {
			inString = false
			continue
		}
		if character != '\\' {
			if character < 0x20 {
				return errors.New("unescaped control character in JSON string")
			}
			continue
		}
		if index+1 >= len(raw) {
			return errors.New("truncated JSON string escape")
		}
		escape := raw[index+1]
		if escape != 'u' {
			if !strings.ContainsRune(`"\\/bfnrt`, rune(escape)) {
				return errors.New("invalid JSON string escape")
			}
			index++
			continue
		}
		unit, ok := parseHexQuad(raw, index+2)
		if !ok {
			return errors.New("invalid JSON Unicode escape")
		}
		index += 5
		if unit >= 0xd800 && unit <= 0xdbff {
			if index+6 >= len(raw) || raw[index+1] != '\\' || raw[index+2] != 'u' {
				return errors.New("unpaired high surrogate in JSON string")
			}
			low, ok := parseHexQuad(raw, index+3)
			if !ok || low < 0xdc00 || low > 0xdfff {
				return errors.New("unpaired high surrogate in JSON string")
			}
			index += 6
		} else if unit >= 0xdc00 && unit <= 0xdfff {
			return errors.New("unpaired low surrogate in JSON string")
		}
	}
	if inString {
		return errors.New("unterminated JSON string")
	}
	return nil
}

func parseHexQuad(raw []byte, start int) (uint16, bool) {
	if start < 0 || start+4 > len(raw) {
		return 0, false
	}
	var value uint16
	for _, character := range raw[start : start+4] {
		value <<= 4
		switch {
		case character >= '0' && character <= '9':
			value |= uint16(character - '0')
		case character >= 'a' && character <= 'f':
			value |= uint16(character-'a') + 10
		case character >= 'A' && character <= 'F':
			value |= uint16(character-'A') + 10
		default:
			return 0, false
		}
	}
	return value, true
}

func parseJSONValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > maxJSONDepth {
		return nil, errors.New("JSON depth exceeds 128")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	switch value := token.(type) {
	case json.Delim:
		switch value {
		case '{':
			object := jsonObject{values: make(map[string]any)}
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, fmt.Errorf("invalid object key: %w", err)
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, errors.New("object key is not a string")
				}
				if _, exists := object.values[key]; exists {
					return nil, fmt.Errorf("duplicate JSON key: %s", key)
				}
				child, err := parseJSONValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				object.keys = append(object.keys, key)
				object.values[key] = child
			}
			if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
				return nil, errors.New("unterminated JSON object")
			}
			return object, nil
		case '[':
			var result []any
			for decoder.More() {
				child, err := parseJSONValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				result = append(result, child)
			}
			if end, err := decoder.Token(); err != nil || end != json.Delim(']') {
				return nil, errors.New("unterminated JSON array")
			}
			return result, nil
		default:
			return nil, errors.New("unexpected closing delimiter")
		}
	case json.Number:
		text := value.String()
		if strings.ContainsAny(text, ".eE") {
			return nil, errors.New("floating-point JSON numbers are forbidden")
		}
		integer, err := strconv.ParseInt(text, 10, 64)
		if err != nil || integer < -9007199254740991 || integer > 9007199254740991 {
			return nil, errors.New("JSON integer is outside I-JSON")
		}
		return integer, nil
	default:
		return value, nil
	}
}

func decodeClosed(raw []byte, target any, rootKeys []string) (jsonObject, error) {
	parsed, err := parseStrictJSON(raw)
	if err != nil {
		return jsonObject{}, err
	}
	root, ok := parsed.(jsonObject)
	if !ok {
		return jsonObject{}, errors.New("manifest root is not an object")
	}
	if !equalStrings(root.keys, rootKeys) {
		return jsonObject{}, fmt.Errorf("manifest root key/order mismatch: %v", root.keys)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return jsonObject{}, fmt.Errorf("closed manifest decode: %w", err)
	}
	return root, nil
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func writeJCS(output *bytes.Buffer, value any) error {
	switch typed := value.(type) {
	case nil:
		output.WriteString("null")
	case bool:
		output.WriteString(strconv.FormatBool(typed))
	case string:
		if err := writeJSONString(output, typed); err != nil {
			return err
		}
	case int64:
		output.WriteString(strconv.FormatInt(typed, 10))
	case uint64:
		output.WriteString(strconv.FormatUint(typed, 10))
	case []any:
		output.WriteByte('[')
		for index, child := range typed {
			if index != 0 {
				output.WriteByte(',')
			}
			if err := writeJCS(output, child); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case jsonObject:
		keys := append([]string(nil), typed.keys...)
		sort.Slice(keys, func(left, right int) bool {
			return utf16Less(keys[left], keys[right])
		})
		output.WriteByte('{')
		for index, key := range keys {
			if index != 0 {
				output.WriteByte(',')
			}
			if err := writeJSONString(output, key); err != nil {
				return err
			}
			output.WriteByte(':')
			if err := writeJCS(output, typed.values[key]); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	default:
		return fmt.Errorf("unsupported JCS value %T", value)
	}
	return nil
}

func writeJSONString(output *bytes.Buffer, value string) error {
	if !utf8.ValidString(value) {
		return errors.New("JCS string is not valid UTF-8")
	}
	const hexDigits = "0123456789abcdef"
	output.WriteByte('"')
	for _, character := range value {
		switch character {
		case '"':
			output.WriteString(`\"`)
		case '\\':
			output.WriteString(`\\`)
		case '\b':
			output.WriteString(`\b`)
		case '\t':
			output.WriteString(`\t`)
		case '\n':
			output.WriteString(`\n`)
		case '\f':
			output.WriteString(`\f`)
		case '\r':
			output.WriteString(`\r`)
		default:
			if character < 0x20 {
				output.WriteString(`\u00`)
				output.WriteByte(hexDigits[byte(character)>>4])
				output.WriteByte(hexDigits[byte(character)&0x0f])
			} else {
				output.WriteRune(character)
			}
		}
	}
	output.WriteByte('"')
	return nil
}

func utf16Less(left, right string) bool {
	leftUnits := utf16.Encode([]rune(left))
	rightUnits := utf16.Encode([]rune(right))
	limit := len(leftUnits)
	if len(rightUnits) < limit {
		limit = len(rightUnits)
	}
	for index := 0; index < limit; index++ {
		if leftUnits[index] != rightUnits[index] {
			return leftUnits[index] < rightUnits[index]
		}
	}
	return len(leftUnits) < len(rightUnits)
}

func jcs(value any) ([]byte, error) {
	var output bytes.Buffer
	if err := writeJCS(&output, value); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

// CanonicalizeRFC8785 parses one bounded I-JSON value and emits exact RFC 8785
// canonical JSON bytes for cross-language golden-vector replay.
func CanonicalizeRFC8785(raw []byte) ([]byte, error) {
	value, err := parseStrictJSON(raw)
	if err != nil {
		return nil, err
	}
	return jcs(value)
}

func objectID(domain string, value any) (string, error) {
	payload, err := jcs(value)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	hash.Write([]byte(domain))
	hash.Write([]byte{0})
	var framed [8]byte
	binary.BigEndian.PutUint64(framed[:], uint64(len(payload)))
	hash.Write(framed[:])
	hash.Write(payload)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func rootWithout(root jsonObject, omitted string) jsonObject {
	result := jsonObject{values: make(map[string]any)}
	for _, key := range root.keys {
		if key == omitted {
			continue
		}
		result.keys = append(result.keys, key)
		result.values[key] = root.values[key]
	}
	return result
}

type fileIdentity struct {
	device uint64
	inode  uint64
	mode   uint64
}

func readRegularAt(root *os.File, relative string, requiredMode os.FileMode) ([]byte, error) {
	raw, _, err := readRegularAtIdentity(root, relative, requiredMode)
	return raw, err
}

func readRegularAtIdentity(
	root *os.File,
	relative string,
	requiredMode os.FileMode,
) ([]byte, fileIdentity, error) {
	if root == nil {
		return nil, fileIdentity{}, errors.New("store root descriptor is closed")
	}
	clean := path.Clean(relative)
	if clean != relative || clean == "." || strings.HasPrefix(clean, "../") ||
		strings.HasPrefix(clean, "/") || strings.ContainsRune(clean, '\x00') {
		return nil, fileIdentity{}, fmt.Errorf("path is not normalized: %q", relative)
	}
	parts := strings.Split(clean, "/")
	parent, err := syscall.Dup(int(root.Fd()))
	if err != nil {
		return nil, fileIdentity{}, fmt.Errorf("duplicate root fd: %w", err)
	}
	defer func() { _ = syscall.Close(parent) }()
	for _, component := range parts[:len(parts)-1] {
		next, err := syscall.Openat(
			parent,
			component,
			syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,
			0,
		)
		if err != nil {
			return nil, fileIdentity{}, fmt.Errorf("open directory %s: %w", component, err)
		}
		syscall.Close(parent)
		parent = next
	}
	fd, err := syscall.Openat(
		parent,
		parts[len(parts)-1],
		syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,
		0,
	)
	if err != nil {
		return nil, fileIdentity{}, fmt.Errorf("open regular file %s: %w", relative, err)
	}
	file := os.NewFile(uintptr(fd), relative)
	if file == nil {
		syscall.Close(fd)
		return nil, fileIdentity{}, errors.New("create os.File from descriptor")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fileIdentity{}, fmt.Errorf("stat %s: %w", relative, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fileIdentity{}, fmt.Errorf("not a regular file: %s", relative)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil, fileIdentity{}, fmt.Errorf("stat identity unavailable for %s", relative)
	}
	unixMode := os.FileMode(stat.Mode & 07777)
	if requiredMode != 0 && unixMode != requiredMode {
		return nil, fileIdentity{}, fmt.Errorf("mode mismatch for %s: %04o", relative, unixMode)
	}
	if requiredMode != 0 && stat.Nlink != 1 {
		return nil, fileIdentity{}, fmt.Errorf(
			"link-count mismatch for %s: %d", relative, stat.Nlink,
		)
	}
	if requiredMode != 0 {
		count, _, errno := syscall.Syscall(
			syscall.SYS_FLISTXATTR, uintptr(fd), 0, 0,
		)
		if errno != 0 {
			return nil, fileIdentity{}, fmt.Errorf("inspect xattrs for %s: %w", relative, errno)
		}
		if count != 0 {
			return nil, fileIdentity{}, fmt.Errorf("xattrs are forbidden for %s", relative)
		}
	}
	if info.Size() < 0 || info.Size() > maxJSONBytes {
		return nil, fileIdentity{}, fmt.Errorf("file size outside bound: %s", relative)
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxJSONBytes+1))
	if err != nil {
		return nil, fileIdentity{}, err
	}
	var after syscall.Stat_t
	if err := syscall.Fstat(fd, &after); err != nil {
		return nil, fileIdentity{}, fmt.Errorf("restat %s: %w", relative, err)
	}
	if stat.Dev != after.Dev || stat.Ino != after.Ino || stat.Mode != after.Mode ||
		stat.Nlink != after.Nlink || stat.Size != after.Size || int64(len(raw)) != after.Size {
		return nil, fileIdentity{}, fmt.Errorf("file changed during read: %s", relative)
	}
	if requiredMode != 0 {
		count, _, errno := syscall.Syscall(
			syscall.SYS_FLISTXATTR, uintptr(fd), 0, 0,
		)
		if errno != 0 {
			return nil, fileIdentity{}, fmt.Errorf("reinspect xattrs for %s: %w", relative, errno)
		}
		if count != 0 {
			return nil, fileIdentity{}, fmt.Errorf("xattrs changed during read for %s", relative)
		}
	}
	return raw, fileIdentity{
		device: uint64(stat.Dev), inode: stat.Ino,
		mode: uint64(unixMode),
	}, nil
}

func directoryIdentityAt(root *os.File, relative string) (fileIdentity, error) {
	clean := path.Clean(relative)
	if clean != relative || clean == "." || strings.HasPrefix(clean, "../") ||
		strings.HasPrefix(clean, "/") || strings.ContainsRune(clean, '\x00') {
		return fileIdentity{}, fmt.Errorf("path is not normalized: %q", relative)
	}
	parent, err := syscall.Dup(int(root.Fd()))
	if err != nil {
		return fileIdentity{}, err
	}
	defer func() { _ = syscall.Close(parent) }()
	for _, component := range strings.Split(clean, "/") {
		next, err := syscall.Openat(
			parent, component,
			syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,
			0,
		)
		if err != nil {
			return fileIdentity{}, fmt.Errorf("open directory %s: %w", component, err)
		}
		_ = syscall.Close(parent)
		parent = next
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(parent, &stat); err != nil {
		return fileIdentity{}, err
	}
	return fileIdentity{
		device: uint64(stat.Dev), inode: stat.Ino,
		mode: uint64(stat.Mode & 07777),
	}, nil
}

func shaHex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func validSHA(value string) bool {
	_, err := hex.DecodeString(value)
	return len(value) == 64 && err == nil && strings.ToLower(value) == value
}

func retainRoot(root *os.File, label string) (*os.File, error) {
	fd, err := syscall.Dup(int(root.Fd()))
	if err != nil {
		return nil, fmt.Errorf("retain %s root descriptor: %w", label, err)
	}
	retained := os.NewFile(uintptr(fd), label+"-root")
	if retained == nil {
		_ = syscall.Close(fd)
		return nil, fmt.Errorf("retain %s root descriptor", label)
	}
	return retained, nil
}

func schemaMember(root *os.File, relative, generation string) (MemberV2, error) {
	raw, err := readRegularAt(root, relative, 0644)
	if err != nil {
		return MemberV2{}, err
	}
	parsed, err := parseStrictJSON(raw)
	if err != nil {
		return MemberV2{}, fmt.Errorf("parse schema %s: %w", relative, err)
	}
	document, ok := parsed.(jsonObject)
	if !ok {
		return MemberV2{}, errors.New("schema root is not an object")
	}
	schemaID, ok := document.values["$id"].(string)
	if !ok || !strings.HasPrefix(schemaID, "https://tetra.invalid/schema/") {
		return MemberV2{}, fmt.Errorf("invalid schema $id: %s", relative)
	}
	if generation == "v2" && !strings.HasSuffix(schemaID, ".v2") {
		return MemberV2{}, fmt.Errorf("current member is not v2: %s", relative)
	}
	if generation == "v1" && strings.HasSuffix(schemaID, ".v2") {
		return MemberV2{}, fmt.Errorf("historical member is v2: %s", relative)
	}
	resolved, retained, advanced, err := closureIDs(document, generation)
	if err != nil {
		return MemberV2{}, err
	}
	return MemberV2{
		Path: relative, SchemaID: schemaID, RootSchemaIdentity: schemaID,
		BytesU64: uint64(len(raw)), SHA256: shaHex(raw),
		ResolvedRefSetID: resolved, RetainedDefinitionSetID: retained,
		AdvancedDefinitionSetID: advanced,
	}, nil
}

type closureRow struct {
	pointer   string
	keyword   string
	reference string
	fragment  string
}

func closureIDs(root jsonObject, generation string) (string, string, string, error) {
	var references, retained, advanced []closureRow
	if err := walkSchema(root, "", func(pointer string, value any) error {
		object, ok := value.(jsonObject)
		if !ok {
			return nil
		}
		for _, keyword := range []string{"$ref", "$dynamicRef"} {
			if raw, exists := object.values[keyword]; exists {
				reference, ok := raw.(string)
				if !ok {
					return errors.New("schema reference is not a string")
				}
				if generation == "v2" && aggregateV1BackEdge(reference) {
					return fmt.Errorf("v2 aggregate back-edge: %s", reference)
				}
				references = append(references, closureRow{
					pointer: pointer, keyword: keyword, reference: reference,
				})
			}
		}
		if strings.HasPrefix(pointer, "/$defs/") &&
			strings.Count(pointer, "/") == 2 {
			fragment, err := jcs(object)
			if err != nil {
				return err
			}
			row := closureRow{pointer: pointer, fragment: shaHex(fragment)}
			if strings.HasSuffix(pointer, "V1") {
				retained = append(retained, row)
			} else {
				advanced = append(advanced, row)
			}
		}
		return nil
	}); err != nil {
		return "", "", "", err
	}
	sort.Slice(references, func(i, j int) bool {
		left := references[i]
		right := references[j]
		if left.pointer != right.pointer {
			return left.pointer < right.pointer
		}
		if left.keyword != right.keyword {
			return left.keyword < right.keyword
		}
		return left.reference < right.reference
	})
	sort.Slice(retained, func(i, j int) bool { return retained[i].pointer < retained[j].pointer })
	sort.Slice(advanced, func(i, j int) bool { return advanced[i].pointer < advanced[j].pointer })
	refValue := make([]any, 0, len(references))
	for _, row := range references {
		refValue = append(refValue, objectFromPairs(
			"pointer", row.pointer, "keyword", row.keyword,
			"reference", row.reference,
		))
	}
	definitionValue := func(rows []closureRow) []any {
		result := make([]any, 0, len(rows))
		for _, row := range rows {
			result = append(result, objectFromPairs(
				"pointer", row.pointer, "fragment_sha256", row.fragment,
			))
		}
		return result
	}
	resolvedID, err := objectID("tetra.roadmap.resolved-reference-set.v1", refValue)
	if err != nil {
		return "", "", "", err
	}
	retainedID, err := objectID(
		"tetra.roadmap.retained-definition-set.v1", definitionValue(retained),
	)
	if err != nil {
		return "", "", "", err
	}
	advancedID, err := objectID(
		"tetra.roadmap.advanced-definition-set.v1", definitionValue(advanced),
	)
	return resolvedID, retainedID, advancedID, err
}

func objectFromPairs(pairs ...string) jsonObject {
	result := jsonObject{values: make(map[string]any)}
	for index := 0; index < len(pairs); index += 2 {
		result.keys = append(result.keys, pairs[index])
		result.values[pairs[index]] = pairs[index+1]
	}
	return result
}

func objectValuePairs(pairs ...any) jsonObject {
	result := jsonObject{values: make(map[string]any)}
	for index := 0; index < len(pairs); index += 2 {
		key, ok := pairs[index].(string)
		if !ok {
			panic("objectValuePairs key is not a string")
		}
		result.keys = append(result.keys, key)
		result.values[key] = pairs[index+1]
	}
	return result
}

func aggregateV1BackEdge(reference string) bool {
	families := []string{
		"roadmap-execution-kernel.v1", "roadmap-execution-receipts.v1",
		"roadmap-json-resolution.v1", "roadmap-output-content-registry.v1",
		"roadmap-proof-cases.v1", "roadmap-proof-registry.v1",
	}
	for _, family := range families {
		if strings.Contains(reference, family) {
			return true
		}
	}
	return false
}

func escapePointer(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "~", "~0"), "/", "~1")
}

func walkSchema(value any, pointer string, visit func(string, any) error) error {
	if err := visit(pointer, value); err != nil {
		return err
	}
	switch typed := value.(type) {
	case jsonObject:
		keys := append([]string(nil), typed.keys...)
		sort.Strings(keys)
		for _, key := range keys {
			if err := walkSchema(
				typed.values[key], pointer+"/"+escapePointer(key), visit,
			); err != nil {
				return err
			}
		}
	case []any:
		for index, child := range typed {
			if err := walkSchema(
				child, pointer+"/"+strconv.Itoa(index), visit,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func topologyConstants(root jsonObject) [4][]int64 {
	var constants [4][]int64
	_ = walkSchema(root, "", func(_ string, value any) error {
		object, ok := value.(jsonObject)
		if !ok {
			return nil
		}
		properties, ok := object.values["properties"].(jsonObject)
		if !ok {
			return nil
		}
		keys := [...]string{
			"product_task_count", "product_hard_edge_count",
			"unified_task_count", "unified_hard_edge_count",
		}
		for index, key := range keys {
			property, ok := properties.values[key].(jsonObject)
			if !ok {
				continue
			}
			constant, ok := property.values["const"].(int64)
			if !ok {
				continue
			}
			constants[index] = append(constants[index], constant)
		}
		return nil
	})
	return constants
}

func requireTopology(rawDocuments [][]byte, expected [4]int64) error {
	var observed [4][]int64
	for _, raw := range rawDocuments {
		parsed, err := parseStrictJSON(raw)
		if err != nil {
			return err
		}
		root, ok := parsed.(jsonObject)
		if !ok {
			return errors.New("topology schema root is not an object")
		}
		constants := topologyConstants(root)
		for index := range observed {
			observed[index] = append(observed[index], constants[index]...)
		}
	}
	for index, values := range observed {
		if len(values) == 0 {
			return fmt.Errorf("topology constant %d is absent", index)
		}
		for _, value := range values {
			if value != expected[index] {
				return fmt.Errorf(
					"topology constant %d mismatch: got %d want %d",
					index, value, expected[index],
				)
			}
		}
	}
	return nil
}

var currentRootKeys = []string{
	"schema", "mode", "generation", "member_count", "members",
	"json_resolution_semantic_input", "retained_definition_manifest_id",
	"advanced_definition_manifest_id", "source_manifest_id", "nonclaims",
	"store_id",
}

var currentMemberKeys = []string{
	"path", "schema_id", "root_schema_identity", "bytes_u64", "sha256",
	"resolved_ref_set_id", "retained_definition_set_id",
	"advanced_definition_set_id",
}

var currentSemanticKeys = []string{
	"path", "schema_identity", "bytes_u64", "sha256", "semantic_id",
}

func verifyCurrentManifestShape(root jsonObject) error {
	members, err := arrayObjects(root, "members")
	if err != nil || len(members) != len(currentMemberPaths) {
		return errors.New("current members shape mismatch")
	}
	for index, member := range members {
		if !equalStrings(member.keys, currentMemberKeys) {
			return fmt.Errorf("current member key/order mismatch at ordinal %d", index)
		}
	}
	semantic, ok := root.values["json_resolution_semantic_input"].(jsonObject)
	if !ok || !equalStrings(semantic.keys, currentSemanticKeys) {
		return errors.New("current semantic input key/order mismatch")
	}
	return nil
}

// NewCurrentV2 constructs only the generation-2 current store.
func NewCurrentV2(
	root *os.File,
	manifestBytes []byte,
	authority CurrentV2Authority,
) (*CurrentV2, error) {
	return newCurrentV2(root, manifestBytes, authority, nil)
}

func newCurrentV2(
	root *os.File,
	manifestBytes []byte,
	authority CurrentV2Authority,
	afterRetain func(*os.File),
) (*CurrentV2, error) {
	if root == nil {
		return nil, errors.New("current root descriptor is nil")
	}
	retainedRoot, err := retainRoot(root, "current-v2")
	if err != nil {
		return nil, err
	}
	rootTransferred := false
	defer func() {
		if !rootTransferred {
			_ = retainedRoot.Close()
		}
	}()
	root = retainedRoot
	if afterRetain != nil {
		afterRetain(retainedRoot)
	}
	if !validSHA(authority.ManifestSHA256) || !validSHA(authority.StoreID) ||
		shaHex(manifestBytes) != authority.ManifestSHA256 {
		return nil, errors.New("current authority manifest binding mismatch")
	}
	var manifest currentManifest
	parsedRoot, err := decodeClosed(manifestBytes, &manifest, currentRootKeys)
	if err != nil {
		return nil, err
	}
	if err := verifyCurrentManifestShape(parsedRoot); err != nil {
		return nil, err
	}
	if manifest.Schema != currentSchema || manifest.Mode != currentMode ||
		manifest.Generation != 2 || manifest.MemberCount != 6 ||
		len(manifest.Members) != 6 {
		return nil, errors.New("current manifest mode/generation/count mismatch")
	}
	for index, relative := range currentMemberPaths {
		member := manifest.Members[index]
		if member.Path != relative {
			return nil, errors.New("current member path/order mismatch")
		}
		if !strings.HasSuffix(member.SchemaID, ".v2") ||
			member.RootSchemaIdentity != member.SchemaID {
			return nil, errors.New("current manifest contains non-v2 aggregate identity")
		}
	}
	var documents [][]byte
	for index, relative := range currentMemberPaths {
		expected, err := schemaMember(root, relative, "v2")
		if err != nil {
			return nil, err
		}
		if manifest.Members[index] != expected {
			return nil, fmt.Errorf(
				"current member mismatch at ordinal %d: got %+v want %+v",
				index, manifest.Members[index], expected,
			)
		}
		raw, err := readRegularAt(root, relative, 0644)
		if err != nil {
			return nil, err
		}
		documents = append(documents, raw)
	}
	semanticRaw, err := readRegularAt(root, currentSemanticPath, 0644)
	if err != nil {
		return nil, err
	}
	semanticParsed, err := parseStrictJSON(semanticRaw)
	if err != nil {
		return nil, err
	}
	semanticID, err := objectID(
		"tetra.roadmap.json-resolution-semantic-input.v2", semanticParsed,
	)
	if err != nil {
		return nil, err
	}
	wantSemantic := semanticInputV2{
		Path:           currentSemanticPath,
		SchemaIdentity: "tetra.v1.roadmap.json-resolution.v2",
		BytesU64:       uint64(len(semanticRaw)), SHA256: shaHex(semanticRaw),
		SemanticID: semanticID,
	}
	if manifest.JSONResolutionSemanticInput != wantSemantic {
		return nil, errors.New("current semantic input mismatch")
	}
	aggregateValue, err := parseStrictJSON(documents[2])
	if err != nil {
		return nil, err
	}
	aggregate, ok := aggregateValue.(jsonObject)
	if !ok {
		return nil, errors.New("current JSON-resolution aggregate is not an object")
	}
	if err := requireTopology(documents, [4]int64{140, 306, 146, 312}); err != nil {
		return nil, err
	}
	retainedRows := make([]any, 0, len(manifest.Members))
	advancedRows := make([]any, 0, len(manifest.Members))
	sourceRows := make([]any, 0, len(manifest.Members)+1)
	for _, member := range manifest.Members {
		retainedRows = append(retainedRows, objectFromPairs(
			"path", member.Path,
			"definition_set_id", member.RetainedDefinitionSetID,
		))
		advancedRows = append(advancedRows, objectFromPairs(
			"path", member.Path,
			"definition_set_id", member.AdvancedDefinitionSetID,
		))
		sourceRows = append(sourceRows, objectFromPairs(
			"path", member.Path, "sha256", member.SHA256,
		))
	}
	sourceRows = append(sourceRows, objectFromPairs(
		"path", wantSemantic.Path, "sha256", wantSemantic.SHA256,
	))
	wantRetained, err := objectID(
		"tetra.roadmap.retained-definition-manifest.v1", retainedRows,
	)
	if err != nil || wantRetained != manifest.RetainedDefinitionManifestID {
		return nil, errors.New("current retained definition manifest mismatch")
	}
	wantAdvanced, err := objectID(
		"tetra.roadmap.advanced-definition-manifest.v1", advancedRows,
	)
	if err != nil || wantAdvanced != manifest.AdvancedDefinitionManifestID {
		return nil, errors.New("current advanced definition manifest mismatch")
	}
	wantSource, err := objectID(
		"tetra.roadmap.current-source-manifest.v2", sourceRows,
	)
	if err != nil || wantSource != manifest.SourceManifestID {
		return nil, errors.New("current source manifest mismatch")
	}
	wantNonclaims := []string{
		"NO_V1_AGGREGATE_MEMBER",
		"NO_SCHEMA_GENERATION_INFERENCE",
		"NO_RELEASE_PROMOTION",
	}
	if !equalStrings(manifest.Nonclaims, wantNonclaims) {
		return nil, errors.New("current nonclaims mismatch")
	}
	wantStoreID, err := objectID(
		"tetra.v1.roadmap.current-schema-store.v2",
		rootWithout(parsedRoot, "store_id"),
	)
	if err != nil {
		return nil, err
	}
	if manifest.StoreID != wantStoreID {
		return nil, errors.New("current store_id mismatch")
	}
	if manifest.StoreID != authority.StoreID {
		return nil, errors.New("current authority store binding mismatch")
	}
	if err := validateExactDraft202012(aggregate, semanticParsed); err != nil {
		return nil, fmt.Errorf("current semantic validation: %w", err)
	}
	rootTransferred = true
	return &CurrentV2{root: retainedRoot, manifest: manifest}, nil
}
