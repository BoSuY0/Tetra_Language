package release_repro

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseV10ReproWorkflowLivesInVersionedReleaseScript(t *testing.T) {
	root := repoRoot(t)
	versionedPath := filepath.Join(root, "scripts", "release", "v1_0", "reproducible-build.sh")
	assertLegacyFileRemoved(
		t,
		"scripts/release_v1_0_repro.sh",
		"scripts/release/v1_0/reproducible-build.sh directly",
	)
	versionedRaw, err := os.ReadFile(versionedPath)
	if err != nil {
		t.Fatalf("read versioned repro script: %v", err)
	}
	versionedText := string(versionedRaw)
	for _, want := range []string{
		"Usage: bash scripts/release/v1_0/reproducible-build.sh",
		`"schema": "tetra.reproducible-build-proof.v1alpha1"`,
		"./tetra build --target",
		"record_artifact_pair()",
	} {
		if !strings.Contains(versionedText, want) {
			t.Fatalf("scripts/release/v1_0/reproducible-build.sh missing %q", want)
		}
	}
	assertNoLegacyMention(
		t,
		versionedText,
		"scripts/release_v1_0_repro.sh",
		"scripts/release/v1_0/reproducible-build.sh",
	)
}

func TestReleaseV10ReproRejectsMissingReportArgument(t *testing.T) {
	root := t.TempDir()
	copyReleaseV10ReproScripts(t, root)

	out, err := runReleaseV10Repro(t, root, "--report")
	if err == nil {
		t.Fatalf("expected missing --report argument rejection\n%s", out)
	}
	if !strings.Contains(string(out), "release/v1_0/reproducible-build: --report requires a path") {
		t.Fatalf("missing report argument output missing controlled error:\n%s", out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
}

func TestReleaseV10ReproRejectsDirectoryReportBeforeBuild(t *testing.T) {
	root := releaseV10ReproOutputPathFakeRepo(t)
	reportPath := filepath.Join(root, "report-dir")
	if err := os.MkdirAll(reportPath, 0o755); err != nil {
		t.Fatal(err)
	}

	out, err := runReleaseV10Repro(t, root, "--report", reportPath)
	if err == nil {
		t.Fatalf("expected directory report path rejection\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"release/v1_0/reproducible-build: refusing to use directory report path: "+reportPath,
	) {
		t.Fatalf("directory report output missing controlled error:\n%s", out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	if _, err := os.Stat(filepath.Join(root, "tetra-build.log")); !os.IsNotExist(err) {
		t.Fatalf("directory report path should block before build, stat err = %v", err)
	}
}

func TestReleaseV10ReproAcceptsDashPrefixedReportPath(t *testing.T) {
	root := releaseV10ReproOutputPathFakeRepo(t)
	reportArg := "-repro.json"

	out, err := runReleaseV10Repro(t, root, "--report", reportArg)
	if err != nil {
		t.Fatalf("dash-prefixed report path should work: %v\n%s", err, out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	if _, err := os.Stat(filepath.Join(root, reportArg)); err != nil {
		t.Fatalf("dash-prefixed report was not written: %v\n%s", err, out)
	}
}

func TestReleaseV10ReproAllowsExistingRegularReportOverwrite(t *testing.T) {
	root := releaseV10ReproOutputPathFakeRepo(t)
	reportPath := filepath.Join(root, "repro.json")
	if err := os.WriteFile(reportPath, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runReleaseV10Repro(t, root, "--report", reportPath)
	if err != nil {
		t.Fatalf("existing regular report should remain overwritable: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "old\n" {
		t.Fatalf("existing report was not overwritten:\n%s", string(raw))
	}
}
