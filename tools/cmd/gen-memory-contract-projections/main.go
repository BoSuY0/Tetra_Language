package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/internal/memorycontractpreimage"
	"tetra_language/tools/internal/memorycontractprojection"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gen-memory-contract-projections", flag.ContinueOnError)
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
	outputDir := flags.String(
		"output-dir",
		"",
		"new directory for exclusive staging; omitted means read-only",
	)
	checkDir := flags.String(
		"check-dir",
		"",
		"existing directory to validate without writing",
	)
	goOutput := flags.String(
		"go-output",
		"",
		"new file path for the generated runtimeabi contract table",
	)
	checkGo := flags.String(
		"check-go",
		"",
		"existing generated runtimeabi contract table to validate without writing",
	)
	if err := flags.Parse(argv); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected positional arguments")
		return 2
	}
	if *outputDir != "" && *checkDir != "" {
		fmt.Fprintln(stderr, "--output-dir and --check-dir cannot be used together")
		return 2
	}
	if *goOutput != "" && *checkGo != "" {
		fmt.Fprintln(stderr, "--go-output and --check-go cannot be used together")
		return 2
	}
	memory, err := memorycontractpreimage.ReadBoundedDocument(*memoryPath)
	if err != nil {
		fmt.Fprintf(stderr, "read %s: %v\n", *memoryPath, err)
		return 2
	}
	execution, err := memorycontractpreimage.ReadBoundedDocument(*executionPath)
	if err != nil {
		fmt.Fprintf(stderr, "read %s: %v\n", *executionPath, err)
		return 2
	}
	artifacts, err := memorycontractprojection.Generate(memory, execution)
	if err != nil {
		fmt.Fprintf(stderr, "memory contract projection generation failed: %v\n", err)
		return 2
	}
	if *goOutput != "" || *checkGo != "" {
		generated, err := memorycontractprojection.GenerateRuntimeABIGo(memory, execution)
		if err != nil {
			fmt.Fprintf(stderr, "runtimeabi contract table generation failed: %v\n", err)
			return 2
		}
		if *checkGo != "" {
			if err := memorycontractprojection.ValidateRuntimeABIGoFile(*checkGo, generated); err != nil {
				fmt.Fprintf(stderr, "runtimeabi contract table validation failed: %v\n", err)
				return 2
			}
			fmt.Fprintf(stdout, "validated generated runtimeabi contract table %s\n", *checkGo)
		} else {
			if err := memorycontractprojection.StageRuntimeABIGo(*goOutput, generated); err != nil {
				fmt.Fprintf(stderr, "stage %s: %v\n", *goOutput, err)
				return 2
			}
			fmt.Fprintf(stdout, "staged generated runtimeabi contract table %s\n", *goOutput)
		}
		if *outputDir == "" && *checkDir == "" {
			return 0
		}
	}
	if *checkDir != "" {
		if err := memorycontractprojection.ValidateArtifactDirectory(artifacts, *checkDir); err != nil {
			fmt.Fprintf(stderr, "memory contract projection validation failed: %v\n", err)
			return 2
		}
		fmt.Fprintf(
			stdout,
			"validated %d Memory contract projections; no files written\n",
			len(artifacts),
		)
		return 0
	}
	if *outputDir != "" {
		if err := memorycontractprojection.StageArtifacts(*outputDir, artifacts); err != nil {
			fmt.Fprintf(stderr, "stage %s: %v\n", *outputDir, err)
			return 2
		}
		if err := memorycontractprojection.ValidateArtifactDirectory(artifacts, *outputDir); err != nil {
			fmt.Fprintf(stderr, "staged projection validation failed: %v\n", err)
			return 2
		}
		fmt.Fprintf(stdout, "staged %d Memory contract projections in %s\n", len(artifacts), *outputDir)
		return 0
	}
	fmt.Fprintf(
		stdout,
		"validated %d Memory contract projections; read-only, no files written\n",
		len(artifacts),
	)
	return 0
}
