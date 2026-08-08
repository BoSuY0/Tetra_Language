package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRepoHealthWritesJSONAndMarkdown(t *testing.T) {
	dir := t.TempDir()
	writeRepoHealthFile(t, dir, "compiler/example.go", "package compiler\n")
	writeRepoHealthFile(t, dir, "compiler/example_test.go", "package compiler\n")
	writeRepoHealthFile(t, dir, "docs/guide.md", "# Guide\n")
	writeRepoHealthFile(t, dir, "docs/generated/report.json", "{}\n")

	jsonPath := filepath.Join(dir, "out", "current.json")
	markdownPath := filepath.Join(dir, "out", "current.md")
	testCountsPath := filepath.Join(dir, "out", "test-counts.json")
	var stdout, stderr bytes.Buffer
	exitCode := runRepoHealth(
		[]string{
			"--roots", ".",
			"--json-output", jsonPath,
			"--markdown-output", markdownPath,
			"--test-counts-output", testCountsPath,
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "repo health OK: true") {
		t.Fatalf("stdout = %q", stdout.String())
	}

	var report repoHealthReport
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != reportSchema {
		t.Fatalf("schema = %q", report.Schema)
	}
	if report.Summary["unknown_files"] != 0 {
		t.Fatalf("unknown_files = %d, want 0", report.Summary["unknown_files"])
	}
	md, err := os.ReadFile(markdownPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "# Repository Health Report") {
		t.Fatalf("markdown output missing title:\n%s", md)
	}
	var testCounts testCountsReport
	raw, err = os.ReadFile(testCountsPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &testCounts); err != nil {
		t.Fatal(err)
	}
	if testCounts.Schema != "tetra.repo-health.test-counts.v1" {
		t.Fatalf("test count schema = %q", testCounts.Schema)
	}
}

func TestRunRepoHealthWritesScriptIndex(t *testing.T) {
	dir := t.TempDir()
	writeRepoHealthFile(t, dir, "scripts/ci/test.sh", strings.Join([]string{
		"#!/usr/bin/env bash",
		"set -euo pipefail",
		"usage() { echo usage; }",
		"tmp_file=\"\"",
		"trap 'rm -f \"$tmp_file\"' EXIT",
		"",
	}, "\n"))
	writeRepoHealthFile(t, dir, "scripts/release/post_v0_4/real-gate.sh", strings.Join([]string{
		"#!/usr/bin/env bash",
		"set -euo pipefail",
		"usage() { echo usage; }",
		"",
	}, "\n"))
	writeRepoHealthFile(t, dir, "scripts/release/v0.4.0_0/gate.sh", strings.Join([]string{
		"#!/usr/bin/env bash",
		"set -euo pipefail",
		"# Compatibility-Owner: release",
		"# Compatibility-Reason: downstream automation still calls this stable alias",
		"# Compatibility-Expires: 2026-12-31",
		"# Canonical-Entrypoint: scripts/release/post_v0_4/real-gate.sh",
		"exec bash \"$repo_root/scripts/release/post_v0_4/real-gate.sh\" \"$@\"",
		"",
	}, "\n"))
	writeRepoHealthFile(t, dir, "scripts/release/v0_3_0/security-review.sh", strings.Join([]string{
		"#!/usr/bin/env bash",
		"set -euo pipefail",
		"validate_canonical_gate_artifacts() { echo validate; }",
		"validate_canonical_gate_artifacts",
		"exec bash \"$repo_root/scripts/release/v1_0/security-review.sh\" \"$@\"",
		"",
	}, "\n"))

	indexPath := filepath.Join(dir, "out", "script-index.json")
	var stdout, stderr bytes.Buffer
	exitCode := runRepoHealth(
		[]string{"--roots", "scripts", "--script-index-output", indexPath},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}

	var index scriptIndexReport
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatal(err)
	}
	if index.Schema != "tetra.repo-health.script-index.v1" {
		t.Fatalf("script index schema = %q", index.Schema)
	}
	if index.Summary["script_files"] != 4 || index.Summary["compatibility_wrappers"] != 1 {
		t.Fatalf("summary = %#v", index.Summary)
	}

	ci := scriptIndexEntryByPath(t, index, "scripts/ci/test.sh")
	if ci.Domain != "ci" || ci.Runtime != "bash" || !ci.HasStrictMode ||
		!ci.HasUsage || !ci.HasCleanupTrap {
		t.Fatalf("ci entry = %#v", ci)
	}

	wrapper := scriptIndexEntryByPath(t, index, "scripts/release/v0.4.0_0/gate.sh")
	if !wrapper.CompatibilityWrapper || wrapper.CompatibilityOwner != "release" ||
		wrapper.CompatibilityExpires != "2026-12-31" ||
		wrapper.CanonicalEntrypoint != "scripts/release/post_v0_4/real-gate.sh" {
		t.Fatalf("wrapper entry = %#v", wrapper)
	}

	facade := scriptIndexEntryByPath(t, index, "scripts/release/v0_3_0/security-review.sh")
	if facade.CompatibilityWrapper {
		t.Fatalf("versioned validation facade must not be treated as a wrapper: %#v", facade)
	}
}

