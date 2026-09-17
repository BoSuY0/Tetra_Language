package plir

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestOwnedInoutReleaseReturnsReplacementAuthority(t *testing.T) {
	b, _ := rawAggregateFunctionBuilderV1(t, `
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func main() -> Int:
    return 0
`, "move")
	fn := Function{Name: "move", ReleaseBindings: b.releaseBindings, Ops: b.ops, Blocks: b.blocks}
	if err := verifyRawAggregateV1(b, fn); err != nil {
		t.Fatal(err)
	}
	if err := verifyReleaseAssignContinuity(fn, b.releaseBindingByID); err != nil {
		t.Fatal(err)
	}
	if err := VerifyReleaseAssignmentContinuityV1(fn); err != nil {
		t.Fatal(err)
	}
	for index, binding := range fn.ReleaseBindings {
		if binding.BirthID == "entry:param:out" || binding.ValueID != "param:out" {
			continue
		}
		mutated := fn
		mutated.ReleaseBindings = append([]ReleaseBindingV1(nil), fn.ReleaseBindings...)
		flags := append([]releasecontract.ReleaseDropFlagBindingV1(nil), binding.DropFlags...)
		flags[0].StateValueID = "wrong-word"
		mutated.ReleaseBindings[index].DropFlags = flags
		if err := VerifyReleaseAssignmentContinuityV1(mutated); err == nil {
			t.Fatal("native admission verifier accepted a changed live-state mapping")
		}
	}
	drops, returns := 0, 0
	for _, op := range b.ops {
		for _, use := range op.ReleaseUses {
			binding := b.releaseBindingByID[use.BindingID]
			if op.Kind == OpRelease && use.Role == ReleaseUseDrop {
				drops++
				if binding.ValueID != "param:out" || binding.BirthID != "entry:param:out" {
					t.Fatal("assignment did not retire the previous destination generation")
				}
			}
			if op.Kind == OpReturn && use.Role == ReleaseUseTransfer {
				returns++
				if binding.ValueID != "param:out" || binding.BirthID == "entry:param:out" {
					t.Fatal("writeback returned the previous destination instead of its replacement")
				}
			}
		}
	}
	if drops != 1 || returns != 1 || len(b.cleanupPlan()) != 0 {
		t.Fatalf("inout lifecycle: drops=%d returns=%d cleanup=%v", drops, returns, b.cleanupPlan())
	}
}

func TestOwnedInoutAssignmentPreservesExactDropState(t *testing.T) {
	source := []releasecontract.ReleaseDropFlagBindingV1{
		{ValuePath: "left", FlagID: "initialized", Mode: releasecontract.ReleaseDropFlagBitset,
			StateValueID: "incoming:0", WordIndex: 0, BitIndex: 0},
		{ValuePath: "right", FlagID: "initialized", Mode: releasecontract.ReleaseDropFlagBitset,
			StateValueID: "incoming:0", WordIndex: 0, BitIndex: 1},
	}
	for _, mutation := range []string{"none", "mode", "bit", "path", "shared-birth", "split-word"} {
		t.Run(mutation, func(t *testing.T) {
			target := releaseMovedDropFlagsV1(source, "outgoing")
			switch mutation {
			case "mode":
				target[0].Mode = releasecontract.ReleaseDropFlagAlwaysSet
				target[0].StateValueID = ""
			case "bit":
				target[0].BitIndex = 1
			case "path":
				target[0].ValuePath = "right"
			case "shared-birth":
				target[0].StateValueID = source[0].StateValueID
			case "split-word":
				target[0].StateValueID = "unrelated"
			}
			if got := sameReleaseDropFlagTransferV1(source, target); got != (mutation == "none") {
				t.Fatalf("drop-state continuity accepted=%t mutation=%s", got, mutation)
			}
		})
	}
}

func TestOwnedInoutReleaseAssignmentResolvesParameterValue(t *testing.T) {
	// A checked consume-to-inout transfer must preserve the parameter identity.
	checked := checkedProgram(t, `
struct Pair:
    left: []u8
    right: []u8

func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0

func main() -> Int:
    return 0
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("checked inout assignment lost its parameter value: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	fn := prog.Funcs[findPLIRFunctionIndex(t, prog, "move")]
	found := false
	for _, value := range fn.Values {
		if value.ID == "param:out" {
			found = true
		}
		if value.ID == "local:out" {
			t.Fatal("inout parameter was replaced with a synthetic local")
		}
	}
	if !found {
		t.Fatal("missing destination parameter")
	}
}
