package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/controller"
)

const (
	evidenceEnvelopeSchema = "tetra.release.evidence-envelope.v1"
	compositionSchema      = "tetra.actor.runtime-integrated-composition.v1"
	compositionDomain      = "tetra.actor-runtime-integrated.provider-composition.v1\x00"

	actorRuntimeOwnerLocator = "compiler/internal/actorsrt/actor_runtime_owner_v1.go"
	runtimeAllocatorLocator  = "compiler/internal/runtimeabi/memory_allocator_v2.go"
	objectDigestLocator      = "compiler/internal/format/tobj/contract_digests_v1.go"
	objectKindLocator        = "compiler/internal/format/tobj/requirements_v1.go"

	dispatchPlanLocator = "compiler/internal/actorprogram/dispatch_plan_v2.go"

	supervisorRegistryLocator = "compiler/internal/runtimeabi/supervisor_factory_registry_v1.go"
	supervisorDispatchLocator = "compiler/internal/buildruntime/actors/" +
		"supervisor_factory_dispatch_linux_x64.go"
	supervisorContractLocator = "docs/contracts/actors/supervisor-factory-registry.v1.json"

	wireGeneratedLocator      = "compiler/internal/actorwire/generated_v1.go"
	wireSchemaContractLocator = "docs/contracts/actors/actor-wire-v1.schema.json"
)

type integrationParentSpec struct {
	Role            string
	TaskID          string
	ReportLocator   string
	ReportPath      string
	RequiredOutputs []string
}

type integrationParentVerdict struct {
	ReportSHA256   string                     `json:"report_sha256"`
	RequiredOutput []integrationOutputVerdict `json:"required_outputs"`
	Role           string                     `json:"role"`
	TaskID         string                     `json:"task_id"`
}

type integrationOutputVerdict struct {
	BytesU64 uint64 `json:"bytes_u64"`
	Locator  string `json:"locator"`
	SHA256   string `json:"sha256"`
}

type integrationVerdict struct {
	CompositionSHA256      string                     `json:"composition_sha256"`
	Kind32SHA256           string                     `json:"kind32_sha256"`
	Nonclaims              []string                   `json:"nonclaims"`
	ObjectCount            uint32                     `json:"object_count"`
	ObjectKind             uint32                     `json:"object_kind"`
	Parents                []integrationParentVerdict `json:"parents"`
	ProviderOwner          string                     `json:"provider_owner"`
	Schema                 string                     `json:"schema"`
	TargetNoteMaterialized bool                       `json:"target_note_materialized"`
	Verdict                string                     `json:"verdict"`
}

type flexibleUint64 struct {
	Set   bool
	Value uint64
}

func (value *flexibleUint64) UnmarshalJSON(raw []byte) error {
	text := strings.TrimSpace(string(raw))
	if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
		unquoted, err := strconv.Unquote(text)
		if err != nil {
			return err
		}
		text = unquoted
	}
	parsed, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid unsigned byte count %q", text)
	}
	value.Set = true
	value.Value = parsed
	return nil
}

type evidenceOutput struct {
	BytesU64 flexibleUint64 `json:"bytes_u64"`
	Kind     string         `json:"kind"`
	Locator  string         `json:"locator"`
	SHA256   string         `json:"sha256"`
}

type evidenceEnvelope struct {
	EnvelopeRootSHA256    string           `json:"envelope_root_sha256"`
	Outputs               []evidenceOutput `json:"outputs"`
	ProducerIdentity      string           `json:"producer_identity"`
	RunID                 string           `json:"run_id"`
	Schema                string           `json:"schema"`
	ScopedInputRootSHA256 string           `json:"scoped_input_root_sha256"`
	SourceCommit          string           `json:"source_commit"`
	SourceTreeSHA256      string           `json:"source_tree_sha256"`
	SourceWorktreeClean   bool             `json:"source_worktree_clean"`
	TaskID                string           `json:"task_id"`
	Verdict               string           `json:"verdict"`
}

