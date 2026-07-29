package envelope

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	SchemaID   = "tetra.release.evidence-envelope.v1"
	rootDomain = "tetra-evidence-envelope-v1\x00"
)

type DigestBinding struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}

type OutputDigest struct {
	Locator  string `json:"locator"`
	Kind     string `json:"kind"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}

type Document struct {
	Schema                string          `json:"schema"`
	TaskID                string          `json:"task_id"`
	RunID                 string          `json:"run_id"`
	SourceCommit          string          `json:"source_commit"`
	SourceTreeSHA256      string          `json:"source_tree_sha256"`
	SourceWorktreeClean   bool            `json:"source_worktree_clean"`
	ScopedInputRootSHA256 string          `json:"scoped_input_root_sha256"`
	ProducerIdentity      string          `json:"producer_identity"`
	Argv                  []string        `json:"argv"`
	EnvironmentBindings   []DigestBinding `json:"environment_bindings"`
	DecisionBindings      []DigestBinding `json:"decision_bindings"`
	ABIBindings           []DigestBinding `json:"abi_bindings"`
	SchemaBindings        []DigestBinding `json:"schema_bindings"`
	ToolchainBindings     []DigestBinding `json:"toolchain_bindings"`
	ProfileBindings       []DigestBinding `json:"profile_bindings"`
	Outputs               []OutputDigest  `json:"outputs"`
	ParentEvidenceSHA256  []string        `json:"parent_evidence_sha256"`
	RawEvidenceRootSHA256 string          `json:"raw_evidence_root_sha256"`
	Verdict               string          `json:"verdict"`
	Nonclaims             []string        `json:"nonclaims"`
	EnvelopeRootSHA256    string          `json:"envelope_root_sha256"`
}

func Validate(raw []byte) (Document, error) {
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		return Document{}, fmt.Errorf("strict JSON: %w", err)
	}
	if !bytes.Equal(raw, jcs) {
		return Document{}, errors.New("evidence envelope is not RFC 8785 canonical JSON")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var document Document
	if err := decoder.Decode(&document); err != nil {
		return Document{}, fmt.Errorf("decode evidence envelope: %w", err)
	}
	if err := requireEOF(decoder); err != nil {
		return Document{}, err
	}
	if err := validateDocument(document, true); err != nil {
		return Document{}, err
	}
	return document, nil
}

func SealRoot(document Document) ([]byte, error) {
	document.EnvelopeRootSHA256 = strings.Repeat("0", 64)
	if err := validateDocument(document, false); err != nil {
		return nil, err
	}
	root, err := rootSHA256(document)
	if err != nil {
		return nil, err
	}
	document.EnvelopeRootSHA256 = root
	encoded, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(encoded)
}

func validateDocument(document Document, checkRoot bool) error {
	if document.Schema != SchemaID {
		return errors.New("evidence envelope schema identity is invalid")
	}
	for label, value := range map[string]string{
		"task_id": document.TaskID, "run_id": document.RunID, "producer_identity": document.ProducerIdentity,
	} {
		if !boundedID(value) {
			return fmt.Errorf("%s is not a bounded ID", label)
		}
	}
	if !lowerHex(document.SourceCommit, 40) {
		return errors.New("source_commit is not a full lower-hex SHA-1")
	}
	if !document.SourceWorktreeClean {
		return errors.New("source_worktree_clean must be true")
	}
	for label, value := range map[string]string{
		"source_tree_sha256": document.SourceTreeSHA256, "scoped_input_root_sha256": document.ScopedInputRootSHA256,
		"raw_evidence_root_sha256": document.RawEvidenceRootSHA256, "envelope_root_sha256": document.EnvelopeRootSHA256,
	} {
		if !lowerHex(value, 64) {
			return fmt.Errorf("%s is not a lower-hex SHA-256", label)
		}
	}
	if len(document.Argv) == 0 || len(document.Argv) > 4096 {
		return errors.New("argv cardinality is invalid")
	}
	for _, argument := range document.Argv {
		if argument == "" || len(argument) > 8192 || strings.ContainsRune(argument, 0) {
			return errors.New("argv contains an invalid argument")
		}
	}
	for label, bindings := range map[string][]DigestBinding{
		"environment_bindings": document.EnvironmentBindings, "decision_bindings": document.DecisionBindings,
		"abi_bindings": document.ABIBindings, "schema_bindings": document.SchemaBindings,
		"toolchain_bindings": document.ToolchainBindings, "profile_bindings": document.ProfileBindings,
	} {
		if err := validateBindings(bindings); err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
	}
	if len(document.Outputs) == 0 || len(document.Outputs) > 16384 {
		return errors.New("outputs cardinality is invalid")
	}
	for index, output := range document.Outputs {
		if index > 0 && document.Outputs[index-1].Locator >= output.Locator {
			return errors.New("outputs must be locator-sorted and unique")
		}
		if !repositoryPath(output.Locator) {
			return fmt.Errorf("output %q has an invalid repository locator", output.Locator)
		}
		if output.Kind != "FILE" && output.Kind != "TREE" && output.Kind != "EXTERNAL_EFFECT" {
			return fmt.Errorf("output %q has an invalid kind", output.Locator)
		}
		if _, err := strconv.ParseUint(output.BytesU64, 10, 64); err != nil || (len(output.BytesU64) > 1 && output.BytesU64[0] == '0') {
			return fmt.Errorf("output %q has an invalid bytes_u64", output.Locator)
		}
		if !lowerHex(output.SHA256, 64) {
			return fmt.Errorf("output %q has an invalid SHA-256", output.Locator)
		}
	}
	if len(document.ParentEvidenceSHA256) > 16384 || !sortedUniqueSHA256(document.ParentEvidenceSHA256) {
		return errors.New("parent_evidence_sha256 must be sorted, unique lower-hex SHA-256 values")
	}
	if document.Verdict != "PASS" && document.Verdict != "REJECTED_FAIL_CLOSED" {
		return errors.New("evidence verdict is invalid")
	}
	if len(document.Nonclaims) == 0 || len(document.Nonclaims) > 256 {
		return errors.New("nonclaims cardinality is invalid")
	}
	nonclaims := make(map[string]struct{}, len(document.Nonclaims))
	for _, nonclaim := range document.Nonclaims {
		if nonclaim == "" || len(nonclaim) > 8192 {
			return errors.New("nonclaim is empty or over limit")
		}
		if _, exists := nonclaims[nonclaim]; exists {
			return errors.New("nonclaims must be unique")
		}
		nonclaims[nonclaim] = struct{}{}
	}
	if checkRoot {
		want := document.EnvelopeRootSHA256
		document.EnvelopeRootSHA256 = strings.Repeat("0", 64)
		got, err := rootSHA256(document)
		if err != nil {
			return err
		}
		if want != got {
			return fmt.Errorf("evidence envelope root = %s, want %s", want, got)
		}
	}
	return nil
}

func validateBindings(bindings []DigestBinding) error {
	if len(bindings) == 0 || len(bindings) > 4096 {
		return errors.New("binding cardinality is invalid")
	}
	for index, binding := range bindings {
		if !boundedID(binding.ID) || !lowerHex(binding.SHA256, 64) {
			return errors.New("binding identity or digest is invalid")
		}
		if index > 0 && bindings[index-1].ID >= binding.ID {
			return errors.New("bindings must be ID-sorted and unique")
		}
	}
	return nil
}

func sortedUniqueSHA256(values []string) bool {
	return sort.SliceIsSorted(values, func(i, j int) bool { return values[i] < values[j] }) &&
		func() bool {
			for index, value := range values {
				if !lowerHex(value, 64) || (index > 0 && values[index-1] == value) {
					return false
				}
			}
			return true
		}()
}

func rootSHA256(document Document) (string, error) {
	encoded, err := json.Marshal(document)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte(rootDomain), jcs...))
	return hex.EncodeToString(digest[:]), nil
}

func requireEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("evidence envelope contains trailing JSON")
		}
		return fmt.Errorf("decode trailing evidence bytes: %w", err)
	}
	return nil
}

func boundedID(value string) bool {
	if value == "" || len(value) > 256 {
		return false
	}
	for index, ch := range value {
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '.' ||
			(index > 0 && strings.ContainsRune("_:/-", ch)) {
			continue
		}
		return false
	}
	return true
}

func lowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, ch := range value {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func repositoryPath(value string) bool {
	if value == "" || len(value) > 4096 || filepath.IsAbs(value) || strings.Contains(value, "\\") || strings.ContainsRune(value, 0) {
		return false
	}
	return filepath.ToSlash(filepath.Clean(filepath.FromSlash(value))) == value && value != "." &&
		value != ".." && !strings.HasPrefix(value, "../")
}
