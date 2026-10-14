package semantics

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func aggregateIslandBorrowSourceV10(declarations, typeName, path, body string) string {
	return declarations + fmt.Sprintf(`
func view(box: borrow %s) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
%s
func main() -> Int:
    return 0
`, typeName, strings.ReplaceAll(body, "$field", path))
}

func TestIslandAggregateBorrowMakeV10Admission(t *testing.T) {
	for _, test := range []struct{ name, declarations, typeName, path string }{
		{"direct", "struct Box:\n    value: island\n", "Box", "box.value"},
		{"offset", "struct Box:\n    marker: Int\n    value: island\n", "Box", "box.value"},
		{"generic", "struct Box<T>:\n    value: T\n", "Box<island>", "box.value"},
		{"nested", "struct Inner:\n    value: island\nstruct Box:\n    inner: Inner\n",
			"Box", "box.inner.value"},
		{"siblings", "struct Box:\n    left: island\n    right: island\n", "Box", "box.right"},
	} {
		for _, alias := range []bool{false, true} {
			for _, explicit := range []bool{false, true} {
				name := fmt.Sprintf("%s/alias-%t/v2-%t", test.name, alias, explicit)
				t.Run(name, func(t *testing.T) {
					body := "        return core.island_make_u8($field, 2)"
					if alias {
						body = "        let local: island = $field\n" +
							"        return core.island_make_u8(local, 2)"
					}
					source := aggregateIslandBorrowSourceV10(test.declarations,
						test.typeName, test.path, body)
					err := checkIslandBorrowedMakeSourceV2(source, explicit)
					if explicit || alias {
						if err != nil {
							t.Fatal(err)
						}
					} else if err == nil || !strings.Contains(err.Error(),
						"cannot be passed to non-borrow parameter 1 of 'core.island_make_u8'") {
						t.Fatalf("source-only default check=%v, want predecessor boundary", err)
					}
				})
			}
		}
	}
}

func TestIslandAggregateBorrowMakeV10OperandMutations(t *testing.T) {
	for _, mutation := range []string{
		"valid", "default", "noncanonical", "wrong-intrinsic", "wrong-operand",
		"wrong-type", "wrong-region", "missing-region-row", "wrong-region-param",
		"wrong-owner", "unknown-field", "nonstruct-root", "wrong-field-type",
		"missing-resource", "wrong-resource-param", "wrong-resource-path",
		"not-borrow", "missing-param", "cyclic-alias", "unknown-resource",
	} {
		t.Run(mutation, func(t *testing.T) {
			state := &regionState{
				explicitMemoryRuntimeV2: true, canonicalAggregateReleaseV1: true,
				borrowedParamRegion: map[int]string{-2: "box"},
				paramRegionIndex:    map[int]int{-2: 0},
				regionVars:          map[string]int{"box": -2},
				paramNames:          []string{"box"}, paramOwnership: []string{"borrow"},
				resourceVars:       map[string]int{"box.value": 1},
				resourceParamIndex: map[int]int{1: 0},
				resourceParamPath:  map[int]string{1: "value"},
			}
			locals := map[string]LocalInfo{"box": {TypeName: "Box"}}
			types := map[string]*TypeInfo{"Box": {Kind: TypeStruct,
				FieldMap: map[string]FieldInfo{"value": {TypeName: "island"}}}}
			arg := frontend.Expr(&frontend.FieldAccessExpr{
				Base: &frontend.IdentExpr{Name: "box"}, Field: "value"})
			name, index, argType, region := "core.island_make_u8", 0, "island", -2
			switch mutation {
			case "default":
				state.explicitMemoryRuntimeV2 = false
			case "noncanonical":
				state.canonicalAggregateReleaseV1 = false
			case "wrong-intrinsic":
				name = "core.island_reset"
			case "wrong-operand":
				index = 1
			case "wrong-type":
				argType = "ptr"
			case "wrong-region":
				region = -3
			case "missing-region-row":
				delete(state.paramRegionIndex, -2)
			case "wrong-region-param":
				state.paramRegionIndex[-2] = 1
			case "wrong-owner":
				state.borrowedParamRegion[-2] = "other"
			case "unknown-field":
				delete(types["Box"].FieldMap, "value")
			case "nonstruct-root":
				types["Box"].Kind = TypeOptional
			case "wrong-field-type":
				types["Box"].FieldMap["value"] = FieldInfo{TypeName: "ptr"}
			case "missing-resource":
				delete(state.resourceVars, "box.value")
			case "wrong-resource-param":
				state.resourceParamIndex[1] = 1
			case "wrong-resource-path":
				state.resourceParamPath[1] = "other"
			case "not-borrow":
				state.paramOwnership[0] = "consume"
			case "missing-param":
				state.paramNames = nil
			case "cyclic-alias":
				state.ownershipAliases = map[string]string{"box.value": "box.value"}
			case "unknown-resource":
				state.unknownResources = map[int]bool{1: true}
			}
			_, got := islandMakeAggregateBorrowRegionV10(name, index, arg, argType, region,
				locals, types, state)
			if got != (mutation == "valid") {
				t.Fatalf("field operand proof=%t for mutation %s", got, mutation)
			}
		})
	}
}

