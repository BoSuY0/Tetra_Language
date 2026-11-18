package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestExactFixtureV3KeepsV2AsExactPredecessor(t *testing.T) {
	checkExactFixturePredecessor(t, exactFixtureV2PredecessorPath,
		exactFixtureV2PredecessorSHA256, exactFixtureV2SchemaPath, exactFixtureV2SchemaSHA256)
}

func checkExactFixturePredecessor(t *testing.T, registryPath, registryHash,
	schemaPath, schemaHash string) {
	t.Helper()
	matches := 0
	for _, exception := range digestBoundFileExceptions {
		if exception.Path != registryPath {
			continue
		}
		matches++
		if exception.SHA256 != registryHash {
			t.Fatalf("predecessor digest = %s", exception.SHA256)
		}
	}
	if matches != 1 {
		t.Fatalf("predecessor registrations = %d, want 1", matches)
	}

	raw := readRepositoryFile(t, registryPath)
	var predecessor exactFixtureInstance
	if err := json.Unmarshal(raw, &predecessor); err != nil {
		t.Fatal(err)
	}
	if predecessor.SchemaBinding.SHA256 != schemaHash {
		t.Fatalf("predecessor schema binding = %s", predecessor.SchemaBinding.SHA256)
	}
	got := exactFixtureDigest(readRepositoryFile(t, schemaPath))
	if got != schemaHash {
		t.Fatalf("predecessor schema digest = %s", got)
	}

	path := filepath.Join(t.TempDir(), "predecessor.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err := digestBoundWholeFile(path, registryPath)
	if err != nil || !ok {
		t.Fatalf("exact predecessor was rejected: ok=%t err=%v", ok, err)
	}
	raw[len(raw)-1] ^= 1
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err = digestBoundWholeFile(path, registryPath)
	if err != nil || ok {
		t.Fatalf("mutated predecessor result: ok=%t err=%v", ok, err)
	}
}
