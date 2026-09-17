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

func TestLinuxX64RawAllocationSourceLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct {
		name          string
		first, second int
		want          int
	}{
		{"success", 19, 8193, 0},
		{"first-failure", 0, 8193, 11},
		{"second-failure", 19, 0, 11},
	} {
		for _, explicit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/explicit%t", tc.name, explicit), func(t *testing.T) {
				drops := ""
				if explicit {
					drops = "        drop(second)\n        drop(first)\n        drop(allocator)\n"
				}
				source := fmt.Sprintf(`
func exercise() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let first = try core.allocate_raw(raw.Layout{bytes: %d, alignment: 8}, allocator, mem)
        let second = try core.allocate_raw(raw.Layout{bytes: %d, alignment: 8}, allocator, mem)
%s    return 0
func check() -> Int uses capability, mem:
    let result: Int = catch exercise():
    case raw.AllocateError.invalid_layout:
        11
    case raw.AllocateError.resource_exhausted:
        22
    case raw.AllocateError.os_error(code):
        code
    if result != %d:
        return 1
    return 0
func main() -> Int uses capability, mem:
    let first = check()
    return first + check()
`, tc.first, tc.second, drops, tc.want)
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
						t.Fatalf("raw allocation optimized=%t: %v\n%s", optimized, err, output)
					}
				}
			})
		}
	}
}
