package actorremoteabi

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
	"sort"
	"strings"
)

const (
	CausalManifestPathV1 = "docs/contracts/actors/remote-entry-causal-manifest.v1.json"
	manifestSchemaV1     = "tetra.actor.remote-entry-causal-manifest.v1"
	manifestTargetV1     = "linux-x64"
	maxManifestEntriesV1 = 512
	maxManifestEdgesV1   = 4096
	maxAuthorityBytesV1  = 33_554_432
)

var rolesV1 = map[string]struct{}{
	"DECISION": {}, "SEMANTIC_AUTHORITY": {}, "SOURCE": {}, "PRODUCER": {},
	"VALIDATOR": {}, "SCHEMA_ENGINE": {}, "FIXTURE": {}, "GENERATED_OUTPUT": {},
	"EVIDENCE_CONSUMER": {},
}

var relationsV1 = map[string]struct{}{
	"CONSUMES": {}, "PROJECTS": {}, "GENERATES": {}, "VALIDATES": {},
	"EXECUTES": {}, "DERIVES": {}, "BINDS": {}, "PINS": {}, "INVALIDATES": {},
}

var captureKindsV1 = map[string]struct{}{
	"WHOLE_FILE": {}, "EXACT_FENCE": {}, "HEADING_RANGE": {}, "MODULE_ZIP": {},
}

type requiredEntryV1 struct {
	role     string
	location string
}

var requiredEntriesV1 = map[string]requiredEntryV1{
	"ARCH_CLOSURE": {
		"DECISION", "docs/architecture/remote_entry_executable_closure_v1.md",
	},
	"ARCH_DISPATCH": {
		"DECISION", "docs/architecture/actor_task_program_dispatch_v1.md",
	},
	"ARCH_EVIDENCE": {
		"DECISION", "docs/architecture/remote_entry_executable_evidence_v1.md",
	},
	"ARCH_REGISTRY": {
		"DECISION", "docs/architecture/actor_task_program_registry_v1.md",
	},
	"CAUSAL_SCHEMA": {
		"SEMANTIC_AUTHORITY",
		"docs/contracts/actors/remote-entry-causal-manifest.v1.schema.json",
	},
	"CLOSURE_SCHEMA": {
		"SEMANTIC_AUTHORITY",
		"docs/contracts/actors/remote-entry-executable-closure.v1.schema.json",
	},
	"D_CONFORMANCE": {
		"PRODUCER", "tools/cmd/p74-dual-conformance/main.go",
	},
	"D_REPORT": {
		"GENERATED_OUTPUT", "reports/v1_0/actors/actor-remote-dual-conformance.json",
	},
	"E_ABI_PRODUCER": {
		"PRODUCER", "compiler/internal/actorremoteabi/executable_closure_v1.go",
	},
	"E_ABI_VALIDATOR": {
		"VALIDATOR", "compiler/internal/actorremoteabi/executable_closure_v1_test.go",
	},
	"E_REPORT": {
		"GENERATED_OUTPUT", "reports/v1_0/actors/actor-remote-executable-closure.json",
	},
	"FIXTURE_CORPUS": {
		"FIXTURE", "docs/contracts/actors/remote-semantic-execution-fixtures.v1.json",
	},
	"FIXTURE_SCHEMA": {
		"SEMANTIC_AUTHORITY",
		"docs/contracts/actors/remote-semantic-execution-fixtures.v1.schema.json",
	},
	"GO_INTERPRETER": {
		"PRODUCER", "compiler/internal/semantics/remoteclosure/vm_v1.go",
	},
	"GO_REPORT": {
		"GENERATED_OUTPUT", "reports/v1_0/actors/actor-remote-go-interpreter.json",
	},
	"GOLDENS": {
		"SEMANTIC_AUTHORITY", "docs/contracts/actors/remote-semantic-ir-goldens.v1.json",
	},
	"IMPLEMENTATION_SCHEMA": {
		"SEMANTIC_AUTHORITY",
		"docs/contracts/actors/remote-entry-implementation-binding.v1.schema.json",
	},
	"OPCODES": {
		"SEMANTIC_AUTHORITY", "docs/contracts/actors/remote-semantic-ir-opcodes.v1.json",
	},
	"OUTCOME_SCHEMA": {
		"SEMANTIC_AUTHORITY",
		"docs/contracts/actors/remote-semantic-outcome.v1.schema.json",
	},
	"P61_REGISTRY": {
		"SOURCE", "docs/contracts/actors/generated-remote-actor-entry-registry.v1.json",
	},
	"P74_AUTHORITY": {
		"EVIDENCE_CONSUMER",
		"compiler/internal/semantics/remoteclosure/cmd/p74-authority/main.go",
	},
	"PROGRAMS": {
		"SEMANTIC_AUTHORITY",
		"docs/contracts/actors/remote-semantic-ir-validator-programs.v1.json",
	},
	"PYTHON_INTERPRETER": {
		"PRODUCER", "scripts/release/v1_0/p74_reference_interpreter.py",
	},
	"PYTHON_REPORT": {
		"GENERATED_OUTPUT", "reports/v1_0/actors/actor-remote-python-interpreter.json",
	},
	"REPLAY_HARNESS": {
		"EVIDENCE_CONSUMER",
		"scripts/release/v1_0/replay-remote-semantic-contracts.sh",
	},
	"SCHEMA_ENGINE": {
		"SCHEMA_ENGINE", "github.com/santhosh-tekuri/jsonschema/v6@v6.0.2",
	},
	"VALIDATOR_PY": {
		"VALIDATOR", "scripts/release/v1_0/validate-remote-semantic-contracts.py",
	},
}

