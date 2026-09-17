package compiler

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestLinuxX64InheritedSliceResultSource(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, scenario := range []struct {
		element string
		bytes   int
	}{{"u8", 0}, {"u8", 19}, {"u8", 8193}, {"u16", 19}, {"i32", 8193}, {"bool", 19}} {
		t.Run(fmt.Sprintf("%s/%d", scenario.element, scenario.bytes), func(t *testing.T) {
			write, read := "", "    let observed = 0\n"
			if scenario.bytes != 0 && scenario.element != "bool" {
				write = "    value[0] = 37\n"
				read = "    let observed = owner[0] - 37\n"
			}
			source := fmt.Sprintf(`
func produce(size: Int) -> []%[1]s uses alloc, mem:
    let scratch = make_%[1]s(7)
    var value = make_%[1]s(size)
%[3]s    let moved = value
    return moved
func forward(size: Int) -> []%[1]s uses alloc, mem:
    return produce(size)
func check() -> Int uses alloc, mem:
    var owner = forward(%[2]d)
    owner = forward(%[2]d)
%[4]s    let length = owner.len
    drop(owner)
    return length + observed - %[2]d
func main() -> Int uses alloc, mem:
    let first = check()
    return first + check()
`, scenario.element, scenario.bytes, write, read)
			dir := t.TempDir()
			path := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, optimize := range []bool{false, true} {
				outputPath := filepath.Join(dir, fmt.Sprintf("main-%t", optimize))
				_, err := BuildFileWithStatsOpt(path, outputPath, "linux-x64", BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true, InheritedMemoryCallABIV3: true,
					ReleaseOptimize: optimize,
				})
				if err != nil {
					t.Fatalf("build optimized=%t: %v", optimize, err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				output, err := exec.CommandContext(ctx, outputPath).CombinedOutput()
				cancel()
				if err != nil || len(output) != 0 {
					t.Fatalf("slice result optimized=%t: %v\n%s", optimize, err, output)
				}
			}
		})
	}
}
