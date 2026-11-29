package entryledger_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

func TestBuildWrappersCaptureWorldSources(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "ledger")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	files := map[string]string{
		"app/main.t4": "module app.main\nimport engine.math as math\n" +
			"func main() -> Int:\n    return math.add_two(1)\n",
		"engine/math.tetra": "module engine.math\n",
		"engine/math.parts/extra.tetra": "module engine.math\n" +
			"func add_two(x: Int) -> Int:\n    return x + 2\n",
	}
	for name, source := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	input := filepath.Join(dir, "app/main.t4")
	if err := compiler.BuildFile(input, filepath.Join(dir, "out"), "linux-x64"); err != nil {
		t.Fatal(err)
	}
	entries := readLedgerEntries(t, ledger)
	if len(entries) != 1 || entries[0].Entry != "BuildFileWithStatsOpt" {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Entry)
		}
		t.Fatalf("wrapper entries = %v", names)
	}
	entry := entries[0]
	if !entry.Unrecordable || entry.Reason == "" {
		t.Fatal("incomplete closure must be unrecordable")
	}
	seen := make(map[string]entryledger.InputFile)
	var absent, listing bool
	for _, file := range entry.Build.Files {
		switch {
		case file.Class == "captured":
			seen[file.Path] = file
		case file.Class == "absent" && file.Path == filepath.Join(dir, "engine/math.t4"):
			absent = true
		case file.Class == "listing" &&
			file.Path == filepath.Join(dir, "engine/math.parts/*.tetra"):
			listing = len(file.Matches) == 1 &&
				file.Matches[0] == filepath.Join(dir, "engine/math.parts/extra.tetra")
		}
	}
	if !absent || !listing {
		t.Fatalf("absent lookup = %v, fragment listing = %v", absent, listing)
	}
	for name, source := range files {
		path := filepath.Join(dir, name)
		got := seen[path]
		if got.Class != "captured" || string(got.Bytes) != source ||
			got.Digest != entryledger.Digest([]byte(source)) {
			t.Fatalf("captured %s = %+v", name, got)
		}
	}
}

func TestWarmBuildCapturesCacheObject(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.t4"), filepath.Join(dir, "program")
	ledger := filepath.Join(dir, "ledger")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", "")
	if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	if err := os.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt)
	if err != nil || len(stats.CacheHits) == 0 {
		t.Fatalf("warm build did not use its cache: stats=%v, error=%v", stats, err)
	}
	entries := readLedgerEntries(t, ledger)
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want one", len(entries))
	}
	for _, file := range entries[0].Build.Files {
		if strings.Contains(filepath.ToSlash(file.Path), "/.tetra_cache/") {
			if file.Class != "captured" || len(file.Bytes) == 0 ||
				file.Digest != entryledger.Digest(file.Bytes) {
				t.Fatalf("invalid cached object capture: %s", file.Path)
			}
			return
		}
	}
	t.Fatal("cached object read is absent from the ledger")
}

func TestColdBuildCapturesMissingCacheObject(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.t4"), filepath.Join(dir, "program")
	ledger := filepath.Join(dir, "ledger")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatal(err)
	}
	entries := readLedgerEntries(t, ledger)
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want one", len(entries))
	}
	for _, file := range entries[0].Build.Files {
		if file.Class == "absent" && file.Scope == "captured" &&
			strings.Contains(filepath.ToSlash(file.Path), "/.tetra_cache/") {
			return
		}
	}
	t.Fatal("missing cached object lookup is absent from the ledger")
}
