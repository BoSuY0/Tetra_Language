package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestCollectionEnumSourcePositionsV7(t *testing.T) {
	prefix := `enum Packet:
    case bytes([]u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let first: Packet = Packet.bytes(fill())
    xs[0] = first
`
	for _, test := range []struct{ name, body, diagnostic string }{
		{"branch", "    if xs.len > 0:\n        let empty: Packet = Packet.empty\n" +
			"        xs[0] = empty\n    return 0\n", ""},
		{"intrinsic_payload", "    let direct: Packet = Packet.bytes(core.make_u8(8))\n" +
			"    xs[1] = direct\n    return 0\n", ""},
		{"empty_put", "    let empty: Packet = Packet.empty\n    xs[1] = empty\n    return 0\n", ""},
		{"source_after_put", "    let copy: Packet = first\n    return 0\n", "used after consume"},
		{"take", "    let moved: Packet = xs[0]\n    return 0\n", ""},
		{"root_copy", "    let copy: []Packet = xs\n    return 0\n", "local collection_new birth"},
		{"inline_put", "    xs[1] = Packet.empty\n    return 0\n", ""},
		{"replace", "    xs = core.collection_new<Packet>(2)\n    return 0\n",
			"only local put, take and len"},
		{"mutable_index", "    var index: Int = 1\n    let empty: Packet = Packet.empty\n" +
			"    xs[index] = empty\n    return 0\n", ""},
		{"mutable_take", "    var index: Int = 0\n    let moved: Packet = xs[index]\n" +
			"    return 0\n", "locally initialized stable slot"},
		{"unstable_put_with_hole", "    let moved: Packet = xs[0]\n    var index: Int = 0\n" +
			"    xs[index] = moved\n    return 0\n", "restored"},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(prefix+test.body), "enum-collection.tetra")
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
			} else if err == nil ||
				!strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v; want %q", err, test.diagnostic)
			}
		})
	}
}
