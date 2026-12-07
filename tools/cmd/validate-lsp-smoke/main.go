package main

import (
	"os"

	"tetra_language/tools/internal/reportverify"
)

func main() {
	os.Exit(reportverify.Run(os.Args[1:], os.Stderr, "lsp-smoke", "report"))
}
