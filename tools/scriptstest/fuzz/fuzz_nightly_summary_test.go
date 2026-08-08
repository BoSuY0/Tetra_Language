package fuzz

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type fuzzNightlySummary struct {
	Mode        string `json:"mode"`
	Status      string `json:"status"`
	ExitCode    int    `json:"exit_code"`
	Fuzztime    string `json:"fuzztime"`
	StepCount   int    `json:"step_count"`
	FailedCount int    `json:"failed_count"`
	Artifacts   struct {
		SummaryMD          string `json:"summary_md"`
		SummaryJSON        string `json:"summary_json"`
		LogsDir            string `json:"logs_dir"`
		UnstableSeedLog    string `json:"unstable_seed_log"`
		CrasherArchivePath string `json:"crasher_archive_path"`
	} `json:"artifacts"`
	Steps []struct {
		Name            string `json:"name"`
		Status          string `json:"status"`
		ExitCode        int    `json:"exit_code"`
		DurationSeconds int    `json:"duration_seconds"`
		Command         string `json:"command"`
		Log             string `json:"log"`
	} `json:"steps"`
}

type fuzzNightlyInventory struct {
	SchemaVersion int    `json:"schema_version"`
	Kind          string `json:"kind"`
	ScannedRoots  []struct {
		Root       string `json:"root"`
		Exists     bool   `json:"exists"`
		Targets    int    `json:"targets"`
		Corpus     int    `json:"corpus_files"`
		Crashers   int    `json:"crasher_files"`
		TotalFiles int    `json:"total_files"`
	} `json:"scanned_roots"`
	Counts struct {
		Roots        int `json:"roots"`
		Existing     int `json:"existing_roots"`
		Targets      int `json:"targets"`
		CorpusFiles  int `json:"corpus_files"`
		CrasherFiles int `json:"crasher_files"`
		TotalFiles   int `json:"total_files"`
	} `json:"counts"`
}

func TestFuzzNightlyWritesDeterministicCrasherInventory(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}

	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
