package main

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/internal/toon"
)

func TestRunMigratesJSONAndWritesStrictV33Atomically(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.json")
	output := filepath.Join(dir, "output.toon")
	if err := os.WriteFile(input, []byte(`{"z":1,"a":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"--in", input, "--out", output, "--input-format=json"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "z: 1\na: 2" {
		t.Fatalf("got:\n%s", raw)
	}
	if _, err := toon.ConvertTOONToJSON(raw, toon.DefaultDecoderOptions()); err != nil {
		t.Fatal(err)
	}
}
