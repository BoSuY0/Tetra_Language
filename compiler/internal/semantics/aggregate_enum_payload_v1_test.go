package semantics

import (
	"testing"
)

// The twenty-third slice let an enum be the aggregate. Until it, this proof
// only knew the struct: a set of named fields, one of them holding the owned
// allocation slice, all of them present at once. An enum holds one case at a
// time, so the allocation is reachable only through the arm that matched it,
// and the name it is reachable under is invented by that arm.
//
// That is the whole of the difference, and it splits into two obligations the
// tables below pin separately. The construction has to be narrow enough that
// there is exactly one place the allocation can be: one case carrying exactly
// one owned slice, filled from a local this scan already follows. And the
// `match` has to bind that payload under a name no other rule has claimed, so
// the read-only walk can hold the binding to the same element-read bar an
// aggregate field is held to.
//
// A `match` is control flow, so every program here is also judged by the rule
// the twentieth slice wrote: with control flow present the body is admitted
// only in the shape the PLIR cleanup-only verifier can follow too. That is why
// `payload[i]` is an acceptance row below and `payload.len` is a refusal.

// aggregateEnumStoreV1 is the enum every program here is about: one case
// carrying the allocation, one case carrying nothing.
const aggregateEnumStoreV1 = `
enum Buffer:
    case bytes([]u8)
    case empty
`

