package memorycontractprojection

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/tools/internal/memorycontractpreimage"
	"tetra_language/tools/internal/v1roadmapexec/canonical"

	"tetra_language/tools/internal/releasefixture"
)

func TestGenerateCurrentProjections(t *testing.T) {
	memory, execution := readArchitectureDocuments(t)
	artifacts, err := Generate(memory, execution)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if got, want := len(artifacts), 7; got != want {
		t.Fatalf("artifact count = %d, want %d", got, want)
	}
	for _, artifact := range artifacts {
		if err := ValidateProjectionBytes(artifact.Spec, artifact.Bytes); err != nil {
			t.Fatalf("ValidateProjectionBytes(%s): %v", artifact.Spec.Filename, err)
		}
		if !bytes.HasSuffix(artifact.Bytes, []byte{'\n'}) {
			t.Fatalf("%s has no final LF", artifact.Spec.Filename)
		}
	}
}

func TestArtifactSpecsMatchV26Requirements(t *testing.T) {
	root := releasefixture.Root(t, "memory-projection")
	raw, err := os.ReadFile(filepath.Join(
		root,
		"docs/contracts/release/v1-roadmap-evidence-contracts.v26.json",
	))
	if err != nil {
		t.Fatalf("read v26 requirements: %v", err)
	}
	if len(raw) > 8<<20 {
		t.Fatalf("v26 requirements exceed test bound: %d", len(raw))
	}
	var document struct {
		Contracts []struct {
			TaskID                   string `json:"task_id"`
			TaskSpecificRequirements []struct {
				ArtifactValidators []struct {
					Locator  string `json:"locator"`
					SchemaID string `json:"schema_id"`
				} `json:"artifact_validators"`
			} `json:"task_specific_requirements"`
		} `json:"contracts"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("decode v26 requirements: %v", err)
	}
	var rows = make(map[string]string)
	for _, contract := range document.Contracts {
		if contract.TaskID != "V1-023A" {
			continue
		}
		for _, requirement := range contract.TaskSpecificRequirements {
			for _, validator := range requirement.ArtifactValidators {
				if validator.Locator != "" {
					rows[validator.Locator] = validator.SchemaID
				}
			}
		}
	}
	for _, spec := range artifactSpecs {
		if got := rows[spec.Locator]; got != spec.TaskDomainSchemaID {
			t.Fatalf("v26 schema ID for %s = %q, want %q", spec.Locator, got, spec.TaskDomainSchemaID)
		}
	}
}

func TestValidateArtifactsRejectsClosedShapeAndRehashedAlternatives(t *testing.T) {
	memory, execution := readArchitectureDocuments(t)
	artifacts, err := Generate(memory, execution)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	files := artifactMap(artifacts)
	tests := []struct {
		name   string
		mutate func([]byte) []byte
		want   string
	}{
		{
			name: "unknown key",
			mutate: func(raw []byte) []byte {
				value := decodeJSONValue(t, raw)
				value["unknown"] = "rejected"
				return encodeJSONValue(t, value)
			},
			want: "object has",
		},
		{
			name: "missing key",
			mutate: func(raw []byte) []byte {
				value := decodeJSONValue(t, raw)
				delete(value, "authority")
				return encodeJSONValue(t, value)
			},
			want: "object has",
		},
		{
			name: "duplicate key",
			mutate: func(raw []byte) []byte {
				payload := bytes.TrimSuffix(raw, []byte{'\n'})
				return append(append([]byte(nil), bytes.Replace(
					payload,
					[]byte(`"artifact":`),
					[]byte(`"artifact":"wrong","artifact":`),
					1,
				)...), '\n')
			},
			want: "duplicate key",
		},
		{
			name: "rehashed source alternative",
			mutate: func(raw []byte) []byte {
				value := decodeJSONValue(t, raw)
				leaf := value["canonical_leaf"].(map[string]any)
				lines := leaf["source_lines"].([]any)
				lines[0] = lines[0].(string) + "-alternative"
				digest := sha256.Sum256([]byte(strings.Join(stringLines(lines), "\n") + "\n"))
				leaf["sha256"] = hex.EncodeToString(digest[:])
				return encodeJSONValue(t, value)
			},
			want: "canonical_leaf mapping",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mutated := make(map[string][]byte, len(files))
			for name, raw := range files {
				mutated[name] = append([]byte(nil), raw...)
			}
			mutated[artifacts[0].Spec.Filename] = test.mutate(mutated[artifacts[0].Spec.Filename])
			err := ValidateArtifacts(memory, execution, mutated)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ValidateArtifacts() error = %v, want %q", err, test.want)
			}
		})
	}
}

func artifactMap(artifacts []Artifact) map[string][]byte {
	files := make(map[string][]byte, len(artifacts))
	for _, artifact := range artifacts {
		files[artifact.Spec.Filename] = append([]byte(nil), artifact.Bytes...)
	}
	return files
}

func decodeJSONValue(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(bytes.TrimSuffix(raw, []byte{'\n'}), &value); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return value
}

func encodeJSONValue(t *testing.T, value map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	canonicalBytes, err := canonical.CanonicalizeBounded(raw, maxCanonicalInput)
	if err != nil {
		t.Fatalf("canonicalize fixture: %v", err)
	}
	return append(canonicalBytes, '\n')
}

func stringLines(values []any) []string {
	lines := make([]string, len(values))
	for index, value := range values {
		lines[index] = value.(string)
	}
	return lines
}

func readArchitectureDocuments(t *testing.T) ([]byte, []byte) {
	t.Helper()
	root := repositoryRoot(t)
	memory, err := os.ReadFile(filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath))
	if err != nil {
		t.Fatalf("read memory document: %v", err)
	}
	execution, err := os.ReadFile(filepath.Join(
		root,
		memorycontractpreimage.DefaultExecutionKernelPath,
	))
	if err != nil {
		t.Fatalf("read execution document: %v", err)
	}
	return memory, execution
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller() failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}
