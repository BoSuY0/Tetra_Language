package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/repohealth"
)

func TestRunPassesShortFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, filepath.Join("docs", "guide.md"), "short line\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stdout.String(), "line length OK") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunReportsLongLine(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, filepath.Join("docs", "guide.md"), strings.Repeat("x", 101)+"\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), "docs/guide.md:1: line is 101 chars, max 100") {
		t.Fatalf("stderr missing diagnostic:\n%s", stderr.String())
	}
}

func TestRunSkipsGeneratedAndCachePaths(t *testing.T) {
	dir := t.TempDir()
	longLine := strings.Repeat("x", 140) + "\n"
	writeFile(t, dir, filepath.Join("docs", "generated", "manifest.json"), longLine)
	writeFile(t, dir, filepath.Join("docs", "baselines", "api.json"), longLine)
	writeFile(t, dir, filepath.Join("docs", "benchmarks", "local_report.json"), longLine)
	writeFile(t, dir, filepath.Join("docs", "plans", "historical-prompt.md"), longLine)
	writeFile(t, dir, filepath.Join("docs", "release", "v0_4", "data", "scope.json"), longLine)
	writeFile(t, dir, filepath.Join(".cache", "generated.md"), longLine)
	writeFile(
		t,
		dir,
		filepath.Join("tools", "cmd", "validate", "line-length", "baseline.json"),
		longLine,
	)
	writeFile(t, dir, filepath.Join("docs", "guide.md"), "short\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--root", ".cache", "--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
}

func TestRunAllowsURLAndChecksumExceptions(t *testing.T) {
	dir := t.TempDir()
	longURL := "see https://example.com/" + strings.Repeat("a", 110) + "\n"
	longHash := "checksum sha256:" + strings.Repeat("a", 64) + strings.Repeat("b", 50) + "\n"
	writeFile(t, dir, filepath.Join("docs", "links.md"), longURL+longHash)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
}

func TestRunAllowsManualIgnoreAndReportsCount(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("x", 110) +
		" // line-length: ignore owner=tools reason=test-fixture expires=2999-01-01\n"
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), "package tools\n"+line)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stdout.String(), "manual ignores: 1") {
		t.Fatalf("stdout missing manual ignore count:\n%s", stdout.String())
	}
}

func TestRunRejectsManualIgnoreWithoutMetadata(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("x", 110) + " // line-length: ignore\n"
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), "package tools\n"+line)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), "manual ignore policy violations") {
		t.Fatalf("stderr missing manual ignore policy header:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "missing owner") ||
		!strings.Contains(stderr.String(), "missing reason") ||
		!strings.Contains(stderr.String(), "missing expires or review") {
		t.Fatalf("stderr missing metadata diagnostics:\n%s", stderr.String())
	}
}

func TestRunRejectsExpiredManualIgnore(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("x", 110) +
		" // line-length: ignore owner=tools reason=test-fixture expires=2000-01-01\n"
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), "package tools\n"+line)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), "expired expires date 2000-01-01") {
		t.Fatalf("stderr missing expired-date diagnostic:\n%s", stderr.String())
	}
}

func TestRunRejectsInvalidManualIgnoreDate(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("x", 110) +
		" // line-length: ignore owner=tools reason=test-fixture expires=soon\n"
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), "package tools\n"+line)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), `invalid expires date "soon"`) {
		t.Fatalf("stderr missing invalid-date diagnostic:\n%s", stderr.String())
	}
}

func TestExplainReportsBaselineExemption(t *testing.T) {
	dir := t.TempDir()
	longLine := strings.Repeat("baseline-debt-", 8)
	writeFile(t, dir, filepath.Join("docs", "guide.md"), longLine+"\n")
	baselinePath := filepath.Join(dir, "baseline.json")
	writeLineBaseline(t, baselinePath, lineBaselineFile{
		Schema: baselineSchema,
		Max:    100,
		Allowances: []baselineAllowance{
			{
				Path:     "docs/guide.md",
				LineHash: repohealth.HashLine(longLine),
				Length:   len(longLine),
				Reason:   "existing debt",
			},
		},
	})

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root", "docs",
			"--max", "100",
			"--baseline", baselinePath,
			"--explain", "docs/guide.md:1",
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	for _, want := range []string{
		"path: docs/guide.md",
		"line: 1",
		"status: baseline-exempt",
		"reason: baseline allowance",
		repohealth.HashLine(longLine),
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestExplainReportsAutomaticURLException(t *testing.T) {
	dir := t.TempDir()
	longURL := "see https://example.com/" + strings.Repeat("a", 110)
	writeFile(t, dir, filepath.Join("docs", "links.md"), longURL+"\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root", "docs",
			"--max", "100",
			"--explain", "docs/links.md:1",
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	for _, want := range []string{
		"status: automatic-exception",
		"reason: url",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestExplainReportsManualIgnorePolicyIssue(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("x", 110) + " // line-length: ignore\n"
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), "package tools\n"+line)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root", "tools",
			"--max", "100",
			"--explain", "tools/fixture.go:2",
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	for _, want := range []string{
		"status: manual-ignore-policy-violation",
		"problem: missing owner",
		"problem: missing reason",
		"problem: missing expires or review",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
}
