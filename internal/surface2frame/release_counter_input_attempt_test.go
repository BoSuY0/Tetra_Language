//go:build tetra_swo142_diagnostic

package surface2frame_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
)

func TestReleaseCounterV2InputAttemptCompiles(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux x64")
	}

	root := repositoryRoot(t)
	dir := t.TempDir()
	testdata := filepath.Join(root, "internal", "surface2frame", "testdata")
	const entry = "swo142_counter_attempt/attempt.tetra"
	for _, file := range []string{
		"swo84_counter_v2/counter.tetra", "swo141_counter_receipt/receipt.tetra", entry,
	} {
		raw, err := os.ReadFile(filepath.Join(testdata, file))
		if err != nil {
			t.Fatal(err)
		}
		switch file {
		case "swo84_counter_v2/counter.tetra":
			main := []byte("\nfunc main() -> Int\n")
			if bytes.Count(raw, main) != 1 {
				t.Fatal("counter fixture no longer has one native entry")
			}
			raw = bytes.Replace(raw, main, []byte("\nfunc native_entry() -> Int\n"), 1)
		case entry:
			raw = append(raw, compileAttemptMain...)
		}
		path := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := compiler.BuildFileWithStatsOpt(
		filepath.Join(dir, entry), filepath.Join(dir, "compile-only"), "linux-x64",
		compiler.BuildOptions{DependencyRoots: []compiler.ModuleRoot{{Root: root}}, Jobs: 1},
	); err != nil {
		t.Fatalf("compile fixture attempt without launching it: %v", err)
	}
}

const compileAttemptMain = `
func main() -> Int
uses alloc, capability, mem, surface:
    var app: runtime.App = runtime.app_init()
    var attempt: Attempt = begin(app)
    if receive(app, attempt) < 0:
        return 31
    if reset_if_presented(app, attempt) < 0:
        return 31
    let result: InputResult = take(app, attempt)
    match result:
        case InputResult.discarded:
            return 31
        case InputResult.complete(packets, ordinals):
            return packets.len + ordinals.len
`
