package api_diff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseV10APIDiffWorkflowLivesInVersionedReleaseScript(t *testing.T) {
	root := repoRoot(t)
	versionedPath := filepath.Join(root, "scripts", "release", "v1_0", "api-diff.sh")
	assertLegacyFileRemoved(
		t,
		"scripts/release_v1_0_api_diff.sh",
		"scripts/release/v1_0/api-diff.sh directly",
	)
	versionedRaw, err := os.ReadFile(versionedPath)
	if err != nil {
		t.Fatalf("read versioned API diff script: %v", err)
	}
	versionedText := string(versionedRaw)
	for _, want := range []string{
		"Usage: bash scripts/release/v1_0/api-diff.sh",
		`release_artifact="tetra.release.v1_0.api-diff-report.v1alpha1"`,
		"git ls-files 'examples/*.tetra'",
		"go run ./tools/cmd/gen-docs",
		"node scripts/tools/api_diff_report.mjs",
	} {
		if !strings.Contains(versionedText, want) {
			t.Fatalf("scripts/release/v1_0/api-diff.sh missing %q", want)
		}
	}
	assertNoLegacyMention(
		t,
		versionedText,
		"scripts/release_v1_0_api_diff.sh",
		"scripts/release/v1_0/api-diff.sh",
	)
}

func TestReleaseV10APIDiffRejectsMissingReportDirArgument(t *testing.T) {
	root := releaseV10APIDiffFakeRepo(t)

	out, err := runReleaseV10APIDiff(t, root, "--report-dir")
	if err == nil {
		t.Fatalf("expected missing --report-dir argument rejection\n%s", out)
	}
	if !strings.Contains(string(out), "release/v1_0/api-diff: --report-dir requires a directory") {
		t.Fatalf("missing report-dir argument output missing controlled error:\n%s", out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
}

func TestReleaseV10APIDiffRejectsNonDirectoryReportDirBeforeMkdir(t *testing.T) {
	root := releaseV10APIDiffFakeRepo(t)
	regularFile := filepath.Join(root, "report-file")
	if err := os.WriteFile(regularFile, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	danglingSymlink := filepath.Join(root, "dangling-report-link")
	if err := os.Symlink(filepath.Join(root, "missing-report-target"), danglingSymlink); err != nil {
		t.Fatal(err)
	}
	fileTarget := filepath.Join(root, "report-file-target")
	if err := os.WriteFile(fileTarget, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileSymlink := filepath.Join(root, "file-report-link")
	if err := os.Symlink(fileTarget, fileSymlink); err != nil {
		t.Fatal(err)
	}

	for _, reportDir := range []string{regularFile, danglingSymlink, fileSymlink} {
		out, err := runReleaseV10APIDiff(t, root, "--report-dir", reportDir)
		if err == nil {
			t.Fatalf("expected non-directory report dir rejection for %s\n%s", reportDir, out)
		}
		for _, want := range []string{
			"release/v1_0/api-diff: refusing to use non-directory report path: " + reportDir,
			"release/v1_0/api-diff: choose a fresh --report-dir directory",
		} {
			if !strings.Contains(string(out), want) {
				t.Fatalf("non-directory report dir output missing %q:\n%s", want, out)
			}
		}
		assertOutputAvoidsRawPathUtilityErrors(t, out)
	}
}

func TestReleaseV10APIDiffRejectsSymlinkReportDirBeforeWork(t *testing.T) {
	root := releaseV10APIDiffFakeRepo(t)
	targetDir := filepath.Join(root, "report-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reportDir := filepath.Join(root, "report-link")
	if err := os.Symlink(targetDir, reportDir); err != nil {
		t.Fatal(err)
	}

	out, err := runReleaseV10APIDiff(t, root, "--report-dir", reportDir)
	if err == nil {
		t.Fatalf("expected symlink report dir rejection\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"release/v1_0/api-diff: refusing to use symlink report path: "+reportDir,
	) {
		t.Fatalf("symlink report dir output missing controlled error:\n%s", out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	if _, err := os.Stat(filepath.Join(targetDir, "api-docs.md")); !os.IsNotExist(err) {
		t.Fatalf("symlink report dir should block before writing artifacts, stat err = %v", err)
	}
}

func TestReleaseV10APIDiffRejectsNonEmptyReportDirBeforeWork(t *testing.T) {
	root := releaseV10APIDiffFakeRepo(t)
	reportDir := filepath.Join(root, "report")
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(reportDir, "api-diff.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	out, err := runReleaseV10APIDiff(t, root, "--report-dir", reportDir)
	if err == nil {
		t.Fatalf("expected non-empty report dir rejection\n%s", out)
	}
	for _, want := range []string{
		"release/v1_0/api-diff: refusing to reuse non-empty report directory: " + reportDir,
		"release/v1_0/api-diff: choose a fresh --report-dir so stale reports cannot be reused",
	} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("non-empty report dir output missing %q:\n%s", want, out)
		}
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
}

func TestReleaseV10APIDiffRejectsDashPrefixedNonEmptyReportDirBeforeRawFind(t *testing.T) {
	root := releaseV10APIDiffFakeRepo(t)
	reportDirArg := "-stale-api-diff"
	reportDirPath := filepath.Join(root, reportDirArg)
	if err := os.MkdirAll(reportDirPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(reportDirPath, "api-docs.md"),
		[]byte("# stale\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	out, err := runReleaseV10APIDiff(t, root, "--report-dir", reportDirArg)
	if err == nil {
		t.Fatalf("expected dash-prefixed non-empty report dir rejection\n%s", out)
	}
	expectedReportDir := normalizeDashLeadingPathForTest(reportDirArg)
	for _, want := range []string{
		"release/v1_0/api-diff: refusing to reuse non-empty report directory: " + expectedReportDir,
		"release/v1_0/api-diff: choose a fresh --report-dir so stale reports cannot be reused",
	} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("dash-prefixed non-empty report dir output missing %q:\n%s", want, out)
		}
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
}

func TestReleaseV10APIDiffRejectsMissingBaselineBeforeDocsWork(t *testing.T) {
	root := releaseV10APIDiffToolFakeRepo(t)
	reportDir := filepath.Join(root, "report")
	missingBaseline := filepath.Join(root, "docs", "baselines", "missing-api-baseline.json")

	out, err := runReleaseV10APIDiff(
		t,
		root,
		"--report-dir",
		reportDir,
		"--baseline",
		missingBaseline,
	)
	if err == nil {
		t.Fatalf("expected missing baseline rejection\n%s", out)
	}
	for _, want := range []string{
		"release/v1_0/api-diff: missing baseline " + missingBaseline,
		"release/v1_0/api-diff: rerun with --write-baseline to create it",
	} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("missing baseline output missing %q:\n%s", want, out)
		}
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	for _, path := range []string{
		filepath.Join(root, "gen-docs.log"),
		filepath.Join(root, "validate-api-docs.log"),
		filepath.Join(reportDir, "api-docs.md"),
		filepath.Join(reportDir, "api-diff.json"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf(
				"missing baseline should block before docs work/artifact write: %s stat err = %v",
				path,
				err,
			)
		}
	}
}
