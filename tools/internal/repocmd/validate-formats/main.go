package command

import (
	"os"

	"tetra_language/tools/internal/reportverify"
)

func main() {
	os.Exit(reportverify.Run(os.Args[1:], os.Stderr, "formats", "report"))
}

func validateFormatsReport(raw []byte) error {
	return reportverify.Validate("formats", raw, "auto")
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
