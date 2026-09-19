// Package memorycontractprojection generates and validates the seven closed
// Memory contract JSON projections. It does not write declared product paths.
package memorycontractprojection

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/memorycontractpreimage"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	ProjectionSchema  = "tetra.memory.contract-projection.v1"
	ProjectionTarget  = "linux-x64"
	AuthorityDocument = memorycontractpreimage.DefaultExecutionKernelPath

	MaxArtifactBytes   = 1 << 20
	MaxSourceLines     = 8192
	MaxSourceLineChars = 16384
	MaxArtifactFiles   = 8
	maxCanonicalInput  = 4 * MaxArtifactBytes
)

// ArtifactSpec is the frozen mapping for one product output.
type ArtifactSpec struct {
	Filename              string
	Locator               string
	ContractSchema        string
	TaskDomainSchemaID    string
	AuthorityEntryID      string
	ExpectedPayloadSHA256 string
}

// Artifact contains one exact JCS-plus-LF product byte set.
type Artifact struct {
	Spec  ArtifactSpec
	Bytes []byte
}

var artifactSpecs = [...]ArtifactSpec{
	{
		Filename:       "memory-runtime-v2-full-provider.v1.json",
		Locator:        "docs/contracts/memory/memory-runtime-v2-full-provider.v1.json",
		ContractSchema: "tetra.memrt.full-provider-contract.v3",
		TaskDomainSchemaID: "urn:tetra:task-domain-json:v1:V1-023A:" +
			"520702f00eb361b0aa1f4505836c7e6c7c4708e62f5f900f6132800754d70cea",
		AuthorityEntryID:      "1745fbbf1bc58535a23b411ebbedc85e6e0a9ffe39ce7b80ce9108acea5fa948",
		ExpectedPayloadSHA256: "7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61",
	},
	{
		Filename:       "memrt-allocator-authority-layout.v1.json",
		Locator:        "docs/contracts/memory/memrt-allocator-authority-layout.v1.json",
		ContractSchema: "tetra.memrt.allocator-authority-layout.v1",
		TaskDomainSchemaID: "urn:tetra:task-domain-json:v1:V1-023A:" +
			"7cd08e5e06549b135873572e6931a0dcee2b0b8217d7f90f4be099002a329a0e",
		AuthorityEntryID:      "a87d35b021f24087ce6513ba667a78df2cb96d89a3baf48bd2a443713df358b9",
		ExpectedPayloadSHA256: "c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273",
	},
	{
		Filename:       "memory-domain-binding-layout.v1.json",
		Locator:        "docs/contracts/memory/memory-domain-binding-layout.v1.json",
		ContractSchema: "tetra.memory.domain-binding.v1",
		TaskDomainSchemaID: "urn:tetra:task-domain-json:v1:V1-023A:" +
			"59f6ebe19dac57e9fff060514069cbee45b58e25b8cc608a78fbcfd779e77669",
		AuthorityEntryID:      "8aa2eb2a6adb0c5c13bf456b0d14f73c5660bff7aeb09f8809ef0ae6da23584f",
		ExpectedPayloadSHA256: "6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df",
	},
	{
		Filename:       "memory-domain-owner-layout.v1.json",
		Locator:        "docs/contracts/memory/memory-domain-owner-layout.v1.json",
		ContractSchema: "tetra.memory.domain-owner-layout.v1",
		TaskDomainSchemaID: "urn:tetra:task-domain-json:v1:V1-023A:" +
			"27396249c17a01a0af3d41f2d283936990f38147096c80c465479a4b987ddcd2",
		AuthorityEntryID:      "bb4d8db5b0e4bb1293c857178eb0a29e72fbea5fbbbfb5291113f247b153946d",
		ExpectedPayloadSHA256: "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
	},
	{
		Filename:       "memrt-typed-owner-directory-layout.v2.json",
		Locator:        "docs/contracts/memory/memrt-typed-owner-directory-layout.v2.json",
		ContractSchema: "tetra.memrt.typed-owner-directory-layout.v2",
		TaskDomainSchemaID: "urn:tetra:task-domain-json:v1:V1-023A:" +
			"38a8e5146409f4578ae6169db0eb1b3952a6d4e3dc9b0d350e49b1844454cb35",
		AuthorityEntryID:      "894f2c4674965d3f28e485dd9bbb7071b49e9f1e5754c33d94ca1fc1eea02b70",
		ExpectedPayloadSHA256: "91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0",
	},
	{
		Filename:       "memrt-process-root-layout.v2.json",
		Locator:        "docs/contracts/memory/memrt-process-root-layout.v2.json",
		ContractSchema: "tetra.memrt.process-root-layout.v2",
		TaskDomainSchemaID: "urn:tetra:task-domain-json:v1:V1-023A:" +
			"fe95a3be2a5e8a9565e343e0cdd2f49f1043b4a37c35baeae144dddb46e9f69b",
		AuthorityEntryID:      "6b4c7e075ec09d5a1e66be086587ae7562c14684b9aa6f8a94636b95f87f3189",
		ExpectedPayloadSHA256: "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
	},
	{
		Filename:       "memrt-lifecycle-binding.v1.json",
		Locator:        "docs/contracts/memory/memrt-lifecycle-binding.v1.json",
		ContractSchema: "tetra.memrt.lifecycle-binding.v1",
		TaskDomainSchemaID: "urn:tetra:task-domain-json:v1:V1-023A:" +
			"6106def6bae82ac234fb8f1f7b577c570a485d4134b1c11ab69b9489d3e022d6",
		AuthorityEntryID:      "9b00e7d1c0820c371eb136864a841786e29e2f09fb68eeef72d01090fcaefd18",
		ExpectedPayloadSHA256: "8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a",
	},
}

