package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func aggregateIslandBorrowNativeSourceV10(
	shape, element string, alias bool, iterations int,
) string {
	declarations := "struct Box:\n    marker: Int\n    value: island\n"
	typeName, field := "Box", "box.value"
	construction := "Box(marker: 3, value: owner)"
	extraOwner := ""
	if shape == "generic" {
		declarations = "struct Box<T>:\n    marker: Int\n    value: T\n"
		typeName, construction = "Box<island>", "Box<island>(marker: 3, value: owner)"
	} else if shape == "nested" {
		declarations = "struct Inner:\n    marker: Int\n    value: island\n" +
			"struct Box:\n    inner: Inner\n"
		field, construction = "box.inner.value", "Box(inner: Inner(marker: 3, value: owner))"
	} else if shape == "siblings" {
		declarations = "struct Box:\n    marker: Int\n    sibling: island\n    value: island\n"
		construction = "Box(marker: 3, sibling: other, value: owner)"
		extraOwner = "\n        let other: island = core.island_new(64)"
	}
	body := "        return core.island_make_" + element + "(" + field + ", 4)"
	if alias {
		body = "        let local: island = " + field + "\n" +
			"        return core.island_make_" + element + "(local, 4)"
	}
	use := "        bytes[0] = 13\n        let result: Int = bytes[0]\n" +
		"        drop(" + field + ")\n        return result - 13"
	if element == "bool" {
		use = "        bytes[0] = true\n        let result: bool = bytes[0]\n" +
			"        drop(" + field + ")\n" +
			"        if result:\n            return 0\n        return 2"
	}
	if shape == "siblings" {
		use = "        drop(box.sibling)\n" + use
	}
	main := "    return step()"
	if iterations > 0 {
		main = fmt.Sprintf(`    var index: Int = 0
    var total: Int = 0
    while index < %d:
        total = total + step()
        index = index + 1
    return total`, iterations)
	}
	return declarations + fmt.Sprintf(`
func view(box: borrow %s) -> borrow []%s
uses alloc, islands, mem:
    unsafe:
%s
func step() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)%s
        let box: %s = %s
        var bytes: []%s = view(box)
%s
func main() -> Int
uses alloc, islands, mem:
%s
`, typeName, element, body, extraOwner, typeName, construction, element, use, main)
}

func buildAggregateIslandBorrowNativeV10(t *testing.T, source string, explicit bool) string {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
		compiler.BuildOptions{MemoryRuntimeV2: explicit, Jobs: 1})
	if err != nil {
		t.Fatalf("aggregate borrowed Island build: %v", err)
	}
	if stats.MemoryRuntimeSelection == nil || stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("aggregate borrowed Island did not select the complete v2 route: %+v", stats)
	}
	return output
}

func TestIslandAggregateBorrowMakeV10ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, shape := range []string{"direct", "generic", "nested", "siblings"} {
		for _, element := range []string{"u8", "u16", "i32", "bool"} {
			for _, alias := range []bool{false, true} {
				for _, explicit := range []bool{false, true} {
					name := fmt.Sprintf("%s/%s/alias-%t/v2-%t", shape, element, alias, explicit)
					t.Run(name, func(t *testing.T) {
						output := buildAggregateIslandBorrowNativeV10(t,
							aggregateIslandBorrowNativeSourceV10(shape, element, alias, 0), explicit)
						testkit.RequireIslandNativeReleaseV2(t, output, 0, "")
					})
				}
			}
		}
	}
}

func TestIslandAggregateBorrowMakeV10LoopRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, shape := range []string{"direct", "generic", "nested", "siblings"} {
		for _, explicit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/v2-%t", shape, explicit), func(t *testing.T) {
				var peaks [2]int64
				for index, iterations := range []int{1000, 2000} {
					output := buildAggregateIslandBorrowNativeV10(t,
						aggregateIslandBorrowNativeSourceV10(shape, "u8", true, iterations), explicit)
					testkit.RequireIslandNativeReleaseV2(t, output, 0, "")
					peaks[index] = islandNativeFreshRSSV10(t, output)
				}
				if peaks[1] > peaks[0]+512 {
					t.Fatalf("aggregate borrowed Island RSS grows: %v KiB", peaks)
				}
			})
		}
	}
}
