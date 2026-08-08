package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestTrustPublicVectorExceptionsBindExactRepositoryBytes(t *testing.T) {
	expected := map[string]string{
		trustPublicVectorPath:        trustPublicVectorSHA,
		trustPublicVectorContextPath: trustPublicVectorContextSHA,
	}
	for path, digest := range expected {
		matches := 0
		for _, exception := range digestBoundFileExceptions {
			if exception.Path != path {
				continue
			}
			matches++
			if exception.SHA256 != digest {
				t.Fatalf("%s digest = %s, want %s", path,
					exception.SHA256, digest)
			}
		}
		if matches != 1 {
			t.Fatalf("%s registrations = %d, want 1", path, matches)
		}
		raw := readRepositoryFile(t, path)
		dir := t.TempDir()
		writeFile(t, dir, path, string(raw))
		ok, err := digestBoundWholeFile(
			filepath.Join(dir, filepath.FromSlash(path)), path,
		)
		if err != nil || !ok {
			t.Fatalf("%s did not bind exact repository bytes: %v", path, err)
		}
	}
}

func TestTrustPublicVectorExceptionsRejectDigestDrift(t *testing.T) {
	for _, path := range []string{
		trustPublicVectorPath,
		trustPublicVectorContextPath,
	} {
		raw := readRepositoryFile(t, path)
		mutated := bytes.Clone(raw)
		if len(mutated) == 0 {
			t.Fatalf("%s is empty", path)
		}
		mutated[len(mutated)-1] ^= 1

		dir := t.TempDir()
		fullPath := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, mutated, 0o644); err != nil {
			t.Fatal(err)
		}
		ok, err := digestBoundWholeFile(fullPath, path)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Fatalf("%s digest drift retained line exception", path)
		}
	}
}