// ArtifactSpecs returns a copy of the fixed seven-output mapping.
func ArtifactSpecs() []ArtifactSpec {
	return append([]ArtifactSpec(nil), artifactSpecs[:]...)
}

type authorityValue struct {
	Document      string `json:"document"`
	EntryIDSHA256 string `json:"entry_id_sha256"`
	Selector      string `json:"selector"`
}

type canonicalLeafValue struct {
	Schema      string   `json:"schema"`
	SHA256      string   `json:"sha256"`
	SourceLines []string `json:"source_lines"`
}

type projectionValue struct {
	Schema             string             `json:"schema"`
	SchemaVersion      int                `json:"schema_version"`
	Artifact           string             `json:"artifact"`
	TaskDomainSchemaID string             `json:"task_domain_schema_id"`
	Target             string             `json:"target"`
	Authority          authorityValue     `json:"authority"`
	CanonicalLeaf      canonicalLeafValue `json:"canonical_leaf"`
}

// Generate validates both architecture documents and derives all seven
// projections without selecting a provider or consulting generated outputs.
func Generate(memoryLanguage, executionKernel []byte) ([]Artifact, error) {
	_, leaves, err := memorycontractpreimage.VerifyAndExtract(memoryLanguage, executionKernel)
	if err != nil {
		return nil, err
	}
	bySchema := make(map[string]memorycontractpreimage.VerifiedPreimage, len(leaves))
	for _, leaf := range leaves {
		bySchema[leaf.Identity] = leaf
	}
	artifacts := make([]Artifact, 0, len(artifactSpecs))
	for _, spec := range artifactSpecs {
		leaf, ok := bySchema[spec.ContractSchema]
		if !ok {
			return nil, fmt.Errorf("missing verified source leaf %q", spec.ContractSchema)
		}
		if leaf.Document != AuthorityDocument {
			return nil, fmt.Errorf("source leaf %q is not in the execution document", spec.ContractSchema)
		}
		if leaf.EntryID != spec.AuthorityEntryID {
			return nil, fmt.Errorf("source leaf %q authority entry changed", spec.ContractSchema)
		}
		if leaf.PayloadSHA256 != spec.ExpectedPayloadSHA256 {
			return nil, fmt.Errorf("source leaf %q payload digest changed", spec.ContractSchema)
		}
		if err := validateSourceLines(leaf.SourceLines); err != nil {
			return nil, fmt.Errorf("source leaf %q: %w", spec.ContractSchema, err)
		}
		normative, err := reconstructSource(leaf.SourceLines)
		if err != nil {
			return nil, fmt.Errorf("source leaf %q: %w", spec.ContractSchema, err)
		}
		if digest := sha256Hex(normative); digest != leaf.PayloadSHA256 {
			return nil, fmt.Errorf("source leaf %q digest changed during extraction", spec.ContractSchema)
		}
		value := projectionValue{
			Schema:             ProjectionSchema,
			SchemaVersion:      1,
			Artifact:           spec.Locator,
			TaskDomainSchemaID: spec.TaskDomainSchemaID,
			Target:             ProjectionTarget,
			Authority: authorityValue{
				Document:      AuthorityDocument,
				EntryIDSHA256: spec.AuthorityEntryID,
				Selector:      "schema=" + spec.ContractSchema,
			},
			CanonicalLeaf: canonicalLeafValue{
				Schema:      spec.ContractSchema,
				SHA256:      spec.ExpectedPayloadSHA256,
				SourceLines: append([]string(nil), leaf.SourceLines...),
			},
		}
		bytesValue, err := marshalProjection(value)
		if err != nil {
			return nil, fmt.Errorf("artifact %q: %w", spec.Filename, err)
		}
		if err := ValidateProjectionBytes(spec, bytesValue); err != nil {
			return nil, fmt.Errorf("artifact %q: generated bytes are invalid: %w", spec.Filename, err)
		}
		artifacts = append(artifacts, Artifact{
			Spec:  spec,
			Bytes: bytesValue,
		})
	}
	return artifacts, nil
}

