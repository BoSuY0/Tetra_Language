package check

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"tetra_language/cli/internal/cmd/diagnostic"
	"tetra_language/compiler"
	"tetra_language/internal/compilergate"
)

// Input identifies the entry file and its project, if any.
type Input struct {
	Path      string
	World     compiler.WorldOptions
	InProject bool
}

func Run(
	args []string,
	stdout, stderr io.Writer,
	workDir string,
	resolve func(string) (Input, error),
) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	interfaceOnly := fs.Bool(
		"interface-only",
		false,
		"check interface/API surface without requiring executable output",
	)
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !diagnostic.ValidateMode(stderr, *diagnostics) {
		return 2
	}
	input := ""
	if fs.NArg() > 0 {
		input = fs.Arg(0)
	}
	if fs.NArg() > 1 {
		diagnostic.Validation(stderr, *diagnostics, "check accepts at most one input path")
		return 2
	}
	requestedInput := input
	resolved, err := resolve(input)
	if err != nil {
		diagnostic.Write(stderr, *diagnostics, err)
		return 1
	}
	input = resolved.Path
	if err := File(input, resolved.World, !*interfaceOnly); err != nil {
		diagnostic.Write(stderr, *diagnostics, err)
		return 1
	}
	if workDir != "" && !resolved.InProject {
		if requestedInput == "" {
			input = filepath.Base(input)
		} else {
			input = requestedInput
		}
	}
	fmt.Fprintf(stdout, "Checked: %s\n", input)
	return 0
}

func Prove(input Input) (count int, err error) {
	lease, err := compilergate.Enter(context.Background(), "cli.prove")
	if err != nil {
		return 0, err
	}
	defer lease.Finish(&err)
	world, err := compiler.LoadWorldOpt(input.Path, input.World)
	if err != nil {
		return 0, err
	}
	checked, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{})
	if err != nil {
		return 0, err
	}
	return compiler.ProveModule(checked, world.EntryModule)
}

func File(input string, worldOpt compiler.WorldOptions, requireMain bool) (err error) {
	lease, err := compilergate.Enter(context.Background(), "cli.check")
	if err != nil {
		return err
	}
	defer lease.Finish(&err)
	world, err := compiler.LoadWorldOpt(input, worldOpt)
	if err != nil {
		return err
	}
	_, err = compiler.CheckWorldOpt(world, compiler.CheckOptions{RequireMain: requireMain})
	return err
}
