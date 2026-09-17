package compiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLinuxX64MemoryRuntimeV2ReusedSlicesAreZeroedNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"u8", "u16", "i32"} {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized=%t", kind, optimized), func(t *testing.T) {
				dir := t.TempDir()
				sourcePath := filepath.Join(dir, "memory_reuse.tetra")
				outputPath := filepath.Join(dir, "memory_reuse")
				var source strings.Builder
				fmt.Fprintf(&source, `
func check(value: %[1]s, expected: %[1]s) -> Int:
    if value != expected:
        return 1
    return 0

func main() -> Int
uses alloc, mem:
    var first: []%[1]s = core.make_%[1]s(17)
    var neighbor: []%[1]s = core.make_%[1]s(17)
`, kind)
				// This source probe uses the supported straight-line owned
				// lifecycle. CFG cleanup is a separate, still-open contract.
				for i := 0; i < 17; i++ {
					fmt.Fprintf(&source, "    first[%d] = 37\n", i)
					fmt.Fprintf(&source, "    neighbor[%d] = 91\n", i)
				}
				fmt.Fprintf(&source, `    drop(first)
    let replacement: []%s = core.make_%s(17)
    var result: Int = 0
`, kind, kind)
				for i := 0; i < 17; i++ {
					fmt.Fprintf(&source, "    result = result + check(replacement[%d], 0)\n", i)
					fmt.Fprintf(&source, "    result = result + check(neighbor[%d], 91)\n", i)
				}
				source.WriteString(`    drop(replacement)
    drop(neighbor)
    return result
`)
				if err := os.WriteFile(sourcePath, []byte(source.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				if _, err := BuildFileWithStatsOpt(
					sourcePath, outputPath, "linux-x64", BuildOptions{
						Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: optimized,
					},
				); err != nil {
					t.Fatal(err)
				}
				if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
					t.Fatalf("native slice reuse: %v\n%s", err, output)
				}
			})
		}
	}
}
