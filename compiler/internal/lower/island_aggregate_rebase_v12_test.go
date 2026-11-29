package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandAggregateRebaseIRV12(t *testing.T) {
	proof, fn := collectionOptionalSourceTextIRV4(t, `struct Inner:
    marker: Int
    value: island
struct Box:
    inner: Inner
func view(box: borrow Box) -> borrow []u8 uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(box.inner.value, 4)
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let inner: Inner = Inner(marker: 3, value: owner)
        let box: Box = Box(inner: inner)
        var bytes: []u8 = view(box)
        bytes[0] = 13
        let result: Int = bytes[0] + box.inner.marker - 16
        drop(box.inner.value)
        return result
`)
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	drop := -1
	for index, instr := range fn.Instrs {
		if instr.Pos.Line == 17 && instr.Kind == ir.IRDropOwned &&
			instr.OwnershipDomain == ir.IROwnershipDomainIsland {
			drop = index
		}
	}
	if drop < 0 || fn.Instrs[drop].ReleasePlan.PlanID == "" {
		t.Fatal("rebased Island leaf has no authenticated drop")
	}
	mutated := fn
	mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
	mutated.Instrs[drop].ReleasePlan = ir.IRReleasePlanRefV1{}
	if err := proof.validateIR(mutated); err == nil {
		t.Fatal("rebased Island drop without its release plan was accepted")
	}
}
