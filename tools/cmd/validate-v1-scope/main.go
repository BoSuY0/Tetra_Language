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
		"docs/contracts/release/v1-scope.v1.json",
		"typed v1 scope registry",
	)
	flag.Parse()
	if err := verifydocs.ValidateV1ScopeRegistry(*root, *registry); err != nil {
		fmt.Fprintf(os.Stderr, "validate-v1-scope: %v\n", err)
		os.Exit(1)
	}
}