func marshalProjection(value projectionValue) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	canonicalBytes, err := canonical.CanonicalizeBounded(raw, maxCanonicalInput)
	if err != nil {
		return nil, fmt.Errorf("canonicalize projection: %w", err)
	}
	if len(canonicalBytes)+1 > MaxArtifactBytes {
		return nil, fmt.Errorf("projection exceeds %d bytes", MaxArtifactBytes)
	}
	return append(canonicalBytes, '\n'), nil
}

func reconstructSource(lines []string) ([]byte, error) {
	if err := validateSourceLines(lines); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	for _, line := range lines {
		output.WriteString(line)
		output.WriteByte('\n')
	}
	return output.Bytes(), nil
}

func validateSourceLines(lines []string) error {
	if len(lines) < 1 || len(lines) > MaxSourceLines {
		return fmt.Errorf("source_lines must contain 1..%d lines", MaxSourceLines)
	}
	for index, line := range lines {
		if strings.ContainsAny(line, "\r\n") {
			return fmt.Errorf("source_lines[%d] contains CR or LF", index)
		}
		if utf8.RuneCountInString(line) > MaxSourceLineChars {
			return fmt.Errorf("source_lines[%d] exceeds %d Unicode characters", index, MaxSourceLineChars)
		}
	}
	return nil
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ValidateProjectionBytes checks the closed shape and canonical bytes of one
// artifact. It does not claim that source-derived fields match a document.
func ValidateProjectionBytes(spec ArtifactSpec, raw []byte) error {
	if err := validateSpec(spec); err != nil {
		return err
	}
	if len(raw) == 0 || len(raw) > MaxArtifactBytes {
		return fmt.Errorf("artifact byte length must be 1..%d", MaxArtifactBytes)
	}
	if bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return errors.New("artifact BOM is forbidden")
	}
	if bytes.Contains(raw, []byte{'\r'}) {
		return errors.New("artifact CR is forbidden")
	}
	if !bytes.HasSuffix(raw, []byte{'\n'}) || len(raw) < 2 || raw[len(raw)-2] == '\n' {
		return errors.New("artifact must end with exactly one LF")
	}
	payload := raw[:len(raw)-1]
	canonicalBytes, err := canonical.CanonicalizeBounded(payload, MaxArtifactBytes-1)
	if err != nil {
		return fmt.Errorf("artifact JSON is not valid canonical JSON: %w", err)
	}
	if !bytes.Equal(payload, canonicalBytes) {
		return errors.New("artifact JSON is not canonical JCS")
	}
	limits := strictjson.DefaultLimits()
	var object map[string]json.RawMessage
	if err := strictjson.Decode(payload, &object, limits); err != nil {
		return fmt.Errorf("artifact JSON decode: %w", err)
	}
	if err := requireExactKeys(object, []string{
		"schema",
		"schema_version",
		"artifact",
		"task_domain_schema_id",
		"target",
		"authority",
		"canonical_leaf",
	}); err != nil {
		return err
	}
	var value projectionValue
	if err := strictjson.Decode(payload, &value, limits); err != nil {
		return fmt.Errorf("artifact shape: %w", err)
	}
	var authorityObject map[string]json.RawMessage
	if err := strictjson.Decode(object["authority"], &authorityObject, limits); err != nil {
		return fmt.Errorf("authority shape: %w", err)
	}
	if err := requireExactKeys(authorityObject, []string{
		"document",
		"entry_id_sha256",
		"selector",
	}); err != nil {
		return fmt.Errorf("authority shape: %w", err)
	}
	var leafObject map[string]json.RawMessage
	if err := strictjson.Decode(object["canonical_leaf"], &leafObject, limits); err != nil {
		return fmt.Errorf("canonical_leaf shape: %w", err)
	}
	if err := requireExactKeys(leafObject, []string{"schema", "sha256", "source_lines"}); err != nil {
		return fmt.Errorf("canonical_leaf shape: %w", err)
	}
	if value.Schema != ProjectionSchema || value.SchemaVersion != 1 ||
		value.Artifact != spec.Locator || value.TaskDomainSchemaID != spec.TaskDomainSchemaID ||
		value.Target != ProjectionTarget {
		return errors.New("artifact top-level mapping does not match the fixed output row")
	}
	if value.Authority.Document != AuthorityDocument ||
		value.Authority.EntryIDSHA256 != spec.AuthorityEntryID ||
		value.Authority.Selector != "schema="+spec.ContractSchema {
		return errors.New("artifact authority mapping does not match the fixed output row")
	}
	if !isDigest(value.Authority.EntryIDSHA256) {
		return errors.New("artifact authority entry_id_sha256 is not lowercase SHA-256")
	}
	if value.CanonicalLeaf.Schema != spec.ContractSchema ||
		value.CanonicalLeaf.SHA256 != spec.ExpectedPayloadSHA256 {
		return errors.New("artifact canonical_leaf mapping is invalid")
	}
	if err := validateSourceLines(value.CanonicalLeaf.SourceLines); err != nil {
		return fmt.Errorf("artifact canonical_leaf: %w", err)
	}
	normative, err := reconstructSource(value.CanonicalLeaf.SourceLines)
	if err != nil {
		return fmt.Errorf("artifact canonical_leaf source: %w", err)
	}
	if sha256Hex(normative) != value.CanonicalLeaf.SHA256 {
		return errors.New("artifact canonical_leaf sha256 does not match source_lines")
	}
	return nil
}

