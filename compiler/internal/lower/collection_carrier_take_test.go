package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

const collectionCarrierTakeSource = `struct Buffer:
    items: []String
    len: Int

func take(values: inout Buffer) -> String? uses mem:
    if values.len <= 0:
        return none
    let last: Int = values.len - 1
    let removed: String = values.items[last]
    values.len = last
    return removed

func main() -> Int uses alloc, mem:
    var values = Buffer(items: core.collection_new<String>(1), len: 1)
    let text: String = "kept".copy()
    values.items[0] = text
    let result = take(values)
    if let word = result:
        return word.len - 4
    return 1
`

func TestManagedBackingTakeKeepsResultAndBackingTokensSeparate(t *testing.T) {
	checked, schedule, program := lowerGenericOwnedProgramV12(
		t, collectionCarrierTakeSource, "collection-carrier-take.tetra",
	)
	sig := checked.FuncSigs["take"]
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		"take", sig, checked.Types, checked.ReleaseDescriptors, "linux-x64", true,
	)
	if err != nil || abi == nil {
		t.Fatalf("take ABI: %v", err)
	}
	payload, backing := -1, -1
	for _, slot := range abi.contract.ResultSlots {
		switch slot.Kind {
		case callabi.LinuxX64SlotResultTokenV2:
			payload = slot.Slot
		case callabi.LinuxX64SlotInoutTokenV2:
			backing = slot.Slot
		}
	}
	count := abi.contract.ResultSlotCount
	if payload < 0 || backing <= payload || backing != count-1 {
		t.Fatalf("unexpected token slots: payload %d, backing %d of %d", payload, backing, count)
	}
	var take semantics.ManagedBackingTake
	for _, fn := range checked.Funcs {
		if fn.Name == "take" {
			var proved bool
			take, proved = semantics.ProveManagedBackingTake(fn.Decl, sig, checked.Types)
			if !proved {
				t.Fatal("missing checked take")
			}
		}
	}
	changed := 0
	for _, original := range program.Funcs {
		for index, instr := range original.Instrs {
			mutated := original
			switch {
			case instr.Kind == ir.IRReturn && original.Name == "take":
				at := index - count + payload
				mutated.Instrs = append([]ir.IRInstr(nil), original.Instrs...)
				if instr.Pos == take.ReturnAt {
					if original.Instrs[at].Kind != ir.IRLoadLocal ||
						original.Instrs[index-1].Kind != ir.IRLoadLocal {
						t.Fatal("present arm token loads are absent")
					}
					mutated.Instrs[at].Local = original.Instrs[index-1].Local
				} else {
					if original.Instrs[at].Kind != ir.IRConstI32 || original.Instrs[at].Imm != 0 {
						t.Fatal("absent arm has an active token")
					}
					mutated.Instrs[at].Imm = 1
				}
			case instr.Kind == ir.IRCall && instr.Name == "take":
				at := index + 1 + count
				if original.Instrs[at].Kind != ir.IRLoadLocal ||
					original.Instrs[index+1].Kind != ir.IRStoreLocal {
					t.Fatal("result ABI spill and token capture are absent")
				}
				mutated.Instrs = append([]ir.IRInstr(nil), original.Instrs...)
				mutated.Instrs[at].Local = original.Instrs[index+1].Local
			default:
				continue
			}
			err := schedule.functions[original.Name].validateIR(mutated)
			if err == nil || !strings.Contains(err.Error(), "token mismatch") {
				t.Fatalf("%s instruction %d accepted a token change: %v",
					original.Name, index, err)
			}
			changed++
		}
	}
	if changed != 3 {
		t.Fatalf("tested %d token changes, want 3", changed)
	}
}
