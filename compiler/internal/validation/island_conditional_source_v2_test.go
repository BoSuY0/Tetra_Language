package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const conditionalIslandSourceV2 = `enum Owner:
    case empty
    case held(island)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64))
        return Owner.empty
func relay(flag: Bool) -> Owner
uses alloc, islands, mem:
    return create(flag)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = relay(true)
        drop(value)
        return 0
`

func TestIslandConditionalSourceLifetimeProofV2(t *testing.T) {
	for _, mutation := range []string{"none", "active-tag", "empty-tag", "call-guard", "transfer"} {
		t.Run(mutation, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, conditionalIslandSourceV2)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatal(err)
			}
			changed := mutation == "none"
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				for i := range fn.Instrs {
					if changed {
						break
					}
					instr := &fn.Instrs[i]
					if mutation == "call-guard" && instr.Kind == ir.IRCall && instr.Name == "relay" {
						instr.IslandResultPlansV2[0].Guards[0].ExpectedOrdinal = 0
						changed = true
					}
					if fn.Name != "create" {
						continue
					}
					if mutation == "transfer" && len(instr.IslandResultPlansV2) != 0 {
						instr.ReleaseTransferPlan = ir.IRReleasePlanRefV1{}
						changed = true
					}
					if mutation == "active-tag" && instr.Kind == ir.IRConstI32 && instr.Imm == 1 {
						instr.Imm, changed = 0, true
					}
					if mutation == "empty-tag" && instr.Kind == ir.IRReturn &&
						len(instr.IslandResultPlansV2) == 0 && i >= 2 {
						if fn.Instrs[i-2].Kind != ir.IRConstI32 || fn.Instrs[i-2].Imm != 0 {
							t.Fatal("empty return lost its physical tag")
						}
						fn.Instrs[i-2].Imm, changed = 1, true
					}
				}
			}
			if !changed {
				t.Fatal("mutation found no conditional source authority")
			}
			err := ValidateAllocationLowering(plan, program)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("source lifetime proof = %v", err)
			}
		})
	}
}

func TestTranslationPreservesConditionalIslandDropV2(t *testing.T) {
	for _, mutation := range []string{"local", "ordinal", "target"} {
		t.Run(mutation, func(t *testing.T) {
			_, before := islandCallLifetimeProgramV2(t, conditionalIslandSourceV2)
			if _, err := ValidateTranslation(before, before); err != nil {
				t.Fatal(err)
			}
			after := *before
			after.Funcs = append([]ir.IRFunc(nil), before.Funcs...)
			changed := false
			for f, fn := range before.Funcs {
				if fn.Name != "main" {
					continue
				}
				ops := append([]ir.IRInstr(nil), fn.Instrs...)
				after.Funcs[f].Instrs = ops
				for i, instr := range ops {
					if instr.Kind != ir.IRDropOwned || i < 5 {
						continue
					}
					switch mutation {
					case "local":
						ops[i-5].Local++
					case "ordinal":
						ops[i-4].Imm = 0
					case "target":
						ops[i-2].Label = 900001
						after.Funcs[f].Instrs = append(ops, ir.IRInstr{Kind: ir.IRLabel, Label: 900001},
							ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn})
					}
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("no guarded Island drop")
			}
			if _, err := ValidateTranslation(before, &after); err == nil ||
				!strings.Contains(err.Error(), "release guard changed") {
				t.Fatalf("conditional guard translation = %v", err)
			}
		})
	}
}