func main() {
	repo := flag.String("repo", ".", "repository root")
	dispatchReport := flag.String(
		"dispatch-report",
		"",
		"optional V1-068P evidence report path inside the repository",
	)
	supervisionReport := flag.String(
		"supervision-report",
		"",
		"optional V1-068F evidence report path inside the repository",
	)
	wireReport := flag.String(
		"wire-report",
		"",
		"optional V1-069A evidence report path inside the repository",
	)
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "error: positional arguments are not permitted")
		os.Exit(2)
	}
	root, err := filepath.Abs(*repo)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: resolve repository root: %v\n", err)
		os.Exit(2)
	}
	parents := defaultIntegrationParents(root)
	for index, override := range []string{*dispatchReport, *supervisionReport, *wireReport} {
		if override == "" {
			continue
		}
		parents[index].ReportPath = resolveInsideRoot(root, override)
	}
	verdict, err := validateRuntimeIntegration(root, parents)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(verdict); err != nil {
		fmt.Fprintf(os.Stderr, "error: encode verdict: %v\n", err)
		os.Exit(1)
	}
}

func defaultIntegrationParents(root string) []integrationParentSpec {
	return []integrationParentSpec{
		{
			Role:          "PROGRAM_DISPATCH",
			TaskID:        "V1-068P",
			ReportLocator: "reports/v1_0/actors/actor-program-dispatch.json",
			ReportPath: filepath.Join(
				root,
				filepath.FromSlash("reports/v1_0/actors/actor-program-dispatch.json"),
			),
			RequiredOutputs: []string{dispatchPlanLocator},
		},
		{
			Role:          "FACTORY_SUPERVISION",
			TaskID:        "V1-068F",
			ReportLocator: "reports/v1_0/actors/actor-supervision.json",
			ReportPath: filepath.Join(
				root,
				filepath.FromSlash("reports/v1_0/actors/actor-supervision.json"),
			),
			RequiredOutputs: []string{
				supervisorRegistryLocator,
				supervisorDispatchLocator,
				supervisorContractLocator,
			},
		},
		{
			Role:          "WIRE_SCHEMA",
			TaskID:        "V1-069A",
			ReportLocator: "reports/v1_0/actors/actor-wire-schema.json",
			ReportPath: filepath.Join(
				root,
				filepath.FromSlash("reports/v1_0/actors/actor-wire-schema.json"),
			),
			RequiredOutputs: []string{
				wireGeneratedLocator,
				wireSchemaContractLocator,
			},
		},
	}
}

func validateRuntimeIntegration(
	root string,
	parents []integrationParentSpec,
) (integrationVerdict, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return integrationVerdict{}, fmt.Errorf("resolve repository root: %w", err)
	}
	if err := validateRoot(root); err != nil {
		return integrationVerdict{}, err
	}
	if err := validateParentComposition(root, parents); err != nil {
		return integrationVerdict{}, err
	}
	kind, digest, err := validateKind32Projections(root)
	if err != nil {
		return integrationVerdict{}, err
	}

	parentVerdicts := make([]integrationParentVerdict, 0, len(parents))
	for _, parent := range parents {
		verdict, err := validateParentEvidence(root, parent)
		if err != nil {
			return integrationVerdict{}, fmt.Errorf("%s parent: %w", parent.TaskID, err)
		}
		parentVerdicts = append(parentVerdicts, verdict)
	}
	composition := computeCompositionDigest(digest, parentVerdicts)
	return integrationVerdict{
		CompositionSHA256: composition,
		Kind32SHA256:      digest,
		Nonclaims: []string{
			"REMOTE_SEMANTIC_CLOSURE_REMAINS_DOWNSTREAM",
			"FINAL_TARGET_NOTE_REMAINS_V1_080_OWNED",
			"BROKER_PRODUCTION_REMAINS_DOWNSTREAM",
		},
		ObjectCount:            1,
		ObjectKind:             kind,
		Parents:                parentVerdicts,
		ProviderOwner:          "V1-068",
		Schema:                 compositionSchema,
		TargetNoteMaterialized: false,
		Verdict:                "PASS",
	}, nil
}

