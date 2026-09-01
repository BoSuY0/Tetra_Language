package main

import (
	"flag"
	"fmt"
	"os"

	"tetra_language/compiler/internal/semantics/remoteclosure"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	if len(arguments) == 0 || arguments[0] != "verify" {
		return fmt.Errorf("usage: p74-authority verify --go-only --root ROOT --out DIR")
	}
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	goOnly := flags.Bool("go-only", false, "run only the Go interpreter")
	root := flags.String("root", "", "captured repository root")
	out := flags.String("out", "", "private result directory")
	manifest := flags.String("manifest", "", "causal manifest path for dual verification")
	fixtures := flags.String("fixtures", remoteclosure.FixtureDocumentPathV1, "fixture contract path")
	if err := flags.Parse(arguments[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || *root == "" || *out == "" {
		return fmt.Errorf("P74_FRAMING: exact root and out arguments are required")
	}
	if *fixtures != remoteclosure.FixtureDocumentPathV1 {
		return fmt.Errorf("P74_FRAMING: fixture path is not canonical")
	}
	if !*goOnly {
		return fmt.Errorf("P74_RECEIVER_JOIN: dual verification is not active; manifest=%q", *manifest)
	}
	if *manifest != "" {
		return fmt.Errorf("P74_FRAMING: go-only verification does not accept a manifest")
	}
	stream, summary, err := remoteclosure.RunGoAuthorityV1(*root)
	if err != nil {
		return err
	}
	return remoteclosure.WriteGoAuthorityResultV1(*out, stream, summary)
}
