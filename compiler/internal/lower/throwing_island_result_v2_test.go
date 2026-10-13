package lower

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const throwingIslandResultSourceV2 = `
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

func TestThrowingIslandResultLoweringV2(t *testing.T) {
	for _, bare := range []bool{false, true} {
		source := throwingIslandResultSourceV2
		if bare {
			source = strings.NewReplacer("-> Box", "-> island", "box: Box", "box: island",
				"Box(owner: core.island_new(64))", "core.island_new(64)", "box.owner", "box").Replace(source)
		}
		checked, state := aggregateDataflowCheckedStateV1(t, source, true)
		result, err := LowerPlannedProgram(checked, state.Plan, memoryRuntimeV2LowerOptions())
		if err != nil {
			t.Fatal(err)
		}
		if err := VerifyProgram(result.Program); err != nil {
			t.Fatal(err)
		}
		if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
			t.Fatal(err)
		}
	}
}

func TestThrowingIslandStatusParticipatesInDigestV2(t *testing.T) {
	var previous [32]byte
	for _, status := range []int{0, 2} {
		payload := moduleLoweringDigestPayload{Schema: "tetra.lowering.module.v1",
			Funcs: []ir.IRFunc{{Name: "make", Instrs: []ir.IRInstr{{Kind: ir.IRReturn,
				IslandResultPlansV2: []ir.IRIslandResultPlanV2{{Slot: 0, StatusSlot: status,
					Plan: ir.IRReleasePlanRefV1{PlanID: "result"}}}}}}}}
		raw, err := json.Marshal(payload)
		if err != nil || strings.Contains(string(raw), "StatusSlot") != (status != 0) {
			t.Fatalf("status metadata JSON: %s, %v", raw, err)
		}
		digest, err := moduleLoweringPayloadSHA256(payload)
		if err != nil || digest == previous {
			t.Fatalf("status metadata digest: %x, %v", digest, err)
		}
		previous = digest
	}
}

func TestThrowingIslandResultRejectsChangedAuthorityV2(t *testing.T) {
	for _, mutation := range []string{
		"call-status", "return-status", "success-status", "success-branch",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, throwingIslandResultSourceV2, true)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			name := "make"
			if mutation == "call-status" || mutation == "success-branch" {
				name = "inspect"
			}
			fn := findIRFuncByName(t, result.Program.Funcs, name)
			proof := schedule.function(name)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			changed := false
			for index := range fn.Instrs {
				instr := &fn.Instrs[index]
				if (mutation == "call-status" || mutation == "return-status") &&
					len(instr.IslandResultPlansV2) != 0 {
					instr.IslandResultPlansV2[0].StatusSlot = 0
					changed = true
				}
				if mutation == "success-status" && instr.Kind == ir.IRConstI32 &&
					instr.Pos.Line == 10 && instr.Imm == 0 {
					instr.Imm, changed = 1, true
				}
				if mutation == "success-branch" && instr.Kind == ir.IRJmpIfZero && instr.Pos.Line == 15 {
					fn.Instrs[index-1] = ir.IRInstr{Kind: ir.IRConstI32, Pos: instr.Pos}
					changed = true
				}
			}
			if !changed {
				t.Fatal("no authority mutation target")
			}
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("accepted changed throwing Island authority")
			}
		})
	}
}
