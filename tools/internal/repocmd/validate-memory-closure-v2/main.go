package command

import (
	"flag"
	"fmt"
	"os"

	"tetra_language/tools/internal/memory100validate"
)

func main() {
	phase := flag.String("phase", "", "Memory closure phase to validate")
	flag.Parse()
	if *phase != "functional" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: validate-memory-closure-v2 --phase functional")
		os.Exit(2)
	}
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	report, err := memory100validate.ValidateFunctionalMemoryClosure(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	raw, err := memory100validate.MarshalFunctionalClosureReport(report)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err := os.Stdout.Write(raw); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
