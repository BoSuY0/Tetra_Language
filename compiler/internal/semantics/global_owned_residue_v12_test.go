package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

const globalOwnedNamedStringV12 = `var storage: String = "initial".copy()
func fresh() -> String uses alloc, mem:
    return "replacement".copy()
func replace() -> Int uses alloc, mem:
    let next: String = fresh()
    storage = next
    return storage.len - 11
func main() -> Int uses alloc, mem:
    return replace()
`

const globalOwnedNamedSliceV12 = `var storage: []u8 = fill()
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func replace() -> Int uses alloc, mem:
    let next: []u8 = fill()
    storage = next
    return storage.len - 8
func main() -> Int uses alloc, mem:
    return replace()
`

const globalOwnedFieldV12 = `struct Box:
    data: []u8
var storage: Box = Box(data: fill())
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func replace() -> Int uses alloc, mem:
    let next: []u8 = fill()
    storage.data = next
    return storage.data.len - 8
func main() -> Int uses alloc, mem:
    return replace()
`

func TestGlobalOwnedResidueV12Admissions(t *testing.T) {
	for _, row := range []struct {
		name, source string
	}{
		{"empty_string", strings.Replace(globalOwnedNamedStringV12,
			`var storage: String = "initial".copy()`, "var storage: String", 1)},
		{"named_string", globalOwnedNamedStringV12},
		{"named_slice", globalOwnedNamedSliceV12},
		{"single_field", globalOwnedFieldV12},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked, world, err := checkGlobalRootsSourceV7(t, row.source, true, true)
			if err != nil {
				t.Fatal(err)
			}
			if row.name == "empty_string" && world.ByModule[world.EntryModule].Globals[0].Init != nil {
				t.Fatal("construction changed the source global initializer")
			}
			found := false
			for _, fn := range checked.Funcs {
				if !strings.HasSuffix(fn.Name, ".replace") {
					continue
				}
				found = true
				for _, stmt := range fn.Decl.Body {
					if local, ok := stmt.(*frontend.LetStmt); ok && local.Name == "next" {
						t.Fatal("single-use owner local survived the checked construction")
					}
				}
				if len(fn.GlobalOwnedWritebacksV10) != 1 {
					t.Fatalf("writeback facts = %#v", fn.GlobalOwnedWritebacksV10)
				}
			}
			if !found {
				t.Fatal("checked replacement frame is missing")
			}
		})
	}
}

func TestGlobalOwnedResidueV12EmptyStringImageRoot(t *testing.T) {
	source := strings.Replace(globalOwnedNamedStringV12,
		`var storage: String = "initial".copy()`, "var storage: String", 1)
	checked, _, err := checkGlobalRootsSourceV7(t, source, true, true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, fn := range checked.Funcs {
		if fn.Name != checked.MainName {
			continue
		}
		for _, stmt := range fn.Decl.Body {
			local, ok := stmt.(*frontend.LetStmt)
			if !ok || !fn.GlobalOwnedRootsV10[local.Name] {
				continue
			}
			literal, image := local.Value.(*frontend.StringLitExpr)
			if image && len(literal.Value) == 0 {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("omitted String root did not become an empty image root")
	}
}

func TestGlobalOwnedResidueV12TransferRefusals(t *testing.T) {
	for _, row := range []struct {
		name, source, reason string
	}{
		{"used_after", strings.Replace(globalOwnedNamedStringV12,
			"return storage.len - 11", "return next.len - 11", 1),
			"disjoint-owner proof"},
		{"not_adjacent", strings.Replace(globalOwnedNamedStringV12,
			"    storage = next", "    let marker: Int = 0\n    storage = next", 1),
			"disjoint-owner proof"},
		{"mutable", strings.Replace(globalOwnedNamedStringV12,
			"    let next: String", "    var next: String", 1),
			"disjoint-owner proof"},
		{"field_has_sibling_owner", strings.Replace(
			strings.Replace(globalOwnedFieldV12, "    data: []u8",
				"    data: []u8\n    other: []u16", 1),
			"Box(data: fill())", "Box(data: fill(), other: core.make_u16(8))", 1),
			"general borrowed token writeback"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, row.source, true, true)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Fatalf("check = %v, want %q", err, row.reason)
			}
		})
	}
}

func TestGlobalOwnedResidueV12RequiresSelectedV2(t *testing.T) {
	for _, source := range []string{globalOwnedNamedStringV12, globalOwnedNamedSliceV12,
		globalOwnedFieldV12} {
		if _, _, err := checkGlobalRootsSourceV7(t, source, false, true); err == nil {
			t.Fatal("unselected checker admitted the V2 process-root construction")
		}
	}
}
