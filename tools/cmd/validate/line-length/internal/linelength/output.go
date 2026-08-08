package linelength

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func emitLineReport(
	format string,
	strict bool,
	report lineReport,
	hasBaseline bool,
	stdout io.Writer,
	stderr io.Writer,
) int {
	if format == "json" {
		writeJSONReport(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}
	if report.OK {
		fmt.Fprintln(stdout, "line length OK")
		fmt.Fprintf(stdout, "manual ignores: %d\n", report.ManualIgnores)
		return 0
	}
	if len(report.Violations) > 0 {
		printViolations(stderr, report.Violations, hasBaseline && !strict)
	}
	if len(report.ManualIgnoreIssues) > 0 {
		printManualIgnoreIssues(stderr, report.ManualIgnoreIssues)
	}
	fmt.Fprintf(stderr, "manual ignores: %d\n", report.ManualIgnores)
	return 1
}

func writeJSONReport(w io.Writer, report lineReport) {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(report)
}

func printViolations(w io.Writer, violations []lineViolation, usingBaseline bool) {
	if usingBaseline {
		fmt.Fprintln(w, "line length violations above baseline:")
	} else {
		fmt.Fprintln(w, "line length violations:")
	}
	for _, violation := range violations {
		fmt.Fprintf(
			w,
			"- %s:%d: line is %d chars, max %d\n",
			violation.Path,
			violation.Line,
			violation.Length,
			violation.Max,
		)
	}
}

func printManualIgnoreIssues(w io.Writer, issues []manualIgnoreIssue) {
	fmt.Fprintln(w, "manual ignore policy violations:")
	for _, issue := range issues {
		fmt.Fprintf(
			w,
			"- %s:%d: %s\n",
			issue.Path,
			issue.Line,
			strings.Join(issue.Problems, "; "),
		)
	}
}

func printLineExplanation(w io.Writer, explanation lineExplanation) {
	fmt.Fprintln(w, "line length explanation:")
	fmt.Fprintf(w, "path: %s\n", explanation.Path)
	fmt.Fprintf(w, "line: %d\n", explanation.Line)
	fmt.Fprintf(w, "length: %d\n", explanation.Length)
	fmt.Fprintf(w, "max: %d\n", explanation.Max)
	if explanation.LineHash != "" {
		fmt.Fprintf(w, "line_hash: %s\n", explanation.LineHash)
	}
	fmt.Fprintf(w, "status: %s\n", explanation.Status)
	for _, reason := range explanation.Reasons {
		fmt.Fprintf(w, "reason: %s\n", reason)
	}
	for _, problem := range explanation.Problems {
		fmt.Fprintf(w, "problem: %s\n", problem)
	}
}

func printBaselineUpdateDelta(w io.Writer, delta baselineUpdateDelta) {
	fmt.Fprintf(w, "previous allowances: %d\n", delta.PreviousAllowances)
	fmt.Fprintf(w, "candidate allowances: %d\n", delta.CandidateAllowances)
	printBaselineFingerprintChanges(w, "added fingerprints", delta.Added)
	printBaselineFingerprintChanges(w, "removed fingerprints", delta.Removed)
	printBaselineFingerprintChanges(w, "moved fingerprints", delta.Moved)
}

func printBaselineFingerprintChanges(
	w io.Writer,
	title string,
	changes []baselineFingerprintChange,
) {
	if len(changes) == 0 {
		return
	}
	fmt.Fprintf(w, "%s:\n", title)
	for _, change := range changes {
		fmt.Fprintf(
			w,
			"- %s: %d -> %d\n",
			change.Fingerprint,
			change.PreviousCount,
			change.CandidateCount,
		)
		if len(change.PreviousPaths) > 0 {
			fmt.Fprintf(w, "  previous paths: %s\n", strings.Join(change.PreviousPaths, ", "))
		}
		if len(change.CandidatePaths) > 0 {
			fmt.Fprintf(w, "  candidate paths: %s\n", strings.Join(change.CandidatePaths, ", "))
		}
	}
}
