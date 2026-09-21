package semantics

import (
	"testing"
)

// The twenty-first slice let one wrapper stand between an aggregate field and
// the allocation in it: an optional.
//
// The measurement that scoped it is in the matrix note. Three probes, all
// refused before this slice and all correct on the default lane, separate the
// three things that could have been the obstacle: a struct with an optional
// field and no read of it at all was refused, so the read was not it; an
// `if let` over an `Int?` beside a live owner was already admitted, so the
// unwrap was not it; and `let maybe: []u8? = raw` with no struct anywhere was
// refused, so the aggregate was not it either. What was left is the coercion
// itself -- `typeContainsOwnedAllocationSlice` follows an optional into its
// element, `ownedAllocationSliceType("[]u8?")` is false, and the field read as
// a nested aggregate whose leaf has no alias.
//
// An optional does have an alias there, and that is the whole argument: it
// stores the same slice an unwrapped field stores, with a tag beside it, so a
// field declared `[]u8?` and filled from a local names that local's
// allocation exactly as `[]u8` would. The release plan's owner is unchanged.
//
// Two refusals pay for it, and both are measured rather than assumed. An
// allocation called straight into an optional field reaches lowering as
// `unplanned release birth` -- the plan looks for the stores that fill the
// binding under the field path, and the tag sits between -- so only a local
// may fill one. And the local an `if let` binds is held to the same
// element-read-only rule the field is, because PLIR cannot see that name at
// all: the guard the unwrap lowers to carries the field path and nothing else.

// aggregateOptionalStoreV1 is the struct these programs are about: one owned
// allocation slice behind one optional.
const aggregateOptionalStoreV1 = `
struct Buffer:
    bytes: []u8?
`

// aggregateOptionalHolds asks the predicate the way both gates ask it.
func aggregateOptionalHolds(t *testing.T, source string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(t, source, "main")
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
		fn.Decl,
		sig,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func TestAggregateReleaseLifecycleAcceptsAnOptionalField(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/microservices/memory/slices/
			// memory_slice_optional_service.tetra, the row this slice
			// exists for. Measured: this exact program builds and exits
			// zero on both lanes.
			name: "the payload read through if let",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99
`,
		},
		{
			// The optional never opened. The field is still a coercion, so
			// the marker is still raised and this proof is still the one
			// that has to clear it.
			name: "an optional field that is never read",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    let box: Buffer = Buffer(bytes: raw)
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// The else arm is an ordinary body, judged by the same rules.
			name: "an else arm beside the payload",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 21
    raw[1] = 21
    raw[2] = 0
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload[1] - 42
    return 99
`,
		},
		{
			// A scalar local declared inside the arm is not a tracked one,
			// so it stands where a source or an aggregate could not.
			name: "a scalar local inside the arm",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 20
    raw[1] = 22
    raw[2] = 0
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let half: Int = payload[0] + payload[1]
        if half == 42:
            return 0
        return half
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateOptionalHolds(t, test.source) {
				t.Fatalf("optional aggregate field refused: %s", test.name)
			}
		})
	}
}

func TestAggregateReleaseLifecycleRefusesAWiderOptional(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Measured: admitting this one reaches lowering as `unplanned
			// release birth`, because the plan proves a birth by finding
			// the stores that fill the binding's own storage and an
			// optional field's storage carries a tag the search does not
			// cross. A local filling the same field is fine -- it carries
			// the birth itself -- which is the acceptance table above.
			name: "an allocation born straight into the optional field",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer(bytes: core.make_u8(3))
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// The binding is an alias of the allocation, and PLIR cannot
			// see its name: the guard the unwrap lowers to carries the
			// field path and nothing else. So it is held to element reads,
			// and a whole-name mention is refused here as it would be for
			// the field.
			name: "the payload handed to a call",
			source: aggregateOptionalStoreV1 + `
func sum(bytes: []u8) -> Int:
    return bytes[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return sum(payload) - 42
    return 99
`,
		},
		{
			// A bare field read of the binding -- its length -- is wider
			// than an element read, and PLIR sees it as a path rooted at a
			// name it cannot follow. It is refused for the same reason
			// `agg.field` beside control flow is.
			name: "the payload length read",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload.len - 45
    return 99
`,
		},
		// There is no row for a store through the binding. An `if let`
		// binds a `val`, so `payload[0] = 7` is refused by the checker
		// itself -- "cannot assign to val 'payload'" -- before any release
		// proof runs. The rule in admitsAssignTarget still stands through
		// namesTrackedLocal; nothing can reach it. The same finding shape
		// as the eighteenth slice's `spent` and the twentieth's `raw =
		// other`.
		{
			// An optional over anything but an owned allocation slice is
			// the nested aggregate the proof has always refused: its leaf
			// has no alias of its own.
			name: "an optional over a nested struct",
			source: `
struct Inner:
    bytes: []u8

struct Outer:
    inner: Inner?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let inner: Inner = Inner(bytes: raw)
    let box: Outer = Outer(inner: inner)
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// Unwrapping something that is not an optional aggregate field
			// binds a name this proof has made no argument about.
			name: "an unwrap of a local rather than a field",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    let maybe: []u8? = box.bytes
    if let payload = maybe:
        return payload[0] - 42
    return 99
`,
		},
		{
			// A drop beside the unwrap is a release on one path and not the
			// other, and a cleanup-only function is by definition one with
			// no release operation in it.
			name: "a drop beside the unwrap",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0]
        drop(raw)
        return total - 42
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateOptionalHolds(t, test.source) {
				t.Fatalf("optional aggregate field admitted: %s", test.name)
			}
		})
	}
}
