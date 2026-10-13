package validation

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const islandAggregateReturnSourceV2 = `
struct Pair:
    first: island
    marker: Int
    second: island
func forward(pair: consume Pair) -> Pair:
    return pair
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let input: Pair = Pair(first: core.island_new(64), marker: 19,
            second: core.island_new(64))
        let pair: Pair = forward(input)
        drop(pair)
        return 0
`

func TestValidateIslandAggregateResultAuthorityV2(t *testing.T) {
	for _, site := range []string{"call", "return"} {
		for _, mutation := range []string{
			"none", "missing-all", "missing-primary", "missing-secondary", "duplicate-slot",
			"scalar-slot", "negative-slot", "past-end", "swapped-bindings", "duplicate-binding",
			"digest", "role", "action", "binding", "binding-digest", "descriptor", "source",
		} {
			t.Run(site+"/"+mutation, func(t *testing.T) {
				plan, program := islandCallLifetimeProgramV2(t, islandAggregateReturnSourceV2)
				if err := ValidateAllocationLowering(plan, program); err != nil {
					t.Fatal(err)
				}
				changed := false
				for f := range program.Funcs {
					fn := &program.Funcs[f]
					for i := range fn.Instrs {
						instr := &fn.Instrs[i]
						if !(site == "call" && instr.Kind == ir.IRCall && instr.Name == "forward" ||
							site == "return" && fn.Name == "forward" && instr.Kind == ir.IRReturn) {
							continue
						}
						changed = true
						if len(instr.IslandResultPlansV2) != 2 ||
							instr.IslandResultPlansV2[0].Slot != 0 || instr.IslandResultPlansV2[1].Slot != 2 {
							t.Fatalf("Island result slots = %+v", instr.IslandResultPlansV2)
						}
						leaf := &instr.IslandResultPlansV2[1]
						switch mutation {
						case "missing-all":
							instr.IslandResultPlansV2 = nil
							instr.ReleaseProducePlan = ir.IRReleasePlanRefV1{}
							instr.ReleaseTransferPlan = ir.IRReleasePlanRefV1{}
						case "missing-primary":
							instr.ReleaseProducePlan = ir.IRReleasePlanRefV1{}
							instr.ReleaseTransferPlan = ir.IRReleasePlanRefV1{}
						case "missing-secondary":
							instr.IslandResultPlansV2 = instr.IslandResultPlansV2[:1]
						case "duplicate-slot":
							leaf.Slot = 0
						case "scalar-slot":
							leaf.Slot = 1
						case "negative-slot":
							leaf.Slot = -1
						case "past-end":
							leaf.Slot = 3
						case "swapped-bindings":
							instr.IslandResultPlansV2[0].Plan, leaf.Plan =
								leaf.Plan, instr.IslandResultPlansV2[0].Plan
						case "duplicate-binding":
							leaf.Plan = instr.IslandResultPlansV2[0].Plan
						case "digest":
							leaf.Plan.PlanDigest += "wrong"
						case "role":
							leaf.Plan.Role = "consume"
						case "action":
							leaf.Plan.ActionID += "wrong"
						case "binding":
							leaf.Plan.BindingID += "wrong"
						case "binding-digest":
							leaf.Plan.BindingDigest += "wrong"
						case "descriptor":
							leaf.Plan.DescriptorAction = ""
						case "source":
							leaf.Plan.ActionSource += "wrong"
						}
					}
				}
				if !changed {
					t.Fatal("missing aggregate result site")
				}
				err := ValidateAllocationLowering(plan, program)
				if mutation == "none" {
					if err != nil {
						t.Fatal(err)
					}
				} else if err == nil {
					t.Fatal("accepted changed aggregate result authority")
				}
			})
		}
	}
}

func TestValidateIslandAggregateReturnOperandV2(t *testing.T) {
	for _, mutation := range []string{"constant", "other-owner"} {
		t.Run(mutation, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, islandAggregateReturnSourceV2)
			changed := false
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				if fn.Name != "forward" {
					continue
				}
				for i, instr := range fn.Instrs {
					if instr.Kind == ir.IRReturn && i > 0 && fn.Instrs[i-1].Kind == ir.IRLoadLocal {
						changed = true
						if mutation == "constant" {
							fn.Instrs[i-1] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 7}
						} else {
							fn.Instrs[i-1].Local = fn.OwnedParams[0].Local
						}
					}
				}
			}
			if !changed {
				t.Fatal("missing return operand")
			}
			if err := ValidateAllocationLowering(plan, program); err == nil {
				t.Fatal("accepted forged aggregate return operand")
			}
		})
	}
}

func TestTranslationPreservesIslandResultSlotsV2(t *testing.T) {
	for _, mutation := range []string{"none", "slot", "plan", "missing", "status"} {
		t.Run(mutation, func(t *testing.T) {
			_, program := islandCallLifetimeProgramV2(t, islandAggregateReturnSourceV2)
			before := program.Funcs[0]
			for _, fn := range program.Funcs {
				if fn.Name == "forward" {
					before = fn
				}
			}
			after := before
			after.Instrs = append([]ir.IRInstr(nil), before.Instrs...)
			changed := false
			for i := range after.Instrs {
				instr := &after.Instrs[i]
				if len(instr.IslandResultPlansV2) == 0 {
					continue
				}
				changed = true
				instr.IslandResultPlansV2 = append([]ir.IRIslandResultPlanV2(nil), instr.IslandResultPlansV2...)
				switch mutation {
				case "slot":
					instr.IslandResultPlansV2[0].Slot++
				case "plan":
					instr.IslandResultPlansV2[0].Plan.PlanDigest += "wrong"
				case "missing":
					instr.IslandResultPlansV2 = nil
				case "status":
					instr.IslandResultPlansV2[0].StatusSlot = 2
				}
			}
			if !changed {
				t.Fatal("missing Island result authority")
			}
			err := validateReleaseAuthorityV1(before, after)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("translation authority = %v", err)
			}
		})
	}
}

func TestValidateIslandResultRejectsForeignInstructionV2(t *testing.T) {
	plan, program := islandCallLifetimeProgramV2(t, islandAggregateReturnSourceV2)
	changed := false
	for f := range program.Funcs {
		fn := &program.Funcs[f]
		if fn.Name != "forward" {
			continue
		}
		for _, instr := range fn.Instrs {
			if len(instr.IslandResultPlansV2) != 0 {
				fn.Instrs[0].IslandResultPlansV2 = append([]ir.IRIslandResultPlanV2(nil),
					instr.IslandResultPlansV2...)
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatal("missing metadata to mutate")
	}
	if err := ValidateAllocationLowering(plan, program); err == nil {
		t.Fatal("accepted result authority on a non-result instruction")
	}
}
