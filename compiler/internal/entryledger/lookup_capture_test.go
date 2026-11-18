package entryledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/entryledger/capture"
)

func TestLedgerRecordsLookupsAndListings(t *testing.T) {
	dir := t.TempDir()
	ledger, absent := filepath.Join(dir, "ledger"), filepath.Join(dir, "missing.t4")
	pattern := filepath.Join(dir, "parts", "*.t4")
	match := filepath.Join(dir, "parts", "a.t4")
	if err := os.Mkdir(filepath.Dir(match), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(match, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
	capture.Lookup(absent, os.ErrNotExist)
	if _, err := capture.Glob(pattern); err != nil {
		t.Fatal(err)
	}
	build.Finish(nil, nil)
	entries := readEntries(t, ledger)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	var gotAbsent, gotListing bool
	for _, file := range entries[0].Build.Files {
		switch {
		case file.Class == "absent" && file.Path == absent:
			gotAbsent = file.Scope == "captured" && file.Digest == Digest([]byte("absent"))
		case file.Class == "listing" && file.Path == pattern:
			raw, _ := json.Marshal([]string{match})
			gotListing = file.Scope == "captured" && file.Digest == Digest(raw) &&
				len(file.Matches) == 1 && file.Matches[0] == match
		}
	}
	if !gotAbsent || !gotListing {
		t.Fatalf("absent = %v, listing = %v", gotAbsent, gotListing)
	}
}

func TestLedgerNamesChangingLookups(t *testing.T) {
	dir := t.TempDir()
	ledger, path := filepath.Join(dir, "ledger"), filepath.Join(dir, "input")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	build := BeginBuild(path, filepath.Join(dir, "output"), "linux-x64",
		buildapi.BuildOptions{}, false)
	capture.Lookup(path, os.ErrNotExist)
	capture.Lookup(path, nil)
	pattern := filepath.Join(dir, "*.t4")
	if _, err := capture.Glob(pattern); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.t4"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := capture.Glob(pattern); err != nil {
		t.Fatal(err)
	}
	build.Finish(nil, nil)
	entry := readEntries(t, ledger)[0]
	if !entry.Unrecordable || !strings.Contains(entry.Reason, "lookup changed during build") ||
		!strings.Contains(entry.Reason, "directory listing changed during build") {
		t.Fatalf("missing changing-input reasons: %s", entry.Reason)
	}
}
