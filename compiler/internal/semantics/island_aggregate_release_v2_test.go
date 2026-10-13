package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestIslandAggregateDropAuthorityV2(t *testing.T) {
	for _, test := range []struct{ name, parameter, body, want string }{
		{"consumed", "consume", "drop(box)", ""},
		{"borrowed", "borrow", "drop(box)", "explicit consume ownership"},
		{"default", "", "drop(box)", "explicit consume ownership"},
		{"inout", "inout", "drop(box)", "explicit consume ownership"},
		{"partial", "consume", "drop(box.first)\n    drop(box)", "dropped resource"},
		{"twice", "consume", "drop(box)\n    drop(box)", "dropped resource"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := `
struct Box:
    first: island
    second: island
func dispose(box: ` + test.parameter + ` Box) -> Int:
    ` + test.body + `
    return 0
func main() -> Int:
    return 0
`
			_, err := checkIslandAggregateSourceV2(t, source)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("aggregate drop = %v, want %q", err, test.want)
			}
		})
	}
}

func TestIslandAggregateDropRejectsAliasedOwnersV2(t *testing.T) {
	_, err := checkIslandAggregateSourceV2(t, `
struct Box:
    first: island
    second: island
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: Box = Box(first: owner, second: owner)
        drop(box)
        return 0
`)
	if err == nil || !strings.Contains(err.Error(), "cannot use consumed value 'owner'") {
		t.Fatalf("duplicate aggregate owner = %v", err)
	}
}

func TestIslandAggregateDropInvalidatesDerivedViewsV2(t *testing.T) {
	_, err := checkIslandAggregateSourceV2(t, `
struct Box:
    owner: island
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(owner: core.island_new(64))
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        drop(box)
        return bytes[0]
`)
	if err == nil || !strings.Contains(err.Error(), "cannot use consumed value 'bytes'") {
		t.Fatalf("stale aggregate borrow = %v", err)
	}
}

func checkIslandAggregateSourceV2(t *testing.T, source string) (*CheckedProgram, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "aggregate-island.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	return CheckWorldOpt(world, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
}
