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

func TestLinuxX64RawMatchSourceLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, size := range []int{19, 8193, 0} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			want := 7
			if size == 0 {
				want = 11
			}
			source := fmt.Sprintf(`
func exercise() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let allocation = try core.allocate_raw(raw.Layout{bytes: %d, alignment: 8}, allocator, mem)
        let result = core.free_raw(allocation, mem)
        match result:
            case raw.FreeResult.freed:
                return 7
            case raw.FreeResult.rejected(returned, error):
                let retry = core.free_raw(returned, mem)
                match retry:
                    case raw.FreeResult.freed:
                        return 13
                    case raw.FreeResult.rejected(returned_again, error_again):
                        drop(returned_again)
                        return 17
func check() -> Int uses capability, mem:
    let result: Int = catch exercise():
    case raw.AllocateError.invalid_layout:
        11
    case raw.AllocateError.resource_exhausted:
        22
    case raw.AllocateError.os_error(code):
        code
    return result - %d
func main() -> Int uses capability, mem:
    let first = check()
    return first + check()
`, size, want)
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
					t.Fatalf("raw match optimized=%t: %v\n%s", optimized, err, output)
				}
			}
		})
	}
}
