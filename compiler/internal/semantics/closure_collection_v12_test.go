package semantics_test

import (
	"strings"
	"testing"

	"tetra_language/compiler"
)

func TestClosureCollectionAdmissionsV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{"slice", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    let result: Int = moved()
    values[0] = moved
    drop(values)
    return result
`},
		{"array", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [1](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    let result: Int = moved()
    values[0] = moved
    return result
`},
		{"enum-payload", `enum Callback:
    case some(fn() -> Int)
    case empty
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let value: Callback = Callback.some(f)
    return match value:
    case Callback.some(cb):
        cb()
    case Callback.empty:
        0
`},
		{"heap-frame", `enum Callback:
    case some(fn() -> Int)
    case empty
func main() -> Int uses alloc, mem:
    var value: Callback = Callback.empty
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    if true:
        value = Callback.some(f)
    return match value:
    case Callback.some(cb):
        cb()
    case Callback.empty:
        0
`},
		{"record-slice", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = holder
    let moved: Holder = values[0]
    let result: Int = moved.cb()
    values[0] = moved
    drop(values)
    return result
`},
		{"map-storage", `struct CallbackMap:
    keys: []Int
    values: [](fn() -> Int)
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let keys: []Int = core.make_i32(1)
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    var callbacks: CallbackMap = CallbackMap { keys: keys, values: values }
    let moved: fn() -> Int = callbacks.values[0]
    let result: Int = moved()
    callbacks.values[0] = moved
    return result
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := compiler.CheckWorldOpt(closureWorldV7(t, row.source), compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReviewClosureCollectionRecordParameterBoundaryV12(t *testing.T) {
	source := `struct CallbackMap:
    keys: []Int
    values: [](fn() -> Int)

func observe(callbacks: borrow CallbackMap) -> Int:
    return callbacks.values.len

func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let keys: []Int = core.make_i32(1)
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let callbacks: CallbackMap = CallbackMap { keys: keys, values: values }
    return observe(callbacks)
`
	_, err := compiler.CheckWorldOpt(closureWorldV7(t, source), compiler.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	want := "closure_environment_v7.tetra:5:14: closure collection parameters require " +
		"a checked whole-root transport proof"
	if err == nil || err.Error() != want {
		t.Fatalf("error=%v, want %q", err, want)
	}
}

func TestClosureCollectionRecursiveRecordBoundaryV12(t *testing.T) {
	source := `struct CallbackTree:
    children: []CallbackTree
    values: [](fn() -> Int)

func observe(callbacks: borrow CallbackTree) -> Int:
    return callbacks.values.len

func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    values[0] = moved
    drop(values)
    return 0
`
	_, err := compiler.CheckWorldOpt(closureWorldV7(t, source), compiler.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	want := "closure_environment_v7.tetra:5:14: closure collection parameters require " +
		"a checked whole-root transport proof"
	if err == nil || err.Error() != want {
		t.Fatalf("error=%v, want %q", err, want)
	}
}

func TestClosureCollectionRecursiveRecordTraversalTerminatesV12(t *testing.T) {
	source := `struct CallbackTree:
    children: []CallbackTree

func observe(callbacks: borrow CallbackTree) -> Int:
    return callbacks.children.len

func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    values[0] = moved
    drop(values)
    return 0
`
	_, err := compiler.CheckWorldOpt(closureWorldV7(t, source), compiler.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	want := "closure_environment_v7.tetra:1:8: recursive struct 'CallbackTree'"
	if err == nil || err.Error() != want {
		t.Fatalf("error=%v, want %q", err, want)
	}
}

func TestClosureCollectionNestedBoundaryTraversalV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
		want   string
	}{
		{"nested-record-array", `struct CallbackMap:
    values: [](fn() -> Int)
struct CallbackBatch:
    maps: [1]CallbackMap

func observe(callbacks: borrow CallbackBatch) -> Int:
    return callbacks.maps.len

func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    values[0] = moved
    drop(values)
    return 0
`, "closure_environment_v7.tetra:6:14: closure collection parameters require " +
			"a checked whole-root transport proof"},
		{"enum-payload", `enum Callback:
    case some(fn() -> Int)
    case empty

func observe(callback: borrow Callback) -> Int:
    return 0

func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    values[0] = moved
    drop(values)
    return 0
`, "closure_environment_v7.tetra:5:14: closure collection parameters require " +
			"a checked whole-root transport proof"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := compiler.CheckWorldOpt(closureWorldV7(t, row.source), compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || err.Error() != row.want {
				t.Fatalf("error=%v, want %q", err, row.want)
			}
		})
	}
}

func TestClosureCollectionRefusalsV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
		want   string
	}{
		{"inline-put", `func main() -> Int uses alloc, mem:
    let seed: []u8 = core.make_u8(8)
    let first: fn() -> Int = fn() -> Int:
        return seed.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = fn() -> Int:
        return 1
    drop(first)
    drop(values)
    return 0
`, "requires a named owned function value"},
		{"parameter", `func observe(values: borrow [1](fn() -> Int)) -> Int:
    return values.len
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    values[0] = moved
    drop(values)
    return 0
`, "closure collection parameters require"},
		{"global", `var stored: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    values[0] = moved
    drop(values)
    return 0
`, "global closure collection storage requires"},
		{"return", `func make() -> [1](fn() -> Int) uses alloc, mem:
    return core.collection_new<fn() -> Int>(1)
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    let moved: fn() -> Int = values[0]
    values[0] = moved
    drop(values)
    return 0
`, "returning closure collection storage requires"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := compiler.CheckWorldOpt(closureWorldV7(t, row.source), compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("error=%v, want %q", err, row.want)
			}
		})
	}
}
