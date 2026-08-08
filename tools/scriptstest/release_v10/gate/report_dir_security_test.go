package gate

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	fixture "tetra_language/tools/scriptstest/release_v10/internal/releasefixture"
)

func TestReleaseV10GateRejectsMissingReportDirArgument(t *testing.T) {
	root := releaseV10MinimalGateRoot(t)

	cmd := exec.Command("bash", "scripts/release/v1_0/gate.sh", "--report-dir")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected missing report-dir argument rejection\n%s", out)
	}
	if !strings.Contains(string(out), "release/v1_0/gate: --report-dir requires a directory") {
		t.Fatalf("missing report-dir argument output missing controlled error:\n%s", out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	for _, forbidden := range []string{
		"bootstrap should not run",
		"tetra should not run",
	} {
		if strings.Contains(string(out), forbidden) {
			t.Fatalf(
				"missing report-dir argument should reject before workflow side effects:\n%s",
				out,
			)
		}
	}
}

func TestReleaseV10GateRejectsNonDirectoryReportPathBeforeSideEffects(t *testing.T) {
	root := releaseV10MinimalGateRoot(t)
	reportDir := filepath.Join(root, "report-file")
	if err := os.WriteFile(reportDir, []byte("not a directory\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	assertReleaseV10RejectsNonDirectoryReportPath(t, root, reportDir)
}

func TestReleaseV10GateRejectsDanglingReportDirSymlinkBeforeSideEffects(t *testing.T) {
	root := releaseV10MinimalGateRoot(t)
	reportDir := filepath.Join(root, "dangling-report-link")
	if err := os.Symlink(filepath.Join(root, "missing-report-target"), reportDir); err != nil {
		t.Fatal(err)
	}

	assertReleaseV10RejectsNonDirectoryReportPath(t, root, reportDir)
}

func TestReleaseV10GateRejectsNonEmptyReportDirBeforeSideEffects(t *testing.T) {
	root := releaseV10MinimalGateRoot(t)
	reportDir := filepath.Join(root, "report")
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(reportDir, "summary.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v1_0/gate.sh", "--report-dir", reportDir)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected non-empty report dir to block gate\n%s", out)
	}
	for _, want := range []string{
		"release/v1_0/gate: refusing to reuse non-empty report directory: " + reportDir,
		"release/v1_0/gate: choose a fresh --report-dir so stale reports cannot be reused",
	} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("non-empty report dir output missing %q:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{
		"bootstrap should not run",
		"tetra should not run",
		"mkdir:",
	} {
		if strings.Contains(string(out), forbidden) {
			t.Fatalf(
				"gate should reject stale report dir before raw shell or workflow side effects:\n%s",
				out,
			)
		}
	}
}

func TestReleaseV10GateAcceptsDashPrefixedFreshReportDirBeforeBootstrapSentinel(t *testing.T) {
	root := releaseV10MinimalGateRoot(t)
	reportDirArg := "-fresh-v10-report"

	cmd := exec.Command("bash", "scripts/release/v1_0/gate.sh", "--report-dir", reportDirArg)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf(
			"minimal fake root should fail at bootstrap/version sentinel after accepting report dir\n%s",
			out,
		)
	}
	if !strings.Contains(
		string(out),
		"release/v1_0/gate: bootstrapping local binaries before v1 version preflight",
	) {
		t.Fatalf(
			"dash-prefixed fresh report dir should reach the bootstrap stage, not fail in path setup:\n%s",
			out,
		)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	reportDir := filepath.Join(root, reportDirArg)
	for _, rel := range []string{"logs", "artifacts"} {
		if _, err := os.Stat(filepath.Join(reportDir, rel)); err != nil {
			t.Fatalf(
				"dash-prefixed report dir should create normalized %s directory: %v\n%s",
				rel,
				err,
				out,
			)
		}
	}
}

func TestReleaseV10GateRejectsSymlinkReportDirBeforeSideEffects(t *testing.T) {
	root := releaseV10MinimalGateRoot(t)
	targetDir := filepath.Join(root, "report-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reportDir := filepath.Join(root, "report-link")
	if err := os.Symlink(targetDir, reportDir); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v1_0/gate.sh", "--report-dir", reportDir)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected symlink report dir rejection\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"release/v1_0/gate: refusing to use symlink report path: "+reportDir,
	) {
		t.Fatalf("symlink report dir output missing controlled error:\n%s", out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	for _, forbidden := range []string{
		"bootstrap should not run",
		"tetra should not run",
	} {
		if strings.Contains(string(out), forbidden) {
			t.Fatalf("symlink report dir should reject before workflow side effects:\n%s", out)
		}
	}
	for _, rel := range []string{"logs", "artifacts"} {
		if _, err := os.Stat(filepath.Join(targetDir, rel)); !os.IsNotExist(err) {
			t.Fatalf(
				"symlink report dir should not write through target %s, stat err = %v\n%s",
				rel,
				err,
				out,
			)
		}
	}
}

func TestReleaseV10GateAcceptsDashPrefixedSecuritySignoff(t *testing.T) {
	root := fixture.GateFakeRepo(t)
	reportDir := filepath.Join(root, "report")
	signoffPath := "-security-review.md"
	if err := os.WriteFile(
		filepath.Join(root, signoffPath),
		[]byte("# Security Review\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v1_0/gate.sh", "--report-dir", reportDir)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH="+filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TETRA_SECURITY_REVIEW_SIGNOFF="+signoffPath,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf(
			"v1.0 gate should accept dash-prefixed security signoff source path: %v\n%s",
			err,
			out,
		)
	}
	if _, err := os.Stat(filepath.Join(reportDir, "artifacts", "security-review.md")); err != nil {
		t.Fatalf(
			"security review artifact was not archived from dash-prefixed source: %v\n%s",
			err,
			out,
		)
	}
	reviewRaw, err := os.ReadFile(filepath.Join(reportDir, "artifacts", "security-review.md"))
	if err != nil {
		t.Fatalf("read archived security review: %v", err)
	}
	hashRaw, err := os.ReadFile(filepath.Join(reportDir, "artifacts", "security-review.md.sha256"))
	if err != nil {
		t.Fatalf("security review detached hash was not archived: %v\n%s", err, out)
	}
	wantHash := fmt.Sprintf("%x  artifacts/security-review.md\n", sha256.Sum256(reviewRaw))
	if string(hashRaw) != wantHash {
		t.Fatalf("security review detached hash = %q, want %q", string(hashRaw), wantHash)
	}
}

func TestReleaseV10GateWritesBlockedSecurityArtifactWhenSignoffMissing(t *testing.T) {
	root := fixture.GateFakeRepo(t)
	reportDir := filepath.Join(root, "report")

	cmd := exec.Command("bash", "scripts/release/v1_0/gate.sh", "--report-dir", reportDir)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH="+filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("v1.0 gate should block when security signoff is missing\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"release/v1_0/gate: missing TETRA_SECURITY_REVIEW_SIGNOFF=<security-review.md>",
	) {
		t.Fatalf("missing signoff output did not explain the blocker:\n%s", out)
	}
	reviewPath := filepath.Join(reportDir, "artifacts", "security-review.md")
	reviewRaw, err := os.ReadFile(reviewPath)
	if err != nil {
		t.Fatalf("blocked security review artifact was not written: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Decision: blocked",
		"Reason: missing TETRA_SECURITY_REVIEW_SIGNOFF for the exact v1.0.0 candidate.",
		"bash scripts/release/v1_0/security-review.sh --write-template <security-review.md>",
	} {
		if !strings.Contains(string(reviewRaw), want) {
			t.Fatalf("blocked security review artifact missing %q:\n%s", want, reviewRaw)
		}
	}
	hashRaw, err := os.ReadFile(filepath.Join(reportDir, "artifacts", "security-review.md.sha256"))
	if err != nil {
		t.Fatalf("blocked security review detached hash was not written: %v\n%s", err, out)
	}
	wantHash := fmt.Sprintf("%x  artifacts/security-review.md\n", sha256.Sum256(reviewRaw))
	if string(hashRaw) != wantHash {
		t.Fatalf("blocked security review detached hash = %q, want %q", string(hashRaw), wantHash)
	}
}

func TestReleaseV10GateRejectsSecuritySignoffPlaceholders(t *testing.T) {
	root := fixture.GateFakeRepo(t)
	reportDir := filepath.Join(root, "report")
	signoffPath := filepath.Join(root, "security-review.md")
	if err := os.WriteFile(
		signoffPath,
		[]byte("# Security Review\n\nDecision: approved\nEvidence: <fill-me>\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v1_0/gate.sh", "--report-dir", reportDir)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH="+filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TETRA_SECURITY_REVIEW_SIGNOFF="+signoffPath,
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("v1.0 gate should reject placeholder security signoff\n%s", out)
	}
	if !strings.Contains(string(out), "handoff/signoff lint found unresolved placeholders") {
		t.Fatalf("placeholder signoff output did not explain lint blocker:\n%s", out)
	}
}

func releaseV10MinimalGateRoot(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	for _, dir := range []string{
		"scripts/dev",
		"scripts/release/v1_0",
		"scripts/release/v1_0/gate",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{
		"scripts/release/v1_0/gate.sh",
		"scripts/release/v1_0/gate/helpers.sh",
		"scripts/release/v1_0/gate/reporting.sh",
		"scripts/release/v1_0/gate/checks.sh",
	} {
		if err := copyFile(
			filepath.Join(repoRoot(t), filepath.FromSlash(rel)),
			filepath.Join(root, filepath.FromSlash(rel)),
			0o755,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(
		root,
		"scripts",
		"dev",
		"bootstrap.sh",
	), []byte(`#!/usr/bin/env bash
set -euo pipefail
echo "bootstrap should not run when report dir is invalid" >&2
exit 2
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tetra"), []byte(`#!/usr/bin/env bash
set -euo pipefail
echo "tetra should not run when report dir is invalid" >&2
exit 2
`), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func assertReleaseV10RejectsNonDirectoryReportPath(t *testing.T, root, reportDir string) {
	t.Helper()

	cmd := exec.Command("bash", "scripts/release/v1_0/gate.sh", "--report-dir", reportDir)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected non-directory report dir to block gate\n%s", out)
	}
	for _, want := range []string{
		"release/v1_0/gate: refusing to use non-directory report path: " + reportDir,
		"release/v1_0/gate: choose a fresh --report-dir directory",
	} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("non-directory report dir output missing %q:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{
		"bootstrap should not run",
		"tetra should not run",
		"mkdir:",
	} {
		if strings.Contains(string(out), forbidden) {
			t.Fatalf(
				"gate should reject invalid report dir before raw shell or workflow side effects:\n%s",
				out,
			)
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
}

func copyFile(src, dst string, mode os.FileMode) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, raw, mode)
}

func assertOutputAvoidsRawPathUtilityErrors(t *testing.T, out []byte) {
	t.Helper()
	for _, forbidden := range []string{
		"unbound variable",
		"mkdir:",
		"dirname:",
		"find:",
		"cp:",
		"cat:",
		"sed:",
	} {
		if strings.Contains(string(out), forbidden) {
			t.Fatalf(
				"output should use controlled path hygiene errors, not raw shell utility failures:\n%s",
				out,
			)
		}
	}
}