func requireExactKeys(object map[string]json.RawMessage, expected []string) error {
	if len(object) != len(expected) {
		return fmt.Errorf("object has %d keys, want %d", len(object), len(expected))
	}
	wanted := make(map[string]struct{}, len(expected))
	for _, key := range expected {
		wanted[key] = struct{}{}
	}
	for key := range object {
		if _, ok := wanted[key]; !ok {
			return fmt.Errorf("unknown key %q", key)
		}
	}
	return nil
}

func isDigest(value string) bool {
	if len(value) != sha256.Size*2 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// ValidateArtifacts compares seven bounded inputs with independently derived
// bytes. The comparison rejects rehashed or otherwise self-consistent edits.
func ValidateArtifacts(memoryLanguage, executionKernel []byte, files map[string][]byte) error {
	artifacts, err := Generate(memoryLanguage, executionKernel)
	if err != nil {
		return err
	}
	if len(files) != len(artifacts) {
		return fmt.Errorf("artifact set has %d files, want %d", len(files), len(artifacts))
	}
	for _, artifact := range artifacts {
		got, ok := files[artifact.Spec.Filename]
		if !ok {
			return fmt.Errorf("missing artifact %q", artifact.Spec.Filename)
		}
		if err := ValidateProjectionBytes(artifact.Spec, got); err != nil {
			return fmt.Errorf("artifact %q: %w", artifact.Spec.Filename, err)
		}
		if !bytes.Equal(got, artifact.Bytes) {
			return fmt.Errorf("artifact %q does not match source-derived bytes", artifact.Spec.Filename)
		}
	}
	for name := range files {
		known := false
		for _, artifact := range artifacts {
			if artifact.Spec.Filename == name {
				known = true
				break
			}
		}
		if !known {
			return fmt.Errorf("unknown artifact %q", name)
		}
	}
	return nil
}

// ValidateArtifactDirectory validates the exact flat artifact set in dir.
func ValidateArtifactDirectory(artifacts []Artifact, dir string) error {
	if err := validateArtifactSet(artifacts); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("artifact path %q is not a directory", dir)
	}
	names, err := boundedDirectoryNames(dir)
	if err != nil {
		return err
	}
	files := make(map[string][]byte, len(names))
	for _, name := range names {
		if !knownFilename(artifacts, name) {
			return fmt.Errorf("unknown artifact %q", name)
		}
		data, err := readBoundedArtifact(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("read artifact %q: %w", name, err)
		}
		files[name] = data
	}
	for _, artifact := range artifacts {
		data, ok := files[artifact.Spec.Filename]
		if !ok {
			return fmt.Errorf("missing artifact %q", artifact.Spec.Filename)
		}
		if err := ValidateProjectionBytes(artifact.Spec, data); err != nil {
			return fmt.Errorf("artifact %q: %w", artifact.Spec.Filename, err)
		}
		if !bytes.Equal(data, artifact.Bytes) {
			return fmt.Errorf("artifact %q does not match source-derived bytes", artifact.Spec.Filename)
		}
	}
	if len(files) != len(artifacts) {
		return fmt.Errorf("artifact directory has %d files, want %d", len(files), len(artifacts))
	}
	return nil
}

