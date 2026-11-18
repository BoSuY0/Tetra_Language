package plir

import (
	"strings"
	"testing"
)

func TestSumPayloadLeafRestV16(t *testing.T) {
	for _, row := range []struct {
		rest         string
		direct, want bool
	}{
		{"box.0.data", true, true},
		{"value.box.0", false, true},
		{"value.box.0", true, false},
		{"box", true, false},
		{"box.x", false, false},
		{"$overwrite2.box.0", true, false},
	} {
		if got := sumPayloadLeafRestV16(row.rest, row.direct); got != row.want {
			t.Errorf("sumPayloadLeafRestV16(%q, %v) = %v", row.rest, row.direct, got)
		}
	}
}

// A guard or an unborn-leaf aggregate birth of the sum root reads no payload
// leaf storage; an exact leaf read, a live leaf and an expression input still
// count as reads. A guard of a leaf that an explicit drop released, not an
// overwrite, still counts as a read too.
func TestReleaseDataflowInactiveSumRootReadV16(t *testing.T) {
	leaf := "alloc_intent:m.data.0"
	group := map[string]bool{"leaf": true}
	retire := func(note string) Function {
		return Function{Ops: []Operation{{Kind: OpRelease, Note: note,
			ReleaseUses: []ReleaseUseV1{{BindingID: "leaf", Role: ReleaseUseDrop}}}}}
	}
	overwrite := retire("owned overwrite drops previous value after RHS evaluation")
	dropped := retire("explicit drop")
	if got := releaseDataflowInactiveSumRootReadV16(dropped, group, leaf,
		Operation{Kind: OpGuard, Inputs: []string{"m"}}, releaseReleasedV1); got {
		t.Fatalf("guard of an explicitly dropped leaf = true, want false")
	}
	if got := releaseDataflowInactiveSumRootReadV16(dropped, group, leaf,
		Operation{Kind: OpGuard, Inputs: []string{"m"}}, releaseUnbornV1); !got {
		t.Fatalf("guard of an unborn leaf = false, want true")
	}
	for _, row := range []struct {
		name  string
		op    Operation
		state releaseStateV1
		want  bool
	}{
		{"guard_released", Operation{Kind: OpGuard, Inputs: []string{"m"}},
			releaseReleasedV1, true},
		{"guard_unborn", Operation{Kind: OpGuard, Inputs: []string{"m"}}, releaseUnbornV1, true},
		{"guard_live", Operation{Kind: OpGuard, Inputs: []string{"m"}}, releaseLiveV1, false},
		{"aggregate_unborn", Operation{Kind: OpAggregate, Note: "struct aggregate",
			Inputs: []string{"m"}}, releaseUnbornV1, true},
		{"aggregate_other_root", Operation{Kind: OpAggregate, Note: "struct aggregate",
			Inputs: []string{"h.m"}}, releaseUnbornV1, false},
		{"aggregate_released", Operation{Kind: OpAggregate, Note: "struct aggregate",
			Inputs: []string{"m"}}, releaseReleasedV1, false},
		{"exact_leaf", Operation{Kind: OpGuard, Inputs: []string{"m.data.0"}},
			releaseReleasedV1, false},
		{"expression", Operation{Kind: OpGuard, Inputs: []string{"m.len()"}},
			releaseReleasedV1, false},
		{"assign", Operation{Kind: OpAssign, Inputs: []string{"m"}}, releaseReleasedV1, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := releaseDataflowInactiveSumRootReadV16(overwrite, group, leaf, row.op,
				row.state)
			if got != row.want {
				t.Fatalf("inactive sum root read = %v, want %v", got, row.want)
			}
		})
	}
}

// A call root that a guarded enum field holds is dropped by the write that
// replaces it with a payload-less case, so the field releases its call
// result exactly once.
func TestAggregateOverwriteV16CallRootDroppedByEmptyWrite(t *testing.T) {
	prog := aggregateOverwriteProgramV15(t, `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
struct Slot:
    value: Wrapped
func fresh() -> Wrapped uses alloc, mem:
    return Wrapped.box(Box(data: core.make_u8(32)))
func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: fresh())
    slot.value = Wrapped.empty
    match slot.value:
    case Wrapped.box(b):
        return b.data.len - 32
    case Wrapped.empty:
        return 0
func main() -> Int uses alloc, mem:
    return step(0)
`)
	for _, fn := range prog.Funcs {
		if fn.Name != "step" && !strings.HasSuffix(fn.Name, ".step") {
			continue
		}
		drops := 0
		for _, op := range fn.Ops {
			for _, use := range op.ReleaseUses {
				if op.Kind == OpRelease && use.Role == ReleaseUseDrop &&
					op.Inputs[0] == "local:slot.value" {
					drops++
				}
			}
		}
		if drops != 1 {
			t.Fatalf("call root drops = %d, want 1", drops)
		}
		return
	}
	t.Fatal("step not lowered to PLIR")
}
