package slot

import (
	"bytes"
	"crypto/sha1"
	"os"
	"path/filepath"
	"testing"
)

func TestWritableExceptionIdentityAndChange(t *testing.T) {
	root := t.TempDir()
	name := ".cache/.ignore"
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("*\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inputs, err := readExceptions(root, []string{name})
	if err != nil {
		t.Fatal(err)
	}
	states := exceptionStates(inputs)
	first := imageDigest("sha256:base", inputs)
	blob, _, err := gitBlob(root, name, inputs, sha1.New)
	if err != nil {
		t.Fatal(err)
	}
	if err = CheckExceptions(root, states); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = CheckExceptions(root, states); err == nil {
		t.Fatal("changed bytes were accepted")
	}
	capturedBlob, _, err := gitBlob(root, name, inputs, sha1.New)
	if err != nil || !bytes.Equal(blob.digest, capturedBlob.digest) {
		t.Fatalf("Git blob no longer uses captured bytes: %v", err)
	}
	changed, err := readExceptions(root, []string{name})
	if err != nil || imageDigest("sha256:base", changed) == first {
		t.Fatalf("exception bytes did not change image identity: %v", err)
	}
}
