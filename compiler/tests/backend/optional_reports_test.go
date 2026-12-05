package compiler_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler"
)

func TestOptionalBuildReportsPreserveNativeOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.t4")
	if err := os.WriteFile(path, []byte(`func main() -> Int
uses alloc, mem:
    var values: []i32 = core.make_i32(4)
    var sum: Int = 0
    var i: Int = 0
    while i < values.len:
        values[i] = i + 9
        sum = sum + values[i]
        i = i + 1
    return sum
`), 0o600); err != nil {
		t.Fatal(err)
	}
	without, with := filepath.Join(dir, "plain"), filepath.Join(dir, "reports")
	baseline := compiler.BuildOptions{Emit: compiler.EmitExe, Optimization: compiler.OptimizeRelease}
	if _, err := compiler.BuildFileWithStatsOpt(path, without, "linux-x64", baseline); err != nil {
		t.Fatal(err)
	}
	reporting := baseline
	reporting.EmitMemoryReport = true
	reporting.EmitBoundsReport = true
	if _, err := compiler.BuildFileWithStatsOpt(path, with, "linux-x64", reporting); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{".bounds.json", ".memory.json"} {
		if _, err := os.Stat(without + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unrequested report %s present: %v", suffix, err)
		}
		if info, err := os.Stat(with + suffix); err != nil || info.Size() == 0 {
			t.Fatalf("requested report %s missing: %v", suffix, err)
		}
	}
	a, err := os.ReadFile(without)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(with)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("report flags changed the executable")
	}
}
