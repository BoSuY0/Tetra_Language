package entryledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/entryledger/capture"
)

func TestLedgerEnvironmentReadDoesNotStoreValues(t *testing.T) {
	const name = "TETRA_LEDGER_SECRET_TEST"
	const value = "secret-test-value-not-for-ledger-4181"
	dir := t.TempDir()
	path := filepath.Join(dir, "ledger")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", path)
	t.Setenv(name, value)
	build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
	if got := capture.Getenv(name); got != value {
		t.Fatalf("value = %q", got)
	}
	build.Finish(nil, nil)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), value) {
		t.Fatal("environment value leaked into the ledger")
	}
	entries := readEntries(t, path)
	reads := entries[0].Build.EnvironmentReads
	if len(reads) != 1 || reads[0].Name != name ||
		reads[0].Digest != EnvironmentValueDigest(value, true) {
		t.Fatalf("environment reads = %+v", reads)
	}
	if EnvironmentValueDigest("", false) == EnvironmentValueDigest("", true) {
		t.Fatal("unset and empty values have the same digest")
	}
}

func TestLedgerNamesChangingEnvironmentRead(t *testing.T) {
	const name = "TETRA_LEDGER_CHANGING_TEST"
	path := filepath.Join(t.TempDir(), "ledger")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", path)
	t.Setenv(name, "first")
	build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
	_ = capture.Getenv(name)
	if err := os.Setenv(name, "second"); err != nil {
		t.Fatal(err)
	}
	_ = capture.Getenv(name)
	build.Finish(nil, nil)
	entry := readEntries(t, path)[0]
	if !entry.Unrecordable ||
		!strings.Contains(entry.Reason, "environment variable changed during build") {
		t.Fatalf("missing changing-environment reason: %s", entry.Reason)
	}
}
