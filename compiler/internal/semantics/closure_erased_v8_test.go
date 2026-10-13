package semantics_test

import (
	"strings"
	"testing"

	"tetra_language/compiler"
)

func TestClosureErasedV8AdmissionAndLifetime(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"forged-internal-type", `func main() -> Int:
    let fake: __v7_closure_erased_forged = 0
    return 0
`, "namespace is reserved"},
		{"forged-internal-call", `func main() -> Int:
    return lib.__v7_closure_erased_forged_dispatch()
`, "namespace is reserved"},
		{"erased-parameter", `func use(cb: borrow fn() -> Int) -> Int:
    return cb() + cb()
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(4)
    let second: []u8 = core.make_u8(7)
    let f: fn() -> Int = fn() -> Int:
        return first.len
    let g: fn() -> Int = fn() -> Int:
        return second.len
    return use(f) + use(g)
`, ""},
		{"erased-field", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result
`, "complete enum-field release layout"},
		{"erased-field-literal", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let holder: Holder = Holder { cb: fn() -> Int:
        return data.len
    }
    return holder.cb()
`, "complete enum-field release layout"},
		{"environment-borrow-result", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data.prefix(4)
    let view: []u8 = f()
    let result: Int = view.len
    drop(f)
    return result
`, ""},
		{"named-function-adapter", `func plain() -> Int:
    return 7
func use(cb: borrow fn() -> Int) -> Int:
    return cb()
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let g: fn() -> Int = plain
    return use(f) + use(g)
`, ""},
		{"argument-borrow-result", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn(borrow []u8) -> borrow []u8 = fn(xs: borrow []u8) -> borrow []u8:
        return xs.prefix(4)
    let view: []u8 = f(data)
    let result: Int = view.len
    drop(f)
    drop(data)
    return result
`, ""},
		{"argument-result-after-empty-environment-drop", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn(borrow []u8) -> borrow []u8 = fn(xs: borrow []u8) -> borrow []u8:
        return xs
    let view: []u8 = f(data)
    drop(f)
    return view.len
`, ""},
		{"borrow-result-use-after-drop", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    let view: []u8 = f()
    drop(f)
    return view.len
`, "borrowed by live closure result"},
		{"borrow-result-use-after-consume", `func take(cb: consume fn() -> borrow []u8) -> Int:
    return cb().len
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    let view: []u8 = f()
    let ignored: Int = take(f)
    return view.len
`, "borrowed by live closure result"},
		{"borrow-result-frame-escape", `func bad(data: consume []u8) -> borrow []u8:
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    return f()
func main() -> Int:
    return 0
`, "frame-owned environment"},
		{"aggregate-borrow-result", `struct View:
    data: []u8
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow View = fn() -> borrow View:
        return View { data: data }
    let view: View = f()
    drop(f)
    return view.data.len
`, "separate proof"},
		{"forwarded-result-drop", `func relay(xs: borrow []u8) -> borrow []u8:
    return xs
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    let view: []u8 = relay(f())
    drop(f)
    return view.len
`, "borrowed by live closure result"},
		{"derived-result-drop", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    let view: []u8 = f().prefix(4)
    drop(f)
    return view.len
`, "borrowed by live closure result"},
		{"mixed-target-factory", `func make(data: consume []u8, which: Int) -> fn() -> Int:
    if which == 0:
        return fn() -> Int:
            return data.len
    return fn() -> Int:
        return data.len + 1
func main() -> Int:
    return 0
`, "mixed-target managed closure returns"},
		{"argument-result-owner-drop", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn(borrow []u8) -> borrow []u8 = fn(xs: borrow []u8) -> borrow []u8:
        return xs
    let view: []u8 = f(data)
    drop(data)
    return view.len
`, "borrowed by live closure result"},
		{"argument-result-loop-source-drop", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn(borrow []u8) -> borrow []u8 = fn(xs: borrow []u8) -> borrow []u8:
        return xs
    let view: []u8 = f(data)
    while view.len > 0:
        drop(data)
    return 0
`, "iteration lifetime proof"},
		{"field-owner-drop", `struct Holder:
    cb: fn() -> borrow []u8
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    let holder: Holder = Holder { cb: f }
    let view: []u8 = holder.cb()
    drop(holder)
    return view.len
`, "complete enum-field release layout"},
		{"erased-copy", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let g: fn() -> Int = f
    return g()
`, "explicit consuming boundary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := closureWorldV7(t, tc.source)
			_, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v, want %q", err, tc.want)
			}
		})
	}
}

