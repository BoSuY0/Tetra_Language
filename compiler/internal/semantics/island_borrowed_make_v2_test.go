package semantics

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkIslandBorrowedMakeSourceV2(source string, explicit bool) error {
	file, err := frontend.ParseFile([]byte(source), "borrowed-island.tetra")
	if err != nil {
		return err
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: explicit,
	})
	return err
}

func islandBorrowedMakeSourceV2(element, body, use string) string {
	return fmt.Sprintf(`func view(owner: borrow island) -> borrow []%s
uses alloc, islands, mem:
    unsafe:
%s
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []%s = view(owner)
%s
        drop(owner)
        return 0
`, element, body, element, use)
}

func TestIslandBorrowedMakeV2Admission(t *testing.T) {
	for _, element := range []string{"u8", "u16", "i32", "bool"} {
		for _, alias := range []bool{false, true} {
			for _, explicit := range []bool{false, true} {
				name := fmt.Sprintf("%s/alias-%t/explicit-%t", element, alias, explicit)
				t.Run(name, func(t *testing.T) {
					body := "        return core.island_make_" + element + "(owner, 2)"
					if alias {
						body = "        let alias: island = owner\n" +
							"        let bytes: []" + element + " = core.island_make_" +
							element + "(alias, 2)\n        return bytes"
					}
					source := islandBorrowedMakeSourceV2(element, body,
						"        let size: Int = bytes.len")
					err := checkIslandBorrowedMakeSourceV2(source, explicit)
					if explicit {
						if err != nil {
							t.Fatal(err)
						}
					} else if err == nil || !strings.Contains(err.Error(),
						"cannot be passed to non-borrow parameter 1 of 'core.island_make_") {
						t.Fatalf("default check=%v, want exact predecessor call boundary", err)
					}
				})
			}
		}
	}
}

func TestIslandBorrowedMakeV2OperandProof(t *testing.T) {
	for _, test := range []struct {
		name   string
		call   string
		index  int
		typeID string
		region int
		root   string
		v2     bool
		canon  bool
		want   bool
	}{
		{"u8", "core.island_make_u8", 0, "island", -2, "island", true, true, true},
		{"u16", "core.island_make_u16", 0, "island", -2, "island", true, true, true},
		{"i32", "core.island_make_i32", 0, "island", -2, "island", true, true, true},
		{"bool", "core.island_make_bool", 0, "island", -2, "island", true, true, true},
		{"default", "core.island_make_u8", 0, "island", -2, "island", false, true, false},
		{"noncanonical", "core.island_make_u8", 0, "island", -2, "island", true, false, false},
		{"length operand", "core.island_make_u8", 1, "island", -2, "island", true, true, false},
		{"wrong type", "core.island_make_u8", 0, "ptr", -2, "island", true, true, false},
		{"unknown region", "core.island_make_u8", 0, "island", -3, "island", true, true, false},
		{"no region", "core.island_make_u8", 0, "island", regionNone, "island", true, true, false},
		{"aggregate root", "core.island_make_u8", 0, "island", -2, "Box", true, true, false},
		{"missing root", "core.island_make_u8", 0, "island", -2, "", true, true, false},
		{"reset", "core.island_reset", 0, "island", -2, "island", true, true, false},
		{"heap allocation", "core.make_u8", 0, "island", -2, "island", true, true, false},
		{"unknown intrinsic", "core.island_make_ptr", 0, "island", -2, "island", true, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := &regionState{
				explicitMemoryRuntimeV2: test.v2, canonicalAggregateReleaseV1: test.canon,
				borrowedParamRegion: map[int]string{-2: "owner"},
			}
			locals := map[string]LocalInfo{"owner": {TypeName: test.root}}
			if test.root == "" {
				delete(locals, "owner")
			}
			got := islandMakeBorrowOperandV2(test.call, test.index,
				test.typeID, test.region, locals, state)
			if got != test.want {
				t.Fatalf("borrow operand admission=%t, want %t", got, test.want)
			}
		})
	}
}

func TestIslandBorrowedMakeV2EscapeRefusals(t *testing.T) {
	for _, test := range []struct{ name, source, want string }{
		{"drop borrowed owner", `func misuse(owner: borrow island) -> Int:
    drop(owner)
    return 0
func main() -> Int:
    return 0
`, "drop requires an owned value, but 'owner' is borrowed"},
		{"reset borrowed owner", `func misuse(owner: borrow island) -> Int
uses alloc, islands, mem:
    unsafe:
        let next: island = core.island_reset(owner)
        return 0
func main() -> Int:
    return 0
`, "borrowed value derived from 'owner' cannot be consumed by 'core.island_reset'"},
		{"owned return", `func misuse(owner: borrow island) -> []u8
uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(owner, 2)
func main() -> Int:
    return 0
`, "borrowed slice return requires '-> borrow []u8' or '.copy()'"},
		{"read after release", `func view(owner: borrow island) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(owner, 2)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = view(owner)
        drop(owner)
        return bytes[0]
`, "cannot use consumed value 'bytes'"},
		{"caller frame borrow escape", `func view(owner: borrow island) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(owner, 2)
func bad() -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        return view(owner)
func main() -> Int:
    return 0
`, "borrow result requires caller storage from a borrow or inout parameter"},
		{"caller owned escape", `func view(owner: borrow island) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(owner, 2)
func bad() -> []u8
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        return view(owner)
func main() -> Int:
    return 0
`, "borrowed slice return requires '-> borrow []u8' or '.copy()'"},
		{"unproven optional aggregate root", `struct Box:
    owner: island
func bad(box: borrow Box?) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        if let value = box:
            return core.island_make_u8(value.owner, 2)
        return core.make_u8(0)
func main() -> Int:
    return 0
`, "borrowed value derived from 'box' cannot be passed to non-borrow parameter 1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkIslandBorrowedMakeSourceV2(test.source, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("check=%v, want precise %q refusal", err, test.want)
			}
			t.Logf("check-time refusal: %v", err)
		})
	}
}
