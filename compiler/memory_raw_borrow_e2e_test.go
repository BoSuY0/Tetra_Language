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

func TestLinuxX64RawBorrowSourceLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, scenario := range []struct {
		name  string
		bytes int
	}{{"direct", 19}, {"direct", 8193}, {"direct", 0}, {"later-failure", 19},
		{"nested-scope", 19}, {"owned-entry", 8193}, {"negative-store", 19},
		{"explicit-drop", 19}, {"free", 19}, {"owner-call", 8193}} {
		t.Run(fmt.Sprintf("%s/%d", scenario.name, scenario.bytes), func(t *testing.T) {
			want := 19
			if scenario.bytes == 0 || scenario.name == "later-failure" {
				want = 11
			}
			source := fmt.Sprintf(`
func exercise() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let m = core.cap_mem()
        let a = core.memrt_allocator(m)
        let v = try core.allocate_raw(raw.Layout{bytes: %d, alignment: 8}, a, m)
        let address = core.borrow_raw(v)
        let alias = address
        let before = core.load_i32(alias, m)
        let written = core.store_i32(alias, 17, m)
        let byte_written = core.store_u8(address, 19, m)
        let byte_read = core.load_u8(address, m)
        let value = core.load_i32(address, m)
        return value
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
			case "explicit-drop":
				source = strings.Replace(source, "        return value",
					"        drop(v)\n        return value", 1)
			case "free":
				source = strings.Replace(source, "        return value", `
        let released = core.free_raw(v, m)
        drop(released)
        return value`, 1)
			case "owner-call":
				source = strings.Replace(source, "        return value", `
        let disposed = dispose(v)
        return value`, 1)
				source += `
func dispose(v: consume raw.Allocation) -> Int uses mem:
    return 0
`
			case "later-failure":
				source = strings.Replace(source, "        return value", `
        let second = try core.allocate_raw(raw.Layout{bytes: 0, alignment: 8}, a, m)
        return value`, 1)
			case "nested-scope":
				source = strings.Replace(source, `        let alias = address
        let before = core.load_i32(alias, m)
        let written = core.store_i32(alias, 17, m)`, `        unsafe:
            let alias = address
            let before = core.load_i32(alias, m)
            let written = core.store_i32(alias, 17, m)`, 1)
			case "owned-entry":
				start := strings.Index(source, "        let address =")
				end := strings.Index(source, "func check()")
				body := source[start:end]
				source = source[:start] + "        let value = access(v, m)\n" +
					"        return value\n" + source[end:]
				source += "\nfunc access(v: consume raw.Allocation, m: cap.mem) -> Int uses mem:\n" +
					"    unsafe:\n" + body
			case "negative-store":
				source = strings.Replace(source, "core.store_i32(alias, 17, m)",
					"core.store_i32(alias, -1, m)", 1)
				source = strings.Replace(source, "        return value", "        return value + 256", 1)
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
					t.Fatalf("raw borrow optimized=%t: %v\n%s", optimized, err, output)
				}
			}
		})
	}
}
