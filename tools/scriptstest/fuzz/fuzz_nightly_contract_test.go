package fuzz

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFuzzNightlyWrapperDocumentsBoundedCommands(t *testing.T) {
	assertLegacyFileRemoved(t, "scripts/fuzz_nightly.sh", "scripts/dev/fuzz-nightly.sh")
	devRaw, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"))
	if err != nil {
		t.Fatalf("read dev fuzz nightly script: %v", err)
	}
	devText := string(devRaw)
	assertNoLegacyMention(t, devText, "scripts/fuzz_nightly.sh", "scripts/dev/fuzz-nightly.sh help")
	if strings.Contains(devText, "bash -c") {
		t.Fatalf("fuzz nightly script must not execute fuzz commands through bash -c")
	}
	for _, want := range []string{
		"--fuzztime",
		"FuzzLexer",
		"FuzzParser",
		"compiler-format",
		"FuzzFormatSourceIdempotent",
		"compiler-lowering",
		"FuzzLoweringPipelineVerifiesIR",
		"compiler-linker-linkcore",
		"FuzzLinkX64ObjectsDoesNotPanic",
		"FuzzHTTPParseRequest",
		"FuzzAppendStringProducesValidJSON",
		"FuzzReadFrameDoesNotPanic",
		"FuzzParseCapsuleDoesNotPanic",
		"property-stress-regressions",
		"crasher_archive_path",
		"unstable-seeds.md",
	} {
		if !strings.Contains(devText, want) {
			t.Fatalf("fuzz nightly script missing %q", want)
		}
	}
}

func TestFuzzNightlyScriptsStayUnderHardCeiling(t *testing.T) {
	root := repoRoot(t)
	paths := []string{filepath.Join(root, "scripts", "dev", "fuzz-nightly.sh")}
	matches, err := filepath.Glob(filepath.Join(root, "scripts", "dev", "fuzz-nightly", "*.sh"))
	if err != nil {
		t.Fatalf("glob fuzz nightly helper scripts: %v", err)
	}
	paths = append(paths, matches...)

	var oversized []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read fuzz nightly script %s: %v", path, err)
		}
		if physicalLineCount(string(raw)) <= 400 {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("relativize fuzz nightly script %s: %v", path, err)
		}
		oversized = append(oversized, filepath.ToSlash(rel))
	}
	if len(oversized) > 0 {
		t.Fatalf("fuzz nightly scripts must stay under 400 lines: %s", strings.Join(oversized, ", "))
	}
}

func physicalLineCount(text string) int {
	if text == "" {
		return 0
	}
	lines := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		lines++
	}
	return lines
}

func TestFuzzNightlyDocsNameWrapperAndCrashers(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), "docs", "testing", "fuzz_property_stress.md"),
	)
	if err != nil {
		t.Fatalf("read fuzz docs: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"bash scripts/dev/fuzz-nightly.sh --out-dir reports/fuzz-nightly",
		"bash scripts/dev/fuzz-nightly.sh --short",
		"FuzzFormatSourceIdempotent",
		"FuzzLoweringPipelineVerifiesIR",
		"<package>/testdata/fuzz/<FuzzName>/",
		"unstable-seeds.md",
		"deterministic regression test",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("fuzz docs missing %q", want)
		}
	}
}
