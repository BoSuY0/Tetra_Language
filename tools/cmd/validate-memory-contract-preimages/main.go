package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/internal/memorycontractpreimage"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-memory-contract-preimages", flag.ContinueOnError)
	flags.SetOutput(stderr)
	memoryPath := flags.String(
		"memory",
		memorycontractpreimage.DefaultMemoryLanguagePath,
		"Memory language architecture document",
	)
	executionPath := flags.String(
		"execution",
		memorycontractpreimage.DefaultExecutionKernelPath,
		"Memory execution-kernel architecture document",
	)
	if err := flags.Parse(argv); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected positional arguments")
		return 2
	}
	memoryBytes, err := memorycontractpreimage.ReadBoundedDocument(*memoryPath)
	if err != nil {
		fmt.Fprintf(stderr, "read %s: %v\n", *memoryPath, err)
		return 2
	}
	executionBytes, err := memorycontractpreimage.ReadBoundedDocument(*executionPath)
	if err != nil {
		fmt.Fprintf(stderr, "read %s: %v\n", *executionPath, err)
		return 2
	}
	report, err := memorycontractpreimage.VerifyDocuments(memoryBytes, executionBytes)
	if err != nil {
		fmt.Fprintf(stderr, "memory contract preimages invalid: %v\n", err)
		return 2
	}
	fmt.Fprintf(
		stdout,
		"validated %d Memory contract preimages; full provider has %d symbols\n",
		len(report.Leaves),
		report.FullProviderSymbols,
	)
	return 0
}
