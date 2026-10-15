package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExactFixtureV2KeepsV1AsExactPredecessor(t *testing.T) {
	matches := 0
	for _, exception := range digestBoundFileExceptions {
		if exception.Path != exactFixturePredecessorPath {
			continue
		}
		matches++
		if exception.SHA256 != exactFixturePredecessorSHA256 {
			t.Fatalf("predecessor digest = %s", exception.SHA256)
		}
	}
	if matches != 1 {
		t.Fatalf("predecessor registrations = %d, want 1", matches)
	}

	raw := readRepositoryFile(t, exactFixturePredecessorPath)
	dir := t.TempDir()
	path := filepath.Join(dir, "predecessor.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err := digestBoundWholeFile(path, exactFixturePredecessorPath)
	if err != nil || !ok {
		t.Fatalf("exact predecessor was rejected: ok=%t err=%v", ok, err)
	}
	raw[len(raw)-1] ^= 1
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err = digestBoundWholeFile(path, exactFixturePredecessorPath)
	if err != nil || ok {
		t.Fatalf("mutated predecessor result: ok=%t err=%v", ok, err)
	}
}
