package main

import (
	"os"

	"tetra_language/internal/surface2golden"
)

func main() {
	os.Exit(surface2golden.Run(os.Args[1:], os.Stdout, os.Stderr))
}
