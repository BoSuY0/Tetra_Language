package surfacetextabi

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestCheckedInRuntimeABIMatchesGeneratedSource keeps the checked-in
// runtimeabi/surface_text_v1.go equal to the generator output. Set
// TETRA_UPDATE_SURFACE_TEXT_RUNTIME_V1=1 to rewrite the checked-in file.
func TestCheckedInRuntimeABIMatchesGeneratedSource(t *testing.T) {
	textDocument, webDocument, successorDocument, privacyDocument := repositoryAuthorities(t)
	contracts, err := GenerateContracts(
		textDocument, webDocument, successorDocument, privacyDocument,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "runtimeabi", "surface_text_v1.go")
	if os.Getenv("TETRA_UPDATE_SURFACE_TEXT_RUNTIME_V1") == "1" {
		if err := os.WriteFile(path, contracts.RuntimeGo, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	checkedIn, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(checkedIn, contracts.RuntimeGo) {
		t.Fatal("runtimeabi/surface_text_v1.go differs from the generator output")
	}
	for index, line := range bytes.Split(contracts.RuntimeGo, []byte("\n")) {
		if len([]rune(string(line))) > 100 {
			t.Fatalf("generated runtime ABI line %d exceeds 100 characters", index+1)
		}
	}
}