printf 'fake go %s\n' "$*" >&2
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	workDir := filepath.Join(dir, "work")
	for _, path := range []string{
		filepath.Join(workDir, "compiler/internal/frontend/testdata/fuzz/FuzzLexer/corpus-a"),
		filepath.Join(workDir, "compiler/internal/frontend/testdata/fuzz/FuzzLexer/crashers"),
		filepath.Join(workDir, "compiler/internal/frontend/testdata/fuzz/FuzzParser/corpus-b"),
		filepath.Join(workDir, "cli/cmd/tetra/testdata/fuzz/FuzzParseCapsuleDoesNotPanic/corpus"),
	} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create fuzz fixture dir %s: %v", path, err)
		}
	}
	fixtures := map[string]string{
		("compiler/internal/frontend/testdata/fuzz/FuzzLexer/corpus-a/" +
			"seed-2"): "go test fuzz v1\n[]byte(\"b\")\n",
		("compiler/internal/frontend/testdata/fuzz/FuzzLexer/crashers/" +
			"crasher-1"): "go test fuzz v1\n[]byte(\"boom\")\n",
		("compiler/internal/frontend/testdata/fuzz/FuzzParser/corpus-b/" +
			"seed-1"): "go test fuzz v1\n[]byte(\"parse\")\n",
		("cli/cmd/tetra/testdata/fuzz/FuzzParseCapsuleDoesNotPanic/corpus/" +
			"seed-1"): "go test fuzz v1\n[]byte(\"capsule\")\n",
		("cli/cmd/tetra/testdata/fuzz/FuzzParseCapsuleDoesNotPanic/corpus/" +
			"not-counted.tmp~"): "scratch\n",
		("cli/cmd/tetra/testdata/fuzz/FuzzParseCapsuleDoesNotPanic/corpus/" +
			".not-counted-hidden"): "scratch\n",
		("compiler/internal/frontend/testdata/fuzz/FuzzLexer/crashers/" +
			".not-counted-hidden-crash"): "scratch\n",
		("compiler/internal/frontend/testdata/fuzz/FuzzLexer/crashers/not-" +
			"counted-crash.tmp~"): "scratch\n",
	}
	for rel, contents := range fixtures {
		path := filepath.Join(workDir, filepath.FromSlash(rel))
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", rel, err)
		}
	}

	outDir := filepath.Join(dir, "out")
	cmd := exec.Command(
		"bash",
		filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
		"--short",
		"--out-dir",
		outDir,
	)
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fuzz nightly failed: %v\n%s", err, out)
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "crasher-inventory.json"))
	if err != nil {
		t.Fatalf("read crasher-inventory.json: %v\noutput:\n%s", err, out)
	}
	var inventory fuzzNightlyInventory
	if err := json.Unmarshal(raw, &inventory); err != nil {
		t.Fatalf("unmarshal crasher-inventory.json: %v\n%s", err, raw)
	}
	if inventory.SchemaVersion != 1 || inventory.Kind != "go-testdata-fuzz-inventory" {
		t.Fatalf("unexpected inventory identity: %+v", inventory)
	}
	if len(inventory.ScannedRoots) != 8 || inventory.Counts.Roots != 8 ||
		inventory.Counts.Existing != 2 {
		t.Fatalf(
			"unexpected root counts: counts=%+v roots=%+v",
			inventory.Counts,
			inventory.ScannedRoots,
		)
	}
	if inventory.Counts.Targets != 3 || inventory.Counts.CorpusFiles != 3 ||
		inventory.Counts.CrasherFiles != 1 ||
		inventory.Counts.TotalFiles != 4 {
		t.Fatalf("unexpected inventory totals: %+v", inventory.Counts)
	}
	wantRoots := []string{
		"cli/cmd/tetra/testdata/fuzz",
		"compiler/internal/frontend/testdata/fuzz",
		"compiler/internal/httprt/testdata/fuzz",
		"compiler/internal/jsonrt/testdata/fuzz",
		"compiler/internal/linker/linkcore/testdata/fuzz",
		"compiler/internal/pgrt/testdata/fuzz",
		"compiler/tests/fuzz/testdata/fuzz",
		"tools/cmd/validate-manifest/testdata/fuzz",
	}
	for i, want := range wantRoots {
		if inventory.ScannedRoots[i].Root != want {
			t.Fatalf("root order[%d] = %q want %q", i, inventory.ScannedRoots[i].Root, want)
		}
	}
	again, err := os.ReadFile(filepath.Join(outDir, "crasher-inventory.json"))
	if err != nil {
		t.Fatalf("read crasher-inventory.json again: %v", err)
	}
	if string(raw) != string(again) || !strings.Contains(string(raw), `"crasher_files": 1`) {
		t.Fatalf("inventory should be stable and include crasher count:\n%s", raw)
	}
}

func TestFuzzNightlyWritesMachineReadableSummary(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}

	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
printf 'fake go %s\n' "$*" >&2
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	outDir := filepath.Join(dir, "out")
	cmd := exec.Command(
		"bash",
		filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
		"--short",
		"--out-dir",
		outDir,
	)
	cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fuzz nightly failed: %v\n%s", err, out)
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "summary.json"))
	if err != nil {
		t.Fatalf("read summary.json: %v\noutput:\n%s", err, out)
	}
	var summary fuzzNightlySummary
	if err := json.Unmarshal(raw, &summary); err != nil {
		t.Fatalf("unmarshal summary.json: %v\n%s", err, raw)
	}
	if summary.Mode != "short" || summary.Status != "pass" || summary.ExitCode != 0 ||
		summary.Fuzztime != "2s" {
		t.Fatalf("unexpected top-level summary fields: %+v", summary)
	}
	if summary.StepCount != 11 || summary.FailedCount != 0 ||
		len(summary.Steps) != summary.StepCount {
		t.Fatalf(
			"unexpected summary counts: step_count=%d failed_count=%d len=%d",
			summary.StepCount,
			summary.FailedCount,
			len(summary.Steps),
		)
	}
	if summary.Artifacts.SummaryMD != filepath.Join(outDir, "summary.md") ||
		summary.Artifacts.SummaryJSON != filepath.Join(outDir, "summary.json") ||
		summary.Artifacts.LogsDir != filepath.Join(outDir, "logs") ||
		summary.Artifacts.UnstableSeedLog != filepath.Join(outDir, "unstable-seeds.md") ||
		summary.Artifacts.CrasherArchivePath != "<package>/testdata/fuzz/<FuzzName>/" {
		t.Fatalf("unexpected artifact paths: %+v", summary.Artifacts)
	}
	for _, step := range summary.Steps {
		if step.Status != "pass" || step.ExitCode != 0 {
			t.Fatalf("unexpected step status: %+v", step)
		}
		if step.Name == "" || step.Command == "" || !strings.HasPrefix(step.Log, "logs/") {
			t.Fatalf("step missing stable metadata: %+v", step)
		}
		if step.DurationSeconds < 0 {
			t.Fatalf("step has negative duration: %+v", step)
		}
	}
}