func scriptIndexEntryByPath(
	t *testing.T,
	index scriptIndexReport,
	path string,
) scriptIndexEntry {
	t.Helper()
	for _, entry := range index.Scripts {
		if entry.Path == path {
			return entry
		}
	}
	t.Fatalf("missing %s in script index: %#v", path, index.Scripts)
	return scriptIndexEntry{}
}

func TestRunRepoHealthStrictFailsUnknownClass(t *testing.T) {
	dir := t.TempDir()
	writeRepoHealthFile(t, dir, "mystery.weird", "?\n")

	var stdout, stderr bytes.Buffer
	exitCode := runRepoHealth([]string{"--roots", ".", "--strict"}, &stdout, &stderr, dir)
	if exitCode != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "unknown files: 1") {
		t.Fatalf("stdout missing unknown count:\n%s", stdout.String())
	}
}

func TestRunRepoHealthChangedFromRejectsNewOversizedMarkdownFile(t *testing.T) {
	dir := t.TempDir()
	initRepoHealthGitRepo(t, dir)
	writeRepoHealthFile(t, dir, "docs/seed.md", "seed\n")
	commitRepoHealthGitRepo(t, dir)

	writeRepoHealthFile(t, dir, "docs/giant.md", strings.Repeat("line\n", 801))
	runRepoHealthGit(t, dir, "add", ".")

	var stdout, stderr bytes.Buffer
	exitCode := runRepoHealth(
		[]string{"--roots", ".", "--changed-from", "HEAD", "--strict"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"changed-content repo health violations:",
		"docs/giant.md",
		"new file exceeds hard ceiling",
		"801",
		"800",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestRunRepoHealthChangedFromRejectsNewOversizedGoFunction(t *testing.T) {
	dir := t.TempDir()
	initRepoHealthGitRepo(t, dir)
	writeRepoHealthFile(t, dir, "compiler/seed.go", "package compiler\n")
	commitRepoHealthGitRepo(t, dir)

	writeRepoHealthFile(t, dir, "compiler/big.go", oversizedFunctionSource("Big", 99))
	runRepoHealthGit(t, dir, "add", ".")

	var stdout, stderr bytes.Buffer
	exitCode := runRepoHealth(
		[]string{"--roots", ".", "--changed-from", "HEAD", "--strict"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"changed-content repo health violations:",
		"compiler/big.go",
		"function exceeds hard ceiling",
		"Big",
		"101",
		"100",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestRunRepoHealthChangedFromRejectsDirectoryCountIncrease(t *testing.T) {
	dir := t.TempDir()
	initRepoHealthGitRepo(t, dir)
	for i := 0; i < 6; i++ {
		writeRepoHealthFile(t, dir, filepath.Join("docs", "file"+string(rune('a'+i))+".md"), "ok\n")
	}
	commitRepoHealthGitRepo(t, dir)

	writeRepoHealthFile(t, dir, "docs/fileg.md", "ok\n")
	runRepoHealthGit(t, dir, "add", ".")

	var stdout, stderr bytes.Buffer
	exitCode := runRepoHealth(
		[]string{"--roots", ".", "--changed-from", "HEAD", "--directory-limit", "6", "--strict"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"changed-content repo health violations:",
		"docs",
		"directory file count increased above limit",
		"6",
		"7",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
}

func writeRepoHealthFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initRepoHealthGitRepo(t *testing.T, dir string) {
	t.Helper()
	runRepoHealthGit(t, dir, "init")
	runRepoHealthGit(t, dir, "config", "user.email", "repo-health@example.invalid")
	runRepoHealthGit(t, dir, "config", "user.name", "Repo Health")
}

func commitRepoHealthGitRepo(t *testing.T, dir string) {
	t.Helper()
	runRepoHealthGit(t, dir, "add", ".")
	runRepoHealthGit(t, dir, "commit", "-m", "baseline")
}

func runRepoHealthGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}

func oversizedFunctionSource(name string, statements int) string {
	var b strings.Builder
	b.WriteString("package compiler\n\n")
	b.WriteString("func ")
	b.WriteString(name)
	b.WriteString("() {\n")
	for i := 0; i < statements; i++ {
		b.WriteString("\t_ = ")
		b.WriteString("0\n")
	}
	b.WriteString("}\n")
	return b.String()
}