func validateRoot(root string) error {
	info, err := os.Lstat(root)
	if err != nil {
		return fmt.Errorf("inspect repository root: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("repository root must be a real directory")
	}
	return nil
}

func validateParentComposition(root string, parents []integrationParentSpec) error {
	if len(parents) != 3 {
		return fmt.Errorf("provider composition must contain exactly three parents")
	}
	want := defaultIntegrationParents(root)
	for index := range want {
		got := parents[index]
		expected := want[index]
		if got.Role != expected.Role || got.TaskID != expected.TaskID ||
			got.ReportLocator != expected.ReportLocator ||
			!equalStrings(got.RequiredOutputs, expected.RequiredOutputs) {
			return fmt.Errorf("provider composition row %d is not canonical", index)
		}
		if _, err := relativeInsideRoot(root, got.ReportPath); err != nil {
			return fmt.Errorf("provider composition row %d report: %w", index, err)
		}
	}
	return nil
}

func validateParentEvidence(
	root string,
	parent integrationParentSpec,
) (integrationParentVerdict, error) {
	reportDigest, reportBytes, err := controller.DigestOutputPath(parent.ReportPath, "file")
	if err != nil {
		return integrationParentVerdict{}, fmt.Errorf("digest report: %w", err)
	}
	raw, err := readRegularInsideRoot(root, parent.ReportPath)
	if err != nil {
		return integrationParentVerdict{}, fmt.Errorf("read report: %w", err)
	}
	if reportBytes != uint64(len(raw)) {
		return integrationParentVerdict{}, fmt.Errorf("report byte count changed while reading")
	}
	rawDigest := sha256.Sum256(raw)
	if hex.EncodeToString(rawDigest[:]) != reportDigest {
		return integrationParentVerdict{}, fmt.Errorf("report content changed while reading")
	}
	var envelope evidenceEnvelope
	if err := decodeUniqueJSON(raw, &envelope); err != nil {
		return integrationParentVerdict{}, fmt.Errorf("decode report: %w", err)
	}
	if envelope.Schema != evidenceEnvelopeSchema {
		return integrationParentVerdict{}, fmt.Errorf("schema = %q", envelope.Schema)
	}
	if envelope.TaskID != parent.TaskID {
		return integrationParentVerdict{}, fmt.Errorf(
			"task_id = %q, want %q",
			envelope.TaskID,
			parent.TaskID,
		)
	}
	if envelope.ProducerIdentity != parent.TaskID+"/producer" {
		return integrationParentVerdict{}, fmt.Errorf(
			"producer identity = %q",
			envelope.ProducerIdentity,
		)
	}
	if envelope.Verdict != "PASS" || !envelope.SourceWorktreeClean {
		return integrationParentVerdict{}, fmt.Errorf(
			"report is not a clean PASS",
		)
	}
	if envelope.RunID == "" || !validCommitHex(envelope.SourceCommit) {
		return integrationParentVerdict{}, fmt.Errorf("source identity is invalid")
	}
	for name, value := range map[string]string{
		"envelope root":     envelope.EnvelopeRootSHA256,
		"scoped input root": envelope.ScopedInputRootSHA256,
		"source tree":       envelope.SourceTreeSHA256,
	} {
		if _, err := decodeSHA256(name, value); err != nil {
			return integrationParentVerdict{}, err
		}
	}
	if len(envelope.Outputs) == 0 {
		return integrationParentVerdict{}, fmt.Errorf("report has no outputs")
	}

	outputs := make(map[string]integrationOutputVerdict, len(envelope.Outputs))
	for _, output := range envelope.Outputs {
		if output.Locator == "" || output.Kind == "" {
			return integrationParentVerdict{}, fmt.Errorf("output identity is incomplete")
		}
		if _, exists := outputs[output.Locator]; exists {
			return integrationParentVerdict{}, fmt.Errorf(
				"duplicate output locator %q",
				output.Locator,
			)
		}
		if isTargetNoteLocator(output.Locator) {
			return integrationParentVerdict{}, fmt.Errorf(
				"premature target note output %q",
				output.Locator,
			)
		}
		switch output.Kind {
		case "FILE":
			path := resolveInsideRoot(root, output.Locator)
			if _, err := relativeInsideRoot(root, path); err != nil {
				return integrationParentVerdict{}, err
			}
			actualDigest, actualBytes, err := controller.DigestOutputPath(path, "file")
			if err != nil {
				return integrationParentVerdict{}, fmt.Errorf(
					"digest output %q: %w",
					output.Locator,
					err,
				)
			}
			if output.SHA256 != actualDigest {
				return integrationParentVerdict{}, fmt.Errorf(
					"output %q digest mismatch: report %s, actual %s",
					output.Locator,
					output.SHA256,
					actualDigest,
				)
			}
			if output.BytesU64.Set && output.BytesU64.Value != actualBytes {
				return integrationParentVerdict{}, fmt.Errorf(
					"output %q byte count mismatch",
					output.Locator,
				)
			}
			outputs[output.Locator] = integrationOutputVerdict{
				BytesU64: actualBytes,
				Locator:  output.Locator,
				SHA256:   actualDigest,
			}
		case "TREE":
			path := resolveInsideRoot(root, output.Locator)
			if _, err := relativeInsideRoot(root, path); err != nil {
				return integrationParentVerdict{}, err
			}
			actualDigest, actualBytes, err := controller.DigestOutputPath(path, "directory")
			if err != nil {
				return integrationParentVerdict{}, fmt.Errorf(
					"digest tree output %q: %w",
					output.Locator,
					err,
				)
			}
			if output.SHA256 != actualDigest {
				return integrationParentVerdict{}, fmt.Errorf(
					"output %q digest mismatch: report %s, actual %s",
					output.Locator,
					output.SHA256,
					actualDigest,
				)
			}
			if output.BytesU64.Set && output.BytesU64.Value != actualBytes {
				return integrationParentVerdict{}, fmt.Errorf(
					"output %q byte count mismatch",
					output.Locator,
				)
			}
			outputs[output.Locator] = integrationOutputVerdict{
				BytesU64: actualBytes,
				Locator:  output.Locator,
				SHA256:   actualDigest,
			}
		default:
			return integrationParentVerdict{}, fmt.Errorf(
				"output %q has unsupported kind %q",
				output.Locator,
				output.Kind,
			)
		}
	}

	required := make([]integrationOutputVerdict, 0, len(parent.RequiredOutputs))
	for _, locator := range parent.RequiredOutputs {
		output, ok := outputs[locator]
		if !ok {
			return integrationParentVerdict{}, fmt.Errorf(
				"required output %q is missing",
				locator,
			)
		}
		required = append(required, output)
	}
	return integrationParentVerdict{
		ReportSHA256:   reportDigest,
		RequiredOutput: required,
		Role:           parent.Role,
		TaskID:         parent.TaskID,
	}, nil
}

func validateKind32Projections(root string) (uint32, string, error) {
	kind, err := readGoUintConst(
		root,
		objectKindLocator,
		"ObjectContractActorRuntimeIntegratedV1",
	)
	if err != nil {
		return 0, "", err
	}
	if kind != 32 {
		return 0, "", fmt.Errorf("integrated runtime object kind = %d, want 32", kind)
	}
	actorDigest, err := readGoStringConst(
		root,
		actorRuntimeOwnerLocator,
		"ActorRuntimeIntegratedDigestHexV1",
	)
	if err != nil {
		return 0, "", err
	}
	runtimeDigest, err := readGoStringConst(
		root,
		runtimeAllocatorLocator,
		"MemoryRuntimeActorOwnerContractDigestV1Hex",
	)
	if err != nil {
		return 0, "", err
	}
	objectDigest, err := readGoMapStringEntry(
		root,
		objectDigestLocator,
		"ObjectContractActorRuntimeIntegratedV1",
	)
	if err != nil {
		return 0, "", err
	}
	if actorDigest != runtimeDigest || actorDigest != objectDigest {
		return 0, "", fmt.Errorf(
			"kind-32 digest mismatch: actor=%s runtime=%s object=%s",
			actorDigest,
			runtimeDigest,
			objectDigest,
		)
	}
	if _, err := decodeSHA256("kind-32", actorDigest); err != nil {
		return 0, "", err
	}
	return kind, actorDigest, nil
}

func readGoStringConst(root, locator, name string) (string, error) {
	file, err := parseGoFileInsideRoot(root, locator)
	if err != nil {
		return "", err
	}
	found := make([]string, 0, 1)
	for _, declaration := range file.Decls {
		generic, ok := declaration.(*ast.GenDecl)
		if !ok || generic.Tok != token.CONST {
			continue
		}
		for _, spec := range generic.Specs {
			valueSpec := spec.(*ast.ValueSpec)
			for index, identifier := range valueSpec.Names {
				if identifier.Name != name || len(valueSpec.Values) == 0 {
					continue
				}
				valueIndex := index
				if valueIndex >= len(valueSpec.Values) {
					valueIndex = len(valueSpec.Values) - 1
				}
				value, err := evalStringExpression(valueSpec.Values[valueIndex])
				if err != nil {
					return "", fmt.Errorf("%s: %s: %w", locator, name, err)
				}
				found = append(found, value)
			}
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("%s: %s has %d definitions", locator, name, len(found))
	}
	return found[0], nil
}

func readGoMapStringEntry(root, locator, keyName string) (string, error) {
	file, err := parseGoFileInsideRoot(root, locator)
	if err != nil {
		return "", err
	}
	found := make([]string, 0, 1)
	var expressionErr error
	ast.Inspect(file, func(node ast.Node) bool {
		if expressionErr != nil {
			return false
		}
		entry, ok := node.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, ok := entry.Key.(*ast.Ident)
		if !ok || key.Name != keyName {
			return true
		}
		value, valueErr := evalStringExpression(entry.Value)
		if valueErr != nil {
			expressionErr = valueErr
			return false
		}
		found = append(found, value)
		return true
	})
	if expressionErr != nil {
		return "", fmt.Errorf("%s: %s: %w", locator, keyName, expressionErr)
	}
	if len(found) != 1 {
		return "", fmt.Errorf("%s: %s has %d map entries", locator, keyName, len(found))
	}
	return found[0], nil
}

func readGoUintConst(root, locator, name string) (uint32, error) {
	file, err := parseGoFileInsideRoot(root, locator)
	if err != nil {
		return 0, err
	}
	found := make([]uint64, 0, 1)
	for _, declaration := range file.Decls {
		generic, ok := declaration.(*ast.GenDecl)
		if !ok || generic.Tok != token.CONST {
			continue
		}
		var inherited []ast.Expr
		for iotaIndex, spec := range generic.Specs {
			valueSpec := spec.(*ast.ValueSpec)
			if len(valueSpec.Values) != 0 {
				inherited = valueSpec.Values
			}
			for index, identifier := range valueSpec.Names {
				if identifier.Name != name || len(inherited) == 0 {
					continue
				}
				valueIndex := index
				if valueIndex >= len(inherited) {
					valueIndex = len(inherited) - 1
				}
				value, err := evalUintExpression(inherited[valueIndex], uint64(iotaIndex))
				if err != nil {
					return 0, fmt.Errorf("%s: %s: %w", locator, name, err)
				}
				found = append(found, value)
			}
		}
	}
	if len(found) != 1 || found[0] > uint64(^uint32(0)) {
		return 0, fmt.Errorf("%s: %s is not one u32 constant", locator, name)
	}
	return uint32(found[0]), nil
}

func parseGoFileInsideRoot(root, locator string) (*ast.File, error) {
	raw, err := readRegularInsideRoot(root, resolveInsideRoot(root, locator))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", locator, err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), locator, raw, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", locator, err)
	}
	return file, nil
}

