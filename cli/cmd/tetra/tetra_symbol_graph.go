package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"tetra_language/cli/internal/symbolgraph"
)

func runInspect(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printInspectUsage(stderr)
		return 2
	}
	if isHelpArgs(args) {
		printInspectUsage(stdout)
		return 0
	}
	if args[0] != "symbols" {
		fmt.Fprintf(stderr, "unknown inspect command %q\n", args[0])
		printInspectUsage(stderr)
		return 2
	}
	return runInspectSymbols(args[1:], stdout, stderr)
}

func printInspectUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: tetra inspect symbols [PATH...] [--root PATH] [--format=json]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  symbols  export a deterministic tetra.symbol-graph.v1 JSON document")
}

func runInspectSymbols(args []string, stdout, stderr io.Writer) int {
	root, format, paths, help, err := parseInspectSymbolsArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "inspect symbols: %v\n", err)
		return 2
	}
	if help {
		printInspectUsage(stdout)
		return 0
	}
	if format != "json" {
		fmt.Fprintf(stderr, "inspect symbols: unsupported format %q; want json\n", format)
		return 2
	}
	if root == "" {
		root, err = os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "inspect symbols: current directory: %v\n", err)
			return 1
		}
	}
	if len(paths) == 0 {
		paths = []string{root}
	}
	graph, err := symbolgraph.Build(symbolgraph.Options{Root: root, Paths: paths})
	if err != nil {
		fmt.Fprintf(stderr, "inspect symbols: %v\n", err)
		return 1
	}
	raw, err := symbolgraph.Marshal(graph)
	if err != nil {
		fmt.Fprintf(stderr, "inspect symbols: encode JSON: %v\n", err)
		return 1
	}
	if _, err := stdout.Write(raw); err != nil {
		fmt.Fprintf(stderr, "inspect symbols: write JSON: %v\n", err)
		return 1
	}
	return 0
}

func parseInspectSymbolsArgs(args []string) (root, format string, paths []string, help bool, err error) {
	format = "json"
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			help = true
		case arg == "--root" || arg == "--format":
			if i+1 >= len(args) {
				return "", "", nil, false, fmt.Errorf("%s requires a value", arg)
			}
			i++
			if arg == "--root" {
				root = args[i]
			} else {
				format = args[i]
			}
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
			if root == "" {
				return "", "", nil, false, fmt.Errorf("--root requires a value")
			}
		case strings.HasPrefix(arg, "--format="):
			format = strings.TrimPrefix(arg, "--format=")
		case strings.HasPrefix(arg, "-"):
			return "", "", nil, false, fmt.Errorf("unknown option %q", arg)
		default:
			paths = append(paths, arg)
		}
	}
	return root, format, paths, help, nil
}
