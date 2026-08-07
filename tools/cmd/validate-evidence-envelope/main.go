package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-evidence-envelope", flag.ContinueOnError)
	flags.SetOutput(stderr)
	inputPath := flags.String("input", "", "canonical EvidenceEnvelopeV1 JSON")
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 || *inputPath == "" {
		fmt.Fprintln(stderr, "usage: validate-evidence-envelope --input PATH")
		return 2
	}
	raw, err := os.ReadFile(*inputPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := envelope.Validate(raw); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := stdout.Write(append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
