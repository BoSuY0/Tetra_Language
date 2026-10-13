package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const islandMultipleOwnersSourceV2 = `
func dispose(first: consume island, second: consume island) -> Int:
    drop(second)
    drop(first)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(64)
        let second: island = core.island_new(64)
        let spare: island = core.island_new(64)
        let result: Int = dispose(first, second)
        drop(spare)
        return result
`

func TestValidateIslandMultipleOwnersWithoutSlicesV2(t *testing.T) {
	plan, program := islandCallLifetimeProgramV2(t, islandMultipleOwnersSourceV2)
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatal(err)
	}
}

func TestValidateIslandMultipleOwnerOperandMutationsV2(t *testing.T) {
	for _, mutation := range []string{
		"duplicate", "unplanned-owner", "forged", "missing-primary", "primary-digest",
		"callee-binding", "callee-duplicate", "stale-first", "stale-second",
	} {
		t.Run(mutation, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, islandMultipleOwnersSourceV2)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatal(err)
			}
			changed := false
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				if fn.Name == "dispose" && strings.HasPrefix(mutation, "callee-") {
					if len(fn.OwnedParams) != 2 {
						t.Fatal("missing two callee owners")
					}
					if mutation == "callee-binding" {
						fn.OwnedParams[1].ReleaseBinding.BindingDigest += "wrong"
					} else {
						fn.OwnedParams[1].Local = fn.OwnedParams[0].Local
					}
					changed = true
				}
				if fn.Name != "main" || strings.HasPrefix(mutation, "callee-") {
					continue
				}
				var owners []int
				for i, instr := range fn.Instrs {
					if instr.Kind == ir.IRIslandNew && i+1 < len(fn.Instrs) &&
						fn.Instrs[i+1].Kind == ir.IRStoreLocal {
						owners = append(owners, fn.Instrs[i+1].Local)
					}
					if instr.Kind != ir.IRCall || instr.Name != "dispose" {
						continue
					}
					if len(owners) != 3 || i < 2 || fn.Instrs[i-1].Kind != ir.IRLoadLocal ||
						fn.Instrs[i-1].Local != owners[1] {
						t.Fatal("missing second physical argument")
					}
					switch mutation {
					case "duplicate":
						fn.Instrs[i-1].Local = owners[0]
					case "unplanned-owner":
						fn.Instrs[i-1].Local = owners[2]
					case "forged":
						fn.Instrs[i-1] = ir.IRInstr{Kind: ir.IRConstI64, Imm64: 1 << 16}
					case "missing-primary":
						fn.Instrs[i].ReleaseConsumePlan = ir.IRReleasePlanRefV1{}
					case "primary-digest":
						fn.Instrs[i].ReleaseConsumePlan.PlanDigest += "wrong"
					case "stale-first", "stale-second":
						local := owners[0]
						if mutation == "stale-second" {
							local = owners[1]
						}
						tail := append([]ir.IRInstr(nil), fn.Instrs[i+1:]...)
						fn.Instrs = append(fn.Instrs[:i+1],
							ir.IRInstr{Kind: ir.IRLoadLocal, Local: local},
							ir.IRInstr{Kind: ir.IRIslandFree})
						fn.Instrs = append(fn.Instrs, tail...)
					}
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("missing mutation target")
			}
			if err := ValidateAllocationLowering(plan, program); err == nil {
				t.Fatal("accepted changed multi-owner authority")
			}
		})
	}
}

func TestValidateIslandSecondaryConsumeRejectsLiveBorrowV2(t *testing.T) {
	source := strings.Replace(islandMultipleOwnersSourceV2,
		"let result: Int = dispose(first, second)",
		"let words: []i32 = core.island_make_i32(second, 2)\n"+
			"        let result: Int = words[0] + dispose(first, second)", 1)
	plan, program := islandCallLifetimeProgramV2(t, source)
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatal(err)
	}
	changed := false
	for f := range program.Funcs {
		fn := &program.Funcs[f]
		if fn.Name != "main" {
			continue
		}
		base := -1
		for i, instr := range fn.Instrs {
			if instr.Kind == ir.IRIslandMakeSliceI32 && i+2 < len(fn.Instrs) &&
				fn.Instrs[i+2].Kind == ir.IRStoreLocal {
				base = fn.Instrs[i+2].Local
			}
			if base >= 0 && i >= 3 && instr.Kind == ir.IRStoreLocal && instr.Local == base &&
				fn.Instrs[i-1].Kind == ir.IRStoreLocal && fn.Instrs[i-1].Local == base+1 &&
				fn.Instrs[i-3].Kind == ir.IRConstI32 && fn.Instrs[i-3].Imm == 0 {
				fn.Instrs[i-3] = ir.IRInstr{Kind: ir.IRLoadLocal, Local: base}
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatal("missing secondary borrow invalidation")
	}
	if err := ValidateAllocationLowering(plan, program); err == nil ||
		!strings.Contains(err.Error(), "consume operand has a live slice") {
		t.Fatalf("live secondary borrow: %v", err)
	}
}

func TestValidateIslandChoiceRejectsMissingReturnAuthorityV2(t *testing.T) {
	plan, program := islandCallLifetimeProgramV2(t)
	changed := false
	for f := range program.Funcs {
		fn := &program.Funcs[f]
		if fn.Name != "advance" {
			continue
		}
		for i := range fn.Instrs {
			if fn.Instrs[i].Kind == ir.IRReturn {
				fn.Instrs[i].ReleaseTransferPlan = ir.IRReleasePlanRefV1{}
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatal("missing conditional return")
	}
	if err := ValidateAllocationLowering(plan, program); err == nil ||
		!strings.Contains(err.Error(), "invalid Island return authority") {
		t.Fatalf("unbound return branch: %v", err)
	}
}
