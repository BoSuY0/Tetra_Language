package semantics

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func globalWritebackSourceV10(kind string, forward bool) string {
	typeName, producer, observe := "[]"+kind, "core.make_"+kind+"(size)", "storage.len - size"
	header := ""
	if kind == "box" {
		header = "struct Box:\n    value: []u8\n    tag: Int\n"
		typeName = "Box"
		producer = "Box(value: core.make_u8(size), tag: size)"
		observe = "storage.value.len - storage.tag"
	}
	if kind == "string" {
		typeName, producer, observe = "String", `"replacement".copy()`, "storage.len - 11"
	}
	entry := "replace(65537)"
	if forward {
		entry = "forward(65537)"
	}
	source := header + fmt.Sprintf(`var storage: %s = fresh(65536)
func fresh(size: Int) -> %s uses alloc, mem:
    return %s
func replace(size: Int) -> Int uses alloc, mem:
    storage = fresh(size)
    return %s
func main() -> Int uses alloc, mem:
    return %s
`, typeName, typeName, producer, observe, entry)
	if forward {
		source += `func forward(size: Int) -> Int uses alloc, mem:
    return replace(size)
`
	}
	return source
}

func TestGlobalOwnedWritebackV10Check(t *testing.T) {
	for _, kind := range []string{"u8", "u16", "i32", "bool", "box", "string"} {
		for _, forward := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/forward-%t", kind, forward), func(t *testing.T) {
				source := globalWritebackSourceV10(kind, forward)
				checked, world, err := checkGlobalRootsSourceV7(t, source, true, true)
				if err != nil {
					t.Fatal(err)
				}
				if len(world.ByModule[world.EntryModule].Globals) != 1 {
					t.Fatal("construction changed the original global storage")
				}
				for _, fn := range checked.Funcs {
					if strings.HasSuffix(fn.Name, ".fresh") &&
						(fn.GlobalOwnedRootsV10 != nil || fn.GlobalOwnedWritebacksV10 != nil) {
						t.Fatal("unrelated producer acquired private process-root facts")
					}
					if !strings.HasSuffix(fn.Name, ".replace") &&
						!strings.HasSuffix(fn.Name, ".forward") {
						continue
					}
					index := len(fn.Decl.Params) - 1
					if !GlobalOwnedInoutReleaseV10(checked, fn.Name, index) ||
						checked.FuncSigs[fn.Name].ParamReleaseDescriptors[index] == nil {
						t.Fatalf("%s has no checked writeback authority", fn.Name)
					}
				}
			})
		}
	}
}

func TestGlobalOwnedWritebackV10Refusals(t *testing.T) {
	base := globalWritebackSourceV10("u16", true)
	for _, row := range []struct{ name, source, reason string }{
		{"borrowed_alias", strings.Replace(base, "storage = fresh(size)",
			"storage = storage", 1), "cannot be moved"},
		{"unsafe_sibling", strings.Replace(base, "return replace(size)",
			"let alias: []u16 = storage\n    return replace(size)", 1),
			"cannot be moved"},
		{"throwing", strings.Replace(base, "func replace(size: Int) -> Int",
			"func replace(size: Int) -> Int throws Int", 1), "throwing boundary"},
		{"borrowed_sibling", strings.Replace(base, "func replace(size: Int)",
			"func replace(size: Int, view: borrow []u16)", 1), "disjoint-owner proof"},
		{"immutable_image_string", strings.Replace(globalWritebackSourceV10("string", true),
			"var storage: String = fresh(65536)", `val storage: String = "initial"`, 1),
			"cannot assign to val 'storage'"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, row.source, true, true)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Fatalf("check = %v, want %q", err, row.reason)
			}
		})
	}
}

func TestGlobalOwnedWritebackV10Producers(t *testing.T) {
	base := globalWritebackSourceV10("box", true)
	for _, row := range []struct{ name, source string }{
		{"literal_initializer", strings.Replace(base, "var storage: Box = fresh(65536)",
			"var storage: Box = Box(value: core.make_u8(65536), tag: 65536)", 1)},
		{"literal_replacement", strings.Replace(base, "storage = fresh(size)",
			"storage = Box(value: core.make_u8(size), tag: size)", 1)},
		{"typed_intrinsic", strings.Replace(globalWritebackSourceV10("u16", true),
			"storage = fresh(size)", "storage = core.make_u16(size)", 1)},
		{"string_intrinsic", strings.Replace(globalWritebackSourceV10("string", true),
			"storage = fresh(size)", `storage = "replacement".copy()`, 1)},
		{"conditional", strings.Replace(base, "    storage = fresh(size)",
			"    if size > 0:\n        storage = fresh(size)", 1)},
		{"borrowed_string_copy", `var storage: String = duplicate("initial")
func duplicate(text: borrow String) -> String uses alloc, mem:
    return text.copy()
func length() -> Int:
    return storage.len
func main() -> Int uses alloc, mem:
    storage = duplicate("replacement")
    return length() - 11
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, row.source, true, true)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGlobalOwnedWritebackV10RequiresSelectedV2(t *testing.T) {
	for _, kind := range []string{"u16", "box", "string"} {
		t.Run(kind, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, globalWritebackSourceV10(kind, true),
				false, true)
			if err == nil {
				t.Fatal("unselected checker acquired process-root writeback authority")
			}
		})
	}
}

func TestGlobalOwnedWritebackV10LayoutGuards(t *testing.T) {
	for _, mode := range []string{"valid", "opaque", "guarded", "missing", "cycle"} {
		t.Run(mode, func(t *testing.T) {
			program, _, err := checkGlobalRootsSourceV7(t,
				globalWritebackSourceV10("box", true), true, true)
			if err != nil {
				t.Fatal(err)
			}
			sig := program.FuncSigs["app.main.replace"]
			index := len(sig.ParamTypes) - 1
			id := sig.ParamReleaseDescriptors[index].DescriptorID
			for i := range program.ReleaseDescriptors {
				descriptor := &program.ReleaseDescriptors[i]
				if descriptor.ID != id {
					continue
				}
				switch mode {
				case "opaque":
					descriptor.Action.Kind = releasecontract.ReleaseActionKind("opaque")
				case "guarded":
					descriptor.Guards = []releasecontract.ReleaseGuardV1{{}}
				case "missing":
					descriptor.ID = "missing"
				case "cycle":
					descriptor.Children[0].DescriptorID = id
				}
			}
			if got := globalOwnedWritebackLayoutV10(program, sig, index); got != (mode == "valid") {
				t.Fatalf("layout selection = %t for %s", got, mode)
			}
		})
	}
}
