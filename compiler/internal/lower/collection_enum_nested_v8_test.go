package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const collectionEnumNestedSourceV8 = `enum Group:
    case children([]Packet)
    case empty
enum Packet:
    case bytes([]u8)
    case empty
func main() -> Int uses alloc, mem:
    var groups: []Group = core.collection_new<Group>(2)
    var packets: []Packet = core.collection_new<Packet>(2)
    let first: Packet = Packet.bytes(core.make_u8(8))
    packets[0] = first
    let group: Group = Group.children(packets)
    groups[0] = group
    let taken: Group = groups[0]
    groups[0] = taken
    return 0
`

func TestCollectionEnumNestedSourceGuardV8(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "missing_child_guard", "child_case", "child_mask", "child_frame",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, collectionEnumNestedSourceV8)
			changed := mutation == "unchanged"
			for i := range fn.Instrs {
				instr := &fn.Instrs[i]
				if instr.CollectionNestedV7 == nil || instr.CollectionEnumV7 == nil ||
					instr.Kind != ir.IRCollectionPutV1 {
					continue
				}
				instr.CollectionNestedV7 = ir.CloneCollectionNestedV7(instr.CollectionNestedV7)
				child := instr.CollectionNestedV7.Children[0]
				if child == nil || child.EnumV7 == nil {
					t.Fatal("source needs a guarded child enum walk")
				}
				switch mutation {
				case "missing_child_guard":
					child.EnumV7 = nil
				case "child_case":
					child.EnumV7.Leaves[0].Ordinal++
				case "child_mask":
					child.EnumV7.Cases[0].ValueOffsets = nil
				case "child_frame":
					child.FrameLocal = instr.CollectionAddressLocal
				}
				changed = true
				break
			}
			if !changed {
				t.Fatal("nested source mutation did not run")
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("nested enum validator = %v", err)
			}
		})
	}
}
