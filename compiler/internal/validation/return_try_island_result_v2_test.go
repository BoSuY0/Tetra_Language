package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestValidateReturnTryIslandResultV2(t *testing.T) {
	source := strings.Replace(throwingIslandResultValidationSourceV2,
		"try make(fail)", "try relay(fail)", 1)
	source += `
func relay(fail: Bool) -> Box throws Int
uses alloc, islands, mem:
    unsafe:
        let guard: island = core.island_new(64)
        let heap: []u8 = core.make_u8(3)
        return try make(fail)
`
	for _, mutation := range []string{
		"none", "call-plan", "return-plan", "returned-capability", "success-status", "failure-status",
	} {
		t.Run(mutation, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, source)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatal(err)
			}
			changed := mutation == "none"
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				if fn.Name != "relay" {
					continue
				}
				capabilityLocal := -1
				for index, instr := range fn.Instrs {
					if instr.Kind != ir.IRCall || instr.Name != "make" {
						continue
					}
					if len(instr.IslandResultPlansV2) != 1 {
						t.Fatal("missing relay call result authority")
					}
					store := fn.Instrs[index+instr.RetSlots-instr.IslandResultPlansV2[0].Slot]
					if store.Kind != ir.IRStoreLocal {
						t.Fatal("call normalization did not save the physical capability")
					}
					capabilityLocal = store.Local
					if mutation == "call-plan" {
						fn.Instrs[index].IslandResultPlansV2 = nil
						changed = true
					}
				}
				if capabilityLocal < 0 {
					t.Fatal("relay did not call its producer")
				}
				for index := range fn.Instrs {
					instr := &fn.Instrs[index]
					switch {
					case mutation == "return-plan" && instr.Kind == ir.IRReturn &&
						len(instr.IslandResultPlansV2) != 0:
						instr.IslandResultPlansV2, changed = nil, true
					case mutation == "returned-capability" && instr.Kind == ir.IRLoadLocal &&
						instr.Local == capabilityLocal:
						*instr = ir.IRInstr{Kind: ir.IRConstI32, Pos: instr.Pos}
						changed = true
					case mutation == "success-status" && instr.Kind == ir.IRConstI32 &&
						instr.Imm == 0 && instr.Pos.Col == 9:
						instr.Imm, changed = 1, true
					case mutation == "failure-status" && instr.Kind == ir.IRConstI32 && instr.Imm == 1:
						instr.Imm, changed = 0, true
					}
				}
			}
			if !changed {
				t.Fatal("no return try mutation target")
			}
			err := ValidateAllocationLowering(plan, program)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("return try allocation validation: %v", err)
			}
		})
	}
}
