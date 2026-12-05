package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestGeneratedASTCloneMatchesParserTypes(t *testing.T) {
	dir := filepath.Join("..", "..")
	want, err := os.ReadFile(filepath.Join(dir, output))
	if err != nil {
		t.Fatal(err)
	}
	if got := generate(dir); !bytes.Equal(got, want) {
		t.Fatal("AST copy code is stale; run go generate in compiler/internal/frontend")
	}
}