type SelectorV1 struct {
	CaptureKind string `json:"capture_kind"`
	Value       string `json:"value"`
}

type CausalEntryV1 struct {
	EntryID        string     `json:"entry_id"`
	Role           string     `json:"role"`
	LocationKind   string     `json:"location_kind"`
	Location       string     `json:"location"`
	Selector       SelectorV1 `json:"selector"`
	RawBytes       uint64     `json:"raw_bytes"`
	RawSHA256      string     `json:"raw_sha256"`
	SelectedBytes  uint64     `json:"selected_bytes"`
	SelectedSHA256 string     `json:"selected_sha256"`
	Generator      string     `json:"generator"`
}

type CausalEdgeV1 struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Relation string `json:"relation"`
}

type CausalManifestV1 struct {
	Schema        string          `json:"schema"`
	SchemaVersion uint16          `json:"schema_version"`
	TargetID      string          `json:"target_id"`
	Entries       []CausalEntryV1 `json:"entries"`
	Edges         []CausalEdgeV1  `json:"edges"`
}

type FileReaderV1 func(string) ([]byte, error)

func ReadAndValidateExecutableClosureV1(root string) (*CausalManifestV1, [32]byte, error) {
	if root == "" {
		return nil, [32]byte{}, errors.New("P74_CAPTURE: repository root is empty")
	}
	manifestPath := path.Join(root, CausalManifestPathV1)
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("P74_CAPTURE: read causal manifest: %w", err)
	}
	reader := func(relative string) ([]byte, error) {
		if err := validateRepositoryPathV1(relative); err != nil {
			return nil, err
		}
		return os.ReadFile(path.Join(root, relative))
	}
	manifest, err := ValidateExecutableClosureV1(raw, reader)
	if err != nil {
		return nil, [32]byte{}, err
	}
	receipt, err := GenerationReceiptV1(raw, manifest.Entries)
	if err != nil {
		return nil, [32]byte{}, err
	}
	return manifest, receipt, nil
}

