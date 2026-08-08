package testallharness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func shellScript(lines ...string) []byte {
	return []byte(strings.Join(lines, "\n") + "\n")
}

func FakeRepo(t *testing.T, failFmt bool) string {
	t.Helper()
	root := t.TempDir()
	createFixtureDirs(t, root)
	copyTestAllEntrypoint(t, root)
	writeBaseScripts(t, root)
	writeReleaseFixtureScripts(t, root)
	writeDocsManifest(t, root)

	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(binDir, "go"), fakeGoScript())
	writeExecutable(t, filepath.Join(binDir, "git"), fakeGitScript())

	tetra := fakeTetraScript()
	if failFmt && len(tetra) == 0 {
		t.Fatal("unreachable")
	}
	writeExecutable(t, filepath.Join(root, "tetra"), tetra)
	return root
}

func createFixtureDirs(t *testing.T, root string) {
	t.Helper()
	for _, dir := range []string{
		filepath.Join(root, "scripts"),
		filepath.Join(root, "scripts", "ci"),
		filepath.Join(root, "scripts", "dev"),
		filepath.Join(root, "scripts", "release", "v1_0"),
		filepath.Join(root, "scripts", "release", "post_v0_4"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func copyTestAllEntrypoint(t *testing.T, root string) {
	t.Helper()
	if err := CopyFile(
		filepath.Join(RepoRoot(t), "scripts", "ci", "test-all.sh"),
		filepath.Join(root, "scripts", "ci", "test-all.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	srcDir := filepath.Join(RepoRoot(t), "scripts", "ci", "test-all")
	dstDir := filepath.Join(root, "scripts", "ci", "test-all")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"helpers.sh",
		"reporting.sh",
		"core_checks.sh",
		"blocker_gates.sh",
		"smoke_docs_checks.sh",
		"tooling_checks.sh",
	} {
		if err := CopyFile(filepath.Join(srcDir, name), filepath.Join(dstDir, name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func writeBaseScripts(t *testing.T, root string) {
	t.Helper()
	writeExecutable(
		t,
		filepath.Join(root, "scripts", "dev", "bootstrap.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\ncp ./tetra ./t\n",
	)
	writeExecutable(
		t,
		filepath.Join(root, "scripts", "ci", "test.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n",
	)
}

func writeDocsManifest(t *testing.T, root string) {
	t.Helper()
	generatedDir := filepath.Join(root, "docs", "generated")
	if err := os.MkdirAll(generatedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(generatedDir, "manifest.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
}

func writeExecutable(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}
}
