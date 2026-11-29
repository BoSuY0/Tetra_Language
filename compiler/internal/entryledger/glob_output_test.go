package entryledger_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

func TestGlobRecordingDoesNotChangeOutputs(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 build")
	}
	for _, test := range []struct {
		name     string
		parts    bool
		fragment bool
	}{
		{"absent", false, false},
		{"empty directory", true, false},
		{"fragment", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.t4"), filepath.Join(dir, "program")
			if err := os.WriteFile(input, []byte("module main\nfunc main() -> Int:\n    return 17\n"),
				0o600); err != nil {
				t.Fatal(err)
			}
			parts := filepath.Join(dir, "main.parts")
			if test.parts {
				if err := os.Mkdir(parts, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if test.fragment {
				fragment := []byte("module main\nfunc extra() -> Int:\n    return 23\n")
				if err := os.WriteFile(filepath.Join(parts, "extra.t4"), fragment, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			options := compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy}
			t.Setenv("TETRA_TEST_ENTRY_LEDGER", "")
			if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options); err != nil {
				t.Fatal(err)
			}
			beforeStats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			ledger := filepath.Join(dir, "ledger")
			t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
			afterStats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
			if err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			beforeJSON, _ := json.Marshal(beforeStats)
			afterJSON, _ := json.Marshal(afterStats)
			if !bytes.Equal(before, after) || !bytes.Equal(beforeJSON, afterJSON) {
				t.Fatal("recording changed executable or build stats")
			}
			raw, err := os.ReadFile(ledger)
			if err != nil {
				t.Fatal(err)
			}
			var entry entryledger.Entry
			if err := json.Unmarshal(bytes.TrimSpace(raw), &entry); err != nil {
				t.Fatal(err)
			}
			state := "absent"
			if test.parts {
				state = "directory"
			}
			found := false
			for _, file := range entry.Build.Files {
				if file.Class == "glob-directory" && file.Path == parts && file.Lookup == state {
					found = true
				}
			}
			if !found {
				t.Fatalf("glob directory %s was not recorded", state)
			}
		})
	}
}