func TestAggregateReleaseLifecycleAcceptsAnEnumPayload(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/microservices/memory/slices/
			// memory_slice_enum_service.tetra reduced to its shape, and the
			// corpus row this slice exists for. Measured: this program
			// builds on both lanes and exits zero.
			name: "the payload read through the arm binding",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    raw[1] = 14
    raw[2] = 21
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    case Buffer.empty:
        return 99
`,
		},
		{
			// The arm may bind the payload and never read it. The binding
			// still has to be judged, because a name that reaches no read
			// here could reach one in a later statement.
			name: "the arm binding never read",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return 0
    case Buffer.empty:
        return 99
`,
		},
		{
			// No `match` at all. The enum is built and dropped by the plan,
			// which is the flat case the fifteenth slice proved for a struct.
			name: "the enum built and never matched",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    return 0
`,
		},
		{
			// A default arm binds nothing, so there is no alias to judge.
			name: "a default arm beside the owned case",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case _:
        return 99
`,
		},
		{
			// The `match` may sit under a branch. The twentieth slice already
			// admitted nesting; this row only confirms the new arm does not
			// undo it.
			name: "the match nested in a branch",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    if raw.len == 3:
        match box:
        case Buffer.bytes(payload):
            return payload[0] - 7
        case Buffer.empty:
            return 98
    return 99
`,
		},
		{
			// The carrying case need not be written first. The scan finds it
			// by what it carries, not by its ordinal.
			name: "the owned case declared second",
			source: `
enum Buffer:
    case empty
    case bytes([]u8)
` + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.empty:
        return 99
    case Buffer.bytes(payload):
        return payload[0] - 7
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the predicate refused a shape this slice admits")
			}
		})
	}
}

// Each refusal below was measured against the compiler before it became a row:
// every one of these programs is still quarantined as `aggregate transfer` on
// the v2 lane, so nothing here is a refusal this table invented.
//
// One shape is missing on purpose. A store through the arm binding --
// `payload[0] = 9` -- never reaches any release proof: the checker refuses it
// first with "cannot assign to val 'payload'", because a match binding is not a
// variable. There is no program to put in this table for it.
func TestAggregateReleaseLifecycleRefusesAWiderEnumPayload(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Two cases carrying an allocation means two places the owner
			// could be, and the arm that did not match holds the other. This
			// scan follows one payload, so it follows none of these.
			name: "two cases carrying an allocation",
			source: `
enum Buffer:
    case first([]u8)
    case second([]u8)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.first(raw)
    match box:
    case Buffer.first(payload):
        return payload[0] - 7
    case Buffer.second(other):
        return 99
`,
		},
		{
			// One case, two payloads: the arm binds two names and only one of
			// them is the owner. Telling them apart is a rule this scan does
			// not have.
			name: "one case carrying two allocations",
			source: `
enum Buffer:
    case pair([]u8, []u8)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    var two: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.pair(raw, two)
    match box:
    case Buffer.pair(a, b):
        return a[0] - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// A payload that merely contains an owned slice is a second
			// aggregate inside the first. The arm would bind the struct, not
			// the allocation, and the element read would be two hops deep.
			name: "a payload that only contains an allocation",
			source: `
struct Inner:
    bytes: []u8

enum Buffer:
    case wrapped(Inner)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let inner: Inner = Inner(bytes: raw)
    let box: Buffer = Buffer.wrapped(inner)
    match box:
    case Buffer.wrapped(w):
        return 0
    case Buffer.empty:
        return 99
`,
		},
		{
			// The payload has to come from a local this scan already follows.
			// An allocation made in the argument position is born and handed
			// over in one step, with no name to plan a release against.
			name: "the payload filled by a call",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer.bytes(core.make_u8(3))
    match box:
    case Buffer.bytes(payload):
        return payload[0]
    case Buffer.empty:
        return 99
`,
		},
		{
			// `payload.len` is a field read, which is wider than an element
			// read: it reaches the verifier as a path rooted at a name PLIR
			// cannot follow. With control flow present the narrow shape is
			// the only one admitted.
			name: "a wide read through the arm binding",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload.len - 3
    case Buffer.empty:
        return 99
`,
		},
		{
			// Handing the binding to a callee moves the whole slice across a
			// call boundary. Whether the callee keeps it is a question the
			// aggregate scan answers for a struct field and not for an arm
			// binding, so the binding is refused outright.
			name: "the arm binding handed to a callee",
			source: aggregateEnumStoreV1 + `
func first(view: []u8) -> Int:
    return view[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return first(payload) - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// An arm on a case other than the carrying one may test, but not
			// bind: a name bound there is a payload of a different shape, and
			// this scan has no rule for it.
			name: "an arm that binds on another case",
			source: `
enum Buffer:
    case bytes([]u8)
    case n(Int)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case Buffer.n(v):
        return v
`,
		},
		{
			// A second name for the payload is a second alias, and the plan
			// releases the owner once. The bare mention on the right of the
			// `let` is what the read-only walk refuses.
			name: "the arm binding aliased into a local",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let alias: []u8 = payload
        return alias[0] - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// An explicit `drop` beside a planned release is the shape the
			// twentieth slice already refused for a struct, and an enum
			// changes nothing about it: the owner would be freed twice.
			name: "an explicit drop beside the match",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        drop(raw)
        return payload[0] - 7
    case Buffer.empty:
        return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the predicate admitted a shape it cannot prove")
			}
		})
	}
}

// An enum that carries no allocation is not an aggregate at all, and this proof
// has nothing to say about it. Measured: the program below builds on both lanes
// anyway, because the owner beside the enum is an ordinary top-level owner and
// the cleanup-only proof is what carries it. The row is here so that boundary
// is written down rather than guessed at: the `match` arm binding `v` is not a
// payload this scan tracks, and the enum local is not one either.
func TestAggregateReleaseLifecycleLeavesAPayloadFreeEnumToCleanupOnly(t *testing.T) {
	const source = `
enum Tag:
    case n(Int)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let t: Tag = Tag.n(3)
    match t:
    case Tag.n(v):
        return raw[0] + v - 10
    case Tag.empty:
        return 99
`
	if aggregateControlFlowHolds(t, source) {
		t.Fatal("the aggregate proof claimed a function with no aggregate")
	}
	if !cleanupOnlyHolds(t, source) {
		t.Fatal("no proof carries the owner, yet the program builds")
	}
}
