package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/internal/repohealth"
)

const (
	reportSchema  = "tetra.repo-health.report.v1"
	policyVersion = "2026-06-19"
)

var defaultExcludeDirs = []string{
	".git",
	".cache",
	".gocache",
	".codegraph",
	".codegraph-tool",
	".orchestrator",
	".tetra_cache",
	".workflow",
	"graphify-out",
	"node_modules",
	"vendor",
}

func main() {
	os.Exit(runRepoHealth(os.Args[1:], os.Stdout, os.Stderr, "."))
}

func runRepoHealth(args []string, stdout, stderr io.Writer, cwd string) int {
	flags := flag.NewFlagSet("validate-repo-health", flag.ContinueOnError)
	flags.SetOutput(stderr)

	rootsFlag := flags.String("roots", ".", "comma-separated roots to scan")
	lineMaxFlag := flags.Int("line-max", 100, "maximum visible characters per maintained line")
	dirLimitFlag := flags.Int("directory-limit", 6, "maintained file budget per directory")
	formatFlag := flags.String("format", "text", "output format: text, markdown, or json")
	jsonOutputFlag := flags.String("json-output", "", "optional JSON report output path")
	markdownOutputFlag := flags.String("markdown-output", "", "optional Markdown report output path")
	testCountsOutputFlag := flags.String(
		"test-counts-output",
		"",
		"optional Go function/test-count JSON output path",
	)
	scriptIndexOutputFlag := flags.String(
		"script-index-output",
		"",
		"optional script/command index JSON output path",
	)
	changedFromFlag := flags.String(
		"changed-from",
		"",
		"optional git ref for changed-content file/function no-regression checks",
	)
	strictFlag := flags.Bool("strict", false, "fail on unknown classifications")

	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *lineMaxFlag < 1 {
		fmt.Fprintln(stderr, "error: --line-max must be positive")
		return 2
	}
	if *dirLimitFlag < 1 {
		fmt.Fprintln(stderr, "error: --directory-limit must be positive")
		return 2
	}
	if *formatFlag != "text" && *formatFlag != "markdown" && *formatFlag != "json" {
		fmt.Fprintln(stderr, "error: --format must be text, markdown, or json")
		return 2
	}

	roots := repohealth.SplitCSV(*rootsFlag)
	report, err := buildRepoHealthReport(cwd, reportOptions{
		Roots:          roots,
		LineMax:        *lineMaxFlag,
		DirectoryLimit: *dirLimitFlag,
		ChangedFrom:    *changedFromFlag,
		Strict:         *strictFlag,
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeRepoHealthOutputs(cwd, stdout, report, repoHealthOutputOptions{
		Roots:             roots,
		Format:            *formatFlag,
		JSONOutput:        *jsonOutputFlag,
		MarkdownOutput:    *markdownOutputFlag,
		TestCountsOutput:  *testCountsOutputFlag,
		ScriptIndexOutput: *scriptIndexOutputFlag,
	}); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if report.OK {
		return 0
	}
	return 1
}

type reportOptions struct {
	Roots          []string
	LineMax        int
	DirectoryLimit int
	ChangedFrom    string
	Strict         bool
}
