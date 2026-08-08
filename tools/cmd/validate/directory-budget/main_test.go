package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunReportsViolations(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 7; i++ {
		writeFile(t, dir, filepath.Join("examples", fileName(i, ".tetra")), "fn main() {}\n")
	}

	var stdout, stderr bytes.Buffer
	exitCode := runDirectoryBudget([]string{"--roots", "examples"}, &stdout, &stderr, dir)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), "examples: 7 active files") {
		t.Fatalf("stderr missing violation summary:\n%s", stderr.String())
	}
}

func TestRunWithBaselinePassesKnownViolation(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 7; i++ {
		writeFile(t, dir, filepath.Join("examples", fileName(i, ".tetra")), "fn main() {}\n")
	}
	baselinePath := filepath.Join(dir, "baseline.json")
	writeJSON(t, baselinePath, baselineFile{
		Schema: baselineSchema,
		Limit:  6,
		Allowances: map[string]baselineAllowance{
			"examples": testAllowance(7),
		},
	})

	var stdout, stderr bytes.Buffer
	exitCode := runDirectoryBudget(
		[]string{"--roots", "examples", "--baseline", baselinePath},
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
	if !strings.Contains(stdout.String(), "directory budget OK") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunWritesBaseline(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 7; i++ {
		writeFile(
			t,
			dir,
			filepath.Join("tools", "scriptstest", fileName(i, ".go")),
			"package scriptstest\n",
		)
	}
	baselinePath := filepath.Join(dir, "budget.json")

	var stdout, stderr bytes.Buffer
	exitCode := runDirectoryBudget(
		[]string{"--roots", "tools", "--write-baseline", baselinePath},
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
	loaded, err := readBaseline(baselinePath)
	if err != nil {
		t.Fatalf("readBaseline: %v", err)
	}
	if got := loaded.Allowances["tools/scriptstest"].Count; got != 7 {
		t.Fatalf("tools/scriptstest allowance = %d, want 7", got)
	}
}
