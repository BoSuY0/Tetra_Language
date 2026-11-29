package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestNominalOptionalCollectionLayoutStaysOnCheckedRootV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fetch() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var items: [](Box?) = core.collection_new<Box?>(2)
    let present: Box? = Box(member: fetch())
    items[0] = present
    let empty: Box? = none
    items[1] = empty
    return items.len - 2
func adjacent(seed: [3]Int) -> Int uses alloc, mem:
    var scalars: [3]Int = seed
    let original: Box = Box(member: fetch())
    let alias: Box? = original
    return scalars[0]
`
	file, err := frontend.ParseFile([]byte(source), "nominal-optional.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	types := checked.Types
	root := types["[](Box?)"]
	if !IsNominalOptionalCollectionV4(root) || root.Kind != TypeSlice ||
		root.CollectionElement.OptionalV4.Leaves[0].Path != "value/member" ||
		root.CollectionValue != nil {
		t.Fatalf("nominal layout is not confined to the checked backing: %#v", root)
	}
	optional := types["Box?"]
	if optional == nil || optional.Kind != TypeOptional || optional.CollectionValue != nil ||
		isSupportedCollectionElemTypeV1(optional, types, true) {
		t.Fatalf("standalone optional published collection element authority: %#v", optional)
	}
	array := types["[3]i32"]
	if array == nil || array.Kind != TypeArray || array.ElemType != "i32" ||
		array.CollectionElement == nil || array.CollectionElement.Stride != 4 ||
		array.CollectionElement.OptionalV4 != nil {
		t.Fatalf("scalar fixed array lost its ordinary layout: %#v", array)
	}
	locals := map[string]map[string]LocalInfo{}
	for _, fn := range checked.Funcs {
		locals[fn.Name] = fn.Locals
	}
	if locals["main"]["items"].TypeName != root.Name ||
		locals["adjacent"]["alias"].TypeName != optional.Name ||
		locals["adjacent"]["scalars"].TypeName != array.Name {
		t.Fatal("the checked locals did not retain their distinct container and value types")
	}
}
