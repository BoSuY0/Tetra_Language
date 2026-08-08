package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	harness "tetra_language/tools/scriptstest/test_all/internal/testallharness"
)

func TestTestAllRejectsMalformedReportDirFlag(t *testing.T) {
	root := harness.FakeRepo(t, false)
	out, err := harness.Run(t, root, nil, "--report-dir")
	if err == nil {
		t.Fatalf("expected malformed --report-dir failure\n%s", out)
	}
	if !strings.Contains(string(out), "--report-dir requires a directory") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestTestAllRejectsExistingReportArtifacts(t *testing.T) {
	root := harness.FakeRepo(t, false)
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
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err == nil {
		t.Fatalf("expected stale report-dir rejection\n%s", out)
	}
	if !strings.Contains(string(out), "refusing to reuse non-empty report directory") {
		t.Fatalf("unexpected stale report-dir output:\n%s", out)
	}
}

func assertTestAllRejectsNonDirectoryReportPath(t *testing.T, root, reportPath, label string) {
	t.Helper()
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportPath)
	if err == nil {
		t.Fatalf("expected %s report path rejection\n%s", label, out)
	}
	harness.AssertExitCode(t, err, 2, string(out))
	output := string(out)
	if !strings.Contains(output, "refusing to use non-directory report path: "+reportPath) {
		t.Fatalf("unexpected %s report path output:\n%s", label, out)
	}
	if !strings.Contains(output, "choose a fresh --report-dir directory") {
		t.Fatalf("%s report path output missing remediation:\n%s", label, out)
	}
	if strings.Contains(output, "mkdir:") {
		t.Fatalf("%s report path should fail before mkdir:\n%s", label, out)
	}
}

func TestTestAllRejectsExistingReportPathFile(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportPath := filepath.Join(root, "report-file")
	if err := os.WriteFile(reportPath, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertTestAllRejectsNonDirectoryReportPath(t, root, reportPath, "regular-file")
}

func TestTestAllRejectsDanglingReportDirSymlink(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportPath := filepath.Join(root, "report-link")
	if err := os.Symlink(filepath.Join(root, "missing-report-target"), reportPath); err != nil {
		t.Fatalf("create dangling report-dir symlink: %v", err)
	}
	assertTestAllRejectsSymlinkReportPath(t, root, reportPath, "dangling symlink")
}

func TestTestAllRejectsReportDirSymlinkToFile(t *testing.T) {
	root := harness.FakeRepo(t, false)
	targetPath := filepath.Join(root, "report-file-target")
	if err := os.WriteFile(targetPath, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(root, "report-link")
	if err := os.Symlink(targetPath, reportPath); err != nil {
		t.Fatalf("create report-dir symlink to file: %v", err)
	}
	assertTestAllRejectsSymlinkReportPath(t, root, reportPath, "file symlink")
}

func assertTestAllRejectsSymlinkReportPath(t *testing.T, root, reportPath, label string) {
	t.Helper()
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportPath)
	if err == nil {
		t.Fatalf("expected %s report path rejection\n%s", label, out)
	}
	harness.AssertExitCode(t, err, 2, string(out))
	output := string(out)
	if !strings.Contains(output, "refusing to use symlink report directory: "+reportPath) {
		t.Fatalf("unexpected %s report path output:\n%s", label, out)
	}
	if !strings.Contains(output, "choose a real fresh --report-dir") {
		t.Fatalf("%s report path output missing remediation:\n%s", label, out)
	}
	harness.AssertOutputAvoidsRawPathUtilityErrors(t, out)
}

func TestTestAllRejectsSymlinkToExistingReportArtifacts(t *testing.T) {
	root := harness.FakeRepo(t, false)
	targetDir := filepath.Join(root, "stale-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(targetDir, "summary.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	reportDir := filepath.Join(root, "report-link")
	if err := os.Symlink(targetDir, reportDir); err != nil {
		t.Fatalf("create report-dir symlink: %v", err)
	}
	goLog := filepath.Join(root, "go.log")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_GO_LOG=" + goLog},
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected stale symlinked report-dir rejection\n%s", out)
	}
	harness.AssertExitCode(t, err, 2, string(out))
	if !strings.Contains(string(out), "refusing to reuse non-empty report directory") {
		t.Fatalf("unexpected stale symlinked report-dir output:\n%s", out)
	}
	if _, err := os.Stat(goLog); err == nil {
		t.Fatalf("fake go ran for stale symlinked report-dir\noutput:\n%s", out)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat fake go marker: %v", err)
	}
}

func TestTestAllAllowsExistingEmptyReportDir(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick with empty report-dir failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "pass" {
		t.Fatalf("summary status = %q", summary.Status)
	}
}

func TestTestAllAllowsDashPrefixedFreshReportDir(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := "-fresh-report"
	goLog := filepath.Join(root, "go.log")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_GO_LOG=" + goLog},
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick with dash-prefixed fresh report-dir failed: %v\n%s", err, out)
	}
	harness.AssertOutputAvoidsRawPathUtilityErrors(t, out)
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "pass" {
		t.Fatalf("summary status = %q", summary.Status)
	}
	if _, err := os.Stat(filepath.Join(root, reportDir, "summary.json")); err != nil {
		t.Fatalf("expected summary.json in dash-prefixed report-dir: %v", err)
	}
	if _, err := os.Stat(goLog); err != nil {
		t.Fatalf("expected fake go to run for fresh report-dir: %v", err)
	}
}