func evalStringExpression(expression ast.Expr) (string, error) {
	switch value := expression.(type) {
	case *ast.BasicLit:
		if value.Kind != token.STRING {
			return "", fmt.Errorf("expression is not a string")
		}
		return strconv.Unquote(value.Value)
	case *ast.BinaryExpr:
		if value.Op != token.ADD {
			return "", fmt.Errorf("string expression operator is not +")
		}
		left, err := evalStringExpression(value.X)
		if err != nil {
			return "", err
		}
		right, err := evalStringExpression(value.Y)
		if err != nil {
			return "", err
		}
		return left + right, nil
	case *ast.ParenExpr:
		return evalStringExpression(value.X)
	default:
		return "", fmt.Errorf("unsupported string expression %T", expression)
	}
}

func evalUintExpression(expression ast.Expr, iotaValue uint64) (uint64, error) {
	switch value := expression.(type) {
	case *ast.BasicLit:
		if value.Kind != token.INT {
			return 0, fmt.Errorf("expression is not an integer")
		}
		return strconv.ParseUint(value.Value, 0, 64)
	case *ast.Ident:
		if value.Name != "iota" {
			return 0, fmt.Errorf("unsupported identifier %s", value.Name)
		}
		return iotaValue, nil
	case *ast.BinaryExpr:
		left, err := evalUintExpression(value.X, iotaValue)
		if err != nil {
			return 0, err
		}
		right, err := evalUintExpression(value.Y, iotaValue)
		if err != nil {
			return 0, err
		}
		switch value.Op {
		case token.ADD:
			if ^uint64(0)-left < right {
				return 0, fmt.Errorf("integer addition overflows")
			}
			return left + right, nil
		case token.SUB:
			if right > left {
				return 0, fmt.Errorf("integer subtraction underflows")
			}
			return left - right, nil
		default:
			return 0, fmt.Errorf("unsupported integer operator %s", value.Op)
		}
	case *ast.ParenExpr:
		return evalUintExpression(value.X, iotaValue)
	default:
		return 0, fmt.Errorf("unsupported integer expression %T", expression)
	}
}

