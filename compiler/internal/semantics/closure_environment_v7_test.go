package semantics_test

import (
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
)

const closureOwnedSourceV7 = `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    return f() + f()
`

func closureWorldV7(t *testing.T, source string) *compiler.World {
	t.Helper()
	file, err := compiler.ParseFile([]byte(source), "closure_environment_v7.tetra")
	if err != nil {
		t.Fatal(err)
	}
	return &compiler.World{Files: []*compiler.FileAST{file},
		ByModule: map[string]*compiler.FileAST{file.Module: file}}
}

func TestClosureEnvironmentV7ImportedBorrowResultKeepsSourceLifetime(t *testing.T) {
	world := closureWorldV7(t, `module app.main
import lib.views as views
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let view: []u8 = views.make_view(data)
    let f: fn() -> Int = fn() -> Int:
        return view.len
    drop(data)
    return f()
`)
	library, err := compiler.ParseFile([]byte(`module lib.views
pub func make_view(data: borrow []u8) -> borrow []u8:
    return data.prefix(4)
`), "closure_borrow_library_v7.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world.Files = append(world.Files, library)
	world.ByModule[library.Module] = library
	_, err = compiler.CheckWorldOpt(world, compiler.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err == nil || !strings.Contains(err.Error(), "borrowed by a live managed closure") {
		t.Fatalf("check error=%v, want the imported source's borrow lifetime", err)
	}
}

func TestClosureEnvironmentV7ExplicitGateAndPrivateWorld(t *testing.T) {
	for _, tc := range []struct {
		name      string
		canonical bool
		explicit  bool
		admit     bool
	}{
		{"default", false, false, false},
		{"auto", true, false, false},
		{"incomplete-v2", false, true, false},
		{"explicit-v2", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := closureWorldV7(t, closureOwnedSourceV7)
			checked, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: tc.canonical,
				ExplicitMemoryRuntimeV2: tc.explicit,
			})
			if !tc.admit {
				if err == nil || !strings.Contains(err.Error(), "captures unsupported local 'data'") {
					t.Fatalf("check error=%v, want the unchanged capture refusal", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, fn := range checked.Funcs {
				if strings.HasPrefix(fn.Name, "__v7_closure_") && strings.HasSuffix(fn.Name, "_invoke") {
					found = true
					if len(fn.Decl.Params) == 0 || fn.Decl.Params[0].Ownership != "borrow" {
						t.Fatal("invocation does not borrow its environment")
					}
				}
			}
			if !found {
				t.Fatal("no checked invocation function")
			}
			for _, decl := range world.Files[0].Structs {
				if strings.HasPrefix(decl.Name, "__v7_closure_") {
					t.Fatal("conversion modified the caller's world")
				}
			}
			for _, fn := range world.Files[0].Funcs {
				if fn.Name == "main" {
					binding := fn.Body[1].(*frontend.LetStmt)
					if binding.Type.Kind != frontend.TypeRefFunction {
						t.Fatal("conversion modified the source function type")
					}
				}
			}
		})
	}
}

func TestClosureEnvironmentV7RejectsInvalidLifetimesAndSignatures(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"source-use-after-move", strings.Replace(closureOwnedSourceV7,
			"return f() + f()", "return data.len", 1), "consum"},
		{"call-after-drop", strings.Replace(closureOwnedSourceV7,
			"return f() + f()", "drop(f)\n    return f()", 1), "dropped or consumed"},
		{"second-move", strings.Replace(closureOwnedSourceV7,
			"return f() + f()",
			"let g: fn() -> Int = fn() -> Int:\n        return data.len\n    return g()", 1),
			"consum"},
		{"borrow-source-drop", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let view: []u8 = data.prefix(4)
    let f: fn() -> Int = fn() -> Int:
        return view.len
    drop(data)
    return f()
`, "borrow"},
		{"borrow-source-consume", `func take(data: consume []u8) -> Int:
    return data.len
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let view: []u8 = data.prefix(4)
    let f: fn() -> Int = fn() -> Int:
        return view.len
    return take(data) + f()
`, "borrowed by a live managed closure"},
		{"borrow-source-consume-through-function", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let view: []u8 = data.prefix(4)
    let f: fn() -> Int = fn() -> Int:
        return view.len
    let take: fn(consume []u8) -> Int = fn(xs: consume []u8) -> Int:
        return xs.len
    return take(data) + f()
`, "borrowed by a live managed closure"},
		{"borrow-source-reassignment", `func main() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(4)
    let view: []u8 = data.prefix(4)
    data = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return view.len
    return f()
`, "resource reassignment"},
		{"loop-recapture", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    var i: Int = 0
    while i < 2:
        let f: fn() -> Int = fn() -> Int:
            return data.len
        print(f())
        i = i + 1
    return 0
`, "source born in that iteration"},
		{"loop-drop", strings.Replace(closureOwnedSourceV7, "return f() + f()",
			"while true:\n        drop(f)\n        break\n    return 0", 1),
			"environment born in that iteration"},
		{"deferred-lifetime", strings.Replace(closureOwnedSourceV7, "return f() + f()",
			"defer:\n        print(0)\n    return f() + f()", 1), "lifetime proof is unsupported"},
		{"borrowed-callback-escape", `func pass(cb: borrow fn() -> Int) -> fn() -> Int:
    return cb
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let g: fn() -> Int = pass(f)
    return g()
`, "borrow"},
		{"borrowed-consuming-callback", `func take(cb: consume fn() -> Int) -> Int:
    return cb()
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let view: []u8 = data.prefix(4)
    let f: fn() -> Int = fn() -> Int:
        return view.len
    return take(f)
`, "per-field call proof"},
		{"borrowed-call-result-after-drop", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    let view: []u8 = f()
    drop(f)
    return view[0]
`, "borrow"},
		{"owned-invocation-result-move", `func main() -> Int uses alloc, mem:
    let f: fn() -> []u8 uses alloc, mem = fn() -> []u8 uses alloc, mem:
        return core.make_u8(4)
    let data: []u8 = f()
    let g: fn() -> Int = fn() -> Int:
        return data.len
    return data.len
`, "consum"},
		{"opaque-field", strings.Replace(closureOwnedSourceV7,
			"return f() + f()", "return f.data.len", 1), "opaque"},
		{"opaque-field-method", strings.Replace(closureOwnedSourceV7,
			"return f() + f()", "let leaked: []u8 = f.data.copy()\n    return leaked.len", 1), "opaque"},
		{"signature", strings.Replace(closureOwnedSourceV7,
			"let f: fn() -> Int", "let f: fn(Int) -> Int", 1), "parameter count mismatch"},
		{"borrowed-escape", `func bad(data: borrow []u8) -> fn() -> Int:
    return fn() -> Int:
        return data.len
func main() -> Int:
    return 0
`, "borrow"},
		{"capture-release", strings.Replace(closureOwnedSourceV7,
			"return data.len", "drop(data)\n        return 0", 1), "owned allocation authority"},
		{"callback-effects", `func use(cb: borrow fn() -> Int uses mem) -> Int:
    return cb()
func main() -> Int uses alloc, mem:
    let xs: []u8 = core.make_u8(4)
    let f: fn() -> Int uses mem = fn() -> Int:
        return xs.len
    return use(f)
`, "uses effect 'mem'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := closureWorldV7(t, tc.source)
			_, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("check error=%v, want %q", err, tc.want)
			}
		})
	}
}

