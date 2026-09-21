package plir

import (
	"testing"
)

// The other end of the aggregate escape. A frame adopts a struct a callee
// allocated, then hands the whole struct to a frame that consumes it, and the
// claim has to travel with it exactly once.
//
// Both halves had to learn the same thing: the claim is not on the struct, it
// is on the one owned field inside it. The caller bound `box.bytes`, so that
// is the value it hands over; the callee is given `box`, so that is where it
// has to look for what it now owes. A frame that got either half wrong would
// leak the allocation or free it twice, and the lane has no third answer.

// aggregateConsumeSinkProgramV1 is probe i1 of the twenty-seventh slice, which
// builds and exits zero on both lanes.
const aggregateConsumeSinkProgramV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0]

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42
`

// The caller's half. The claim it adopted under the field path is spent by the
// call, and the verifier reads a `consume` use only on an operation that names
// the value among its inputs -- so the field has to travel beside the
// aggregate the call was written with.
func TestAggregateConsumeSinkCallerHandsOverTheFieldClaim(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"main",
	)
	adopted := valueID(ValueLocal, "box.bytes")
	binding, ok := escapeBindingForValue(fn, adopted)
	if !ok {
		t.Fatalf("caller adopts no claim: %#v", fn.ReleaseBindings)
	}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID ||
				use.Role != ReleaseUseConsume {
				continue
			}
			if op.Kind != OpCall {
				t.Fatalf("consume sits on %s, a %v", op.ID, op.Kind)
			}
			if !escapeOpHasInput(op, adopted) {
				t.Fatalf("hand-off on %s does not carry %q: %v",
					op.ID, adopted, op.Inputs)
			}
			return
		}
	}
	t.Fatalf("caller never hands over %q: %#v", adopted, fn.ReleaseBindings)
}

// Two claimants on one allocation is a double free. The frame that handed the
// struct over must keep nothing for it, which is what retiring the binding at
// the call means: the caller's own exit releases nothing.
func TestAggregateConsumeSinkCallerKeepsNothingAfterTheHandOff(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"main",
	)
	// The frame did hold a claim -- an empty plan on a frame that never had
	// one would prove nothing.
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("caller bindings = %#v, want exactly the adopted claim",
			fn.ReleaseBindings)
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == "box.bytes" || action.OwnerPath == "box" {
			t.Fatalf("caller still releases %q after handing it over: %#v",
				action.OwnerPath, fn.CleanupPlan)
		}
	}
}

// The callee's half. The parameter is a struct, and a struct is not an owned
// allocation slice -- so a binding left on the parameter itself has no
// storage the release lowering can free. The binding has to sit on the field,
// and the frame's exits have to retire it under that same name or the
// allocation the caller gave away is never freed by anyone.
func TestAggregateConsumeSinkCalleeBindsAndReleasesTheField(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"sink",
	)
	field := valueID(ValueParam, "box.bytes")
	binding, ok := escapeBindingForValue(fn, field)
	if !ok {
		t.Fatalf("sink binds no claim on the field: %#v", fn.ReleaseBindings)
	}
	if binding.TypeName != "[]u8" {
		t.Fatalf("binding type = %q, want the field's slice type",
			binding.TypeName)
	}
	if want := "entry:param:box.bytes"; binding.BirthID != want {
		t.Fatalf("birth = %q, want %q", binding.BirthID, want)
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == "box.bytes" {
			return
		}
	}
	t.Fatalf("sink never releases the field it was handed: %#v",
		fn.CleanupPlan)
}
