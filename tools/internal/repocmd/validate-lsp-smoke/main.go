package command

import (
	"os"

	"tetra_language/tools/internal/reportverify"
)

func main() {
	os.Exit(reportverify.Run(os.Args[1:], os.Stderr, "lsp-smoke", "report"))
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
