package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const globalRootsAllocateV7 = `func allocate(size: Int) -> []u8 uses alloc, mem:
    return core.make_u8(size)
`

func globalRootsLoopSourceV7(inout bool, iterations int) string {
	replacement := "        storage = allocate(65536)"
	helper := ""
	if inout {
		helper = `func replace(value: inout []u8) -> Int uses alloc, mem:
    value = fresh()
    return value.len - 65536
func fresh() -> []u8 uses alloc, mem:
    return allocate(65536)
`
		replacement = "        total = total + replace(storage)"
	}
	return fmt.Sprintf(`var storage: []u8 = allocate(65536)
%s%sfunc mutate() -> Int:
    storage[0] = 19
    return storage[0]
func read() -> Int:
    return mutate()
func main() -> Int uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < %d:
%s
        total = total + read()
        index = index + 1
    return total - %d
`, globalRootsAllocateV7, helper, iterations, replacement, 19*iterations)
}

func buildGlobalRootsNativeV7(t *testing.T, source string, optimize bool) string {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
		compiler.BuildOptions{MemoryRuntimeV2: true, ReleaseOptimize: optimize, Jobs: 1}); err != nil {
		t.Fatalf("global-owned production build: %v", err)
	}
	return output
}

func TestGlobalOwnedProcessRootsV7NativeRelease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, optimize := range []bool{false, true} {
		for _, inout := range []bool{false, true} {
			t.Run(fmt.Sprintf("opt-%t/inout-%t", optimize, inout), func(t *testing.T) {
				path := buildGlobalRootsNativeV7(t, globalRootsLoopSourceV7(inout, 1000), optimize)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 1001)
			})
		}
	}
}

func TestGlobalOwnedProcessRootsV7TypedSlices(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, element := range []string{"u16", "i32", "bool"} {
		t.Run(element, func(t *testing.T) {
			source := globalRootsLoopSourceV7(false, 1000)
			source = strings.ReplaceAll(source, "[]u8", "[]"+element)
			source = strings.ReplaceAll(source, "make_u8", "make_"+element)
			if element == "bool" {
				source = strings.ReplaceAll(source, "storage[0] = 19", "storage[0] = true")
				source = strings.ReplaceAll(source, "return storage[0]",
					"if storage[0]:\n        return 19\n    return 0")
			}
			path := buildGlobalRootsNativeV7(t, source, false)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 1001)
		})
	}
}

func TestGlobalOwnedProcessRootsV7InitializationAndExit(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, row := range []struct {
		name, source string
		births       uint64
		exit         int
	}{
		{"optional_root", `var storage: []u8? = none
func main() -> Int uses alloc, mem:
    storage = allocate(65536)
    return 0
` + globalRootsAllocateV7, 1, 0},
		{"struct_root", `struct Box:
    value: []u8
var storage: Box = Box(value: allocate(65536))
func main() -> Int:
    return storage.value.len - 65536
` + globalRootsAllocateV7, 1, 0},
		{"enum_root", `enum Payload:
    case empty
    case held([]u8)
var storage: Payload = Payload.held(allocate(65536))
func main() -> Int:
    return 0
` + globalRootsAllocateV7, 1, 0},
		{"empty_declaration_initializer", `var storage: []u8
func main() -> Int uses alloc, mem:
    storage = allocate(65536)
    return 0
` + globalRootsAllocateV7, 1, 0},
		{"unused_root_still_initializes", `var storage: []u8 = allocate(65536)
func main() -> Int:
    return 0
` + globalRootsAllocateV7, 1, 0},
		{"declaration_order", `var first: []u8 = allocate(65536)
var second: []u8 = allocate(length())
func length() -> Int:
    return first.len
func main() -> Int:
    return second.len - first.len
` + globalRootsAllocateV7, 2, 0},
		{"immutable_root_and_exit_code", `val storage: []u8 = allocate(65536)
func length() -> Int:
    return storage.len
func main() -> Int:
    return length() - 65523
` + globalRootsAllocateV7, 1, 13},
		{"source_defer_before_exit_release", `var storage: []u8 = allocate(65536)
func main() -> Int:
    defer:
        storage[0] = 9
    return 0
` + globalRootsAllocateV7, 1, 0},
		{"owned_string", `var storage: String = "initial".copy()
func length() -> Int:
    return storage.len
func main() -> Int uses alloc, mem:
    storage = "replacement".copy()
    return length() - 11
`, 2, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			path := buildGlobalRootsNativeV7(t, row.source, false)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, row.exit, row.births)
		})
	}
}

func globalRootsFreshRSSV7(t *testing.T, path string) int64 {
	t.Helper()
	command := exec.Command(os.Args[0],
		"-test.run=^TestThrowingAggregateResultReleasesEveryPathV1$", "-test.v", "--",
		"1600000", "73728", path)
	command.Env = append(os.Environ(), "TETRA_NATIVE_RSS_PROBE_V1=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("global-owned fresh RSS helper: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`isolated native peak resident set: (\d+)`).FindSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("fresh RSS helper did not report its measurement:\n%s", output)
	}
	rss, err := strconv.ParseInt(string(match[1]), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("global-owned fresh peak RSS: %d KiB", rss)
	return rss
}

func TestGlobalOwnedProcessRootsV7LoopRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, inout := range []bool{false, true} {
		t.Run(fmt.Sprintf("inout-%t", inout), func(t *testing.T) {
			var peaks [2]int64
			for index, iterations := range []int{1000, 2000} {
				path := buildGlobalRootsNativeV7(t, globalRootsLoopSourceV7(inout, iterations), false)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, uint64(iterations+1))
				peaks[index] = globalRootsFreshRSSV7(t, path)
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("global-owned RSS grows from 1000 to 2000 iterations: %v KiB", peaks)
			}
		})
	}
}
