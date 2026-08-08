package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/repohealth"
)

type repoHealthOutputOptions struct {
	Roots             []string
	Format            string
	JSONOutput        string
	MarkdownOutput    string
	TestCountsOutput  string
	ScriptIndexOutput string
}

func writeRepoHealthOutputs(
	cwd string,
	stdout io.Writer,
	report repoHealthReport,
	opts repoHealthOutputOptions,
) error {
	if opts.JSONOutput != "" {
		if err := repohealth.WriteJSONFile(opts.JSONOutput, report); err != nil {
			return err
		}
	}
	if opts.MarkdownOutput != "" {
		if err := writeMarkdownFile(opts.MarkdownOutput, report); err != nil {
			return err
		}
	}
	if opts.TestCountsOutput != "" {
		if err := repohealth.WriteJSONFile(
			opts.TestCountsOutput,
			buildTestCountsReport(report),
		); err != nil {
			return err
		}
	}
	if opts.ScriptIndexOutput != "" {
		scriptIndex, err := buildScriptIndexReport(cwd, reportOptions{
			Roots: opts.Roots,
		})
		if err != nil {
			return err
		}
		if err := repohealth.WriteJSONFile(opts.ScriptIndexOutput, scriptIndex); err != nil {
			return err
		}
	}

	switch opts.Format {
	case "json":
		return writeJSON(stdout, report)
	case "markdown":
		writeMarkdown(stdout, report)
	default:
		writeText(stdout, report)
	}
	return nil
}

func writeText(w io.Writer, report repoHealthReport) {
	fmt.Fprintf(w, "repo health OK: %t\n", report.OK)
	fmt.Fprintf(w, "git head: %s\n", report.GitHead)
	fmt.Fprintf(w, "files scanned: %d\n", report.Summary["files_scanned"])
	fmt.Fprintf(w, "maintained files: %d\n", report.Summary["maintained_files"])
	fmt.Fprintf(w, "unknown files: %d\n", report.Summary["unknown_files"])
	fmt.Fprintf(w, "over-limit maintained lines: %d\n", report.Summary["over_limit_lines"])
	fmt.Fprintf(w, "go functions: %d\n", report.Summary["go_functions"])
	fmt.Fprintf(w, "go test functions: %d\n", report.Summary["go_test_functions"])
	printChangedViolations(w, report.Changed)
}

func writeJSON(w io.Writer, report repoHealthReport) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

func writeMarkdownFile(path string, report repoHealthReport) error {
	var b strings.Builder
	writeMarkdown(&b, report)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func writeMarkdown(w io.Writer, report repoHealthReport) {
	fmt.Fprintln(w, "# Repository Health Report")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- Schema: `%s`\n", report.Schema)
	fmt.Fprintf(w, "- Policy version: `%s`\n", report.PolicyVersion)
	fmt.Fprintf(w, "- Git head: `%s`\n", report.GitHead)
	fmt.Fprintf(w, "- OK: `%t`\n", report.OK)
	fmt.Fprintf(w, "- Files scanned: `%d`\n", report.Summary["files_scanned"])
	fmt.Fprintf(w, "- Maintained files: `%d`\n", report.Summary["maintained_files"])
	fmt.Fprintf(w, "- Unknown files: `%d`\n", report.Summary["unknown_files"])
	fmt.Fprintf(w, "- Over-limit maintained lines: `%d`\n", report.Summary["over_limit_lines"])
	fmt.Fprintf(w, "- Go functions: `%d`\n", report.Summary["go_functions"])
	fmt.Fprintf(w, "- Go test functions: `%d`\n", report.Summary["go_test_functions"])
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Class Summary")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Class | Files | Maintained | Bytes | Lines | Over Limit |")
	fmt.Fprintln(w, "|---|---:|---:|---:|---:|---:|")
	for _, className := range sortedClassNames(report.Classes) {
		row := report.Classes[className]
		fmt.Fprintf(
			w,
			"| `%s` | %d | %d | %d | %d | %d |\n",
			className,
			row.Files,
			row.MaintainedFiles,
			row.Bytes,
			row.PhysicalLines,
			row.OverLimitLines,
		)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Largest Maintained Files")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Path | Class | Lines | Bytes | Over Limit |")
	fmt.Fprintln(w, "|---|---|---:|---:|---:|")
	for _, record := range report.Top["largest_maintained_files"] {
		fmt.Fprintf(
			w,
			"| `%s` | `%s` | %d | %d | %d |\n",
			record.Path,
			record.Class,
			record.Metrics.PhysicalLines,
			record.Metrics.Bytes,
			record.Metrics.OverLimitLines,
		)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Longest Go Functions And Tests")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Path | Name | Lines | Span | Test |")
	fmt.Fprintln(w, "|---|---|---:|---:|---|")
	for _, fn := range report.TopFunctions {
		fmt.Fprintf(
			w,
			"| `%s` | `%s` | %d-%d | %d | `%t` |\n",
			fn.Path,
			fn.Name,
			fn.StartLine,
			fn.EndLine,
			fn.Span,
			fn.IsTest,
		)
	}
	if len(report.Changed) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "## Changed-Content Violations")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "| Path | Kind | Name | Metric | Previous | Current | Limit | Reason |")
		fmt.Fprintln(w, "|---|---|---|---|---:|---:|---:|---|")
		for _, violation := range report.Changed {
			fmt.Fprintf(
				w,
				"| `%s` | `%s` | `%s` | `%s` | %d | %d | %d | %s |\n",
				violation.Path,
				violation.Kind,
				violation.Name,
				violation.Metric,
				violation.Previous,
				violation.Current,
				violation.Limit,
				violation.Reason,
			)
		}
	}
}

func printChangedViolations(w io.Writer, violations []changedViolation) {
	if len(violations) == 0 {
		return
	}
	fmt.Fprintln(w, "changed-content repo health violations:")
	for _, violation := range violations {
		name := ""
		if violation.Name != "" {
			name = " " + violation.Name
		}
		if violation.Previous > 0 {
			fmt.Fprintf(
				w,
				"- %s%s: %s %d -> %d, limit %d (%s)\n",
				violation.Path,
				name,
				violation.Metric,
				violation.Previous,
				violation.Current,
				violation.Limit,
				violation.Reason,
			)
			continue
		}
		fmt.Fprintf(
			w,
			"- %s%s: %s %d, limit %d (%s)\n",
			violation.Path,
			name,
			violation.Metric,
			violation.Current,
			violation.Limit,
			violation.Reason,
		)
	}
}
