package command

import (
	"os"

	"tetra_language/tools/internal/reportverify"
)

func main() {
	os.Exit(reportverify.Run(os.Args[1:], os.Stderr, "eco-materialization", "materialization"))
}

func validateEcoMaterializationFormat(raw []byte, format string) error {
	return reportverify.Validate("eco-materialization", raw, format)
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
