package semantics

import (
	"testing"
)

// The aggregate escape is the one transfer the sibling proofs could not
// speak for: an allocation born in this frame, packed into a flat struct
// and handed back inside it. Every other aggregate proof rests on the
// allocation having been born somewhere else, so none of them could say
// what happens to a claim this frame created and then gave away.
//
// The tables below pin both halves of that claim. What is admitted is a
// frame whose every allocation leaves inside the returned literal, so the
// frame keeps no release at all; what is refused is every shape where the
// frame would still hold one, or where a second claimant could appear.
//
// `lib.core.surface.begin_frame` is the corpus site, and the first row of
// the acceptance table is that function with its scalars cut away.

// aggregateEscapeMainV1 gives every program below an entry point. None of
// these tests says anything about it.
const aggregateEscapeMainV1 = `
func main() -> Int:
    return 0
`

// aggregateEscapeBoxV1 is the returned aggregate: one owned allocation
// slice field, which is the shape a single return release descriptor can
// describe.
const aggregateEscapeBoxV1 = `
struct Box:
    bytes: []u8
`

// aggregateEscapeHolds asks the proof the way the seed asks it.
func aggregateEscapeHolds(t *testing.T, source, name string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+aggregateEscapeMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateEscapeV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func TestAggregateEscapeAdmitsTheAllocationItHandsOut(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// lib.core.surface.begin_frame with its scalar fields
			// cut away: allocate, fill, pack, return. Measured:
			// this exact program builds and exits zero on both
			// lanes.
			name:   "an allocation bound to a local and packed out",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The scalar fields put back. They carry no claim, so
			// they are judged only on mentioning no allocation.
			name:   "a scalar field beside the owned one",
			target: "make_box",
			source: `
struct Box:
    bytes: []u8
    n: Int

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw, n: 2)
`,
		},
		{
			// A borrowed slice parameter carries no claim in, and
			// cannot reach the owned field, so reading one is as
			// harmless as reading a scalar.
			name:   "a borrowed slice parameter read along the way",
			target: "sized",
			source: aggregateEscapeBoxV1 + `
func sized(xs: borrow []u8) -> Box
uses alloc, mem:
    let width: Int = xs[0] + 1
    var raw: []u8 = core.make_u8(width)
    raw[0] = xs[0]
    return Box(bytes: raw)
`,
		},
		{
			// An aggregate parameter holding nothing owned is a
			// plain value; begin_frame takes its Surface this way.
			name:   "a borrowed aggregate holding no allocation",
			target: "frame_of",
			source: `
struct Screen:
    width: Int
    height: Int

struct Box:
    bytes: []u8
    stride: Int

func frame_of(screen: borrow Screen) -> Box
uses alloc, mem:
    let stride: Int = screen.width * 4
    var raw: []u8 = core.make_u8(stride * screen.height)
    raw[0] = 0
    return Box(bytes: raw, stride: stride)
`,
		},
		{
			// lib.core.block.tree_init: clamp the argument, then
			// allocate on the path that always runs and hand the
			// result out at the one exit. The branch holds neither
			// the birth nor the exit, which is the whole condition.
			name:   "a guard before the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(capacity: Int) -> Box
uses alloc, mem:
    var safe: Int = capacity
    if safe < 0:
        safe = 0
    var raw: []u8 = core.make_u8(safe)
    return Box(bytes: raw)
`,
		},
		{
			// An arm that fills the allocation moves nothing. The
			// owner is the same one on both edges out of the join.
			name:   "a branch filling the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    if flag:
        raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The same for a loop, which is the ordinary way an
			// allocation gets filled before it is handed out.
			name:   "a loop filling the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var index: Int = 0
    while index < 2:
        raw[index] = 1
        index = index + 1
    return Box(bytes: raw)
`,
		},
		{
			// A for range over something that is not the owner is
			// control flow the walk steps through, nothing more.
			name:   "a for range over a borrowed slice",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(src: borrow []u8) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var total: Int = 0
    for v in src:
        total = total + v
    raw[0] = total
    return Box(bytes: raw)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateEscapeHolds(t, test.source, test.target) {
				t.Fatalf("aggregate escape refused")
			}
		})
	}
}

