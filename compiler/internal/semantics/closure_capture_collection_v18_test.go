package semantics_test

import (
	"strings"
	"testing"

	"tetra_language/compiler"
)

const closureCaptureCollectionPreludeV18 = `struct Named:
    name: String
    id: Int
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(16)
    bytes[0] = 7
    return bytes
`

const closureCaptureCollectionBirthV18 = `func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(1)
    let a: String = "abc".copy()
    xs[0] = a
`

const closureCaptureCollectionMainV18 = `func main() -> Int uses alloc, mem:
    return step(0)
`

func closureCaptureCollectionCheckV18(t *testing.T, source string) error {
	t.Helper()
	_, err := compiler.CheckWorldOpt(closureWorldV7(t,
		closureCaptureCollectionPreludeV18+source+closureCaptureCollectionMainV18),
		compiler.CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
		})
	return err
}

// A local collection with owned elements, born by a direct collection_new in
// the creating scope, moves into the closure environment, which releases the
// collection and every element. A calls-only fn parameter reads as borrow.
func TestClosureCaptureCollectionV18Admissions(t *testing.T) {
	birth := closureCaptureCollectionBirthV18
	for _, row := range []struct{ name, source string }{
		{"string-collection", birth + `    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    return f() - 3
`},
		{"record-collection", `func step(i: Int) -> Int uses alloc, mem:
    var xs: []Named = core.collection_new<Named>(1)
    let a: Named = Named(name: "abcd".copy(), id: 1)
    xs[0] = a
    let f: fn() -> Int = fn() -> Int:
        return xs[0].name.len + xs[0].id
    return f() - 5
`},
		{"default-param-calls-only", `func run(f: fn() -> Int) -> Int:
    return f() + f()
` + birth + `    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    return run(f) - 6
`},
		{"bytes-default-param", `func run(f: fn() -> Int) -> Int:
    return f() + f()
func step(i: Int) -> Int uses alloc, mem:
    let data: []u8 = fill()
    let f: fn() -> Int = fn() -> Int:
        return data[0]
    return run(f) - 14
`},
		{"copy-out-expression", birth +
			`    let f: fn() -> String uses alloc, mem = fn() -> String uses alloc, mem:
        return xs[0].copy()
    let out: String = f()
    return out.len - 3
`},
		{"two-string-collections", birth + `    var ys: []String = core.collection_new<String>(1)
    let b: String = "de".copy()
    ys[0] = b
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len + ys[0].len
    return f() - 5
`},
		{"collection-and-int", birth + `    let k: Int = 2
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len + k
    return f() - 5
`},
		{"nested-environment-call", birth + `    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    let g: fn() -> Int = fn() -> Int:
        return f() + 1
    return g() - 4
`},
		{"capture-in-branch", birth + `    if i > 5:
        let f: fn() -> Int = fn() -> Int:
            return xs[0].len
        return f() - 3
    return 0
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			if err := closureCaptureCollectionCheckV18(t, row.source); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Ended sources, loop roots, a later use, escaping or consuming transport, a
// take from the borrowed receiver and a mixed owned environment keep a typed
// refusal.
func TestClosureCaptureCollectionV18Refusals(t *testing.T) {
	birth := closureCaptureCollectionBirthV18
	capture := `    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
`
	for _, row := range []struct{ name, source, want string }{
		{"loop-root", birth + `    var k: Int = 0
    var t: Int = 0
    while k < 2:
        let f: fn() -> Int = fn() -> Int:
            return xs[0].len
        t = t + f()
        k = k + 1
    return t - 6
`, "owned capture 'xs' in a loop requires a source born in that iteration"},
		{"dropped-source", birth + "    drop(xs)\n" + capture + "    return f() - 3\n",
			"capture 'xs' has no source lifetime proof after drop of 'xs'"},
		{"reassigned-source", birth + `    xs = core.collection_new<String>(1)
    let b: String = "abc".copy()
    xs[0] = b
` + capture + "    return f() - 3\n",
			"capture 'xs' has no source lifetime proof after resource reassignment of 'xs'"},
		{"use-after-capture", birth + capture + "    return f() + xs[0].len - 6\n",
			"capture 'xs' was consumed by a managed closure"},
		{"take-from-receiver", birth +
			`    let f: fn() -> String uses alloc, mem = fn() -> String uses alloc, mem:
        let s: String = xs[0]
        return s.copy()
    let out: String = f()
    return out.len - 3
`, "collection element take requires consume, inout, or local ownership"},
		{"default-param-escape", `func keep(f: fn() -> Int) -> fn() -> Int:
    return f
` + birth + capture + `    let g: fn() -> Int = keep(f)
    return g() - 3
`, "managed closure parameter 'f' requires explicit borrow or consume"},
		{"consume-param", `func eat(f: consume fn() -> Int) -> Int:
    return f()
` + birth + capture + "    return eat(f) - 3\n",
			"aggregate with a collection field cannot be returned, thrown or consumed"},
		{"factory-return", `func make(n: Int) -> fn() -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(1)
    let a: String = "abcd".copy()
    xs[0] = a
    return fn() -> Int:
        return xs[0].len + n
func step(i: Int) -> Int uses alloc, mem:
    let f: fn() -> Int = make(1)
    return f() - 5
`, "managed closure function-type signature mismatch"},
		{"collection-and-bytes", birth + `    let data: []u8 = fill()
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len + data[0]
    return f() - 10
`, "managed closure capture 'xs' with owned elements cannot share an environment " +
			"with resource capture 'data'"},
		{"collection-and-string", birth + `    let t: String = "xyz".copy()
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len + t.len
    return f() - 6
`, "managed closure capture 'xs' with owned elements cannot share an environment " +
			"with resource capture 't'"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := closureCaptureCollectionCheckV18(t, row.source)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("error=%v, want %q", err, row.want)
			}
		})
	}
}

const closureCaptureCollectionThrowsWantV18 = "managed closure capture 'xs' with owned " +
	"elements in a throwing function or closure requires an unwind release proof"

// An environment that owns a collection with owned elements has no unwind
// release proof, so a throwing creator or a throwing closure keeps a typed
// refusal instead of failing in lowering or on the generated invoke name.
func TestClosureCaptureCollectionV18ThrowingRefusals(t *testing.T) {
	catch := `func step(i: Int) -> Int uses alloc, mem:
    return catch work(i):
    case Failure.failed:
        0
`
	for _, row := range []struct{ name, source string }{
		{"throwing-creator", `func work(i: Int) -> Int throws Failure uses alloc, mem:
    var xs: []String = core.collection_new<String>(1)
    let a: String = "abc".copy()
    xs[0] = a
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    if i > 0:
        throw Failure.failed
    return f() - 3
` + catch},
		{"throwing-creator-throw-first", `func work(i: Int) -> Int throws Failure uses alloc, mem:
    var xs: []String = core.collection_new<String>(1)
    let a: String = "abc".copy()
    xs[0] = a
    if i > 0:
        throw Failure.failed
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    return f() - 3
` + catch},
		{"throwing-creator-record", `func work(i: Int) -> Int throws Failure uses alloc, mem:
    var xs: []Named = core.collection_new<Named>(1)
    let a: Named = Named(name: "ab".copy(), id: 1)
    xs[0] = a
    let f: fn() -> Int = fn() -> Int:
        return xs[0].name.len
    if i > 0:
        throw Failure.failed
    return f() - 2
` + catch},
		{"throwing-closure", closureCaptureCollectionBirthV18 +
			`    let f: fn(Int) -> Int throws Failure = fn(k: Int) -> Int throws Failure:
        if k > 0:
            throw Failure.failed
        return xs[0].len
    let r: Int = catch f(i):
    case Failure.failed:
        3
    return r - 3
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := "enum Failure:\n    case failed\n" + closureCaptureCollectionPreludeV18 +
				row.source + closureCaptureCollectionMainV18
			_, err := compiler.CheckWorldOpt(closureWorldV7(t, source), compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), closureCaptureCollectionThrowsWantV18) {
				t.Fatalf("error=%v, want %q", err, closureCaptureCollectionThrowsWantV18)
			}
		})
	}
}

// A borrowed collection capture inside a throwing function and an owned
// environment that stays live across a caught throwing call keep their
// existing admission.
func TestClosureCaptureCollectionV18ThrowingNeighbours(t *testing.T) {
	for _, row := range []struct{ name, source string }{
		{"borrowed-capture-in-throwing-fn", "func work(xs: borrow []String, i: Int) -> Int " +
			`throws Failure uses alloc, mem:
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    if i > 0:
        throw Failure.failed
    return f() - 3
` + closureCaptureCollectionBirthV18 + `    return catch work(xs, i):
    case Failure.failed:
        0
`},
		{"owned-env-across-caught-call", `func run(f: fn() -> Int, i: Int) -> Int throws Failure:
    if i > 0:
        throw Failure.failed
    return f()
` + closureCaptureCollectionBirthV18 + `    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    let r: Int = catch run(f, i):
    case Failure.failed:
        3
    return r - 3
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := "enum Failure:\n    case failed\n" + closureCaptureCollectionPreludeV18 +
				row.source + closureCaptureCollectionMainV18
			_, err := compiler.CheckWorldOpt(closureWorldV7(t, source), compiler.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