func TestTestAllRejectsSymlinkToEmptyReportDirBeforeExecution(t *testing.T) {
	root := harness.FakeRepo(t, false)
	targetDir := filepath.Join(root, "empty-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reportDir := filepath.Join(root, "report-link")
	if err := os.Symlink(targetDir, reportDir); err != nil {
		t.Fatalf("create report-dir symlink: %v", err)
	}
	goLog := filepath.Join(root, "go.log")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_GO_LOG=" + goLog},
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected symlink report-dir rejection\n%s", out)
	}
	harness.AssertExitCode(t, err, 2, string(out))
	output := string(out)
	if !strings.Contains(output, "refusing to use symlink report directory: "+reportDir) {
		t.Fatalf("unexpected symlink report-dir output:\n%s", out)
	}
	if !strings.Contains(output, "choose a real fresh --report-dir") {
		t.Fatalf("symlink report-dir output missing remediation:\n%s", out)
	}
	harness.AssertOutputAvoidsRawPathUtilityErrors(t, out)
	if _, err := os.Stat(goLog); err == nil {
		t.Fatalf("fake go ran for symlink report-dir\noutput:\n%s", out)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat fake go marker: %v", err)
	}
}

func TestTestAllRejectsDashPrefixedExistingReportArtifacts(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := "-stale-report"
	if err := os.MkdirAll(filepath.Join(root, reportDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, reportDir, "summary.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err == nil {
		t.Fatalf("expected dash-prefixed stale report-dir rejection\n%s", out)
	}
	harness.AssertExitCode(t, err, 2, string(out))
	if !strings.Contains(string(out), "refusing to reuse non-empty report directory: "+reportDir) {
		t.Fatalf("unexpected dash-prefixed stale report-dir output:\n%s", out)
	}
	if strings.Contains(string(out), "find:") {
		t.Fatalf("dash-prefixed report-dir should not be parsed as a find option:\n%s", out)
	}
}

func TestTestAllRejectsDashPrefixedSymlinkToExistingReportArtifacts(t *testing.T) {
	root := harness.FakeRepo(t, false)
	targetDir := filepath.Join(root, "stale-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(targetDir, "summary.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	reportDir := "-stale-report-link"
	if err := os.Symlink(targetDir, filepath.Join(root, reportDir)); err != nil {
		t.Fatalf("create dash-prefixed report-dir symlink: %v", err)
	}
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err == nil {
		t.Fatalf("expected dash-prefixed stale symlink report-dir rejection\n%s", out)
	}
	harness.AssertExitCode(t, err, 2, string(out))
	if !strings.Contains(string(out), "refusing to reuse non-empty report directory: "+reportDir) {
		t.Fatalf("unexpected dash-prefixed stale symlink report-dir output:\n%s", out)
	}
	if strings.Contains(string(out), "find:") {
		t.Fatalf("dash-prefixed symlink report-dir should not be parsed as a find option:\n%s", out)
	}
}

func TestTestAllRunsFromNestedWorkingDirectory(t *testing.T) {
	root := harness.FakeRepo(t, false)
	nested := filepath.Join(root, "sub", "dir")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := harness.RunFromWorkingDir(
		t,
		root,
		nested,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		filepath.Join(root, "report"),
	)
	if err != nil {
		t.Fatalf("test_all run from nested dir failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "pass" {
		t.Fatalf("summary status = %q", summary.Status)
	}
}