func TestAggregateEscapeRefusesEverythingElse(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// A second allocation stays behind, so the frame does
			// hold a release -- the one thing this proof says it
			// has none of.
			name:   "an allocation the return does not carry out",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var scratch: []u8 = core.make_u8(2)
    scratch[0] = 1
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The escape is recorded at exits, and a literal bound
			// to a local moves its owners one statement earlier
			// than that. This spelling stays quarantined.
			name:   "the literal bound to a local first",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
`,
		},
		{
			// Two exits handing out two different allocations is
			// what the nested guard is for. The accounting is
			// flow-insensitive, so it sees two births and two
			// escapes and balances, while at run time each path
			// leaks whichever one it did not carry.
			name:   "two exits each handing out its own allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var a: []u8 = core.make_u8(2)
    var b: []u8 = core.make_u8(4)
    if flag:
        return Box(bytes: a)
    return Box(bytes: b)
`,
		},
		{
			// The same two exits over one allocation. The escaped
			// bookkeeping refuses this one as well, by seeing the
			// second hand-off of a value already handed out.
			name:   "an exit inside a branch",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    if flag:
        return Box(bytes: raw)
    return Box(bytes: raw)
`,
		},
		{
			// A birth inside a loop happens once per iteration and
			// leaves every allocation but the last with nothing
			// that ends it. Measured: a local born in an arm or a
			// body is out of scope after it ("identifier 'raw' is
			// out of scope"), so no such birth can reach the exit,
			// and the escaped bookkeeping refuses this shape too.
			name:   "a birth inside a loop",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var index: Int = 0
    while index < 2:
        var scratch: []u8 = core.make_u8(2)
        index = index + 1
    return Box(bytes: raw)
`,
		},
		{
			// Iterating the owner hands the loop a view of it, and
			// what that view may do is a separate argument from
			// the one this proof makes.
			name:   "a for range over the born allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var total: Int = 0
    for v in raw:
        total = total + v
    return Box(bytes: raw)
`,
		},
		{
			// A frame that releases and transfers the same
			// allocation is two claimants on one owner.
			name:   "a drop of a second allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var scratch: []u8 = core.make_u8(2)
    drop(scratch)
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// An owned slice parameter arrives with a claim this
			// frame would have to answer for. That is the
			// parameter transfer proof's shape, not this one.
			name:   "an owned slice parameter",
			target: "wrap",
			source: aggregateEscapeBoxV1 + `
func wrap(xs: []u8) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = xs[0]
    return Box(bytes: raw)
`,
		},
		{
			// An aggregate carrying owned slices arrives whole and
			// is a different proof again.
			name:   "an aggregate parameter carrying an allocation",
			target: "rebox",
			source: aggregateEscapeBoxV1 + `
func rebox(other: borrow Box) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = other.bytes[0]
    return Box(bytes: raw)
`,
		},
		{
			// A signature carries one return release descriptor,
			// so a frame handing back two allocations inside one
			// value has nothing to name the second with.
			name:   "two owned fields in the returned struct",
			target: "make_pair",
			source: `
struct Pair:
    left: []u8
    right: []u8

func make_pair() -> Pair
uses alloc, mem:
    var a: []u8 = core.make_u8(2)
    var b: []u8 = core.make_u8(2)
    a[0] = 1
    b[0] = 2
    return Pair(left: a, right: b)
`,
		},
		{
			// Every born local has exactly one use that moves it:
			// the field it fills. A read leaves a second mention
			// the escape cannot account for.
			name:   "the born allocation read before it leaves",
			target: "make_box",
			source: `
struct Box:
    bytes: []u8
    n: Int

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let first: Int = raw[0]
    return Box(bytes: raw, n: first)
`,
		},
		{
			// A builtin allocation written straight into the field
			// has no local to name it, and the cleanup plan records
			// the escape by retiring the owner a field names.
			// Measured: this program fails lowering with
			// "unplanned release birth".
			name:   "a builtin allocation in the field position",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    return Box(bytes: core.make_u8(2))
`,
		},
		{
			// A transferring helper in the field position is the
			// same gap, and fails lowering with the aggregate
			// transfer quarantine itself.
			name:   "a transferring helper in the field position",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_raw() -> []u8
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return raw

func make_box() -> Box
uses alloc, mem:
    return Box(bytes: make_raw())
`,
		},
		{
			// Nothing was born here, so there is no claim to hand
			// over and no reason for this carve-out to speak.
			name:   "a struct built out of scalars only",
			target: "span_of",
			source: `
struct Span:
    lo: Int
    hi: Int

func span_of(width: Int) -> Span:
    return Span(lo: 0, hi: width)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateEscapeHolds(t, test.source, test.target) {
				t.Fatalf("aggregate escape admitted")
			}
		})
	}
}

