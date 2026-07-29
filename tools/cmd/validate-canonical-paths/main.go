package main

import (
	"flag"
	"fmt"
	"os"

	"tetra_language/tools/internal/verifydocs"
)

func main() {
	root := flag.String("root", ".", "repository root")
	registry := flag.String(
		"registry",
		"docs/contracts/release/canonical-paths.v1.json",
		"typed canonical path registry",
	)
	manifest := flag.String(
		"manifest",
		"docs/generated/manifest.json",
		"live generated manifest",
	)
	flag.Parse()
	if err := verifydocs.ValidateCanonicalPathsRegistry(
		*root,
		*registry,
		*manifest,
	); err != nil {
		fmt.Fprintf(os.Stderr, "validate-canonical-paths: %v\n", err)
		os.Exit(1)
	}
}
