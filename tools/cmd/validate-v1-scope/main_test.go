package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verifydocs"
)

func mutateV1ScopeRegistry(
	t *testing.T,
	mutate func(map[string]any),
) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "contracts", "release", "v1-scope.v1.json",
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
	path := filepath.Join(t.TempDir(), "v1-scope.v1.json")
	if err := os.WriteFile(path, updated, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestV1ScopeCanonicalRegistry(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	path := filepath.Join(root, "docs", "contracts", "release", "v1-scope.v1.json")
	if err := verifydocs.ValidateV1ScopeRegistry(root, path); err != nil {
		t.Fatalf("validate registry: %v", err)
	}
}

func TestV1ScopeDuplicateRowRejected(t *testing.T) {
	path := mutateV1ScopeRegistry(t, func(value map[string]any) {
		rows := value["rows"].([]any)
		duplicate := make(map[string]any)
		for key, item := range rows[0].(map[string]any) {
			duplicate[key] = item
		}
		duplicate["ordinal"] = float64(len(rows) + 1)
		value["rows"] = append(rows, duplicate)
		value["row_count"] = float64(len(rows) + 1)
	})
	err := verifydocs.ValidateV1ScopeRegistry("", path)
	if err == nil || !strings.Contains(err.Error(), "duplicate row_id") {
		t.Fatalf("want duplicate row rejection, got %v", err)
	}
}

func TestV1ScopeMissingMandatoryRowRejected(t *testing.T) {
	path := mutateV1ScopeRegistry(t, func(value map[string]any) {
		rows := value["rows"].([]any)
		value["rows"] = rows[:len(rows)-1]
		value["row_count"] = float64(len(rows) - 1)
	})
	err := verifydocs.ValidateV1ScopeRegistry("", path)
	if err == nil || !strings.Contains(err.Error(), "missing mandatory row") {
		t.Fatalf("want missing row rejection, got %v", err)
	}
}

func TestV1ScopeNarrowedMandatoryRowRejected(t *testing.T) {
	path := mutateV1ScopeRegistry(t, func(value map[string]any) {
		row := value["rows"].([]any)[0].(map[string]any)
		row["requirement"] = "optional"
	})
	err := verifydocs.ValidateV1ScopeRegistry("", path)
	if err == nil || !strings.Contains(err.Error(), "requirement") {
		t.Fatalf("want narrowed row rejection, got %v", err)
	}
}

func TestV1ScopeForgedApprovalRejected(t *testing.T) {
	path := mutateV1ScopeRegistry(t, func(value map[string]any) {
		authority := value["authority"].(map[string]any)
		authority["status"] = "approved"
		authority["kind"] = "person_signoff"
	})
	err := verifydocs.ValidateV1ScopeRegistry("", path)
	if err == nil || !strings.Contains(err.Error(), "DECIDED") {
		t.Fatalf("want forged approval rejection, got %v", err)
	}
}
