package nativebootstrapphase

import (
	"os"
	"path/filepath"
	"testing"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

func TestScanRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink("missing", filepath.Join(root, "escape.json")); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	if _, err := Scan(int(directory.Fd())); err == nil {
		t.Fatal("symlink accepted")
	}
}

func TestScanIndexesCanonicalTypedDocuments(t *testing.T) {
	root := t.TempDir()
	document := contract.NonclaimSet([]string{"NO_EXTERNAL_PUBLICATION"})
	if err := os.WriteFile(filepath.Join(root, "evidence.json"), contract.Canonical(document), 0o600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	tree, err := Scan(int(directory.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := tree.Exactly(contract.SchemaPrefix+"nonclaim-set.v1.schema.json", 1)
	if err != nil || entries[0].Path != "evidence.json" {
		t.Fatalf("unexpected index: %v %v", entries, err)
	}
}
