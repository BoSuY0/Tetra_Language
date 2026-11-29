package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestCollectionNestedSourcesV7(t *testing.T) {
	prefix := `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func main() -> Int uses alloc, mem:
    var outer: [][][]u8 = core.collection_new<[][]u8>(2)
    var inner: [][]u8 = core.collection_new<[]u8>(2)
    let bytes: []u8 = fill()
    inner[0] = bytes
    outer[0] = inner
`
	for _, test := range []struct{ name, body, diagnostic string }{
		{"drop_partial", "    return 0\n", ""},
		{"take_restore", `    var moved: [][]u8 = outer[0]
    let leaf: []u8 = moved[0]
    let size: Int = leaf.len
    moved[0] = leaf
    outer[0] = moved
    return size - 8
`, ""},
		{"uninitialized", "    let bad: [][]u8 = outer[1]\n    return 0\n",
			"locally initialized stable slot"},
		{"consumed_length", "    return inner.len\n", ""},
		{"dropped_length", "    drop(outer)\n    return outer.len\n", "used after consume"},
		{"copy", "    let copied: [][][]u8 = outer\n    return 0\n", "copies require"},
		{"replace", "    outer = core.collection_new<[][]u8>(2)\n    return 0\n",
			"header replacement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(prefix+test.body), "nested-collection.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if test.diagnostic == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v; want %q", err, test.diagnostic)
			}
		})
	}
}
