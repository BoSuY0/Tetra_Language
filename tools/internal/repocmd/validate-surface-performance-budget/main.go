package command

import (
	"flag"
	"fmt"
	"os"

	"tetra_language/tools/validators/surface"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("validate-surface-performance-budget", flag.ContinueOnError)
	reportPath := fs.String(
		"report",
		"",
		"path to tetra.surface.performance-budget.v1 or runtime report",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *reportPath == "" {
		return fmt.Errorf("--report is required")
	}
	raw, err := os.ReadFile(*reportPath)
	if err != nil {
		return err
	}
	return surface.ValidatePerformanceBudgetReport(raw)
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