func ValidateExecutableClosureV1(
	raw []byte,
	readFile FileReaderV1,
) (*CausalManifestV1, error) {
	if len(raw) == 0 || len(raw) > maxAuthorityBytesV1 || raw[len(raw)-1] != '\n' ||
		bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) || bytes.ContainsRune(raw, 0) ||
		bytes.ContainsRune(raw, '\r') {
		return nil, errors.New("P74_FRAMING: causal manifest text")
	}
	if err := rejectDuplicateJSONV1(raw); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var manifest CausalManifestV1
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("P74_FRAMING: causal manifest decode: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("P74_FRAMING: trailing causal manifest token")
	}
	if manifest.Schema != manifestSchemaV1 || manifest.SchemaVersion != 1 ||
		manifest.TargetID != manifestTargetV1 {
		return nil, errors.New("P74_JSON_SCHEMA: causal manifest identity")
	}
	if len(manifest.Entries) == 0 || len(manifest.Entries) > maxManifestEntriesV1 ||
		len(manifest.Edges) == 0 || len(manifest.Edges) > maxManifestEdgesV1 {
		return nil, errors.New("P74_RESOURCE_LIMIT: causal manifest extent")
	}
	byID := make(map[string]CausalEntryV1, len(manifest.Entries))
	roleCount := make(map[string]int, len(rolesV1))
	previousID := ""
	for _, entry := range manifest.Entries {
		if err := validateEntryV1(entry, readFile); err != nil {
			return nil, err
		}
		if previousID != "" && previousID >= entry.EntryID {
			return nil, errors.New("P74_GRAPH_CLOSURE: entries are not strictly sorted")
		}
		if _, duplicate := byID[entry.EntryID]; duplicate {
			return nil, errors.New("P74_GRAPH_CLOSURE: duplicate causal entry")
		}
		previousID = entry.EntryID
		byID[entry.EntryID] = entry
		roleCount[entry.Role]++
	}
	for role := range rolesV1 {
		if roleCount[role] == 0 {
			return nil, fmt.Errorf("P74_GRAPH_CLOSURE: missing causal role: %s", role)
		}
	}
	if len(byID) != len(requiredEntriesV1) {
		return nil, errors.New("P74_GRAPH_CLOSURE: causal entry set size")
	}
	for id, required := range requiredEntriesV1 {
		entry, ok := byID[id]
		if !ok || entry.Role != required.role || entry.Location != required.location {
			return nil, fmt.Errorf("P74_GRAPH_CLOSURE: causal entry set mismatch: %s", id)
		}
	}
	if err := validateEdgesV1(manifest.Edges, byID); err != nil {
		return nil, err
	}
	return &manifest, nil
}

