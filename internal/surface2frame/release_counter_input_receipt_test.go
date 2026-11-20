//go:build tetra_swo141_diagnostic

package surface2frame_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
)

func TestReleaseCounterV2InputReceiptCompiles(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux x64")
	}

	root := repositoryRoot(t)
	dir := t.TempDir()
	testdata := filepath.Join(root, "internal", "surface2frame", "testdata")
	for _, file := range []string{"swo84_counter_v2/counter.tetra", "swo141_counter_receipt/receipt.tetra"} {
		raw, err := os.ReadFile(filepath.Join(testdata, file))
		if err != nil {
			t.Fatal(err)
		}
		if file == "swo84_counter_v2/counter.tetra" {
			main := []byte("\nfunc main() -> Int\n")
			if bytes.Count(raw, main) != 1 {
				t.Fatal("counter fixture no longer has one native entry")
			}
			raw = bytes.Replace(raw, main, []byte("\nfunc native_entry() -> Int\n"), 1)
		}
		dep := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(dep), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dep, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	source := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(source, []byte(`module main
import lib.core.surface_runtime as runtime
import swo84_counter_v2.counter as counter
import swo141_counter_receipt.receipt as diagnostic

func main() -> Int
uses alloc, capability, mem, surface:
    var app: runtime.App = runtime.app_init()
    var state: counter.Counter = counter.init()
    var receipt: diagnostic.Receipt = diagnostic.init()
    return diagnostic.wait_one(app, state, receipt, 0)
`), 0o600); err != nil {
		t.Fatal(err)
	}

	options := compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{
			{Root: root},
		},
		Jobs: 1,
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		source, filepath.Join(dir, "compile-only"), "linux-x64", options,
	); err != nil {
		t.Fatalf("compile fixture receipt without launching it: %v", err)
	}
}
