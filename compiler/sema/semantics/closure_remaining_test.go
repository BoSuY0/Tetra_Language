package semantics_test

import (
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

func checkClosureRemainingV12(t *testing.T, source string) error {
	t.Helper()
	_, err := compiler.CheckWorldOpt(closureWorldV7(t, source), compiler.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	return err
}

func TestClosureRemainingAdmissionsV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{"direct-resource-view", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let view: []u8 = data
    let callback: fn() -> Int = fn() -> Int:
        return view.len
    return callback()
`},
		{"owned-record-capture", `struct Box:
    data: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    let box: Box = Box(data: fill())
    let callback: fn() -> Int = fn() -> Int:
        return box.data.len
    return callback()
`},
		{"nested-return", `func make() -> (fn() -> Int) uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let inner: fn() -> Int = fn() -> Int:
        return data.len
    let outer: fn() -> Int = fn() -> Int:
        return inner() + 1
    return outer
func main() -> Int uses alloc, mem:
    let callback: fn() -> Int = make()
    return callback()
`},
		{"statement-match", `enum Callback:
    case some(fn() -> Int)
    case empty
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    let value: Callback = Callback.some(callback)
    match value:
    case Callback.some(call):
        return call()
    case Callback.empty:
        return 0
`},
		{"unsafe-island-view", `func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let view: []u8 = core.island_make_u8(owner, 1)
        let callback: fn() -> Int = fn() -> Int:
            return view.len
        let result: Int = callback()
        drop(callback)
        drop(owner)
        return result
`},
		{"cross-collection-move-replace", `func main() -> Int uses alloc, mem:
    let first_data: []u8 = core.make_u8(4)
    let first: fn() -> Int = fn() -> Int:
        return first_data.len
    let second_data: []u8 = core.make_u8(7)
    let second: fn() -> Int = fn() -> Int:
        return second_data.len
    var source: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    var target: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    source[0] = first
    let moved: fn() -> Int = source[0]
    target[0] = moved
    target[0] = second
    let active: fn() -> Int = target[0]
    return active()
`},
		{"direct-record-observation", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder(cb: callback)
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = holder
    return values[0].cb()
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			if err := checkClosureRemainingV12(t, row.source); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestClosureRemainingRefusalsV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
		want   string
	}{
		{"nested-borrow", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let view: []u8 = data.prefix(4)
    let inner: fn() -> Int = fn() -> Int:
        return view.len
    let outer: fn() -> Int = fn() -> Int:
        return inner()
    return outer()
`, "requires a proved owned environment"},
		{"mutable-direct-alias", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    var view: []u8 = data
    let callback: fn() -> Int = fn() -> Int:
        return view.len
    return callback()
`, "needs a proved owned source or borrowed source"},
		{"aggregate-alias", `struct Box:
    data: []u8
func main() -> Int uses alloc, mem:
    let first: Box = Box(data: core.make_u8(4))
    let alias: Box = first
    let callback: fn() -> Int = fn() -> Int:
        return alias.data.len
    return callback()
`, "needs a proved owned source or borrowed source"},
		{"island-collection", `func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let callback: fn() -> Int uses alloc, islands, mem =
            fn() -> Int uses alloc, islands, mem:
                return 1 + core.island_make_u8(owner, 1).len
        var values: [](fn() -> Int uses alloc, islands, mem) =
            core.collection_new<(fn() -> Int uses alloc, islands, mem)>(1)
        values[0] = callback
        return 0
`, "Island element release proof"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := checkClosureRemainingV12(t, row.source)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("check error=%v, want %q", err, row.want)
			}
		})
	}
}
