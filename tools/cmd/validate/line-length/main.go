package main

import (
	"io"
	"os"

	"tetra_language/tools/cmd/validate/line-length/internal/linelength"
)

func main() {
	os.Exit(runLineLength(os.Args[1:], os.Stdout, os.Stderr, "."))
}

func runLineLength(args []string, stdout, stderr io.Writer, cwd string) int {
	return linelength.Run(args, stdout, stderr, cwd)
}
