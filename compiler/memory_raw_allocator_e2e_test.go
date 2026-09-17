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

func TestLinuxX64RawAllocatorSourceLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			drop := ""
			if explicit {
				drop = "        drop(allocator)\n"
			}
			source := "func exercise() -> Int uses capability, mem:\n" +
				"    unsafe:\n        let mem = core.cap_mem()\n" +
				"        let allocator = core.memrt_allocator(mem)\n" + drop +
				"    return 0\nfunc main() -> Int uses capability, mem:\n" +
				"    let first = exercise()\n    return first + exercise()\n"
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
					t.Fatalf("raw allocator optimized=%t: %v\n%s", optimized, err, output)
				}
			}
		})
	}
}
