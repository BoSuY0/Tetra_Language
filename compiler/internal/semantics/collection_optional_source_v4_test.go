package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestCollectionOptionalSourcePositionsV4(t *testing.T) {
	prefix := `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(2)
`
	for _, test := range []struct {
		name, body, diagnostic string
	}{
		{"some_and_none", `    let some: []u8? = fill()
    xs[0] = some
    let empty: []u8? = none
    xs[1] = empty
    return 0
`, ""},
		{"take_restore", `    let empty: []u8? = none
    xs[0] = empty
    let taken: []u8? = xs[0]
    xs[0] = taken
    return 0
`, ""},
		{"literal_none", "    xs[0] = none\n    return 0\n",
			collectionOptionalPutSourceDiagnosticV4},
		{"direct_call_put", "    xs[0] = fill()\n    return 0\n",
			collectionOptionalPutSourceDiagnosticV4},
		{"source_copy", `    let empty: []u8? = none
    let copy: []u8? = empty
    xs[0] = copy
    return 0
`, collectionOptionalPutSourceDiagnosticV4},
		{"source_after_put", `    let empty: []u8? = none
    xs[0] = empty
    if let stale = empty:
        return stale.len
    return 0
`, "used after consume"},
		{"source_twice", `    let empty: []u8? = none
    xs[0] = empty
    xs[1] = empty
    return 0
`, "used after consume"},
		{"loop_carried_source", `    let empty: []u8? = none
    var i: Int = 0
    while i < 2:
        xs[0] = empty
        i = i + 1
    return 0
`, "used after consume"},
		{"take_assignment", `    let empty: []u8? = none
    xs[0] = empty
    var moved: []u8? = none
    moved = xs[0]
    return 0
`, "optional collection take requires a new local"},
		{"root_copy", "    let copy: []([]u8?) = xs\n    return 0\n",
			"direct local collection_new birth"},
		{"root_replace", `    xs = core.collection_new<[]u8?>(2)
    return 0
`, "root replacement is not supported"},
		{"for_collection", `    for item in xs:
        if let value = item:
            return value.len
    return 0
`, "local index and len operations"},
		{"source_replace", `    var empty: []u8? = none
    empty = fill()
    xs[0] = empty
    return 0
`, "put source replacement is not supported"},
		{"active_index_view_put", `    let some: []u8? = fill()
    xs[0] = some
    if let view = xs[0]:
        let empty: []u8? = none
        xs[0] = empty
        return view.len
    return 0
`, "put while a payload view is active"},
		{"payload_view_copy", `    let some: []u8? = fill()
    xs[0] = some
    if let view = xs[0]:
        let copy: []u8 = view
        return copy.len
    return 0
`, "payload view supports only local scalar reads"},
		{"deferred_put", `    let empty: []u8? = none
    defer:
        xs[0] = empty
    return 0
`, "put in this source position is not supported"},
		{"unsafe_put", `    let empty: []u8? = none
    unsafe:
        xs[0] = empty
    return 0
`, "put in this source position is not supported"},
		{"indexed_none_comparison", `    let empty: []u8? = none
    xs[0] = empty
    if xs[0] == none:
        return 0
    return 1
`, "new local or a guarded observation"},
		{"uninitialized_read", `    if let view = xs[0]:
        return view.len
    return 0
`, "read requires an initialized stable slot"},
		{"immutable_initialized_index", `    let index: Int = 0
    let empty: []u8? = none
    xs[index] = empty
    if let unexpected = xs[index]:
        return 1
    return 0
`, ""},
		{"mutable_put_index", `    var index: Int = 0
    let empty: []u8? = none
    xs[index] = empty
    return 0
`, ""},
		{"mutable_put_index_read", `    var index: Int = 0
    let empty: []u8? = none
    xs[index] = empty
    if let unexpected = xs[index]:
        return 1
    return 0
`, "read requires an initialized stable slot"},
		{"one_branch_initialized", `    let flag: Bool = true
    if flag:
        let empty: []u8? = none
        xs[0] = empty
    if let unexpected = xs[0]:
        return 1
    return 0
`, "read requires an initialized stable slot"},
		{"zero_loop_initialized", `    var i: Int = 0
    while i < 0:
        let empty: []u8? = none
        xs[0] = empty
        i = i + 1
    if let unexpected = xs[0]:
        return 1
    return 0
`, "read requires an initialized stable slot"},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(prefix+test.body), "optional-position.tetra")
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
				t.Fatalf("checker = %v; want %q", err, test.diagnostic)
			}
		})
	}
}

func TestCollectionOptionalSourceExplicitOnlyV4(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		file, err := frontend.ParseFile([]byte(`func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(2)
    let empty: []u8? = none
    xs[0] = empty
    return 0
`), "optional-lane.tetra")
		if err != nil {
			t.Fatal(err)
		}
		_, err = CheckWorldOpt(&module.World{
			EntryModule: file.Module, Files: []*frontend.FileAST{file},
			ByModule: map[string]*frontend.FileAST{file.Module: file},
		}, CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: explicit,
		})
		if (err == nil) != explicit {
			t.Fatalf("explicit=%v checker=%v", explicit, err)
		}
	}
}

func TestCollectionOptionalTakeMaterializationV4(t *testing.T) {
	for _, test := range []struct {
		name string
		want bool
	}{
		{"checked_optional", true}, {"default", false}, {"auto", false},
		{"nonlocal", false}, {"field_base", false}, {"wrong_type", false},
		{"changed_guard", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			types := baseTypes()
			optional, err := ensureTypeInfo("[]u8?", types)
			if err != nil || !admitCollectionOptionalElementV4(optional, types, true) {
				t.Fatalf("checked optional layout: %v", err)
			}
			root, err := ensureCanonicalCollectionTypeInfoV1("[]([]u8?)", types)
			if err != nil {
				t.Fatal(err)
			}
			scan := releaseDataflowBoundaryV1{
				canonicalAggregates: true, explicitDeferredReleaseV2: true, types: types,
				locals: map[string]bool{"xs": true}, localTypes: map[string]string{"xs": root.Name},
			}
			index := &frontend.IndexExpr{Base: &frontend.IdentExpr{Name: "xs"}}
			name := optional.Name
			switch test.name {
			case "default":
				scan.canonicalAggregates = false
			case "auto":
				scan.explicitDeferredReleaseV2 = false
			case "nonlocal":
				scan.locals["xs"] = false
			case "field_base":
				index.Base = &frontend.FieldAccessExpr{
					Base: &frontend.IdentExpr{Name: "bag"}, Field: "items",
				}
			case "wrong_type":
				name = "[]i32?"
			case "changed_guard":
				root.CollectionElement.OptionalV4.TagOffset = 0
			}
			if got := scan.collectionOptionalTakeMaterializationV4(name, index); got != test.want {
				t.Fatalf("materialization=%v; want %v", got, test.want)
			}
		})
	}
}
