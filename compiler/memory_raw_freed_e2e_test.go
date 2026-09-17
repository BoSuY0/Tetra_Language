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

func TestLinuxX64RawFreedSourceLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			drop := ""
			if explicit {
				drop = "    drop(result)\n"
			}
			source := "func exercise() -> Int:\n    let result = raw.FreeResult.freed\n" +
				drop + "    return 0\nfunc main() -> Int:\n    let first = exercise()\n" +
				"    return first + exercise()\n"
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
					t.Fatalf("freed constructor optimized=%t: %v\n%s", optimized, err, output)
				}
			}
		})
	}
}
