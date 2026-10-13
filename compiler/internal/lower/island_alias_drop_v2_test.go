package lower

import (
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
)

const islandFieldAliasDropSourceV2 = `
struct OwnerBox:
    owner: island

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: OwnerBox = OwnerBox(owner: owner)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        let result: Int = bytes[0]
        drop(box.owner)
        return result
`

func TestLowerIslandFieldAliasDropV2(t *testing.T) {
	for _, mutation := range []string{"valid", "forged", "wrong-owner", "wrong-copy"} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := t06CheckedAndState(t, islandFieldAliasDropSourceV2,
				allocplan.Options{})
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			index := firstInstrKindIndex(fn, ir.IRDropOwned)
			if index <= 0 || fn.Instrs[index-1].Kind != ir.IRLoadLocal {
				t.Fatal("missing field alias load")
			}
			proof := schedule.function("main")
			binding, _, ok := proof.bindingForRef(fn.Instrs[index].ReleasePlan)
			if !ok || fn.Instrs[index-1].Local == binding.local {
				t.Fatal("fixture did not retain a distinct field alias")
			}
			switch mutation {
			case "forged":
				fn.Instrs[index-1] = ir.IRInstr{Kind: ir.IRConstI64, Imm64: 1 << 16}
			case "wrong-owner":
				fn.Instrs[index-1].Local = fn.MemoryDomainLocal
			case "wrong-copy":
				alias := fn.Instrs[index-1].Local
				found := false
				for i := 1; i < index; i++ {
					if fn.Instrs[i].Kind == ir.IRStoreLocal && fn.Instrs[i].Local == alias {
						fn.Instrs[i-1] = ir.IRInstr{Kind: ir.IRConstI64, Imm64: 1 << 16}
						found = true
					}
				}
				if !found {
					t.Fatal("missing field alias store")
				}
			}
			err = proof.validateIR(fn)
			if mutation == "valid" && err != nil {
				t.Fatal(err)
			}
			if mutation != "valid" && err == nil {
				t.Fatal("substituted field alias retained release authority")
			}
		})
	}
}
