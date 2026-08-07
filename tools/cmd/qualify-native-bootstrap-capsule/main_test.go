package main

import (
	"testing"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

func TestParseOptionsRequiresExactProfile(t *testing.T) {
	args := []string{"--phase-p-root-fd=10", "--qualification-fd=11", "--matrix-fd=12", "--negative-root-fd=13"}
	if _, err := parseOptions(args); err != nil {
		t.Fatal(err)
	}
	args[0] = "--phase-p-root-fd=9"
	if _, err := parseOptions(args); err == nil {
		t.Fatal("wrong phase root accepted")
	}
}

func TestRequireCellSetRejectsDuplicate(t *testing.T) {
	matrix := map[string]any{"rows": []any{map[string]any{"cell_id": "a"}, map[string]any{"cell_id": "b"}}}
	documents := []contract.Document{{Value: map[string]any{"cell": "a"}}, {Value: map[string]any{"cell": "a"}}}
	if err := requireCellSet(matrix, documents); err == nil {
		t.Fatal("duplicate cell accepted")
	}
}
