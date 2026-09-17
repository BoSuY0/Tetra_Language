package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/internal/strictjson"
	"unicode/utf16"
)

// --contracts-only validates the V1-023A memrt contract evidence envelope
// against compiler-owned contract authority. It does not depend on the generic
// evidence-envelope validator or on the projection generators: every declared
// output is read from the repository, its bytes are bound to the envelope, and
// the contract products are checked against the generated runtimeabi table
// that the compiler links. The two-generator byte reproduction stays with
// gen-memory-contract-projections; this validator proves that the bytes the
// envelope vouches for are the bytes the compiler's contract tables describe.
const (
	memrtContractsEnvelopeSchema     = "tetra.release.evidence-envelope.v1"
	memrtContractsEnvelopeRootDomain = "tetra-evidence-envelope-v1\x00"
	memrtContractsMaxEnvelopeBytes   = 4 << 20
	memrtContractsMaxOutputBytes     = 8 << 20
	memrtContractProjectionSchema    = "tetra.memory.contract-projection.v1"
	memrtContractProjectionDir       = "docs/contracts/memory/"
	memrtContractTaskDomainPrefix    = "urn:tetra:task-domain-json:v1:V1-023A:"
	memrtContractGeneratedGoLocator  = "compiler/internal/runtimeabi/" +
		"memory_runtime_v2_contract_gen.go"
	memrtContractTLSControlLocator = memrtContractProjectionDir +
		"memrt-worker-tls-control.v1.json"
)

// memrtContractSourceLocators are the remaining roadmap-declared V1-023A
// outputs. Their bytes are bound to the envelope; no contract content is
// derived from them.
var memrtContractSourceLocators = []string{
	"compiler/internal/runtimeabi/memory_runtime_v2_contract_gen_test.go",
	"compiler/internal/runtimeabi/memrt_worker_tls_control_v1.go",
	"compiler/internal/runtimeabi/memrt_worker_tls_control_v1_test.go",
}

type memrtContractsEnvelope struct {
	Schema              string                         `json:"schema"`
	SourceWorktreeClean bool                           `json:"source_worktree_clean"`
	Outputs             []memrtContractsEnvelopeOutput `json:"outputs"`
	Verdict             string                         `json:"verdict"`
	EnvelopeRootSHA256  string                         `json:"envelope_root_sha256"`
}

