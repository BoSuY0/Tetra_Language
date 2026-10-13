package validation

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const throwingIslandResultValidationSourceV2 = `
struct Box:
    owner: island
func make(fail: Bool) -> Box throws Int
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(owner: core.island_new(64))
        if fail:
            throw 1
        return box
func inspect(fail: Bool) -> Int throws Int
uses alloc, islands, mem:
    unsafe:
        let guard: island = core.island_new(64)
        let box: Box = try make(fail)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        return bytes[0]
func main() -> Int:
    return 0
`

func TestValidateThrowingIslandResultV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "call-status-missing", "call-status-slot", "return-status-missing",
		"success-status", "failure-status", "failure-capability", "success-branch",
	} {
		t.Run(mutation, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, throwingIslandResultValidationSourceV2)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatal(err)
			}
			changed := mutation == "none"
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				for index := range fn.Instrs {
					instr := &fn.Instrs[index]
					if len(instr.IslandResultPlansV2) != 0 {
						leaf := &instr.IslandResultPlansV2[0]
						if leaf.StatusSlot != 2 || leaf.Slot != 0 {
							t.Fatalf("unexpected result authority: %+v", leaf)
						}
						switch {
						case mutation == "call-status-missing" && instr.Kind == ir.IRCall:
							leaf.StatusSlot, changed = 0, true
						case mutation == "call-status-slot" && instr.Kind == ir.IRCall:
							leaf.StatusSlot, changed = 1, true
						case mutation == "return-status-missing" && instr.Kind == ir.IRReturn:
							leaf.StatusSlot, changed = 0, true
						}
					}
					if fn.Name == "make" && instr.Kind == ir.IRConstI32 {
						switch {
						case mutation == "success-status" && instr.Pos.Line == 10 && instr.Imm == 0:
							instr.Imm, changed = 1, true
						case mutation == "failure-status" && instr.Pos.Line == 9 && instr.Imm == 1:
							instr.Imm, changed = 0, true
						case mutation == "failure-capability" && instr.Pos.Line == 9 && instr.Imm == 0:
							instr.Imm, changed = 8, true
						}
					}
					if mutation == "success-branch" && fn.Name == "inspect" &&
						instr.Kind == ir.IRJmpIfZero && instr.Pos.Line == 15 {
						// Force the failed result through the success-only binding.
						fn.Instrs[index-1] = ir.IRInstr{Kind: ir.IRConstI32, Pos: instr.Pos}
						changed = true
					}
				}
			}
			if !changed {
				t.Fatal("mutation did not find its target")
			}
			err := ValidateAllocationLowering(plan, program)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("throwing Island result verification: %v", err)
			}
		})
	}
}
