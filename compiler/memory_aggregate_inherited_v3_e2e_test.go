package compiler

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLinuxX64InheritedAggregateInoutSource(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, fields := range []int{2, 3} {
		for _, bytes := range []int{0, 19, 8193} {
			t.Run(fmt.Sprintf("fields-%d/bytes-%d", fields, bytes), func(t *testing.T) {
				var source strings.Builder
				source.WriteString("struct Value:\n")
				for i := 0; i < fields; i++ {
					fmt.Fprintf(&source, "    f%d: []u8\n", i)
				}
				source.WriteString("func move(src: consume Value, out: inout Value) -> Int uses mem:\n" +
					"    out = src\n    return 0\n" +
					"func forward(src: consume Value, out: inout Value) -> Int uses mem:\n" +
					"    return move(src, out)\n" +
					"func exercise() -> Int uses alloc, mem:\n")
				for _, local := range []string{"src", "next", "out"} {
					fmt.Fprintf(&source, "    var %s = Value(", local)
					for i := 0; i < fields; i++ {
						if i > 0 {
							source.WriteString(", ")
						}
						fmt.Fprintf(&source, "f%d: make_u8(%d)", i, bytes+i)
					}
					source.WriteString(")\n")
				}
				source.WriteString("    forward(src, out)\n    forward(next, out)\n")
				source.WriteString("    let status = 0")
				for i := 0; i < fields; i++ {
					fmt.Fprintf(&source, " + out.f%d.len - %d", i, bytes+i)
				}
				source.WriteString("\n    drop(out.f0)\n    return status\n" +
					"func main() -> Int uses alloc, mem:\n" +
					"    let first = exercise()\n    return first + exercise()\n")
				dir := t.TempDir()
				path := filepath.Join(dir, "main.tetra")
				if err := os.WriteFile(path, []byte(source.String()), 0o644); err != nil {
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
						t.Fatalf("inherited aggregate optimized=%t: %v\n%s", optimize, err, output)
					}
				}
			})
		}
	}
}
