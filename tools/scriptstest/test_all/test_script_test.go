package testall

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	harness "tetra_language/tools/scriptstest/test_all/internal/testallharness"
)

func TestCanonicalTestScriptHasFrontendFocusedTarget(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := harness.CopyFile(
		filepath.Join(harness.RepoRoot(t), "scripts", "ci", "test.sh"),
		filepath.Join(root, "scripts", "ci", "test.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(`#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  rev-parse)
    exit 0
    ;;
  ls-files)
    exit 0
    ;;
  *)
    echo "unexpected git command: $*" >&2
    exit 9
    ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "gofmt"), []byte(`#!/usr/bin/env bash
set -euo pipefail
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	goLog := filepath.Join(root, "go.log")
	if err := os.WriteFile(filepath.Join(binDir, "go"), []byte(`#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"${TETRA_TEST_GO_LOG:?}"
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/ci/test.sh", "--frontend-focused")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TETRA_TEST_GO_LOG="+goLog,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("frontend-focused target failed: %v\n%s", err, out)
	}
	rawLog, err := os.ReadFile(goLog)
	if err != nil {
		t.Fatalf("read go log: %v", err)
	}
	log := string(rawLog)
	for _, want := range []string{
		("test ./compiler/internal/frontend ./compiler -run " +
			"Lex|Parser|Flow|Diagnostic|Stabilization -count=1"),
		"test ./compiler/internal/backend/wasm32_web -count=1",
	} {
		if !strings.Contains(log, want) {
			t.Fatalf("frontend-focused target missing %q in go calls:\n%s", want, log)
		}
	}
	for _, forbidden := range []string{
		"test ./compiler/...",
		"test ./cli/...",
		"test ./tools/...",
	} {
		if strings.Contains(log, forbidden) {
			t.Fatalf(
				"frontend-focused target should not run canonical full suite command %q; go calls:\n%s",
				forbidden,
				log,
			)
		}
	}
	if !strings.Contains(string(out), "OK") {
		t.Fatalf("frontend-focused target should print OK; output:\n%s", out)
	}
}

func TestTOONFormatCheckCoversExpandedStructuredSurfaces(t *testing.T) {
	root := harness.RepoRoot(t)
	script := filepath.Join(root, "scripts", "ci", "toon-format-check.sh")
	if out, err := exec.Command("bash", "-n", script).CombinedOutput(); err != nil {
		t.Fatalf("bash -n failed: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(script)
	if err != nil {
		t.Fatalf("read toon format check: %v", err)
	}
	text := harness.NormalizeShellContractText(string(raw))
	for _, want := range []string{
		"GOTMPDIR",
		"lsp --stdio-smoke",
		"lsp --stdio --format=toon",
		"smoke --list --target linux-x64 --format=toon",
		"smoke --target linux-x64 --run=false",
		"--report-format=both",
		"gen-manifest",
		"validate-test-all-summary",
		"eco verify",
		"eco seed export",
		"eco needmap",
		"compiler/internal/webrt",
		"OK toon-format-check",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("toon format check missing %q", want)
		}
	}
}

func TestCanonicalTestScriptArtifactFollowsTetraVersion(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := harness.CopyFile(
		filepath.Join(harness.RepoRoot(t), "scripts", "ci", "test.sh"),
		filepath.Join(root, "scripts", "ci", "test.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(`#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  rev-parse)
    exit 0
    ;;
  ls-files)
    exit 0
    ;;
  *)
    echo "unexpected git command: $*" >&2
    exit 9
    ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(binDir, "gofmt"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(binDir, "go"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "tetra"),
		[]byte(
			"#!/usr/bin/env bash\n"+
				"set -euo pipefail\n"+
				"if [[ \"${1:-}\" == version ]]; then echo v0.4.0; exit 0; fi\n"+
				"exit 9\n",
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/ci/test.sh", "--frontend-focused")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("frontend-focused target failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "Artifact: tetra.release.v0_4_0.go-test-suite.v1") {
		t.Fatalf("test.sh artifact should follow ./tetra version; output:\n%s", out)
	}
}

func TestCanonicalTestScriptSkipsDeletedTrackedGoFilesDuringFormatCheck(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := harness.CopyFile(
		filepath.Join(harness.RepoRoot(t), "scripts", "ci", "test.sh"),
		filepath.Join(root, "scripts", "ci", "test.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "existing.go"),
		[]byte("package main\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "untracked.go"),
		[]byte("package main\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(`#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  rev-parse)
    exit 0
    ;;
  ls-files)
    printf 'existing.go\0deleted.go\0untracked.go\0'
    exit 0
    ;;
  *)
    echo "unexpected git command: $*" >&2
    exit 9
    ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	gofmtLog := filepath.Join(root, "gofmt.log")
	if err := os.WriteFile(filepath.Join(binDir, "gofmt"), []byte(`#!/usr/bin/env bash
set -euo pipefail
for path in "$@"; do
  if [[ "$path" == -* ]]; then
    continue
  fi
  printf '%s\n' "$path" >>"${TETRA_TEST_GOFMT_LOG:?}"
  if [[ ! -e "$path" ]]; then
    echo "lstat $path: no such file or directory" >&2
    exit 123
  fi
done
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(binDir, "go"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/ci/test.sh", "--frontend-focused")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TETRA_TEST_GOFMT_LOG="+gofmtLog,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("frontend-focused target should ignore deleted tracked Go files: %v\n%s", err, out)
	}
	rawLog, err := os.ReadFile(gofmtLog)
	if err != nil {
		t.Fatalf("read gofmt log: %v", err)
	}
	log := string(rawLog)
	for _, want := range []string{"existing.go", "untracked.go"} {
		if !strings.Contains(log, want) {
			t.Fatalf("format check did not inspect %s; gofmt log:\n%s", want, log)
		}
	}
	if strings.Contains(log, "deleted.go") {
		t.Fatalf("format check passed deleted tracked file to gofmt; gofmt log:\n%s", log)
	}
}

func TestCanonicalTestScriptUsageDocumentsFrontendFocusedTarget(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(harness.RepoRoot(t), "scripts", "ci", "test.sh"))
	if err != nil {
		t.Fatalf("read ci test script: %v", err)
	}
	text := harness.NormalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/ci/test.sh [--frontend-focused]",
		"--frontend-focused",
		"go test ./compiler/... -count=1",
		"go test ./cli/... -count=1",
		"go test ./tools/... -count=1",
		"go test ./compiler/internal/frontend ./compiler -run",
		"go test ./compiler/internal/backend/wasm32_web",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("scripts/ci/test.sh missing usage/contract text %q", want)
		}
	}
	harness.AssertNoLegacyMention(t, text, "scripts/test.sh", "scripts/ci/test.sh usage")
}
