package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/internal/repohealth"
)

func main() {
	os.Exit(runDirectoryBudget(os.Args[1:], os.Stdout, os.Stderr, "."))
}

func runDirectoryBudget(args []string, stdout, stderr io.Writer, cwd string) int {
	flags := flag.NewFlagSet("validate-directory-budget", flag.ContinueOnError)
	flags.SetOutput(stderr)
	rootsFlag := flags.String(
		"roots",
		"compiler,cli,tools,lib,examples,docs",
		"comma-separated roots to scan",
	)
	limitFlag := flags.Int("limit", 6, "maximum active source/script files per directory")
	extensionsFlag := flags.String(
		"extensions",
		".go,.tetra,.sh,.mjs,.js,.ts",
		"comma-separated active source/script extensions",
	)
	docsMarkdownFlag := flags.Bool(
		"docs-markdown",
		true,
		"count Markdown files under docs/ as maintained docs",
	)
	excludeDirsFlag := flags.String(
		"exclude-dirs",
		".cache,.tetra_cache,node_modules,generated",
		"comma-separated directory names to skip anywhere",
	)
	excludePathsFlag := flags.String(
		"exclude-paths",
		"docs/assets",
		"comma-separated repo-relative directory paths to skip",
	)
	baselinePath := flags.String(
		"baseline",
		"",
		"optional baseline JSON for ratcheting existing violations",
	)
	writeBaselinePath := flags.String(
		"write-baseline",
		"",
		"write current over-budget directories as a baseline JSON",
	)
	strict := flags.Bool(
		"strict",
		false,
		"ignore baseline allowances and require every directory to satisfy --limit",
	)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *limitFlag < 1 {
		fmt.Fprintln(stderr, "error: --limit must be positive")
		return 2
	}

	cfg := scanConfig{
		Limit:        *limitFlag,
		Roots:        repohealth.SplitCSV(*rootsFlag),
		Extensions:   repohealth.ExtensionSet(repohealth.SplitCSV(*extensionsFlag)),
		DocsMarkdown: *docsMarkdownFlag,
		ExcludeDirs:  repohealth.StringSet(repohealth.SplitCSV(*excludeDirsFlag)),
		ExcludePaths: repohealth.NormalizePaths(repohealth.SplitCSV(*excludePathsFlag)),
	}
	if len(cfg.Roots) == 0 {
		fmt.Fprintln(stderr, "error: --roots must name at least one root")
		return 2
	}
	if len(cfg.Extensions) == 0 && !cfg.DocsMarkdown {
		fmt.Fprintln(stderr, "error: no active extensions configured")
		return 2
	}

	counts, err := scanDirectories(cwd, cfg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if *writeBaselinePath != "" {
		baseline := buildBaseline(cfg, counts)
		if err := writeBaseline(*writeBaselinePath, baseline); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(
			stdout,
			"wrote directory budget baseline: %s (%d allowances)\n",
			*writeBaselinePath,
			len(baseline.Allowances),
		)
		return 0
	}

	var baseline *baselineFile
	if *baselinePath != "" && !*strict {
		loaded, err := readBaseline(*baselinePath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		baseline = &loaded
	}

	violations := findViolations(cfg.Limit, counts, baseline)
	if len(violations) == 0 {
		fmt.Fprintln(stdout, "directory budget OK")
		return 0
	}
	printViolations(stderr, violations, baseline != nil)
	return 1
}
