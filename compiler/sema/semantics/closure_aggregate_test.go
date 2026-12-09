package semantics_test

import (
	"strings"
	"testing"

	"tetra_language/compiler"
)

func TestClosureAggregateV10Admission(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"field-drop", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result
`, ""},
		{"mixed-factory", `func make(data: consume []u8, which: Int) -> fn() -> Int:
    if which == 0:
        return fn() -> Int:
            return data.len
    return fn() -> Int:
        return data.len + 1
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = make(data, 1)
    let result: Int = f() + f()
    drop(f)
    return result
`, ""},
		{"mixed-named-factory", `func plain() -> Int:
    return 7
func make(data: consume []u8, which: Int) -> fn() -> Int:
    if which == 0:
        return fn() -> Int:
            return data.len
    return plain
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = make(data, 1)
    let result: Int = f() + f()
    drop(f)
    return result
`, ""},
		{"field-source-use", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    return f()
`, "dropped or consumed"},
		{"field-borrow-result-drop", `struct Holder:
    cb: fn() -> borrow []u8
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    let holder: Holder = Holder { cb: f }
    let view: []u8 = holder.cb()
    drop(holder)
    return view.len
`, "borrowed by live closure result"},
		{"field-copy", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    let alias: fn() -> Int = holder.cb
    return alias()
`, "whole-root transfer"},
		{"field-return", `struct Holder:
    cb: fn() -> Int
func extract(holder: borrow Holder) -> fn() -> Int:
    return holder.cb
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    return holder.cb()
`, "whole-aggregate consuming transfer"},
		{"field-partial-replace", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var holder: Holder = Holder { cb: f }
    let more: []u8 = core.make_u8(7)
    let g: fn() -> Int = fn() -> Int:
        return more.len
    holder.cb = g
    return holder.cb()
`, "whole-struct assignment"},
		{"consume-struct-parameter", `struct Holder:
    cb: fn() -> Int
func take(holder: consume Holder) -> Int:
    return holder.cb()
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    return take(holder)
`, "whole-root entry proof"},
		{"same-carrier-new-loop-instance", `func main() -> Int uses alloc, mem:
    let outer: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return outer.len
    var i: Int = 0
    var result: Int = 0
    while i < 3:
        let data: []u8 = core.make_u8(7)
        let g: fn() -> Int = fn() -> Int:
            return data.len
        result = result + g()
        drop(g)
        i = i + 1
    result = result + f()
    drop(f)
    return result
`, ""},
		{"recursive-factory-after-carrier-result", `
func make(data: consume []u8, depth: Int) -> fn() -> Int:
    if depth == 0:
        return fn() -> Int:
            return data.len
    return make(data, depth - 1)
func main() -> Int:
    return 0
`, "recursive managed closure factories"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compiler.CheckWorldOpt(closureWorldV7(t, tc.source), compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if tc.want == "" && err != nil || tc.want != "" &&
				(err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("error=%v, want %q", err, tc.want)
			}
		})
	}
}
