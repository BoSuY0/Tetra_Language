package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func globalOwnedImageStringLoopV12(mode string, iterations, exit int) string {
	payload := strconv.Quote(strings.Repeat("x", 65536))
	helpers := ""
	step := "        storage = fresh()\n        bad = bad + storage.len - 65536\n"
	if mode == "callee" || mode == "forward" {
		helpers = `func replace() -> Int uses alloc, mem:
    storage = fresh()
    return storage.len - 65536
`
		step = "        bad = bad + replace()\n"
	}
	if mode == "forward" {
		helpers += `func forward() -> Int uses alloc, mem:
    return replace()
`
		step = "        bad = bad + forward()\n"
	}
	return fmt.Sprintf(`var storage: String = "image"
func fresh() -> String uses alloc, mem:
    return %s.copy()
%sfunc main() -> Int uses alloc, mem:
    var index: Int = 0
    var bad: Int = storage.len - 5
    while index < %d:
%s        index = index + 1
    return bad + %d
`, payload, helpers, iterations, step, exit)
}

func globalOwnedImageStringLiteralReplacementLoopV12(iterations int) string {
	return fmt.Sprintf(`var storage: String = "image"
func main() -> Int uses alloc, mem:
    var index: Int = 0
    var bad: Int = 0
    while index < %d:
        storage = "world"
        bad = bad + storage.len - 5
        index = index + 1
    return bad
`, iterations)
}

func globalOwnedImageStringLiteralReplacementSmokeV12() string {
	return `val greeting: String = "hello"
var title: String = "hi"
const base: Int = 34
func main() -> Int:
    title = "world"
    if greeting.len + title.len + base + 3 == 47:
        return 0
    return 1
`
}

func TestGlobalOwnedImageStringV12NativeRelease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, mode := range []string{"direct", "callee", "forward"} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/opt-%t", mode, optimize), func(t *testing.T) {
				path := buildGlobalRootsNativeV7(
					t, globalOwnedImageStringLoopV12(mode, 1000, 0), optimize,
				)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 1000)
			})
		}
	}
}

func TestGlobalOwnedImageStringV12ImageIsInactive(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("opt-%t", optimize), func(t *testing.T) {
			path := buildGlobalRootsNativeV7(
				t, globalOwnedImageStringLoopV12("forward", 0, 0), optimize,
			)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 0)
		})
	}
}

func TestGlobalOwnedImageStringV12LiteralReplacementNativeRelease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("opt-%t", optimize), func(t *testing.T) {
			path := buildGlobalRootsNativeV7(
				t, globalOwnedImageStringLiteralReplacementLoopV12(1000), optimize,
			)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 0)
		})
	}
}

func TestGlobalOwnedImageStringV12LiteralReplacementDefaultSelectsV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	binary := filepath.Join(dir, "program")
	if err := os.WriteFile(
		input, []byte(globalOwnedImageStringLiteralReplacementSmokeV12()), 0o600,
	); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(
		input, binary, "linux-x64", compiler.BuildOptions{Jobs: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	if stats == nil || stats.MemoryRuntimeSelection == nil ||
		stats.MemoryRuntimeSelection.RequestedPolicy != "auto" ||
		stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("runtime selection = %#v", stats)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, 0)
}

func TestGlobalOwnedImageStringV12LiteralReplacementRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	var peaks [2]int64
	for index, iterations := range []int{1000, 2000} {
		path := buildGlobalRootsNativeV7(
			t, globalOwnedImageStringLiteralReplacementLoopV12(iterations), false,
		)
		peaks[index] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, path, 0)
	}
	t.Logf("literal replacement post-exec peaks at 1000/2000 iterations: %v KiB", peaks)
	if peaks[1] > peaks[0]+512 {
		t.Fatalf("literal replacement RSS grows from 1000 to 2000 iterations: %v KiB", peaks)
	}
}

func TestGlobalOwnedImageStringV12ExitRelease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("opt-%t", optimize), func(t *testing.T) {
			path := buildGlobalRootsNativeV7(
				t, globalOwnedImageStringLoopV12("forward", 1000, 13), optimize,
			)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 13, 1000)
		})
	}
}

func TestGlobalOwnedImageStringV12RSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	var peaks [2]int64
	for index, iterations := range []int{1000, 2000} {
		path := buildGlobalRootsNativeV7(
			t, globalOwnedImageStringLoopV12("forward", iterations, 0), false,
		)
		peaks[index] = testkit.RequireGlobalOwnedNativePeakRSSV8(
			t, path, uint64(iterations),
		)
	}
	t.Logf("image String post-exec peaks at 1000/2000 iterations: %v KiB", peaks)
	if peaks[1] > peaks[0]+512 {
		t.Fatalf("image String RSS grows from 1000 to 2000 iterations: %v KiB", peaks)
	}
}
