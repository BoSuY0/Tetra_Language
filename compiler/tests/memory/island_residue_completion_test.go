package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func islandResidueSourceV10(t *testing.T, family string, iterations int) (string, string) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "examples", "services", "microservices")
	path := filepath.Join(root, "memory", "islands", "core", family+".tetra")
	if family == "compiler_island_generic_pack" {
		path = filepath.Join(root, family, "app", "main.tetra")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	source := string(body)
	if iterations > 0 {
		if strings.Count(source, "func main() -> Int") != 1 {
			t.Fatal("corpus source has no unique main declaration")
		}
		source = strings.Replace(source, "func main() -> Int", "func step() -> Int", 1)
		source += fmt.Sprintf(`
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    var total: Int = 0
    while index < %d:
        total = total + step()
        index = index + 1
    return total
`, iterations)
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "examples", "services", "microservices", "memory", "islands", "core",
		family+".tetra")
	if family == "compiler_island_generic_pack" {
		input = filepath.Join(dir, "app", "main.tetra")
		for _, child := range []string{"app", "lib"} {
			if err := os.Mkdir(filepath.Join(dir, child), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		library, err := os.ReadFile(filepath.Join(root, family, "lib", "regions.tetra"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "lib", "regions.tetra"), library, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(input), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return input, filepath.Join(dir, "program")
}

func buildIslandResidueV10(t *testing.T, family string, iterations int,
	explicit, debug, optimize bool,
) string {
	t.Helper()
	input, output := islandResidueSourceV10(t, family, iterations)
	stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		MemoryRuntimeV2: explicit, IslandsDebug: debug, ReleaseOptimize: optimize, Jobs: 1,
	})
	if err != nil {
		t.Fatalf("Island residue %s build: %v", family, err)
	}
	if stats.MemoryRuntimeSelection == nil || stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("Island residue selected another route: %+v", stats.MemoryRuntimeSelection)
	}
	return output
}

var islandResidueFamiliesV10 = []string{
	"compiler_island_generic_pack", "island_cache_pool_service",
	"memory_island_alias_region_service", "memory_island_generic_box_region_service",
}

func TestIslandResidueCompletionV10ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, family := range islandResidueFamiliesV10 {
		for _, explicit := range []bool{false, true} {
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					name := fmt.Sprintf("%s/v2-%t/debug-%t/opt-%t", family, explicit, debug, optimize)
					t.Run(name, func(t *testing.T) {
						output := buildIslandResidueV10(t, family, 0, explicit, debug, optimize)
						testkit.RequireIslandNativeReleaseV2(t, output, 0, "")
					})
				}
			}
		}
	}
}

func TestIslandResidueCompletionV10LoopRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, family := range islandResidueFamiliesV10 {
		for _, explicit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/v2-%t", family, explicit), func(t *testing.T) {
				t.Parallel()
				var peaks [2]int64
				for index, iterations := range []int{1000, 2000} {
					output := buildIslandResidueV10(t, family, iterations, explicit, false, false)
					testkit.RequireIslandNativeReleaseV2(t, output, 0, "")
					peaks[index] = islandNativeFreshRSSV10(t, output)
				}
				if peaks[1] > peaks[0]+512 {
					t.Fatalf("Island residue RSS grows between 1000 and 2000 loops: %v KiB", peaks)
				}
			})
		}
	}
}
