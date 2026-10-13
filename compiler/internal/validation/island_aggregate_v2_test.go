package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const islandAggregateConsumeSourceV2 = `
struct Pair:
    first: island
    marker: Int
    second: island
struct Outer:
    marker: Int
    pair: Pair
func dispose(box: consume Outer) -> Int:
    drop(box)
    return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let box: Outer = Outer(marker: 17,
            pair: Pair(first: core.island_new(64), marker: 23,
                second: core.island_new(64)))
        return dispose(box)
`

func TestValidateIslandAggregateConsumeAuthorityV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "scalar-slot", "duplicate-slot", "missing-owner", "heap-token",
		"binding-digest", "binding-swap", "layout", "release-kind",
	} {
		t.Run(mutation, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, islandAggregateConsumeSourceV2)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatal(err)
			}
			found := false
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				if fn.Name != "dispose" {
					continue
				}
				found = true
				if len(fn.OwnedParams) != 2 || fn.OwnedParams[0].Local != 1 ||
					fn.OwnedParams[1].Local != 3 {
					t.Fatalf("nested Island slots = %+v", fn.OwnedParams)
				}
				for _, param := range fn.OwnedParams {
					if param.HasOwnerToken || param.OwnershipDomain != ir.IROwnershipDomainIsland {
						t.Fatalf("Island gained heap authority: %+v", param)
					}
				}
				switch mutation {
				case "scalar-slot":
					fn.OwnedParams[1].Local = 2
				case "duplicate-slot":
					fn.OwnedParams[1].Local = fn.OwnedParams[0].Local
				case "missing-owner":
					fn.OwnedParams = fn.OwnedParams[:1]
				case "heap-token":
					fn.OwnedParams[1].HasOwnerToken = true
				case "binding-digest":
					fn.OwnedParams[1].ReleaseBinding.BindingDigest += "wrong"
				case "binding-swap":
					fn.OwnedParams[0].ReleaseBinding, fn.OwnedParams[1].ReleaseBinding =
						fn.OwnedParams[1].ReleaseBinding, fn.OwnedParams[0].ReleaseBinding
				case "layout":
					fn.OwnedParams[1].LayoutID = "layout:slice:u8:v1"
				case "release-kind":
					fn.OwnedParams[1].ReleaseKind = ""
				}
			}
			if !found {
				t.Fatal("missing consumed aggregate function")
			}
			err := ValidateAllocationLowering(plan, program)
			if mutation == "none" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil {
				t.Fatal("accepted changed aggregate Island authority")
			}
		})
	}
}

func TestValidateIslandCleanupRejectsRetainedBorrowV2(t *testing.T) {
	for _, budget := range []string{"", ", budget\nbudget(1024)"} {
		t.Run(budget, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, `
func main() -> Int
uses alloc, islands, mem`+budget+`:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 1)
        return bytes[0]
`)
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
					if instr.Kind == ir.IRIslandMakeSliceU8 && i+2 < len(fn.Instrs) &&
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
				t.Fatal("missing cleanup borrow invalidation")
			}
			if err := ValidateAllocationLowering(plan, program); err == nil ||
				!strings.Contains(err.Error(), "token.drop_live_compiler_borrows") {
				t.Fatalf("retained borrow at cleanup: %v", err)
			}
		})
	}
}