func computeCompositionDigest(
	kind32 string,
	parents []integrationParentVerdict,
) string {
	digest := sha256.New()
	_, _ = digest.Write([]byte(compositionDomain))
	kindBytes, _ := hex.DecodeString(kind32)
	writeFramed(digest, kindBytes)
	for _, parent := range parents {
		writeFramed(digest, []byte(parent.Role))
		writeFramed(digest, []byte(parent.TaskID))
		reportBytes, _ := hex.DecodeString(parent.ReportSHA256)
		writeFramed(digest, reportBytes)
		for _, output := range parent.RequiredOutput {
			writeFramed(digest, []byte(output.Locator))
			outputBytes, _ := hex.DecodeString(output.SHA256)
			writeFramed(digest, outputBytes)
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}

func writeFramed(writer hash.Hash, value []byte) {
	var length [8]byte
	binary.LittleEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = writer.Write(length[:])
	_, _ = writer.Write(value)
}

func decodeUniqueJSON(raw []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := decodeUniqueJSONValue(decoder)
	if err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return err
	}
	normalized, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(normalized, destination)
}

func decodeUniqueJSONValue(decoder *json.Decoder) (any, error) {
	tokenValue, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, isDelimiter := tokenValue.(json.Delim)
	if !isDelimiter {
		return tokenValue, nil
	}
	switch delimiter {
	case '{':
		object := make(map[string]any)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, fmt.Errorf("JSON object key is not a string")
			}
			if _, exists := object[key]; exists {
				return nil, fmt.Errorf("duplicate JSON key %q", key)
			}
			value, err := decodeUniqueJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			object[key] = value
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim('}') {
			return nil, fmt.Errorf("unterminated JSON object")
		}
		return object, nil
	case '[':
		array := make([]any, 0)
		for decoder.More() {
			value, err := decodeUniqueJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim(']') {
			return nil, fmt.Errorf("unterminated JSON array")
		}
		return array, nil
	default:
		return nil, fmt.Errorf("unexpected JSON delimiter %q", delimiter)
	}
}

func readRegularInsideRoot(root, path string) ([]byte, error) {
	relative, err := relativeInsideRoot(root, path)
	if err != nil {
		return nil, err
	}
	current := root
	parts := strings.Split(relative, string(filepath.Separator))
	for index, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("path component %q is a symlink", current)
		}
		if index < len(parts)-1 && !info.IsDir() {
			return nil, fmt.Errorf("path component %q is not a directory", current)
		}
		if index == len(parts)-1 && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("path %q is not a regular file", current)
		}
	}
	return os.ReadFile(filepath.Join(root, relative))
}

