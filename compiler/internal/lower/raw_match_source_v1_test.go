package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const rawMatchSourceV1 = `
func exercise(cap1: cap.mem, cap2: cap.mem) -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let allocation = try core.allocate_raw(raw.Layout{bytes: 19, alignment: 8}, allocator, mem)
        let result = core.free_raw(allocation, cap1)
        match result:
            case raw.FreeResult.freed:
                return 7
            case raw.FreeResult.rejected(returned, error):
                let retry = core.free_raw(returned, cap2)
                match retry:
                    case raw.FreeResult.freed:
                        return 11
                    case raw.FreeResult.rejected(returned_again, error_again):
                        drop(returned_again)
                        return 17
func main() -> Int:
    return 0
`

func TestRawMatchSourceV1HasConditionalPublication(t *testing.T) {
	result := lowerRawAllocationTextV1(t, rawMatchSourceV1)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	f := result.releaseVerifier.function("exercise")
	consume, produce := 0, 0
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRStoreLocal && instr.ReleaseConsumePlan.PlanID != "" {
			consume++
		}
		if instr.ReleaseProducePlan.PlanID != "" {
			produce++
		}
	}
	if len(f.rawMatchGroupsV1) != 4 || consume != 2 || produce != 2 {
		t.Fatalf("incomplete match dispatch: groups=%d consume=%d produce=%d",
			len(f.rawMatchGroupsV1), consume, produce)
	}
}

func rawMatchVariantSourceV1(variant string) string {
	source := rawMatchSourceV1
	switch variant {
	case "reversed":
		freed := "            case raw.FreeResult.freed:\n                return 7\n"
		source = strings.Replace(source, freed, "", 1)
		source = strings.Replace(source, "func main()", freed+"func main()", 1)
	case "implicit":
		source = strings.Replace(source, "                        drop(returned_again)\n", "", 1)
	case "failure":
		source = strings.Replace(source, "                let retry =",
			"                let later = try core.allocate_raw(\n"+
				"                    raw.Layout{bytes: 0, alignment: 8}, allocator, mem)\n"+
				"                let retry =", 1)
	}
	return source
}

func TestRawMatchSourceV1Variants(t *testing.T) {
	for _, variant := range []string{"reversed", "implicit", "failure"} {
		t.Run(variant, func(t *testing.T) {
			lowerRawAllocationTextV1(t, rawMatchVariantSourceV1(variant))
		})
	}
}

func TestRawMatchSourceRejectsForgedIRV1(t *testing.T) {
	for _, mutation := range []string{"consume-plan", "produce-plan", "input-load", "source-clear",
		"branch-kind", "branch-target", "scratch-clear", "payload-store", "error-store",
		"private-read", "private-write", "body-entry", "prologue-entry", "dead-dispatch"} {
		t.Run(mutation, func(t *testing.T) {
			result := lowerRawAllocationTextV1(t, rawMatchSourceV1)
			fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
			f := result.releaseVerifier.function("exercise")
			consume := -1
			var group canonicalRawMatchGroupV1
			for i, instr := range fn.Instrs {
				if found, ok := f.rawMatchGroupsV1[instr.ReleaseConsumePlan.PlanID]; ok {
					consume, group = i, found
					break
				}
			}
			if consume < 0 {
				t.Fatal("missing match dispatch")
			}
			start := consume - group.consumeOffset
			produce := start + group.produceOffset
			switch mutation {
			case "consume-plan":
				fn.Instrs[consume].ReleaseConsumePlan = ir.IRReleasePlanRefV1{}
			case "produce-plan":
				fn.Instrs[produce].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
			case "input-load":
				fn.Instrs[start].Local++
			case "source-clear":
				fn.Instrs[consume-1].ImmU64 = 1
			case "branch-kind":
				fn.Instrs[consume+2].Kind = ir.IRJmp
			case "branch-target":
				fn.Instrs[consume+2].Label = group.bodyLabels[1]
			case "scratch-clear":
				fn.Instrs[produce-7].ImmU64 = 1
			case "payload-store":
				fn.Instrs[produce].Local++
			case "error-store":
				fn.Instrs[produce-5].Local++
			case "private-read":
				fn.Instrs = append(fn.Instrs, ir.IRInstr{
					Kind: ir.IRLoadLocal, Local: group.scratch})
			case "private-write":
				fn.Instrs = append(fn.Instrs, ir.IRInstr{
					Kind: ir.IRStoreLocal, Local: group.scratch})
			case "body-entry":
				fn.Instrs = append(fn.Instrs, ir.IRInstr{
					Kind: ir.IRJmp, Label: group.bodyLabels[0]})
			case "prologue-entry":
				fn.Instrs = append(fn.Instrs, ir.IRInstr{
					Kind: ir.IRJmp, Label: fn.Instrs[consume+2].Label})
			case "dead-dispatch":
				fn.Instrs = append([]ir.IRInstr{{Kind: ir.IRReturn}}, fn.Instrs...)
			}
			if err := f.validateIR(fn); err == nil {
				t.Fatal("forged match dispatch passed canonical validation")
			}
		})
	}
}