func TestIslandAggregateBorrowMakeV10ClosedBodyRefusals(t *testing.T) {
	for _, test := range []struct{ name, body string }{
		{"intermediate slice", "        let view: []u8 = core.island_make_u8($field, 2)\n" +
			"        return view"},
		{"extra operation", "        let marker: Int = 1\n" +
			"        return core.island_make_u8($field, 2)"},
		{"empty", "        return core.island_make_u8($field, 0)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := aggregateIslandBorrowSourceV10("struct Box:\n    value: island\n",
				"Box", "box.value", test.body)
			err := checkIslandBorrowedMakeSourceV2(source, true)
			want := "borrowed Island field allocation requires the checked " +
				"single-parameter allocation-return body and exact owner summary"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("unproved aggregate borrower=%v, want exact body boundary", err)
			}
		})
	}
}

func TestIslandAggregateBorrowMakeV10ViewRefusals(t *testing.T) {
	view := aggregateIslandBorrowSourceV10("struct Box:\n    value: island\n",
		"Box", "box.value", "        return core.island_make_u8($field, 2)")
	view = strings.TrimSuffix(view, "func main() -> Int:\n    return 0\n")
	for _, test := range []struct{ name, caller, want string }{
		{name: "read after field release", caller: `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: Box = Box(value: owner)
        let bytes: []u8 = view(box)
        drop(box.value)
        return bytes[0]
`, want: "cannot use consumed value 'bytes'"},
		{name: "read after field replacement", caller: `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var box: Box = Box(value: owner)
        let bytes: []u8 = view(box)
        box.value = core.island_new(64)
        return bytes[0]
`, want: "borrowed Island view 'bytes' cannot be used after owner replacement at"},
		{name: "caller frame borrow escape", caller: `func bad() -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: Box = Box(value: owner)
        return view(box)
func main() -> Int:
    return 0
`, want: "borrow result requires caller storage from a borrow or inout parameter"},
		{name: "caller owned escape", caller: `func bad() -> []u8
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: Box = Box(value: owner)
        return view(box)
func main() -> Int:
    return 0
`, want: "borrowed slice return requires '-> borrow []u8' or '.copy()'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkIslandBorrowedMakeSourceV2(view+test.caller, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("aggregate view check=%v, want precise %q refusal", err, test.want)
			}
		})
	}
	t.Run("sibling release preserves exact owner", func(t *testing.T) {
		view := aggregateIslandBorrowSourceV10(
			"struct Box:\n    left: island\n    right: island\n", "Box", "box.right",
			"        return core.island_make_u8($field, 2)")
		view = strings.TrimSuffix(view, "func main() -> Int:\n    return 0\n")
		caller := `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let left: island = core.island_new(64)
        let right: island = core.island_new(64)
        let box: Box = Box(left: left, right: right)
        let bytes: []u8 = view(box)
        drop(box.left)
        let value: Int = bytes[0]
        drop(box.right)
        return value
`
		if err := checkIslandBorrowedMakeSourceV2(view+caller, true); err != nil {
			t.Fatal(err)
		}
	})
}