func relativeInsideRoot(root, path string) (string, error) {
	absolute := path
	if !filepath.IsAbs(absolute) {
		absolute = filepath.Join(root, absolute)
	}
	absolute = filepath.Clean(absolute)
	relative, err := filepath.Rel(root, absolute)
	if err != nil {
		return "", err
	}
	if relative == "." || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q is outside the repository", path)
	}
	return relative, nil
}

func resolveInsideRoot(root, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(root, filepath.FromSlash(path))
}

func decodeSHA256(name, value string) ([]byte, error) {
	if len(value) != sha256.Size*2 || value != strings.ToLower(value) {
		return nil, fmt.Errorf("%s SHA-256 is not canonical", name)
	}
	raw, err := hex.DecodeString(value)
	if err != nil || bytes.Equal(raw, make([]byte, sha256.Size)) {
		return nil, fmt.Errorf("%s SHA-256 is invalid", name)
	}
	return raw, nil
}

func validCommitHex(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	if value != strings.ToLower(value) {
		return false
	}
	raw, err := hex.DecodeString(value)
	return err == nil && !bytes.Equal(raw, make([]byte, len(raw)))
}

func isTargetNoteLocator(locator string) bool {
	compact := strings.NewReplacer(
		"/", "",
		"\\", "",
		"-", "",
		"_", "",
		".", "",
	).Replace(strings.ToLower(locator))
	return strings.Contains(compact, "actorprogramtargetnote") ||
		strings.Contains(compact, "actortargetnote")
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
