package entryledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/entryledger/capture"
)

func TestGlobDirectoryRecordsLookupState(t *testing.T) {
	for _, test := range []struct {
		name  string
		setup string
		want  string
	}{
		{"absent", "", "absent"},
		{"empty directory", "directory", "directory"},
		{"regular file", "file", "regular"},
		{"lookup error", "bad parent", "error:"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "parts")
			switch test.setup {
			case "directory":
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			case "file", "bad parent":
				if err := os.WriteFile(dir, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				if test.setup == "bad parent" {
					dir = filepath.Join(dir, "child")
				}
			}
			ledger := filepath.Join(root, "ledger")
			t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
			build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
			if _, err := capture.Glob(filepath.Join(dir, "*.t4")); err != nil {
				t.Fatal(err)
			}
			build.Finish(nil, nil)
			entry := readEntries(t, ledger)[0]
			found := false
			for _, file := range entry.Build.Files {
				if file.Class == "glob-directory" && file.Path == dir {
					found = strings.HasPrefix(file.Lookup, test.want) &&
						file.Digest == Digest([]byte(file.Lookup))
				}
			}
			if !found {
				t.Fatalf("missing %s state: %+v", test.want, entry.Build.Files)
			}
			if test.setup == "bad parent" && !strings.Contains(entry.Reason, "directory lookup failed") {
				t.Fatalf("lookup error was not refused: %s", entry.Reason)
			}
		})
	}
}

func TestGlobDirectoryNamesChangesWithinBuild(t *testing.T) {
	for _, test := range []struct {
		name  string
		first bool
	}{
		{"appeared", false},
		{"disappeared", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			dir, ledger := filepath.Join(root, "parts"), filepath.Join(root, "ledger")
			if test.first {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
			build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
			pattern := filepath.Join(dir, "*.t4")
			build.recordGlobStart(pattern)
			if test.first {
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			build.recordGlob(pattern, nil, nil, true)
			build.Finish(nil, nil)
			entry := readEntries(t, ledger)[0]
			if !entry.Unrecordable || !strings.Contains(entry.Reason, "directory lookup changed") {
				t.Fatalf("changed lookup was not refused: %s", entry.Reason)
			}
		})
	}
}
