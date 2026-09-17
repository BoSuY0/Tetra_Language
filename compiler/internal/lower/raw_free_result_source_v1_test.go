package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func rawFreeResultSourceV1(explicit bool) string {
	free := "        let result = core.free_raw(first, mem)\n"
	if explicit {
		free += "        drop(result)\n"
	}
	return strings.Replace(rawAllocationSourceV1, "        let second =",
		free+"        let second =", 1)
}

func TestRawFreeResultSourceV1(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		result := lowerRawAllocationTextV1(t, rawFreeResultSourceV1(explicit))
		fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
		free := 0
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRRawFreeV1 {
				free++
				if instr.ReleaseConsumePlan.PlanID == "" || instr.ReleasePlan.PlanID == "" {
					t.Fatal("raw free lacks its consume and result plans")
				}
			}
		}
		if free != 1 {
			t.Fatalf("native raw free count: %d", free)
		}
	}
}

func TestRawFreeResultSourceRejectsForgedIRV1(t *testing.T) {
	for _, mutation := range []string{"consume-plan", "result-kind", "input-load",
		"source-clear", "scratch-clear", "tag-conversion", "result-store", "cleanup-branch",
		"cleanup-clear", "cleanup-entry", "cleanup-after-return"} {
		t.Run(mutation, func(t *testing.T) {
			result := lowerRawAllocationTextV1(t, rawFreeResultSourceV1(false))
			fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
			f := result.releaseVerifier.function("exercise")
			native, drop := -1, -1
			for i, instr := range fn.Instrs {
				if instr.Kind == ir.IRRawFreeV1 {
					native = i
				}
				binding, _, ok := f.bindingForRef(instr.ReleasePlan)
				if ok && instr.Kind == ir.IRRawDropV1 &&
					binding.storage == canonicalReleaseStorageRawFreeResult {
					drop = i
				}
			}
			if native < 0 || drop < 0 {
				t.Fatal("missing native conditional lifecycle")
			}
			group := f.rawFreeGroupsV1[fn.Instrs[native].ReleasePlan.PlanID]
			start := native - group.nativeOffset
			end := start + len(group.instrs)
			switch mutation {
			case "consume-plan":
				fn.Instrs[native].ReleaseConsumePlan = ir.IRReleasePlanRefV1{}
			case "result-kind":
				fn.Instrs[native].Kind = ir.IRRawAllocateV1
			case "input-load":
				fn.Instrs[start].Local++
			case "source-clear":
				fn.Instrs[native+7].ImmU64 = 1
			case "scratch-clear":
				fn.Instrs[end-2].ImmU64 = 1
			case "tag-conversion":
				for i := native; i < end; i++ {
					if fn.Instrs[i].Kind == ir.IRTestBitI64 {
						fn.Instrs[i].Imm = 1
					}
				}
			case "result-store":
				fn.Instrs[end].Local++
			case "cleanup-branch":
				fn.Instrs[drop-6].Kind = ir.IRJmp
			case "cleanup-clear":
				fn.Instrs[drop+2].ImmU64 = 1
			case "cleanup-entry":
				entry := ir.IRInstr{Kind: ir.IRJmp, Label: fn.Instrs[drop+1].Label}
				fn.Instrs = append([]ir.IRInstr{entry}, fn.Instrs...)
			case "cleanup-after-return":
				first, last, ok := f.rawFreeResultCleanupBoundsV1(fn, drop)
				if !ok {
					t.Fatal("invalid original cleanup group")
				}
				moved := append([]ir.IRInstr(nil), fn.Instrs[first:last]...)
				fn.Instrs = append(fn.Instrs[:first], fn.Instrs[last:]...)
				fn.Instrs = append(fn.Instrs, moved...)
			}
			if err := f.validateIR(fn); err == nil {
				t.Fatal("forged conditional lifecycle escaped canonical IR validation")
			}
		})
	}
}
