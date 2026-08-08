package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestChangedFromReportsOnlyChangedLongLines(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.name", "Repo Health Test")
	runGit(t, dir, "config", "user.email", "repo-health@example.invalid")
	writeFile(
		t,
		dir,
		filepath.Join("docs", "guide.md"),
		strings.Repeat("legacy", 21)+"\nshort\n",
	)
	runGit(t, dir, "add", "docs/guide.md")
	runGit(t, dir, "commit", "-m", "initial")

	writeFile(
		t,
		dir,
		filepath.Join("docs", "guide.md"),
		strings.Repeat("legacy", 21)+"\n"+strings.Repeat("changed", 16)+"\n",
	)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100", "--changed-from", "HEAD"},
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
	if strings.Contains(stderr.String(), "docs/guide.md:1:") {
		t.Fatalf("legacy long line should not be reported:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "docs/guide.md:2: line is 112 chars, max 100") {
		t.Fatalf("changed long line should be reported:\n%s", stderr.String())
	}
}