func validateEntryV1(entry CausalEntryV1, readFile FileReaderV1) error {
	if !validIdentifierV1(entry.EntryID) {
		return errors.New("P74_JSON_SCHEMA: invalid causal entry ID")
	}
	if _, ok := rolesV1[entry.Role]; !ok {
		return errors.New("P74_JSON_SCHEMA: invalid causal role")
	}
	if entry.LocationKind != "REPOSITORY" && entry.LocationKind != "GO_MODULE" {
		return errors.New("P74_JSON_SCHEMA: invalid location kind")
	}
	if entry.Location == "" || len([]byte(entry.Location)) > 512 ||
		entry.Generator == "" || len(entry.Generator) > 512 || len(entry.Selector.Value) > 1024 {
		return errors.New("P74_RESOURCE_LIMIT: causal entry string")
	}
	if _, ok := captureKindsV1[entry.Selector.CaptureKind]; !ok {
		return errors.New("P74_JSON_SCHEMA: invalid capture kind")
	}
	if entry.RawBytes > maxAuthorityBytesV1 || entry.SelectedBytes > maxAuthorityBytesV1 ||
		!validDigestV1(entry.RawSHA256) || !validDigestV1(entry.SelectedSHA256) {
		return errors.New("P74_JSON_SCHEMA: invalid causal byte identity")
	}
	if entry.Role == "GENERATED_OUTPUT" &&
		strings.HasSuffix(entry.Generator, ":EVIDENCE_PHASE") {
		empty := fmt.Sprintf("%x", sha256.Sum256(nil))
		if entry.RawBytes != 0 || entry.SelectedBytes != 0 ||
			entry.RawSHA256 != empty || entry.SelectedSHA256 != empty {
			return errors.New("P74_GRAPH_CLOSURE: deferred output identity")
		}
		return nil
	}
	if entry.LocationKind == "GO_MODULE" {
		const moduleDigest = "fe5eb88614e560d2072d1f95708ac217b6cb047789531ad633114ec277338635"
		if entry.Location != "github.com/santhosh-tekuri/jsonschema/v6@v6.0.2" ||
			entry.Selector.CaptureKind != "MODULE_ZIP" || entry.Selector.Value != "v6.0.2.zip" ||
			entry.RawBytes != 89883 || entry.SelectedBytes != 89883 ||
			entry.RawSHA256 != moduleDigest || entry.SelectedSHA256 != moduleDigest {
			return errors.New("P74_CAPTURE: module entry identity")
		}
		return nil
	}
	if entry.Selector.CaptureKind != "WHOLE_FILE" || entry.Selector.Value != "" {
		return errors.New("P74_CAPTURE: unsupported repository selector")
	}
	if err := validateRepositoryPathV1(entry.Location); err != nil {
		return err
	}
	if readFile == nil {
		return errors.New("P74_CAPTURE: repository reader is absent")
	}
	raw, err := readFile(entry.Location)
	if err != nil {
		return fmt.Errorf("P74_CAPTURE: read causal entry %s: %w", entry.EntryID, err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	if uint64(len(raw)) != entry.RawBytes || uint64(len(raw)) != entry.SelectedBytes ||
		digest != entry.RawSHA256 || digest != entry.SelectedSHA256 {
		return fmt.Errorf("P74_CAPTURE: causal entry identity mismatch: %s", entry.EntryID)
	}
	return nil
}

func validateEdgesV1(edges []CausalEdgeV1, entries map[string]CausalEntryV1) error {
	adjacency := make(map[string][]string, len(entries))
	indegree := make(map[string]int, len(entries))
	for id := range entries {
		indegree[id] = 0
	}
	previous := CausalEdgeV1{}
	generatedOwners := make(map[string]int)
	for index, edge := range edges {
		if !validIdentifierV1(edge.From) || !validIdentifierV1(edge.To) || edge.From == edge.To {
			return errors.New("P74_GRAPH_CLOSURE: invalid causal edge identity")
		}
		if _, ok := relationsV1[edge.Relation]; !ok {
			return errors.New("P74_GRAPH_CLOSURE: unknown causal relation")
		}
		if _, ok := entries[edge.From]; !ok {
			return errors.New("P74_GRAPH_CLOSURE: missing causal edge source")
		}
		if _, ok := entries[edge.To]; !ok {
			return errors.New("P74_GRAPH_CLOSURE: missing causal edge target")
		}
		if index > 0 && !edgeLessV1(previous, edge) {
			return errors.New("P74_GRAPH_CLOSURE: edges are not strictly sorted")
		}
		previous = edge
		adjacency[edge.From] = append(adjacency[edge.From], edge.To)
		indegree[edge.To]++
		if edge.Relation == "GENERATES" && entries[edge.To].Role == "GENERATED_OUTPUT" {
			generatedOwners[edge.To]++
		}
	}
	for id, entry := range entries {
		if entry.Role == "GENERATED_OUTPUT" && generatedOwners[id] != 1 {
			return errors.New("P74_GRAPH_CLOSURE: generated output owner count")
		}
	}
	ready := make([]string, 0, len(entries))
	for id, count := range indegree {
		if count == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)
	visited := 0
	for len(ready) != 0 {
		id := ready[0]
		ready = ready[1:]
		visited++
		for _, target := range adjacency[id] {
			indegree[target]--
			if indegree[target] == 0 {
				ready = append(ready, target)
				sort.Strings(ready)
			}
		}
	}
	if visited != len(entries) {
		return errors.New("P74_GRAPH_CLOSURE: causal manifest cycle")
	}
	return nil
}

func GenerationReceiptV1(raw []byte, entries []CausalEntryV1) ([32]byte, error) {
	if len(entries) == 0 {
		return [32]byte{}, errors.New("P74_GRAPH_CLOSURE: empty generation receipt")
	}
	digest := sha256.New()
	digest.Write([]byte("tetra.actor.remote-authority-generation.v1\x00"))
	manifestDigest := sha256.Sum256(raw)
	digest.Write(manifestDigest[:])
	for _, entry := range entries {
		rawDigest, err := hex.DecodeString(entry.RawSHA256)
		if err != nil || len(rawDigest) != sha256.Size {
			return [32]byte{}, errors.New("P74_FRAMING: generation raw digest")
		}
		selectedDigest, err := hex.DecodeString(entry.SelectedSHA256)
		if err != nil || len(selectedDigest) != sha256.Size {
			return [32]byte{}, errors.New("P74_FRAMING: generation selected digest")
		}
		digest.Write([]byte(entry.EntryID))
		digest.Write([]byte{0})
		digest.Write(rawDigest)
		digest.Write(selectedDigest)
	}
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result, nil
}

func validateRepositoryPathV1(value string) error {
	if value == "" || strings.HasPrefix(value, "/") || path.Clean(value) != value ||
		strings.HasPrefix(value, "../") || strings.Contains(value, "//") {
		return fmt.Errorf("P74_CAPTURE: noncanonical repository path %q", value)
	}
	return nil
}

func validIdentifierV1(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}
	for index, char := range value {
		valid := char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' ||
			index > 0 && (char == '.' || char == '_' || char == '-')
		if !valid {
			return false
		}
	}
	return true
}

func validDigestV1(value string) bool {
	if len(value) != sha256.Size*2 || value != strings.ToLower(value) {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size
}

func edgeLessV1(left, right CausalEdgeV1) bool {
	if left.From != right.From {
		return left.From < right.From
	}
	if left.To != right.To {
		return left.To < right.To
	}
	return left.Relation < right.Relation
}

func rejectDuplicateJSONV1(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return scanJSONV1(decoder, "#")
}

func scanJSONV1(decoder *json.Decoder, pointer string) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("P74_FRAMING: JSON token at %s: %w", pointer, err)
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		keys := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			key, keyOK := keyToken.(string)
			if err != nil || !keyOK {
				return errors.New("P74_FRAMING: invalid JSON object key")
			}
			if _, duplicate := keys[key]; duplicate {
				return fmt.Errorf("P74_FRAMING: duplicate JSON key: %s/%s", pointer, key)
			}
			keys[key] = struct{}{}
			if err := scanJSONV1(decoder, pointer+"/"+key); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
	case '[':
		index := uint64(0)
		for decoder.More() {
			if err := scanJSONV1(decoder, fmt.Sprintf("%s/%d", pointer, index)); err != nil {
				return err
			}
			index++
		}
		_, err = decoder.Token()
	default:
		return errors.New("P74_FRAMING: invalid JSON delimiter")
	}
	return err
}

func EncodeBindingRootV1(
	p74Root, p61Registry, p68Plan, p68Provider, p68Leaf, p68Target [32]byte,
) [32]byte {
	digest := sha256.New()
	digest.Write([]byte("tetra.actor.remote-entry-implementation-binding.v1\x00"))
	for _, value := range [][32]byte{
		p74Root, p61Registry, p68Plan, p68Provider, p68Leaf, p68Target,
	} {
		digest.Write(value[:])
	}
	var count [8]byte
	binary.BigEndian.PutUint64(count[:], 6)
	digest.Write(count[:])
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result
}
