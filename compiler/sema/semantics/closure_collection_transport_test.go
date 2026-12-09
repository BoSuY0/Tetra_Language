package semantics_test

import (
	"strings"
	"testing"

	"tetra_language/compiler"
)

// The step bodies store one String-capture closure in a fresh local root, so
// the erased signature is in use and the closure storage gates select it.
const closureCollectionTransportHolderV16 = `struct Holder:
    cb: fn() -> Int
`

const closureCollectionTransportHolderStepV16 = `func step(i: Int) -> Int uses alloc, mem:
    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
`

const closureCollectionTransportFunctionStepV16 = `func step(i: Int) -> Int uses alloc, mem:
    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    var values: []fn() -> Int = core.collection_new<fn() -> Int>(1)
    values[0] = callback
`

const closureCollectionTransportMainV16 = `func main() -> Int uses alloc, mem:
    return step(0)
`

func closureCollectionTransportCheckV16(t *testing.T, source string) error {
	t.Helper()
	_, err := compiler.CheckWorldOpt(closureWorldV7(t, source), compiler.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	return err
}

// A borrowed whole root that the callee only measures crosses the boundary:
// the caller keeps the only owner and its local release walk. A consume
// parameter and a returned whole root are boundary roots of the enum
// collection proof: a take relies on the guarded slot check.
func TestClosureCollectionTransportAdmissionsV16(t *testing.T) {
	holder := closureCollectionTransportHolderV16
	for _, row := range []struct{ name, source string }{
		{"function-borrow-len", `func run(values: borrow []fn() -> Int) -> Int:
    return values.len + 2
` + closureCollectionTransportFunctionStepV16 + `    return run(values) - 3
` + closureCollectionTransportMainV16},
		{"record-borrow-len-then-call", holder + `func run(values: borrow []Holder) -> Int:
    return values.len + 2
` + closureCollectionTransportHolderStepV16 + `    let n: Int = run(values)
    return values[0].cb() + n - 6
` + closureCollectionTransportMainV16},
		{"record-borrow-read", holder + `func run(values: borrow []Holder) -> Int:
    return values[0].cb()
` + closureCollectionTransportHolderStepV16 + `    return run(values) - 3
` + closureCollectionTransportMainV16},
		{"record-consume-read", holder + `func run(values: consume []Holder) -> Int:
    return values[0].cb()
` + closureCollectionTransportHolderStepV16 + `    return run(values) - 3
` + closureCollectionTransportMainV16},
		{"function-consume-len", `func run(values: consume []fn() -> Int) -> Int:
    return values.len + 2
` + closureCollectionTransportFunctionStepV16 + `    return run(values) - 3
` + closureCollectionTransportMainV16},
		{"record-return", `struct Holder:
    cb: fn() -> Int
func make() -> []Holder uses alloc, mem:
    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values
func step(i: Int) -> Int uses alloc, mem:
    let values: []Holder = make()
    return values[0].cb() - 3
` + closureCollectionTransportMainV16},
	} {
		t.Run(row.name, func(t *testing.T) {
			if err := closureCollectionTransportCheckV16(t, row.source); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A default-ownership root has no boundary proof, a borrowed slot the callee
// observes stays out until the checker admits the synthesized restore put,
// and inout, nested, optional and fixed-array roots and globals are refused by
// the closure gates themselves.
func TestClosureCollectionTransportRefusalsV16(t *testing.T) {
	holder := closureCollectionTransportHolderV16
	const slot = "enum collection take requires a locally initialized stable slot"
	const owner = "enum collection owner supports only local put, take and len"
	for _, row := range []struct{ name, source, want string }{
		{"record-default-read", holder + `func run(values: []Holder) -> Int:
    return values[0].cb()
` + closureCollectionTransportHolderStepV16 + `    return run(values) - 3
` + closureCollectionTransportMainV16, slot},
		{"function-default-len", `func run(values: []fn() -> Int) -> Int:
    return values.len + 2
` + closureCollectionTransportFunctionStepV16 + `    return run(values) - 3
` + closureCollectionTransportMainV16, owner},
		{"inout-param", holder + `func run(values: inout []Holder) -> Int:
    return values.len
` + closureCollectionTransportHolderStepV16 + `    return run(values) - 1
` + closureCollectionTransportMainV16,
			"closure aggregate consume or inout parameters need a guarded whole-root entry proof"},
		{"nested-param", holder + `func run(values: borrow [][]Holder) -> Int:
    return values.len
` + closureCollectionTransportHolderStepV16 + `    return values[0].cb() - 3
` + closureCollectionTransportMainV16,
			"closure collection parameters require a checked whole-root transport proof"},
		{"optional-param", holder + `func run(values: borrow []Holder?) -> Int:
    return 0
` + closureCollectionTransportHolderStepV16 + `    return values[0].cb() - 3
` + closureCollectionTransportMainV16,
			"closure collection parameters require a checked whole-root transport proof"},
		{"fixed-array-param", holder + `func run(values: borrow [1]Holder) -> Int:
    return values.len
` + closureCollectionTransportHolderStepV16 + `    return values[0].cb() - 3
` + closureCollectionTransportMainV16,
			"closure collection parameters require a checked whole-root transport proof"},
		{"nested-return", holder + `func make() -> [][]Holder uses alloc, mem:
    var values: [][]Holder = core.collection_new<[]Holder>(1)
    return values
` + closureCollectionTransportHolderStepV16 + `    return values[0].cb() - 3
` + closureCollectionTransportMainV16, "closure"},
		{"global", `struct Holder:
    cb: fn() -> Int
var handlers: []Holder = core.collection_new<Holder>(1)
func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
    handlers[0] = Holder(cb: callback)
    return handlers[0].cb() - 3
` + closureCollectionTransportMainV16,
			"global closure aggregate storage requires a process-root environment release proof"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := closureCollectionTransportCheckV16(t, row.source)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("error=%v, want %q", err, row.want)
			}
		})
	}
}
