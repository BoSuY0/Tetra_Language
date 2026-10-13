package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const globalRootsSourceV7 = `var storage: []u8 = core.make_u8(4)
func mutate() -> Int:
    storage[0] = 19
    return storage[0]
func read() -> Int:
    return mutate()
func main() -> Int uses alloc, mem:
    storage = core.make_u8(8)
    return read() - 19
`

func checkGlobalRootsSourceV7(t *testing.T, source string, explicit, canonical bool,
) (*CheckedProgram, *module.World, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte("module app.main\n"+source), "global-v7.tetra")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	world := &module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := CheckWorldOpt(world, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: canonical,
		ExplicitMemoryRuntimeV2: explicit,
	})
	return checked, world, err
}

func TestGlobalOwnedProcessRootsV7ExplicitSelection(t *testing.T) {
	for _, row := range []struct {
		name                string
		explicit, canonical bool
	}{
		{"default", false, false},
		{"auto_canonical", false, true},
		{"explicit_without_canonical", true, false},
		{"explicit", true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked, world, err := checkGlobalRootsSourceV7(t, globalRootsSourceV7,
				row.explicit, row.canonical)
			if !row.explicit || !row.canonical {
				if err == nil || !strings.Contains(err.Error(), "initializer for type []u8 must be omitted") {
					t.Fatalf("unselected check = %v, want original initializer refusal", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("explicit check: %v", err)
			}
			if len(world.ByModule[world.EntryModule].Globals) != 1 {
				t.Fatal("process-root construction mutated the source declarations")
			}
			if _, err := CheckWorldOpt(world, CheckOptions{RequireMain: true}); err == nil ||
				!strings.Contains(err.Error(), "initializer for type []u8 must be omitted") {
				t.Fatalf("default replay of explicit source world = %v", err)
			}
			if _, exists := checked.GlobalsByModule[world.EntryModule]["storage"]; exists {
				t.Fatal("managed owner remains in untracked image storage")
			}
			for _, fn := range checked.Funcs {
				if !fn.ExplicitMemoryRuntimeV2 {
					t.Fatalf("%s lost checked explicit selection", fn.Name)
				}
				if fn.Name != "app.main.main" && len(fn.Decl.Params) != 1 {
					t.Fatalf("%s root parameters = %d, want 1", fn.Name, len(fn.Decl.Params))
				}
			}
		})
	}
}

func TestGlobalConstInferenceRemainsOrdinaryV9(t *testing.T) {
	for _, test := range []struct {
		name, source, diagnostic string
	}{
		{"integer", `const base: i32 = (20 + 2) * 2
const delta = 100 % 3
func main() -> Int:
    return base + delta - 3
`, ""},
		{"boolean", `const enabled = true
func main() -> Int:
    if enabled:
        return 42
    return 1
`, ""},
		{"owned-typed-const", `const bytes: []u8 = core.make_u8(1)
func main() -> Int:
    return 0
`, "private non-const entry-module storage"},
		{"owned-untyped-const", `const bytes = core.make_u8(1)
func main() -> Int:
    return 0
`, "const"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, test.source, true, true)
			if test.diagnostic == "" {
				if err != nil {
					t.Fatalf("ordinary const inference: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("owned const boundary = %v, want %q", err, test.diagnostic)
			}
		})
	}
}

func TestGlobalOwnedProcessRootsV7CheckTimeBoundaries(t *testing.T) {
	for _, row := range []struct {
		name, source, diagnostic string
	}{
		{"forward_initializer", `var first: []u8 = core.make_u8(second.len)
var second: []u8 = core.make_u8(1)
func main() -> Int:
    return 0
`, "reads global 'second' before its initialization"},
		{"transitive_forward_initializer", `var first: []u8 = core.make_u8(length())
var second: []u8 = core.make_u8(1)
func length() -> Int:
    return second.len
func main() -> Int:
    return 0
`, "initializer call 'length' reads global 'second' before its initialization"},
		{"callee_replacement", `var storage: []u8 = core.make_u8(1)
func replace() -> Int uses alloc, mem:
    if true:
        storage = core.make_u8(2)
    return 0
func main() -> Int uses alloc, mem:
    return replace()
`, "requires a straight-line fresh replacement followed by return"},
		{"global_move", `var storage: []u8 = core.make_u8(1)
func main() -> Int uses alloc, mem:
    let alias: []u8 = storage
    return 0
`, "a process root cannot be moved, returned or explicitly released"},
		{"global_drop", `var storage: []u8 = core.make_u8(1)
func main() -> Int uses alloc, mem:
    drop(storage)
    return 0
`, "a process root cannot be moved, returned or explicitly released"},
		{"global_consume", `var storage: []u8 = core.make_u8(1)
func dispose(value: consume []u8) -> Int:
    drop(value)
    return 0
func main() -> Int uses alloc, mem:
    return dispose(storage)
`, "a process-root argument requires a declared borrow or inout parameter"},
		{"immutable_write", `val storage: []u8 = core.make_u8(1)
func main() -> Int uses alloc, mem:
    storage[0] = 3
    return 0
`, "global 'storage' is immutable"},
		{"shadowing", `var storage: []u8 = core.make_u8(1)
func main() -> Int uses alloc, mem:
    let storage: Int = 1
    return storage
`, "shadows process-root storage"},
		{"public_boundary", `var storage: []u8 = core.make_u8(1)
pub func length() -> Int:
    return storage.len
func main() -> Int:
    return length()
`, "exported, generic, extension or throwing boundary"},
		{"actor_boundary", `var storage: []u8 = core.make_u8(1)
func worker() -> Int:
    return storage.len
func main() -> Int uses actors, alloc, mem:
    let actor: actor = core.spawn("worker")
    return 0
`, "Task and actor access to owned globals is unsupported"},
		{"callback_boundary", `var storage: []u8 = core.make_u8(1)
func worker() -> Int:
    return storage.len
func main() -> Int uses alloc, mem:
    let callback: fn() -> Int = worker
    return callback()
`, "Task, actor and callback access to owned globals is unsupported"},
		{"global_callback_boundary", `var storage: []u8 = core.make_u8(1)
val callback: fn() -> Int = worker
func worker() -> Int:
    return storage.len
func main() -> Int uses alloc, mem:
    return callback()
`, "global callback access to owned globals is unsupported"},
		{"collection_literal_transfer", `struct Box:
    value: []u8
var storage: []Box = core.collection_new<Box>(1)
func main() -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    storage[0] = Box(value: bytes)
    return 0
`, "collection put requires a named owned element with checked transfer authority"},
		{"recursive_entry", `var storage: []u8 = core.make_u8(1)
func main() -> Int:
    return main()
`, "recursive entry calls cannot own process roots"},
		{"fixed_owned_array_store", `struct Box:
    bytes: []u8
var storage: [2]Box
func main() -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    storage[0] = Box(bytes: bytes)
    return 0
`, "collection put requires a named owned element with transfer authority"},
		{"fixed_owned_array_inout", `struct Box:
    value: []u8
var storage: [2]Box
func put(values: inout [2]Box) -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    values[0] = Box(value: bytes)
    return 0
func main() -> Int uses alloc, mem:
    return put(storage)
`, "collection put requires a named owned element with transfer authority"},
		{"string_factory_release_quarantine", `var storage: String = duplicate("initial")
func duplicate(text: borrow String) -> String uses alloc, mem:
    return text.copy()
func length() -> Int:
    return storage.len
func main() -> Int uses alloc, mem:
    storage = duplicate("replacement")
    return length() - 11
`, "process-root release proof is unavailable: release lifecycle unsupported: aggregate transfer"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, row.source, true, true)
			if err == nil || !strings.Contains(err.Error(), row.diagnostic) {
				t.Fatalf("check = %v, want %q", err, row.diagnostic)
			}
		})
	}
}

func TestGlobalOwnedProcessRootsV7EarlierInitializer(t *testing.T) {
	for _, row := range []struct{ name, length string }{
		{"direct", "first.len"}, {"transitive", "length()"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := `var first: []u8 = core.make_u8(4)
var second: []u8 = core.make_u8(` + row.length + `)
func length() -> Int:
    return first.len
func main() -> Int:
    return second.len - first.len
`
			if _, _, err := checkGlobalRootsSourceV7(t, source, true, true); err != nil {
				t.Fatalf("earlier initialized root: %v", err)
			}
		})
	}
}

func TestGlobalOwnedProcessRootsV7FixedArrayReadOnlyBorrow(t *testing.T) {
	for _, row := range []struct{ name, call string }{
		{"unlabeled", "inspect(storage)"}, {"labeled", "inspect(values: storage)"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := `struct Box:
    value: []u8
var storage: [2]Box
func inspect(values: borrow [2]Box) -> Int:
    return values[0].value.len
func main() -> Int:
    return ` + row.call + `
`
			if _, _, err := checkGlobalRootsSourceV7(t, source, true, true); err != nil {
				t.Fatalf("zeroed fixed-array read-only borrow: %v", err)
			}
		})
	}
}
