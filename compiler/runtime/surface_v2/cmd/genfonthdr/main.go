package main

import (
	"fmt"
	"os"
	"path/filepath"

	"tetra_language/compiler/runtime/surface_v2/fontpackgen"
)

func main() {
	root, err := findRepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	output := filepath.Join(root, "compiler", "internal", "buildnative", "native", "surface_v2_builtin_fonts.h")
	if err := fontpackgen.Generate(root, output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func findRepoRoot() (string, error) {
	current, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		manifest := filepath.Join(current, filepath.FromSlash(fontpackgen.ManifestPath))
		if info, statErr := os.Stat(manifest); statErr == nil && !info.IsDir() {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("cannot find repository root containing %s", fontpackgen.ManifestPath)
		}
		current = parent
	}
}
