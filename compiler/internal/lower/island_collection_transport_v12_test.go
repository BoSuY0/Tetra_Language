package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandCollectionTransportIRV12(t *testing.T) {
	proof, fn := collectionOptionalSourceTextIRV4(t, `struct Box:
    value: island
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var boxes: []Box = core.collection_new<Box>(1)
        boxes[0] = Box(value: owner)
        let box: Box = boxes[0]
        drop(box.value)
        return 0
`)
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	indices := map[ir.IRInstrKind]int{}
	for index, instr := range fn.Instrs {
		if len(instr.CollectionIslandLeavesV12) == 1 &&
			instr.CollectionIslandLeavesV12[0] {
			indices[instr.Kind] = index
		}
	}
	for _, kind := range []ir.IRInstrKind{
		ir.IRCollectionPutV1,
		ir.IRCollectionTakeV1,
		ir.IRDropOwned,
	} {
		if _, found := indices[kind]; !found {
			t.Fatalf("Island collection instruction %d is missing", kind)
		}
	}
	if !fn.Instrs[indices[ir.IRCollectionPutV1]].CollectionPutEmptyOnly {
		t.Fatal("Island collection put permits overwrite")
	}
	if fn.Instrs[indices[ir.IRCollectionPutV1]].ReleaseTransferPlan.Role != "transfer" ||
		fn.Instrs[indices[ir.IRCollectionTakeV1]].ReleaseProducePlan.Role != "produce" {
		t.Fatal("Island collection transport lacks exact release authority")
	}
	for _, kind := range []ir.IRInstrKind{
		ir.IRCollectionPutV1,
		ir.IRCollectionTakeV1,
		ir.IRDropOwned,
	} {
		mutated := fn
		mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
		mutated.Instrs[indices[kind]].CollectionIslandLeavesV12 = nil
		if err := proof.validateIR(mutated); err == nil {
			t.Fatalf("Island collection instruction %d without authority metadata was accepted", kind)
		}
	}
	mutated := fn
	mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
	mutated.Instrs[indices[ir.IRCollectionPutV1]].CollectionPutEmptyOnly = false
	if err := proof.validateIR(mutated); err == nil {
		t.Fatal("Island collection overwrite mutation was accepted")
	}
	mutated = fn
	mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
	mutated.Instrs[indices[ir.IRCollectionTakeV1]].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
	if err := proof.validateIR(mutated); err == nil {
		t.Fatal("Island collection take without produce authority was accepted")
	}
	mutated = fn
	mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
	mutated.Instrs[indices[ir.IRCollectionPutV1]].ReleaseTransferPlan = ir.IRReleasePlanRefV1{}
	if err := proof.validateIR(mutated); err == nil {
		t.Fatal("Island collection put without transfer authority was accepted")
	}
}
