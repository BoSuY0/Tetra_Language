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

// docs/spec/memory/islands.md rejects drop or transfer while a safe derived borrow is
// live, and a derived slice is invalid after drop or ownership transfer. These
// rows pin the check-time refusal of a later slice use on every build lane, and
// the native release of the same programs with the borrow ended first.
const islandLiveBorrowPreludeV1 = `struct OwnerBox:
    owner: island

func burn(owner: consume island) -> Int:
    drop(owner)
    return 0

func keep(owner: consume island) -> island:
    return owner

func dispose(box: consume OwnerBox) -> Int:
    drop(box)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
`

// The prelude ends on line 17, so the first body line is line 18.
const islandLiveBorrowFirstBodyLineV1 = 18

type islandLiveBorrowCaseV1 struct {
	name string
	// open binds the owner and derives the slice on its last line; end
	// consumes the owner.
	open, end []string
	// consumeColumn is the column of the consuming operation, on the first line
	// of end; the later use is the slice read on the line after end.
	consumeColumn int
	// slice names the derived []u8 binding.
	slice string
}

var islandLiveBorrowCasesV1 = []islandLiveBorrowCaseV1{
	{"drop", islandLiveBorrowLocalOpenV1("owner"),
		[]string{"drop(owner)"}, 14, "bytes"},
	{"alias-drop", islandLiveBorrowAliasOpenV1(), []string{"drop(alias)"}, 14, "bytes"},
	{"drop-through-alias-root", []string{
		"let owner: island = core.island_new(64)",
		"let alias: island = owner",
		"var bytes: []u8 = core.island_make_u8(alias, 1)",
	}, []string{"drop(owner)"}, 14, "bytes"},
	{"consume-parameter", islandLiveBorrowLocalOpenV1("owner"),
		[]string{"let zero: Int = burn(owner)"}, 30, "bytes"},
	{"alias-consume-parameter", islandLiveBorrowAliasOpenV1(),
		[]string{"let zero: Int = burn(alias)"}, 30, "bytes"},
	{"move-through-return", islandLiveBorrowLocalOpenV1("owner"),
		[]string{"let next: island = keep(owner)", "drop(next)"}, 33, "bytes"},
	{"struct-drop", islandLiveBorrowFieldOpenV1(),
		[]string{"drop(box)"}, 9, "bytes"},
	{"struct-field-drop", islandLiveBorrowFieldOpenV1(),
		[]string{"drop(box.owner)"}, 14, "bytes"},
	{"struct-consume-parameter", islandLiveBorrowFieldOpenV1(),
		[]string{"let zero: Int = dispose(box)"}, 33, "bytes"},
}

func islandLiveBorrowLocalOpenV1(owner string) []string {
	return []string{
		"let " + owner + ": island = core.island_new(64)",
		"var bytes: []u8 = core.island_make_u8(" + owner + ", 1)",
	}
}

// The slice derives from the original binding; the alias later consumes.
func islandLiveBorrowAliasOpenV1() []string {
	return []string{
		"let owner: island = core.island_new(64)",
		"let alias: island = owner",
		"var bytes: []u8 = core.island_make_u8(owner, 1)",
	}
}

func islandLiveBorrowFieldOpenV1() []string {
	return []string{
		"let box: OwnerBox = OwnerBox(owner: core.island_new(64))",
		"var bytes: []u8 = core.island_make_u8(box.owner, 1)",
	}
}

func islandLiveBorrowSourceV1(lines []string) string {
	var source strings.Builder
	source.WriteString(islandLiveBorrowPreludeV1)
	for _, line := range lines {
		source.WriteString("        " + line + "\n")
	}
	return source.String()
}

// The negative keeps the slice live across the consuming operation and reads
// it afterwards.
func islandLiveBorrowNegativeV1(c islandLiveBorrowCaseV1) (string, int, int) {
	lines := append([]string{}, c.open...)
	lines = append(lines, c.end...)
	lines = append(lines, "return "+c.slice+"[0]")
	consumeLine := islandLiveBorrowFirstBodyLineV1 + len(c.open)
	useLine := islandLiveBorrowFirstBodyLineV1 + len(c.open) + len(c.end)
	return islandLiveBorrowSourceV1(lines), consumeLine, useLine
}

// The positive control derives the slice in an inner block, which ends the
// borrow before the consuming operation.
func islandLiveBorrowPositiveV1(c islandLiveBorrowCaseV1) string {
	last := len(c.open) - 1
	lines := append(append([]string{}, c.open[:last]...), "var result: Int = 0", "if true:")
	lines = append(lines, "    "+c.open[last], "    "+c.slice+"[0] = 7",
		"    result = "+c.slice+"[0]")
	lines = append(lines, c.end...)
	return islandLiveBorrowSourceV1(append(lines, "return result - 7"))
}

type islandLiveBorrowLaneV1 struct {
	name    string
	options compiler.BuildOptions
}

var islandLiveBorrowLanesV1 = []islandLiveBorrowLaneV1{
	{"default", compiler.BuildOptions{Jobs: 1}},
	{"v2", compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}},
	{"v2-debug", compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true, IslandsDebug: true}},
}

func TestIslandLiveBorrowBoundaryV1RejectsUseAfterConsume(t *testing.T) {
	t.Parallel()
	for _, c := range islandLiveBorrowCasesV1 {
		source, consumeLine, useLine := islandLiveBorrowNegativeV1(c)
		for _, lane := range islandLiveBorrowLanesV1 {
			t.Run(c.name+"/"+lane.name, func(t *testing.T) {
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				_, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "app"),
					"linux-x64", lane.options)
				want := fmt.Sprintf("main.tetra:%d:16: cannot use consumed value 'bytes' "+
					"(consumed at %s:%d:%d)", useLine, input, consumeLine, c.consumeColumn)
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("build error = %v\nwant %q\nsource:\n%s", err, want, source)
				}
			})
		}
	}
}

func TestIslandLiveBorrowBoundaryV1EndedBorrowReleasesNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, c := range islandLiveBorrowCasesV1 {
		source := islandLiveBorrowPositiveV1(c)
		for _, lane := range islandLiveBorrowLanesV1 {
			t.Run(c.name+"/"+lane.name, func(t *testing.T) {
				dir := t.TempDir()
				input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "app")
				if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
					lane.options)
				if err != nil {
					t.Fatalf("build: %v\nsource:\n%s", err, source)
				}
				if lane.name == "default" && (stats.MemoryRuntimeSelection == nil ||
					stats.MemoryRuntimeSelection.SelectedRoute != "v2") {
					t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
				}
				testkit.RequireIslandNativeReleaseV2(t, output, 0, "")
			})
		}
	}
}
