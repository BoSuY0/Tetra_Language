package compiler_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
)

func TestNativeCopyPreservesValuesLiveAcrossTheLoop(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "copy_value.t4")
	if err := os.WriteFile(source, []byte(`enum Value:
    case pair(Int, String)
    case empty
func main() -> Int uses alloc, mem:
    let value: Value = Value.pair(39, "abc".copy())
    match value:
    case Value.pair(number, text):
        return number + text.len
    case Value.empty:
        return 1
`), 0o600); err != nil {
		t.Fatal(err)
	}
	levels := []compiler.OptimizationLevel{compiler.OptimizeNone, compiler.OptimizeRelease}
	for _, level := range levels {
		t.Run(string(level), func(t *testing.T) {
			out := filepath.Join(dir, "copy_value_"+string(level))
			if _, err := compiler.BuildFileWithStatsOpt(source, out, "linux-x64", compiler.BuildOptions{
				Optimization: level,
			}); err != nil {
				t.Fatal(err)
			}
			log, err := exec.CommandContext(t.Context(), out).CombinedOutput()
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 42 {
				t.Fatalf("copy failed: %v, %s", err, log)
			}
		})
	}
}