// The seed and the checker have to agree, because the seed decides what the
// signature advertises and the checker decides whether the body may be
// lowered. A frame admitted by the checker whose signature advertises no
// claim is the one shape that must never exist: its callers cannot adopt
// what it hands out, so they stay quarantined and the build fails with no
// diagnostic naming the cause.
func TestAggregateEscapeQuarantineFollowsTheSeededDescriptor(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
		want   bool
	}{
		{
			name:   "the admitted producer advertises its claim",
			target: "make_box",
			want:   true,
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			name:   "a refused producer advertises nothing",
			target: "make_box",
			want:   false,
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn, checked := cleanupOnlyFuncDecl(
				t,
				test.source+aggregateEscapeMainV1,
				test.target,
			)
			sig, ok := checked.FuncSigs[fn.Name]
			if !ok {
				t.Fatalf("no signature for %q", fn.Name)
			}
			if got := sig.ReturnReleaseDescriptor != nil; got != test.want {
				t.Fatalf("return release descriptor present = %v, want %v",
					got, test.want)
			}
			cleared := functionClearsAggregateEscapeQuarantineV1(
				fn.Decl,
				sig,
				checked.FuncSigs,
				checked.Types,
				fn.Module,
				fn.Imports,
			)
			if cleared != test.want {
				t.Fatalf("quarantine cleared = %v, want %v",
					cleared, test.want)
			}
		})
	}
}

// AggregateEscapeOwnedFieldV1 is read by PLIR as well as by this package: it
// is what names the field a caller adopts its claim under. One owned field
// is the whole contract, so a struct with none and a struct with two are
// both answered the same way.
func TestAggregateEscapeOwnedFieldNamesTheSingleOwnedField(t *testing.T) {
	_, checked := cleanupOnlyFuncDecl(t, `
struct Box:
    bytes: []u8
    n: Int

struct Pair:
    left: []u8
    right: []u8

struct Span:
    lo: Int
    hi: Int
`+aggregateEscapeMainV1, "main")
	for _, test := range []struct {
		typeName  string
		wantField string
		wantType  string
		wantOK    bool
	}{
		{typeName: "Box", wantField: "bytes", wantType: "[]u8", wantOK: true},
		{typeName: "Pair"},
		{typeName: "Span"},
		{typeName: "Int"},
	} {
		t.Run(test.typeName, func(t *testing.T) {
			field, fieldType, ok := AggregateEscapeOwnedFieldV1(
				test.typeName,
				checked.Types,
			)
			if ok != test.wantOK || field != test.wantField ||
				fieldType != test.wantType {
				t.Fatalf("got (%q, %q, %v), want (%q, %q, %v)",
					field, fieldType, ok,
					test.wantField, test.wantType, test.wantOK)
			}
		})
	}
}
