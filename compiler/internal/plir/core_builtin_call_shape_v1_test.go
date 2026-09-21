package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
)

// The cleanup-only carve-out is proved twice, once on each side of the
// package boundary, and the two halves disagree about nothing except how they
// name a call. PLIR's half admits an owner as the argument of an `OpCall` and
// refuses every other operation that names one. Semantics' half cannot see
// which builtins PLIR turns into an operation of its own, so it used to refuse
// the whole `core.` namespace; `coreBuiltinStaysACallV1` now carves out the
// surface and net externs.
//
// That carve-out is a claim about this package, so this package is where it is
// checked. If PLIR ever grows a rewrite for one of those names, semantics will
// be admitting an owner argument PLIR then refuses -- the function would fail
// in the verifier instead of being quarantined, which is the one failure mode
// the two-sided proof exists to prevent.

// coreBuiltinRewrittenV1 is every way this package turns a core builtin into
// an operation that is not a `call`. It is written out rather than factored
// into the builder, because the point of the test is to notice when the
// builder changes and this list does not.
func coreBuiltinRewrittenV1(name string) bool {
	if borrowOrViewBuiltin(name) || copyBuiltin(name) {
		return true
	}
	if _, ok := makeSliceElem(name); ok {
		return true
	}
	if rawSliceBuiltin(name) || rawMemoryAccessBuiltin(name) {
		return true
	}
	switch name {
	case "core.memrt_allocator", "core.allocate_raw",
		"core.borrow_raw", "core.free_raw",
		"core.__alloc_bytes_internal":
		return true
	default:
		return false
	}
}

func TestSurfaceAndNetBuiltinsAreNotRewrittenByPLIRV1(t *testing.T) {
	manifests, err := semantics.DescribeBuiltins()
	if err != nil {
		t.Fatalf("DescribeBuiltins: %v", err)
	}
	examined := 0
	for _, manifest := range manifests {
		if !strings.HasPrefix(manifest.Name, "core.surface_") &&
			!strings.HasPrefix(manifest.Name, "core.net_") {
			continue
		}
		examined++
		if coreBuiltinRewrittenV1(manifest.Name) {
			t.Fatalf(
				"%s is admitted an owner argument by semantics but rewritten here",
				manifest.Name,
			)
		}
	}
	// A carve-out over an empty set would pass this table without saying
	// anything. The two families are large; a handful means the manifest
	// stopped listing them.
	if examined < 20 {
		t.Fatalf("examined %d surface/net builtins, want the whole family",
			examined)
	}
}

// The other direction: the builtins PLIR does rewrite must still be outside
// the carve-out, or semantics would hand one of them an owner.
func TestRewrittenCoreBuiltinsStayOutsideTheCarveOutV1(t *testing.T) {
	manifests, err := semantics.DescribeBuiltins()
	if err != nil {
		t.Fatalf("DescribeBuiltins: %v", err)
	}
	rewritten := 0
	for _, manifest := range manifests {
		if !coreBuiltinRewrittenV1(manifest.Name) {
			continue
		}
		rewritten++
		if strings.HasPrefix(manifest.Name, "core.surface_") ||
			strings.HasPrefix(manifest.Name, "core.net_") {
			t.Fatalf("%s is rewritten here and carved out by semantics",
				manifest.Name)
		}
	}
	if rewritten < 20 {
		t.Fatalf("found %d rewritten builtins, want the view and copy families",
			rewritten)
	}
}

// End to end for the one corpus site: `lib.core.surface.poll_event` allocates
// a slice, hands it to `core.surface_poll_event_into` and returns from more
// than one branch. The call has to reach PLIR as a plain `call` naming the
// owner among its inputs -- that is exactly what the cleanup-only proof reads.
func TestCoreSurfaceBuiltinReachesPLIRAsACallV1(t *testing.T) {
	fn := cleanupFindFunction(t, cleanupPlanProgram(t, `
struct Event:
    kind: Int
    x: Int

func read_one(flag: Bool) -> Event
uses alloc, mem, surface:
    var slots: []i32 = core.make_i32(9)
    slots[0] = 3
    let copied: Int = core.surface_poll_event_into(0, slots)
    if copied >= 9:
        return Event(kind: slots[0], x: slots[1])
    return Event(kind: slots[0], x: slots[1])

func main() -> Int
uses alloc, mem, surface:
    let event: Event = read_one(true)
    return event.kind - 3
`), "read_one")
	for _, op := range fn.Ops {
		if op.Kind != OpCall || !strings.Contains(op.Note, "surface_poll_event_into") {
			continue
		}
		if !escapeOpHasInput(op, valueID(ValueAllocIntent, "slots")) &&
			!escapeOpHasInput(op, valueID(ValueLocal, "slots")) {
			t.Fatalf("the call does not name the owner: %v", op.Inputs)
		}
		return
	}
	t.Fatalf("no call operation for the surface builtin in %s", fn.Name)
}