func TestFuzzNightlySummaryEscapesControlCharacters(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}

	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
printf 'fake go %s\n' "$*" >&2
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	fuzztime := "2s"
	outDir := filepath.Join(dir, "out\twith\rcontrol\x01")
	cmd := exec.Command(
		"bash",
		filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
		"--fuzztime",
		fuzztime,
		"--out-dir",
		outDir,
	)
	cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fuzz nightly failed: %v\n%s", err, out)
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "summary.json"))
	if err != nil {
		t.Fatalf("read summary.json: %v\noutput:\n%s", err, out)
	}
	var summary fuzzNightlySummary
	if err := json.Unmarshal(raw, &summary); err != nil {
		t.Fatalf(
			"summary.json with tab/CR paths and strings must remain valid JSON: %v\n%s",
			err,
			raw,
		)
	}
	if summary.Fuzztime != fuzztime {
		t.Fatalf("fuzztime did not round-trip: got %q want %q", summary.Fuzztime, fuzztime)
	}
	if summary.Artifacts.SummaryJSON != filepath.Join(outDir, "summary.json") {
		t.Fatalf(
			"summary_json path did not round-trip control characters: got %q want %q",
			summary.Artifacts.SummaryJSON,
			filepath.Join(outDir, "summary.json"),
		)
	}
	if len(summary.Steps) != summary.StepCount {
		t.Fatalf(
			"unexpected summary step count: step_count=%d len=%d",
			summary.StepCount,
			len(summary.Steps),
		)
	}
}

func TestFuzzNightlyFailureSummaryRecordsExitCodes(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}

	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  *FuzzParser*) exit 23 ;;
esac
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	outDir := filepath.Join(dir, "out")
	cmd := exec.Command(
		"bash",
		filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
		"--short",
		"--out-dir",
		outDir,
	)
	cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected failing fuzz nightly run\n%s", out)
	}

	raw, readErr := os.ReadFile(filepath.Join(outDir, "summary.json"))
	if readErr != nil {
		t.Fatalf("read failure summary.json: %v\noutput:\n%s", readErr, out)
	}
	var summary fuzzNightlySummary
	if unmarshalErr := json.Unmarshal(raw, &summary); unmarshalErr != nil {
		t.Fatalf("unmarshal failure summary.json: %v\n%s", unmarshalErr, raw)
	}
	if summary.Status != "fail" || summary.ExitCode != 1 || summary.FailedCount != 1 {
		t.Fatalf("unexpected failure summary: %+v", summary)
	}
	var sawParser bool
	var sawLaterStep bool
	for _, step := range summary.Steps {
		if step.Name == "compiler-frontend-parser" {
			sawParser = true
			if step.Status != "fail" || step.ExitCode != 23 {
				t.Fatalf("parser failure step = %+v", step)
			}
		}
		if step.Name == "property-stress-regressions" && step.Status == "pass" &&
			step.ExitCode == 0 {
			sawLaterStep = true
		}
	}
	if !sawParser || !sawLaterStep {
		t.Fatalf("failure summary did not record failing and later steps: %+v", summary.Steps)
	}
}
