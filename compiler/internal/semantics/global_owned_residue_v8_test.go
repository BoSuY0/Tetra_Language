package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

const fixedOwnedGlobalV8 = `var storage: [2][]u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(65536)
func main() -> Int uses alloc, mem:
    let first: []u8 = fresh()
    storage[0] = first
    let second: []u8 = fresh()
    storage[0] = second
    return storage.len - 2
`

const fixedOwnedLocalV8 = `func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(65536)
func main() -> Int uses alloc, mem:
    var storage: [2][]u8 = core.collection_new<[]u8>(2)
    let first: []u8 = fresh()
    storage[0] = first
    return storage.len - 2
`

const globalCalleeReplaceV8 = `var storage: []u8 = fresh()
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(65536)
func replace() -> Int uses alloc, mem:
    storage = fresh()
    return storage.len - 65536
func main() -> Int uses alloc, mem:
    return replace()
`

const globalCollectionV8 = `struct Box:
    value: []u8
var storage: []Box = core.collection_new<Box>(2)
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(65536)
func main() -> Int uses alloc, mem:
    let first: Box = Box(value: fresh())
    storage[0] = first
    let second: Box = Box(value: fresh())
    storage[0] = second
    return storage.len - 2
`

func TestGlobalOwnedResidueV8Check(t *testing.T) {
	for _, row := range []struct{ name, source string }{
		{"global_array", fixedOwnedGlobalV8},
		{"local_array", fixedOwnedLocalV8},
		{"callee_replacement", globalCalleeReplaceV8},
		{"callee_intrinsic", strings.Replace(globalCalleeReplaceV8,
			"storage = fresh()", "storage = core.make_u8(65536)", 1)},
		{"owned_elements", globalCollectionV8},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked, world, err := checkGlobalRootsSourceV7(t, row.source, true, true)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := checkGlobalRootsSourceV7(t, row.source, false, true); err == nil {
				t.Fatal("Auto unexpectedly admitted the new source construction")
			}
			for _, fn := range checked.Funcs {
				if !fn.ExplicitMemoryRuntimeV2 {
					t.Fatal("lost checked explicit selector")
				}
			}
			if _, err := CheckWorldOpt(world, CheckOptions{RequireMain: true}); err == nil {
				t.Fatal("explicit construction changed default source replay")
			}
			if row.name == "global_array" {
				global := world.ByModule[world.EntryModule].Globals[0]
				if global.Type.Kind != frontend.TypeRefArray || global.Type.Len != 2 {
					t.Fatal("private backing changed the source array type")
				}
			}
		})
	}
}

func TestGlobalOwnedResidueV8FixedArrayQuarantine(t *testing.T) {
	for _, row := range []struct {
		name            string
		frame, explicit bool
		wantRefusal     bool
	}{
		{"ordinary", false, true, false},
		{"default", true, false, false},
		{"constructed", true, true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			program := &CheckedProgram{
				Funcs: []CheckedFunc{{Name: "main", Decl: &frontend.FuncDecl{},
					ExplicitMemoryRuntimeV2: row.explicit, CanonicalAggregateReleaseV1: true}},
				FuncSigs: map[string]FuncSig{"main": {
					ReleaseLifecycleUnsupported: "release lifecycle unsupported: aggregate transfer",
				}},
			}
			err := validateFixedArrayContractsV8(program, map[string]bool{"main": row.frame})
			if (err != nil) != row.wantRefusal {
				t.Fatalf("quarantine = %v, want refusal %t", err, row.wantRefusal)
			}
		})
	}
}

func TestGlobalOwnedResidueV8Refusals(t *testing.T) {
	for _, row := range []struct{ name, source, reason string }{
		{"wrong_length", strings.ReplaceAll(fixedOwnedLocalV8, "(2)", "(3)"), "exact length"},
		{"forwarded_writeback", strings.Replace(globalCalleeReplaceV8,
			"return replace()", "return forward()", 1) + `func forward() -> Int uses alloc, mem:
    return replace()
`, "requires a named local owner"},
		{"header_replace", strings.Replace(fixedOwnedLocalV8, "    return storage.len - 2",
			"    storage = core.collection_new<[]u8>(2)\n    return 0", 1),
			"fixed array headers cannot be replaced"},
		{"header_alias", strings.Replace(fixedOwnedLocalV8, "    return storage.len - 2",
			"    let alias: [][]u8 = storage\n    return 0", 1), "header aliases or moves"},
		{"array_consume", strings.Replace(fixedOwnedLocalV8, "    return storage.len - 2",
			"    return dispose(storage)", 1) + `func dispose(x: consume [2][]u8) -> Int:
    return 0
`, "exact fixed array type"},
		{"array_return", strings.Replace(strings.Replace(fixedOwnedLocalV8,
			"func main() -> Int", "func step() -> [2][]u8", 1),
			"return storage.len - 2", "return storage", 1) + `func main() -> Int:
    return 0
`, "array return needs a fixed-length release ABI"},
		{"wrong_borrow_length", fixedOwnedLocalV8 + `func inspect(x: borrow [3][]u8) -> Int:
    return x.len
`, "exact fixed array type"},
		{"borrowed_storage_mix", fixedOwnedLocalV8 + `func inspect(x: borrow [2][]u8) -> Int:
    return x.len
func other(x: borrow [2][]u8) -> Int:
    return inspect(x)
`, "mix image storage"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := row.source
			if row.name == "wrong_borrow_length" || row.name == "borrowed_storage_mix" {
				source = strings.Replace(source, "return storage.len - 2", "return inspect(storage) - 2", 1)
			}
			_, _, err := checkGlobalRootsSourceV7(t, source, true, true)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Fatalf("check = %v, want %q", err, row.reason)
			}
		})
	}
}