func TestClosureErasedV8CrossModule(t *testing.T) {
	for _, tc := range []struct{ name, library, main string }{
		{"erased-parameter", `module lib.callbacks
pub func use(cb: borrow fn() -> Int) -> Int:
    return cb() + cb()
`, `module app.main
import lib.callbacks as callbacks
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    return callbacks.use(f)
`},
		{"factory", `module lib.callbacks
pub func make(data: consume []u8) -> fn() -> Int:
    return fn() -> Int:
        return data.len
`, `module app.main
import lib.callbacks as callbacks
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = callbacks.make(data)
    return f() + f()
`},
		{"factory-borrow-result", `module lib.callbacks
pub func make(data: consume []u8) -> fn() -> borrow []u8:
    return fn() -> borrow []u8:
        return data.prefix(4)
`, `module app.main
import lib.callbacks as callbacks
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = callbacks.make(data)
    let view: []u8 = f()
    let result: Int = view.len
    drop(f)
    return result
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := closureWorldV7(t, tc.main)
			world.EntryModule = world.Files[0].Module
			library, err := compiler.ParseFile([]byte(tc.library), "closure_cross_library_v8.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world.Files = append(world.Files, library)
			world.ByModule[library.Module] = library
			_, err = compiler.CheckWorldOpt(world, compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestClosureErasedV8OneSignatureCarrierHasAuthenticatedRelease(t *testing.T) {
	world := closureWorldV7(t, `func use(cb: consume fn() -> Int) -> Int:
    return cb() + cb()
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(4)
    let second: []u8 = core.make_u8(7)
    let f: fn() -> Int = fn() -> Int:
        return first.len
    let g: fn() -> Int = fn() -> Int:
        return second.len
    return use(f) + use(g)
`)
	checked, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	sig, ok := checked.FuncSigs["use"]
	if !ok || len(sig.ParamTypes) != 1 || !strings.Contains(sig.ParamTypes[0], "_erased_") {
		t.Fatalf("use has no erased source-signature carrier: %+v", sig)
	}
	if len(sig.ParamReleaseDescriptors) != 1 || sig.ParamReleaseDescriptors[0] == nil {
		t.Fatal("consume parameter has no authenticated release descriptor")
	}
	typ := checked.Types[sig.ParamTypes[0]]
	if typ == nil || len(typ.EnumCases) != 2 {
		t.Fatalf("carrier has no two-target environment: %+v", typ)
	}
	for name := range checked.FuncSigs {
		if strings.Contains(name, "_special_") {
			t.Fatal("erased parameter was specialized per concrete target")
		}
	}
}

func TestClosureErasedV8OriginalModuleVisibility(t *testing.T) {
	const librarySource = `module lib.callbacks
func hidden(cb: borrow fn() -> Int) -> Int:
    return cb()
`
	for _, test := range []struct {
		name, source string
		private      bool
	}{
		{"implicit-public", librarySource, false},
		{"explicit-private", librarySource + `pub func visible() -> Int:
    return 0
`, true},
		{"explicit-public", strings.Replace(librarySource,
			"func hidden", "pub func hidden", 1), false},
		{"implicit-public-with-generated-declarations", librarySource + `
func factory(data: consume []u8) -> fn() -> Int:
    return fn() -> Int:
        return data.len
`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := closureWorldV7(t, `module app.main
import lib.callbacks as callbacks
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    return callbacks.hidden(f)
`)
			world.EntryModule = world.Files[0].Module
			library, err := compiler.ParseFile([]byte(test.source), "closure_callback_v8.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world.Files = append(world.Files, library)
			world.ByModule[library.Module] = library
			_, err = compiler.CheckWorldOpt(world, compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if test.private {
				if err == nil || !strings.Contains(err.Error(), "private function 'lib.callbacks.hidden'") {
					t.Fatalf("error=%v, want the original module visibility guard", err)
				}
			} else if err != nil {
				t.Fatalf("implicit or explicit public declaration refused: %v", err)
			}
			for _, fn := range library.Funcs {
				if fn.Public != strings.Contains(test.source, "pub func "+fn.Name) {
					t.Fatal("closure conversion changed the caller's source visibility")
				}
			}
		})
	}
}

func TestClosureErasedV8InterfaceBoundaryRefusesErasure(t *testing.T) {
	world := closureWorldV7(t, `module app.main
import lib.callbacks as callbacks
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    return callbacks.use(f)
`)
	world.EntryModule = world.Files[0].Module
	world.InterfaceModules = map[string]bool{"lib.callbacks": true}
	library, err := compiler.ParseFile([]byte(`module lib.callbacks
pub func use(cb: borrow fn() -> Int) -> Int:
    return cb()
`), "closure_interface_callback_v8.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world.Files = append(world.Files, library)
	world.ByModule[library.Module] = library
	_, err = compiler.CheckWorldOpt(world, compiler.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err == nil || !strings.Contains(err.Error(), "checked source implementation") {
		t.Fatalf("error=%v, want a source-bound callable ABI proof", err)
	}
}
