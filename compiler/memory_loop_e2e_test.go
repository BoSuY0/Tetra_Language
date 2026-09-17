package compiler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestLinuxX64LoopLocalOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "loop_local_owned_drop.tetra")
	outputPath := filepath.Join(dir, "loop_local_owned_drop")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 128:
        let bytes: []u8 = core.make_u8(16)
        drop(bytes)
        index = index + 1
    return index - 128
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if output, err := exec.CommandContext(ctx, outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native loop-local owned allocation/drop: %v\n%s", err, output)
	}
}
