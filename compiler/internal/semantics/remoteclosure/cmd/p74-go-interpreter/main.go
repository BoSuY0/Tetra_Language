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
	flags := flag.NewFlagSet("p74-go-interpreter", flag.ContinueOnError)
	root := flags.String("root", "", "repository root for standalone verification")
	fdSetPath := flags.String("sealed-fd-set", "", "inherited sealed descriptor-set control file")
	out := flags.String("out", "", "private result directory")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *out == "" || (*root == "") == (*fdSetPath == "") {
		return fmt.Errorf("P74_FRAMING: provide exactly one of root or sealed-fd-set and one out")
	}
	var stream []byte
	var summary remoteclosure.GoAuthoritySummaryV1
	var err error
	if *root != "" {
		stream, summary, err = remoteclosure.RunGoAuthorityV1(*root)
	} else {
		raw, readErr := os.ReadFile(*fdSetPath)
		if readErr != nil {
			return fmt.Errorf("P74_CAPTURE: read fd-set control: %w", readErr)
		}
		var set remoteclosure.InheritedFDSetV1
		if decodeErr := remoteclosure.DecodeStrictJSONV1(raw, &set); decodeErr != nil {
			return fmt.Errorf("P74_FRAMING: fd-set control: %w", decodeErr)
		}
		stream, summary, err = remoteclosure.RunGoInheritedInterpreterV1(set)
	}
	if err != nil {
		return err
	}
	return remoteclosure.WriteGoAuthorityResultV1(*out, stream, summary)
}
