package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const collectionEnumSourceV8 = `enum Packet:
    case bytes([]u8, []u8)
    case other([]u8)
    case empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let named: []u8 = core.make_u8(8)
    let first: Packet = Packet.bytes(named, core.make_u8(8))
    xs[0] = first
    var i: Int = 0
    while i < 3:
        if i % 2 == 0:
            let next: Packet = Packet.other(core.make_u8(8))
            xs[0] = next
        else:
            let empty: Packet = Packet.empty
            xs[0] = empty
        let seen: Int = match (xs[0]):
        case Packet.bytes(a, b):
            a.len + b.len
        case Packet.other(a):
            a.len
        case Packet.empty:
            0
        let taken: Packet = xs[0]
        let size: Int = match taken:
        case Packet.bytes(a, b):
            a.len + b.len
        case Packet.other(a):
            a.len
        case Packet.empty:
            0
        xs[0] = taken
        i = i + 1
    return 0
`

func TestCollectionEnumSourceTransportV8(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "take_guard", "take_token", "take_leaf_case", "birth_transfer", "read_guard",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, collectionEnumSourceV8)
			changed := mutation == "unchanged"
			for i := range fn.Instrs {
				instr := &fn.Instrs[i]
				if mutation == "birth_transfer" && instr.ReleaseTransferPlan.PlanID != "" &&
					proof.operations[instr.ReleaseTransferPlan.ActionID].CollectionEnumBirthV8 != nil {
					instr.Local++
					changed = true
					break
				}
				if mutation == "read_guard" && instr.Kind == ir.IRCollectionLoadV1 &&
					instr.CollectionEnumV7 != nil {
					instr.CollectionEnumV7 = nil
					changed = true
					break
				}
				if instr.Kind != ir.IRCollectionTakeV1 || instr.CollectionEnumV7 == nil {
					continue
				}
				instr.CollectionEnumV7 = ir.CloneCollectionEnumV7(instr.CollectionEnumV7)
				switch mutation {
				case "take_guard":
					instr.CollectionEnumV7 = nil
				case "take_token":
					instr.CollectionTokenLocals = append([]int(nil), instr.CollectionTokenLocals...)
					instr.CollectionTokenLocals[0]++
				case "take_leaf_case":
					instr.CollectionEnumV7.Leaves[0].Ordinal++
				default:
					continue
				}
				changed = true
				break
			}
			if !changed {
				t.Fatal("source mutation did not run")
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("enum transport validator = %v", err)
			}
		})
	}
}
