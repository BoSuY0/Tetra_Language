package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// Keep the old call-gate fixture exact on default. The explicit-v2 result
// follows the approved Wave 7 borrowed-Island allocation successor.
func requireIslandBorrowedMakeSuccessorV7(t *testing.T, explicit bool, err error) bool {
	t.Helper()
	if !explicit {
		return false
	}
	if err != nil {
		t.Fatalf("explicit-v2 borrowed Island allocation: %v", err)
	}
	return true
}

func borrowedIslandMakeNativeSourceV2(element string, alias bool, iterations int) string {
	body := "        return core.island_make_" + element + "(owner, 4)"
	if alias {
		body = "        let alias: island = owner\n" +
			"        return core.island_make_" + element + "(alias, 4)"
	}
	use := "        bytes[0] = 13\n        let result: Int = bytes[0]\n" +
		"        drop(owner)\n        return result"
	if element == "bool" {
		use = "        bytes[0] = true\n        let result: bool = bytes[0]\n" +
			"        drop(owner)\n        if result:\n            return 13\n        return 2"
	}
	main := "    return step()"
	if iterations > 0 {
		main = fmt.Sprintf(`    var index: Int = 0
    var total: Int = 0
    while index < %d:
        total = total + step()
        index = index + 1
    return total - %d`, iterations, 13*iterations)
	}
	return fmt.Sprintf(`func view(owner: borrow island) -> borrow []%s
uses alloc, islands, mem:
    unsafe:
%s
func step() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var bytes: []%s = view(owner)
%s
func main() -> Int
uses alloc, islands, mem:
%s
`, element, body, element, use, main)
}

func buildBorrowedIslandMakeNativeV2(
	t *testing.T, source string, debug, optimize bool,
) string {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
		compiler.BuildOptions{MemoryRuntimeV2: true, IslandsDebug: debug,
			ReleaseOptimize: optimize, Jobs: 1}); err != nil {
		t.Fatalf("borrowed Island allocation build: %v", err)
	}
	return output
}

func TestIslandBorrowedMakeV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, element := range []string{"u8", "u16", "i32", "bool"} {
		for _, alias := range []bool{false, true} {
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					name := fmt.Sprintf("%s/alias-%t/debug-%t/opt-%t",
						element, alias, debug, optimize)
					t.Run(name, func(t *testing.T) {
						output := buildBorrowedIslandMakeNativeV2(t,
							borrowedIslandMakeNativeSourceV2(element, alias, 0), debug, optimize)
						testkit.RequireIslandNativeReleaseV2(t, output, 13, "")
					})
				}
			}
		}
	}
}

// Use the existing fresh test-process helper. A compiler-heavy parent can
// otherwise contaminate the kernel's inherited peak-RSS measurement.
func borrowedIslandMakeFreshRSSV2(t *testing.T, path string) int64 {
	t.Helper()
	command := exec.Command(os.Args[0],
		"-test.run=^TestThrowingAggregateResultReleasesEveryPathV1$", "-test.v", "--",
		"1600000", "73728", path)
	command.Env = append(os.Environ(), "TETRA_NATIVE_RSS_PROBE_V1=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("borrowed Island fresh RSS process: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`isolated native peak resident set: (\d+)`).FindSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("fresh RSS helper did not report its measurement:\n%s", output)
	}
	rss, err := strconv.ParseInt(string(match[1]), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("borrowed Island fresh peak RSS: %d KiB", rss)
	return rss
}

func TestIslandBorrowedMakeV2LoopRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("opt-%t", optimize), func(t *testing.T) {
			var peaks [2]int64
			for index, iterations := range []int{1000, 2000} {
				output := buildBorrowedIslandMakeNativeV2(t,
					borrowedIslandMakeNativeSourceV2("u8", true, iterations), false, optimize)
				testkit.RequireIslandNativeReleaseV2(t, output, 0, "")
				peaks[index] = borrowedIslandMakeFreshRSSV2(t, output)
			}
			// Permit only fresh-process/page accounting noise, below one 4 KiB
			// leaked mapping per additional iteration (4000 KiB).
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("RSS grows between 1000 and 2000 iterations: %v KiB", peaks)
			}
		})
	}
}
