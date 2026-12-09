package command

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPublicVectorAndContracts(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run([]string{
		"--contracts", filepath.Join(root, "docs/contracts/security"),
		"--fixtures", filepath.Join(root, "internal/trustbootstrap/testdata/v1"),
	}, &output); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(output.Bytes(), []byte(`"status":"PASS"`)) {
		t.Fatal("validator did not report PASS")
	}
}

func TestNoGoPrivateKeyRejectsForbiddenIdentifier(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "bad.go")
	if err := os.WriteFile(path, []byte("package bad\nvar _ = ed25519.PrivateKey(nil)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := validatePublicOnlyGoSource(directory); err == nil {
		t.Fatal("forbidden private-key identifier was accepted")
	}
}
