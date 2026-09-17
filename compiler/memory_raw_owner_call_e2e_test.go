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

func TestLinuxX64RawOwnerCallSourceLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, scenario := range []struct {
		name  string
		bytes int
	}{{"direct", 19}, {"direct", 8193}, {"direct", 0}, {"relay", 19},
		{"borrow-allocator", 8193}, {"relay-borrow", 8193},
		{"later-failure", 19}, {"allocator-only", 19}} {
		t.Run(fmt.Sprintf("%s/%d", scenario.name, scenario.bytes), func(t *testing.T) {
			want := 0
			if scenario.bytes == 0 || scenario.name == "later-failure" {
				want = 11
			}
			source := fmt.Sprintf(`
func accept(v: consume raw.Allocation, a: consume raw.Allocator, m: cap.mem) -> Int uses mem:
    unsafe:
        let result = core.free_raw(v, m)
        drop(result)
    return 0
func exercise() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let m = core.cap_mem()
        let a = core.memrt_allocator(m)
        let v = try core.allocate_raw(raw.Layout{bytes: %d, alignment: 8}, a, m)
        let answer = accept(v, a, m)
        return answer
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
`, scenario.bytes, want)
			switch scenario.name {
			case "relay", "relay-borrow":
				source = strings.Replace(source, "let answer = accept(v, a, m)",
					"let answer = relay(v, a, m)", 1)
				source += `
func relay(v: consume raw.Allocation, a: consume raw.Allocator, m: cap.mem) -> Int uses mem:
    let answer = accept(v, a, m)
    return answer
`
				if scenario.name == "relay-borrow" {
					source = strings.ReplaceAll(source, "a: consume raw.Allocator", "a: borrow raw.Allocator")
				}
			case "borrow-allocator":
				source = strings.Replace(source, "a: consume raw.Allocator", "a: borrow raw.Allocator", 1)
			case "later-failure":
				source = strings.Replace(source, "        return answer", `
        let other = core.memrt_allocator(m)
        let second = try core.allocate_raw(raw.Layout{bytes: 0, alignment: 8}, other, m)
        return answer`, 1)
			case "allocator-only":
				source = strings.Replace(source, "v: consume raw.Allocation, ", "", 1)
				source = strings.Replace(source, `    unsafe:
        let result = core.free_raw(v, m)
        drop(result)
`, "", 1)
				source = strings.Replace(source, "accept(v, a, m)", "accept(a, m)", 1)
			}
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
					t.Fatalf("owner call optimized=%t: %v\n%s", optimized, err, output)
				}
			}
		})
	}
}