func knownFilename(artifacts []Artifact, name string) bool {
	for _, artifact := range artifacts {
		if artifact.Spec.Filename == name {
			return true
		}
	}
	return false
}

func boundedDirectoryNames(dir string) ([]string, error) {
	file, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	names, err := file.Readdirnames(MaxArtifactFiles)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(names) > len(artifactSpecs) {
		return nil, fmt.Errorf("artifact directory has more than %d entries", len(artifactSpecs))
	}
	return names, nil
}

func readBoundedArtifact(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("artifact is not a regular file")
	}
	if info.Size() > MaxArtifactBytes {
		return nil, fmt.Errorf("artifact exceeds %d bytes", MaxArtifactBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxArtifactBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxArtifactBytes {
		return nil, fmt.Errorf("artifact exceeds %d bytes", MaxArtifactBytes)
	}
	return data, nil
}

// StageArtifacts writes all seven artifacts into a new directory using
// exclusive file creation. It never overwrites an existing path.
func StageArtifacts(dir string, artifacts []Artifact) error {
	if err := validateArtifactSet(artifacts); err != nil {
		return err
	}
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("output directory %q already exists", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	created := make([]string, 0, len(artifacts))
	cleanup := func() {
		for _, path := range created {
			_ = os.Remove(path)
		}
		_ = os.Remove(dir)
	}
	files := make([]*os.File, 0, len(artifacts))
	for _, artifact := range artifacts {
		path := filepath.Join(dir, artifact.Spec.Filename)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			for _, opened := range files {
				_ = opened.Close()
			}
			cleanup()
			return err
		}
		files = append(files, file)
		created = append(created, path)
	}
	for index, file := range files {
		data := artifacts[index].Bytes
		written, err := file.Write(data)
		if err == nil && written != len(data) {
			err = io.ErrShortWrite
		}
		if err == nil {
			err = file.Close()
		} else {
			_ = file.Close()
		}
		if err != nil {
			for _, opened := range files[index+1:] {
				_ = opened.Close()
			}
			cleanup()
			return err
		}
	}
	return nil
}

func validateArtifactSet(artifacts []Artifact) error {
	if len(artifacts) != len(artifactSpecs) {
		return fmt.Errorf("artifact set has %d files, want %d", len(artifacts), len(artifactSpecs))
	}
	for index, artifact := range artifacts {
		if artifact.Spec != artifactSpecs[index] {
			return fmt.Errorf("artifact %d does not use the fixed output mapping", index+1)
		}
		if err := ValidateProjectionBytes(artifact.Spec, artifact.Bytes); err != nil {
			return fmt.Errorf("artifact %q: %w", artifact.Spec.Filename, err)
		}
	}
	return nil
}

func validateSpec(spec ArtifactSpec) error {
	for _, known := range artifactSpecs {
		if known == spec {
			return nil
		}
	}
	return fmt.Errorf("artifact spec %q is not in the fixed mapping", spec.Filename)
}
