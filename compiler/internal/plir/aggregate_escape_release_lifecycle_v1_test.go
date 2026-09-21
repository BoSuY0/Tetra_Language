package plir

import (
	"testing"
)

// An allocation born in a frame, packed into a struct and returned inside it
// is the one transfer neither half of the release machinery could describe.
// The producer's plan released it at the very return that carried it out --
// `exprPath` answers with one path and a struct literal has none, so the
// transfer path reached `emitCleanupEdge` empty -- and the caller adopted
// nothing, because a call result was only ever bound whole.
//
// These tests pin both halves against the same program. The producer must
// keep no release for what it hands back and must say so at its exit; the
// caller must take the claim under the field it landed in and carry it to
// its own exit. Either half alone is a defect with a measured signature: a
// segmentation fault without the first, MEMRT2011 without the second.

// aggregateEscapeProgramV1 is probe e1 of the twenty-fifth slice, which
// builds and exits zero on both lanes.
const aggregateEscapeProgramV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return box.bytes[0] - 42
`

func TestAggregateEscapeProducerKeepsNoReleaseForWhatItHandsBack(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"make_box",
	)
	// The frame does hold a claim -- an empty plan on a frame that never
	// had one would prove nothing -- and the plan retires all of it.
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("producer bindings = %#v, want exactly the allocation",
			fn.ReleaseBindings)
	}
	if len(fn.CleanupPlan) != 0 {
		t.Fatalf("producer releases what it returns: %#v", fn.CleanupPlan)
	}
}

// Two claimants on one allocation is a double free, so a call that only
// passes an allocation through must not mint a second claim on the way out.
// The caller keeps the one it was already holding, under the name it
// allocated into, and the aggregate it gets back carries nothing of its own.
func TestAggregateEscapePassThroughCallMintsNoSecondClaim(t *testing.T) {
	fn := cleanupFindFunction(t, cleanupPlanProgram(t, `
struct Box:
    bytes: []u8

func wrap(xs: []u8) -> Box
uses mem:
    return Box(bytes: xs)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = wrap(raw)
    return box.bytes[0] - 42
`), "main")
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("caller bindings = %#v, want exactly the allocation",
			fn.ReleaseBindings)
	}
	if got := fn.ReleaseBindings[0].ValueID; got != valueID(ValueAllocIntent, "raw") {
		t.Fatalf("claim sits on %q, want the allocation it made", got)
	}
	for _, op := range fn.Ops {
		if op.Kind == OpCall && len(op.Outputs) > 1 {
			t.Fatalf("pass-through call %s adopts %v", op.ID, op.Outputs)
		}
	}
}

// A binding born in a frame needs a terminal use, and the exit that carries
// the allocation out is where the producer's ends. `transfer` is only a valid
// role on an operation that carries the bound value among its inputs, so the
// exit has to name the value as well as the use.
func TestAggregateEscapeExitTransfersTheBindingItCarries(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"make_box",
	)
	binding, ok := escapeBindingForValue(fn, valueID(ValueLocal, "raw"))
	if !ok {
		binding, ok = escapeBindingForValue(fn, valueID(ValueAllocIntent, "raw"))
	}
	if !ok {
		t.Fatalf("no release binding for the allocation: %#v",
			fn.ReleaseBindings)
	}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID ||
				use.Role != ReleaseUseTransfer {
				continue
			}
			if !escapeOpHasInput(op, binding.ValueID) {
				t.Fatalf("transfer on %s does not carry %q: %v",
					op.ID, binding.ValueID, op.Inputs)
			}
			return
		}
	}
	t.Fatalf("no transfer use for %q at any exit", binding.ID)
}

// The caller's half. A call returning an aggregate grows a second output
// standing for the field the allocation landed in, and the binding born on
// it is what the caller's own exit retires. Without it the frame holds no
// claim at all and the program leaks whatever the callee handed over.
func TestAggregateEscapeCallerAdoptsTheFieldClaim(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"main",
	)
	adopted := valueID(ValueLocal, "box.bytes")
	binding, ok := escapeBindingForValue(fn, adopted)
	if !ok {
		t.Fatalf("caller adopts no claim: %#v", fn.ReleaseBindings)
	}
	var call Operation
	for _, op := range fn.Ops {
		if op.Kind == OpCall && escapeOpHasOutput(op, adopted) {
			call = op
		}
	}
	if call.ID == "" {
		t.Fatalf("no call produces %q", adopted)
	}
	if len(call.Outputs) != 2 || call.Outputs[1] != adopted {
		t.Fatalf("call outputs = %v, want the result and %q",
			call.Outputs, adopted)
	}
	// The birth has to name the ordinal the value actually sits at, which
	// is what the verifier reads to tell a real birth from a claim the
	// frame invented for itself.
	want := call.ID + ":output:1"
	if binding.BirthID != want {
		t.Fatalf("birth = %q, want %q", binding.BirthID, want)
	}
	found := false
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == adoptedOwnerPathV1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("caller never releases %q: %#v",
			adoptedOwnerPathV1, fn.CleanupPlan)
	}
}

// adoptedOwnerPathV1 is the field path the claim is adopted under: the local
// the call result was bound to, then the owned field of the aggregate.
const adoptedOwnerPathV1 = "box.bytes"

func escapeBindingForValue(
	fn Function,
	valueID string,
) (ReleaseBindingV1, bool) {
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == valueID {
			return binding, true
		}
	}
	return ReleaseBindingV1{}, false
}

// escapeOpHasInput asks the question the verifier asks: an operation names
// a value either by its identifier or by the path it was written with.
func escapeOpHasInput(op Operation, bindingValue string) bool {
	for _, input := range op.Inputs {
		if releaseOperationValueMatches(bindingValue, input) {
			return true
		}
	}
	return false
}

func escapeOpHasOutput(op Operation, valueID string) bool {
	for _, output := range op.Outputs {
		if output == valueID {
			return true
		}
	}
	return false
}
