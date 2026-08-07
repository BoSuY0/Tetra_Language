package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verifydocs"
)

func mutateCanonicalRegistry(
	t *testing.T,
	mutate func(map[string]any),
) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "contracts", "release",
		"canonical-paths.v1.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	mutate(value)
	updated, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "canonical-paths.v1.json")
	if err := os.WriteFile(path, updated, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCanonicalPathsRegistry(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	registry := filepath.Join(
		root, "docs", "contracts", "release", "canonical-paths.v1.json",
	)
	manifest := filepath.Join(root, "docs", "generated", "manifest.json")
	if err := verifydocs.ValidateCanonicalPathsRegistry(root, registry, manifest); err != nil {
		t.Fatalf("validate registry: %v", err)
	}
}

func TestCanonicalPathsDuplicateConceptRejected(t *testing.T) {
	path := mutateCanonicalRegistry(t, func(value map[string]any) {
		rows := value["rows"].([]any)
		duplicate := make(map[string]any)
		for key, item := range rows[0].(map[string]any) {
			duplicate[key] = item
		}
		duplicate["ordinal"] = float64(len(rows) + 1)
		value["rows"] = append(rows, duplicate)
		value["row_count"] = float64(len(rows) + 1)
	})
	err := verifydocs.ValidateCanonicalPathsRegistry("", path, "")
	if err == nil || !strings.Contains(err.Error(), "duplicate concept_id") {
		t.Fatalf("want duplicate concept rejection, got %v", err)
	}
}

func TestCanonicalPathsMissingConceptRejected(t *testing.T) {
	path := mutateCanonicalRegistry(t, func(value map[string]any) {
		rows := value["rows"].([]any)
		value["rows"] = rows[:len(rows)-1]
		value["row_count"] = float64(len(rows) - 1)
	})
	err := verifydocs.ValidateCanonicalPathsRegistry("", path, "")
	if err == nil || !strings.Contains(err.Error(), "missing canonical concept") {
		t.Fatalf("want missing concept rejection, got %v", err)
	}
}

func TestCanonicalPathsSupersededManifestReferenceRejected(t *testing.T) {
	registry := mutateCanonicalRegistry(t, func(map[string]any) {})
	manifest := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(
		manifest,
		[]byte(`{"docs":["docs/spec/v1_scope.md"]}`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	err := verifydocs.ValidateCanonicalPathsRegistry("", registry, manifest)
	if err == nil || !strings.Contains(err.Error(), "superseded path") {
		t.Fatalf("want superseded manifest path rejection, got %v", err)
	}
}

func TestCanonicalPathsForgedPersonApprovalRejected(t *testing.T) {
	path := mutateCanonicalRegistry(t, func(value map[string]any) {
		authority := value["authority"].(map[string]any)
		authority["status"] = "approved"
		authority["kind"] = "person_signoff"
	})
	err := verifydocs.ValidateCanonicalPathsRegistry("", path, "")
	if err == nil || !strings.Contains(err.Error(), "DECIDED") {
		t.Fatalf("want forged approval rejection, got %v", err)
	}
}

func TestCanonicalPathsForgedBindingRejected(t *testing.T) {
	path := mutateCanonicalRegistry(t, func(value map[string]any) {
		row := value["rows"].([]any)[0].(map[string]any)
		row["canonical_path"] = "docs/spec/v1_scope.md"
	})
	err := verifydocs.ValidateCanonicalPathsRegistry("", path, "")
	if err == nil || !strings.Contains(err.Error(), "binding") {
		t.Fatalf("want forged path binding rejection, got %v", err)
	}
}
