package workflows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONTOONAssuranceWorkflowAndReleaseWiring(t *testing.T) {
	root := repoRoot(t)
	workflow := readText(t, filepath.Join(root, ".github", "workflows", "json-toon-assurance.yml"))
	for _, want := range []string{
		"pull_request:",
		"push:",
		"- main",
		"schedule:",
		`cron: "17 2 * * *"`,
		"workflow_dispatch:",
		"json-toon-pr-gate",
		"--profile pr",
		"--profile nightly",
		"if: always()",
		"actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
	} {
		if !strings.Contains(workflow, want) {
			t.Fatalf("JSON/TOON workflow missing %q", want)
		}
	}
	if strings.Contains(workflow, "permissions:\n  contents: write") {
		t.Fatal("JSON/TOON assurance workflow must remain read-only")
	}

	release := readText(t, filepath.Join(root, ".github", "workflows", "release-packages.yml"))
	assurance := strings.Index(release, "--profile release")
	build := strings.Index(release, "Build release archives")
	if assurance < 0 || build < 0 || assurance > build {
		t.Fatal("release assurance must run before archive build/publish")
	}
	if !strings.Contains(release, "json-toon-assurance") ||
		!strings.Contains(release, "if: always()") {
		t.Fatal("release workflow must always upload JSON/TOON assurance artifacts")
	}
}

func TestJSONTOONAssuranceRunnerDefinesRequiredProfilesAndTargets(t *testing.T) {
	root := repoRoot(t)
	runner := readText(t, filepath.Join(root, "scripts", "ci", "json-toon-assurance.sh"))
	for _, want := range []string{
		"pr:2s",
		"nightly:5m",
		"release:30s",
		"FuzzStrictJSONValidate",
		"FuzzParseValueView",
		"FuzzConvertTOONToJSON",
		"FuzzOrderedJSONParser",
		"FuzzAppendStringProducesValidJSON",
		"validate-toon-v33-conformance",
		"--current-git-head",
	} {
		if !strings.Contains(runner, want) {
			t.Fatalf("JSON/TOON assurance runner missing %q", want)
		}
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}
