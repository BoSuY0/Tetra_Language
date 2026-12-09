package command

import (
	"flag"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/validators/surfacemigration"
)

func main() {
	os.Exit(runValidateSurfaceMigrationReport(os.Args[1:], os.Stdout, os.Stderr))
}

func runValidateSurfaceMigrationReport(
	args []string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	fs := flag.NewFlagSet("validate-surface-migration-report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	reportPath := fs.String(
		"report",
		"",
		"Surface widget/component migration report JSON",
	)
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(
			stderr,
			"validate-surface-migration-report does not accept positional arguments",
		)
		return 2
	}
	if *reportPath == "" {
		fmt.Fprintln(stderr, "--report is required")
		return 2
	}
	raw, err := os.ReadFile(*reportPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := surfacemigration.ValidateReport(raw); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "surface migration report OK")
	return 0
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
