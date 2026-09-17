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

func TestLinuxX64InheritedMemoryCallABIV3NestedRecords(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, fields := range []int{4, 6, 33} {
		t.Run(fmt.Sprint(fields*2), func(t *testing.T) {
			var source strings.Builder
			source.WriteString("struct Leaf:\n    number: Int\n    flag: Bool\nstruct Value:\n")
			for i := 0; i < fields; i++ {
				fmt.Fprintf(&source, "    field%d: Leaf\n", i)
			}
			source.WriteString("func copy(value: Value) -> Value uses alloc, mem:\n" +
				"    let bytes = make_u8(19)\n    var result = value\n" +
				"    result.field0.number = result.field0.number + bytes.len - 19\n" +
				"    return result\n" +
				"func forward(value: Value) -> Value uses alloc, mem:\n    return copy(value)\n" +
				"func main() -> Int uses alloc, mem:\n    let input = Value(")
			for i := 0; i < fields; i++ {
				if i > 0 {
					source.WriteString(", ")
				}
				fmt.Fprintf(&source, "field%d: Leaf(number: %d, flag: true)", i, i+1)
			}
			source.WriteString(")\n    let result = forward(input)\n")
			for i := 0; i < fields; i++ {
				fmt.Fprintf(&source, "    if result.field%d.number != %d:\n        return 1\n", i, i+1)
				fmt.Fprintf(&source, "    if result.field%d.flag == false:\n        return 2\n", i)
			}
			source.WriteString("    return 0\n")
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
				if err != nil {
					t.Fatalf("native nested records optimized=%t: %v\n%s", optimize, err, output)
				}
			}
		})
	}
}
