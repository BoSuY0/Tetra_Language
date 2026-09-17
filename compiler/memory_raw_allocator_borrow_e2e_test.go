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

func TestLinuxX64RawAllocatorBorrowSourceLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
func attempt(allocator: borrow raw.Allocator, mem: cap.mem, bytes: Int) -> Int
throws raw.AllocateError uses mem:
    unsafe:
        let layout = raw.Layout{bytes: bytes, alignment: 8}
        let allocation = try core.allocate_raw(layout, allocator, mem)
    return 0
func check(allocator: borrow raw.Allocator, mem: cap.mem, bytes: Int) -> Int uses mem:
    let result: Int = catch attempt(allocator, mem, bytes):
    case raw.AllocateError.invalid_layout:
        11
    case raw.AllocateError.resource_exhausted:
        22
    case raw.AllocateError.os_error(code):
        code
    return result
func main() -> Int uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let first = check(allocator, mem, 8193)
        let failed = check(allocator, mem, 0)
        let second = check(allocator, mem, 19)
        drop(allocator)
        return first + second + failed - 11
`
	dir := t.TempDir()
	path := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, optimized := range []bool{false, true} {
		outputPath := filepath.Join(dir, fmt.Sprintf("main-%t", optimized))
		_, err := BuildFileWithStatsOpt(path, outputPath, "linux-x64", BuildOptions{
			Jobs: 1, MemoryRuntimeV2: true, InheritedMemoryCallABIV3: true,
			ReleaseOptimize: optimized,
		})
		if err != nil {
			t.Fatalf("build optimized=%t: %v", optimized, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		output, err := exec.CommandContext(ctx, outputPath).CombinedOutput()
		cancel()
		if err != nil || len(output) != 0 {
			t.Fatalf("borrowed allocator optimized=%t: %v\n%s", optimized, err, output)
		}
	}
}
