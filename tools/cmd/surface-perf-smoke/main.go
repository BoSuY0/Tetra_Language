package main

import (
	"os"

	"tetra_language/internal/surface2performance"
)

func main() {
	os.Exit(surface2performance.Run(os.Args[1:], os.Stdout, os.Stderr))
}
