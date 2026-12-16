//go:build linux && amd64

package testall

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func nativeBridgeInputs(t *testing.T, scenario string) string {
	t.Helper()
	var fixture struct {
		Targets json.RawMessage     `json:"targets"`
		Suites  map[string][]string `json:"suites"`
	}
	path := filepath.Join(repoRoot(t), "tools/scriptstest/test_all/testdata/native-v3-fixture.json")
	nestedBridgeRead(t, path, &fixture)
	dir := t.TempDir()
	captureFixtureWrite(t, filepath.Join(dir, "targets.json"), fixture.Targets, 0o600)
	for _, arch := range []string{"x86", "x64", "x32"} {
		for _, suite := range []string{"abi", "atomic", "fuzz"} {
			name := arch + "-" + suite + ".json"
			names := fixture.Suites[name]
			if len(names) == 0 {
				t.Fatalf("missing semantic fixture %s", name)
			}
			if scenario == "validator fail" && name == "x64-fuzz.json" {
				names[0] = "fixture does not satisfy the actual required case name"
			}
			failed := 0
			results := make([]map[string]any, len(names))
			for i, leaf := range names {
				results[i] = map[string]any{"name": leaf, "filename": "suite",
					"function_name": "__tetra_test_case", "index": i, "exit_code": 0, "passed": true}
				if scenario == "report fail" && name == "x64-fuzz.json" && i == 0 {
					results[i]["passed"], results[i]["exit_code"], failed = false, 1, 1
				}
			}
			report := map[string]any{"target": "linux-" + arch, "total": len(names),
				"passed": len(names) - failed, "failed": failed,
				"files": []map[string]string{{"filename": "suite"}}, "results": results}
			captureFixtureWrite(t, filepath.Join(dir, name), nestedFixtureJSON(t, report), 0o600)
		}
	}
	return dir
}

func checkNativeBridgeValidation(
	t *testing.T, report, argvLog, fixture string, exit int, changed bool,
) {
	t.Helper()
	var receipt struct {
		Schema  string   `json:"schema"`
		Argv    []string `json:"argv"`
		Exit    *int     `json:"exit_code"`
		Mode    string   `json:"validator_mode"`
		Entries []struct {
			Path     string `json:"path"`
			SHA      string `json:"sha256"`
			Snapshot string `json:"snapshot_path"`
		} `json:"payloads"`
	}
	path := filepath.Join(report, "shadow-capture", "nested-native-validation.json")
	nestedBridgeRead(t, path, &receipt)
	gotArgv := strings.Split(strings.TrimSuffix(string(captureFixtureRead(t, argvLog)), "\n"), "\n")
	if !slices.Equal(gotArgv, receipt.Argv) || len(gotArgv) != 14 ||
		slices.Contains(gotArgv, "--pending") ||
		receipt.Schema != "tetra.test-all.native-validation.v1" || receipt.Mode != "suites-only" ||
		receipt.Exit == nil || *receipt.Exit != exit || len(receipt.Entries) != 10 {
		t.Fatalf("native validator was not launched exactly once with the bound argv: %+v", receipt)
	}
	for _, entry := range receipt.Entries {
		name := filepath.Base(entry.Path)
		orig := captureFixtureRead(t, filepath.Join(fixture, name))
		final := captureFixtureRead(t, filepath.Join(report, entry.Path))
		finalMatches := nestedBridgeDigest(final) == entry.SHA
		if !strings.HasPrefix(entry.Snapshot, "/proc/") || nestedBridgeDigest(orig) != entry.SHA ||
			finalMatches == (changed && name == "x32-fuzz.json") {
			t.Fatalf("native payload did not bind the original bytes: %+v", entry)
		}
	}
}

func checkNativeValidatorNotStarted(t *testing.T, argvLog, report string) {
	t.Helper()
	for _, path := range []string{argvLog,
		filepath.Join(report, "shadow-capture", "nested-native-validation.json")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpectedly started or recorded validation: %s: %v", path, err)
		}
	}
}