func TestClosureEnvironmentV7BorrowConsumeReturnAndArgumentABI(t *testing.T) {
	for _, tc := range []struct{ name, source string }{
		{"borrowed-capture", `func use(data: borrow []u8) -> Int:
    let f: fn() -> Int = fn() -> Int:
        return data.len
    return f() + data.len
func main() -> Int uses alloc, mem:
    let xs: []u8 = core.make_u8(4)
    return use(xs)
`},
		{"borrowed-view-drop", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let view: []u8 = data.prefix(4)
    let f: fn() -> Int = fn() -> Int:
        return view.len
    let result: Int = f() + f()
    drop(f)
    drop(data)
    return result
`},
		{"mixed-capture", `func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(4)
    let second: []u8 = core.make_u8(4)
    let view: []u8 = second.prefix(4)
    let f: fn() -> Int = fn() -> Int:
        return first.len + view.len
    let result: Int = f() + f()
    drop(f)
    let remaining: Int = second.len
    drop(second)
    return result + remaining
`},
		{"consume-function", `func consume_cb(cb: consume fn() -> Int) -> Int:
    return cb() + cb()
func main() -> Int uses alloc, mem:
    let xs: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return xs.len
    return consume_cb(f)
`},
		{"returned-function", `func make() -> (fn() -> Int) uses alloc, mem:
    let xs: []u8 = core.make_u8(4)
    return fn() -> Int:
        return xs.len
func main() -> Int uses alloc, mem:
    let f: fn() -> Int = make()
    return f() + f()
`},
		{"owned-argument", `func main() -> Int uses alloc, mem:
    let f: fn(consume []u8) -> Int = fn(xs: consume []u8) -> Int:
        return xs.len
    let xs: []u8 = core.make_u8(4)
    let result: Int = f(xs)
    drop(f)
    return result
`},
		{"owned-invocation-result", `func main() -> Int uses alloc, mem:
    let f: fn() -> []u8 uses alloc, mem = fn() -> []u8 uses alloc, mem:
        return core.make_u8(4)
    let data: []u8 = f()
    let g: fn() -> Int = fn() -> Int:
        return data.len
    return g() + g()
`},
		{"owned-string-field", `func main() -> Int uses alloc, mem:
    let text: str = "hello".copy()
    let f: fn() -> Int uses mem = fn() -> Int uses mem:
        return text.len
    let result: Int = f() + f()
    drop(f)
    return result
`},
		{"owned-string-copy-method", `func main() -> Int uses alloc, mem:
    let text: str = "hello".copy()
    let f: fn() -> Int uses alloc, mem = fn() -> Int uses alloc, mem:
        let copied: str = text.copy()
        return copied.len
    return f() + f()
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := closureWorldV7(t, tc.source)
			if _, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