type memrtContractsEnvelopeOutput struct {
	Locator  string `json:"locator"`
	Kind     string `json:"kind"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}

type memrtContractProjection struct {
	Schema             string `json:"schema"`
	SchemaVersion      int    `json:"schema_version"`
	Artifact           string `json:"artifact"`
	TaskDomainSchemaID string `json:"task_domain_schema_id"`
	Target             string `json:"target"`
	Authority          struct {
		Document      string `json:"document"`
		EntryIDSHA256 string `json:"entry_id_sha256"`
		Selector      string `json:"selector"`
	} `json:"authority"`
	CanonicalLeaf struct {
		Schema      string   `json:"schema"`
		SHA256      string   `json:"sha256"`
		SourceLines []string `json:"source_lines"`
	} `json:"canonical_leaf"`
}

// memrtContractExpectedLocators returns the closed, sorted set of outputs the
// envelope must declare: the seven contract projections known to the compiled
// runtimeabi table, the worker TLS control projection, the generated table,
// and the declared source files.
func memrtContractExpectedLocators() []string {
	locators := []string{memrtContractGeneratedGoLocator, memrtContractTLSControlLocator}
	locators = append(locators, memrtContractSourceLocators...)
	for _, leaf := range runtimeabi.MemrtSuccessorContractLeavesV3() {
		if leaf.ProjectionFile != "" {
			locators = append(locators, memrtContractProjectionDir+leaf.ProjectionFile)
		}
	}
	sort.Strings(locators)
	return locators
}

func validateMemrtContractsEnvelope(root string, envelopePath string) (int, error) {
	raw, err := readMemrtContractFile(envelopePath, memrtContractsMaxEnvelopeBytes)
	if err != nil {
		return 0, fmt.Errorf("read evidence envelope: %w", err)
	}
	body := bytes.TrimSuffix(raw, []byte{'\n'})
	canonical, err := memrtCanonicalJSON(body, memrtContractsMaxEnvelopeBytes)
	if err != nil {
		return 0, fmt.Errorf("evidence envelope: %w", err)
	}
	if !bytes.Equal(body, canonical) || bytes.Contains(body, []byte{'\n'}) {
		return 0, errors.New("evidence envelope is not RFC 8785 canonical JSON")
	}
	var envelope memrtContractsEnvelope
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = memrtContractsMaxEnvelopeBytes
	if err := strictjson.DecodeExtensible(body, &envelope, limits); err != nil {
		return 0, fmt.Errorf("decode evidence envelope: %w", err)
	}
	var issues []string
	if envelope.Schema != memrtContractsEnvelopeSchema {
		issues = append(issues, fmt.Sprintf(
			"envelope schema is %q, want %q", envelope.Schema, memrtContractsEnvelopeSchema,
		))
	}
	if envelope.Verdict != "PASS" {
		issues = append(issues, fmt.Sprintf("envelope verdict is %q, want PASS", envelope.Verdict))
	}
	if !envelope.SourceWorktreeClean {
		issues = append(issues, "envelope source_worktree_clean must be true")
	}
	if root, err := memrtContractsEnvelopeRoot(body, limits); err != nil {
		issues = append(issues, fmt.Sprintf("envelope root: %v", err))
	} else if root != envelope.EnvelopeRootSHA256 {
		issues = append(issues, fmt.Sprintf(
			"envelope_root_sha256 is %s, want %s", envelope.EnvelopeRootSHA256, root,
		))
	}
	issues = append(issues, validateMemrtContractOutputs(root, envelope.Outputs)...)
	if len(issues) > 0 {
		return 0, errors.New(strings.Join(issues, "; "))
	}
	return len(envelope.Outputs), nil
}

func memrtContractsEnvelopeRoot(body []byte, limits strictjson.Limits) (string, error) {
	var value map[string]any
	if err := strictjson.DecodeUseNumber(body, &value, limits); err != nil {
		return "", err
	}
	if _, ok := value["envelope_root_sha256"]; !ok {
		return "", errors.New("envelope_root_sha256 is missing")
	}
	value["envelope_root_sha256"] = strings.Repeat("0", 64)
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	canonical, err := memrtCanonicalJSON(encoded, memrtContractsMaxEnvelopeBytes)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte(memrtContractsEnvelopeRootDomain), canonical...))
	return hex.EncodeToString(digest[:]), nil
}

func validateMemrtContractOutputs(
	root string,
	outputs []memrtContractsEnvelopeOutput,
) []string {
	var issues []string
	declared := make(map[string]memrtContractsEnvelopeOutput, len(outputs))
	for index, output := range outputs {
		if index > 0 && outputs[index-1].Locator >= output.Locator {
			issues = append(issues, fmt.Sprintf(
				"outputs are not locator-sorted and unique at %q", output.Locator,
			))
		}
		declared[output.Locator] = output
	}
	expected := memrtContractExpectedLocators()
	expectedSet := make(map[string]struct{}, len(expected))
	for _, locator := range expected {
		expectedSet[locator] = struct{}{}
	}
	for _, output := range outputs {
		if _, ok := expectedSet[output.Locator]; !ok {
			issues = append(issues, fmt.Sprintf(
				"output %q is not a declared V1-023A contract output", output.Locator,
			))
		}
	}
	leafByFile := make(map[string]runtimeabi.MemrtContractLeafV1)
	for _, leaf := range runtimeabi.MemrtSuccessorContractLeavesV3() {
		if leaf.ProjectionFile != "" {
			leafByFile[memrtContractProjectionDir+leaf.ProjectionFile] = leaf
		}
	}
	for _, locator := range expected {
		output, ok := declared[locator]
		if !ok {
			issues = append(issues, fmt.Sprintf("output %q is not declared", locator))
			continue
		}
		data, err := readMemrtContractFile(
			filepath.Join(root, filepath.FromSlash(locator)), memrtContractsMaxOutputBytes,
		)
		if err != nil {
			issues = append(issues, fmt.Sprintf("output %q: %v", locator, err))
			continue
		}
		issues = append(issues, validateMemrtContractOutputBinding(output, data)...)
		switch {
		case locator == memrtContractGeneratedGoLocator:
			issues = append(issues, validateMemrtGeneratedTableBytes(locator, data)...)
		case locator == memrtContractTLSControlLocator:
			if !runtimeabi.ValidateMemrtWorkerTLSControlProjectionV1(data) {
				issues = append(issues, fmt.Sprintf(
					"output %q differs from the compiled worker TLS control projection",
					locator,
				))
			}
		default:
			if leaf, ok := leafByFile[locator]; ok {
				issues = append(issues, validateMemrtContractProjectionBytes(locator, leaf, data)...)
			}
		}
	}
	return issues
}

func validateMemrtContractOutputBinding(
	output memrtContractsEnvelopeOutput,
	data []byte,
) []string {
	var issues []string
	if output.Kind != "FILE" {
		issues = append(issues, fmt.Sprintf(
			"output %q kind is %q, want FILE", output.Locator, output.Kind,
		))
	}
	size, err := strconv.ParseUint(output.BytesU64, 10, 64)
	if err != nil || strconv.FormatUint(size, 10) != output.BytesU64 {
		issues = append(issues, fmt.Sprintf(
			"output %q bytes_u64 %q is not a canonical decimal", output.Locator, output.BytesU64,
		))
	} else if size != uint64(len(data)) {
		issues = append(issues, fmt.Sprintf(
			"output %q bytes_u64 is %d, file holds %d bytes", output.Locator, size, len(data),
		))
	}
	if digest := sha256Hex(data); output.SHA256 != digest {
		issues = append(issues, fmt.Sprintf(
			"output %q sha256 is %s, file digest is %s", output.Locator, output.SHA256, digest,
		))
	}
	return issues
}

func validateMemrtGeneratedTableBytes(locator string, data []byte) []string {
	var issues []string
	header := "// Code generated by Tetra V1-023A from the Memory execution-kernel " +
		"authority; DO NOT EDIT.\n//\n// Source document: " +
		runtimeabi.MemrtSuccessorSourceDocumentV3 + "\n// Full-provider leaf SHA-256: " +
		runtimeabi.MemrtSuccessorFullProviderSHA256V3 + "\n\npackage runtimeabi\n"
	if !bytes.HasPrefix(data, []byte(header)) {
		issues = append(issues, fmt.Sprintf(
			"output %q header does not bind the compiled full-provider leaf %s",
			locator, runtimeabi.MemrtSuccessorFullProviderSHA256V3,
		))
	}
	if err := runtimeabi.ValidateMemrtSuccessorContractV3(); err != nil {
		issues = append(issues, fmt.Sprintf("compiled successor contract table: %v", err))
	}
	leaves := runtimeabi.MemrtSuccessorContractLeavesV3()
	if len(leaves) == 0 || leaves[0].LeafSHA256 != runtimeabi.MemrtSuccessorFullProviderSHA256V3 {
		issues = append(issues, "compiled successor table leaf 0 is not the full-provider leaf")
	}
	return issues
}

func validateMemrtContractProjectionBytes(
	locator string,
	leaf runtimeabi.MemrtContractLeafV1,
	data []byte,
) []string {
	var issues []string
	if len(data) != leaf.ProjectionBytes || sha256Hex(data) != leaf.ProjectionSHA256 {
		issues = append(issues, fmt.Sprintf(
			"output %q (%d bytes, %s) differs from the compiled projection (%d bytes, %s)",
			locator, len(data), sha256Hex(data), leaf.ProjectionBytes, leaf.ProjectionSHA256,
		))
	}
	if !bytes.HasSuffix(data, []byte{'\n'}) || bytes.Count(data, []byte{'\n'}) != 1 {
		issues = append(issues, fmt.Sprintf(
			"output %q must be canonical JSON followed by exactly one LF", locator,
		))
		return issues
	}
	body := data[:len(data)-1]
	canonical, err := memrtCanonicalJSON(body, memrtContractsMaxOutputBytes)
	if err != nil {
		issues = append(issues, fmt.Sprintf("output %q: %v", locator, err))
		return issues
	}
	if !bytes.Equal(body, canonical) {
		issues = append(issues, fmt.Sprintf(
			"output %q is not RFC 8785 canonical JSON", locator,
		))
	}
	var projection memrtContractProjection
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = memrtContractsMaxOutputBytes
	if err := strictjson.Decode(body, &projection, limits); err != nil {
		issues = append(issues, fmt.Sprintf("output %q: decode projection: %v", locator, err))
		return issues
	}
	prefix := "output " + strconv.Quote(locator)
	if projection.Schema != memrtContractProjectionSchema || projection.SchemaVersion != 1 {
		issues = append(issues, fmt.Sprintf(
			"%s: schema %q version %d, want %q version 1",
			prefix, projection.Schema, projection.SchemaVersion, memrtContractProjectionSchema,
		))
	}
	if projection.Artifact != locator {
		issues = append(issues, fmt.Sprintf(
			"%s: artifact locator is %q", prefix, projection.Artifact,
		))
	}
	if !strings.HasPrefix(projection.TaskDomainSchemaID, memrtContractTaskDomainPrefix) ||
		!lowerHex64(strings.TrimPrefix(projection.TaskDomainSchemaID, memrtContractTaskDomainPrefix)) {
		issues = append(issues, fmt.Sprintf(
			"%s: task_domain_schema_id %q is not a V1-023A task-domain identity",
			prefix, projection.TaskDomainSchemaID,
		))
	}
	if projection.Target != "linux-x64" {
		issues = append(issues, fmt.Sprintf("%s: target is %q", prefix, projection.Target))
	}
	if projection.Authority.Document != runtimeabi.MemrtSuccessorSourceDocumentV3 {
		issues = append(issues, fmt.Sprintf(
			"%s: authority document is %q, want %q",
			prefix, projection.Authority.Document, runtimeabi.MemrtSuccessorSourceDocumentV3,
		))
	}
	if !lowerHex64(projection.Authority.EntryIDSHA256) {
		issues = append(issues, fmt.Sprintf("%s: authority entry id is not SHA-256", prefix))
	}
	if projection.Authority.Selector != "schema="+leaf.Schema ||
		projection.CanonicalLeaf.Schema != leaf.Schema {
		issues = append(issues, fmt.Sprintf(
			"%s: selects %q / %q, compiled leaf is %q",
			prefix, projection.Authority.Selector, projection.CanonicalLeaf.Schema, leaf.Schema,
		))
	}
	if projection.CanonicalLeaf.SHA256 != leaf.LeafSHA256 {
		issues = append(issues, fmt.Sprintf(
			"%s: canonical leaf sha256 %s, compiled leaf is %s",
			prefix, projection.CanonicalLeaf.SHA256, leaf.LeafSHA256,
		))
	}
	lines := projection.CanonicalLeaf.SourceLines
	if len(lines) != leaf.Lines {
		issues = append(issues, fmt.Sprintf(
			"%s: %d source lines, compiled leaf has %d", prefix, len(lines), leaf.Lines,
		))
	}
	var preimage bytes.Buffer
	for index, line := range lines {
		if strings.ContainsAny(line, "\r\n") {
			issues = append(issues, fmt.Sprintf(
				"%s: source_lines[%d] contains CR or LF", prefix, index,
			))
		}
		preimage.WriteString(line)
		preimage.WriteByte('\n')
	}
	if digest := sha256Hex(preimage.Bytes()); digest != leaf.LeafSHA256 {
		issues = append(issues, fmt.Sprintf(
			"%s: reconstructed leaf digest %s differs from compiled leaf %s",
			prefix, digest, leaf.LeafSHA256,
		))
	}
	return issues
}

func readMemrtContractFile(path string, maximum int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > maximum {
		return nil, fmt.Errorf("%s exceeds %d bytes", path, maximum)
	}
	return os.ReadFile(path)
}

func sha256Hex(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func lowerHex64(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, ch := range value {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

// memrtCanonicalJSON re-encodes strict JSON as RFC 8785 canonical bytes: keys
// sorted by UTF-16 code units, integers only, and JCS string escaping (only
// the two-character escapes plus \u00xx for other control characters; no HTML
// escaping). The validator owns this writer so the byte comparison does not
// depend on any other canonicalizer.
func memrtCanonicalJSON(raw []byte, maximum int) ([]byte, error) {
	if len(raw) == 0 || len(raw) > maximum || bytes.ContainsRune(raw, '\r') ||
		bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return nil, errors.New("JSON input violates byte bounds")
	}
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = maximum
	var value any
	if err := strictjson.DecodeUseNumber(raw, &value, limits); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if err := writeMemrtCanonicalJSON(&output, value); err != nil {
		return nil, err
	}
	if output.Len() > maximum {
		return nil, errors.New("canonical JSON exceeds byte bound")
	}
	return output.Bytes(), nil
}

func writeMemrtCanonicalJSON(output *bytes.Buffer, value any) error {
	switch current := value.(type) {
	case nil:
		output.WriteString("null")
	case bool:
		output.WriteString(strconv.FormatBool(current))
	case string:
		writeMemrtCanonicalString(output, current)
	case json.Number:
		text := current.String()
		number, err := strconv.ParseUint(text, 10, 53)
		if err != nil || strconv.FormatUint(number, 10) != text {
			return fmt.Errorf("JSON number %q is not a canonical u53 integer", text)
		}
		output.WriteString(text)
	case []any:
		output.WriteByte('[')
		for index, item := range current {
			if index != 0 {
				output.WriteByte(',')
			}
			if err := writeMemrtCanonicalJSON(output, item); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(current))
		for key := range current {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(left, right int) bool {
			return memrtUTF16Less(keys[left], keys[right])
		})
		output.WriteByte('{')
		for index, key := range keys {
			if index != 0 {
				output.WriteByte(',')
			}
			writeMemrtCanonicalString(output, key)
			output.WriteByte(':')
			if err := writeMemrtCanonicalJSON(output, current[key]); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	default:
		return fmt.Errorf("unsupported JSON value %T", value)
	}
	return nil
}

func writeMemrtCanonicalString(output *bytes.Buffer, value string) {
	const hexDigits = "0123456789abcdef"
	output.WriteByte('"')
	for _, ch := range value {
		switch ch {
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
			if ch < 0x20 {
				output.WriteString(`\u00`)
				output.WriteByte(hexDigits[ch>>4])
				output.WriteByte(hexDigits[ch&0xf])
			} else {
				output.WriteRune(ch)
			}
		}
	}
	output.WriteByte('"')
}

func memrtUTF16Less(left, right string) bool {
	a := utf16.Encode([]rune(left))
	b := utf16.Encode([]rune(right))
	for index := 0; index < len(a) && index < len(b); index++ {
		if a[index] != b[index] {
			return a[index] < b[index]
		}
	}
	return len(a) < len(b)
}
