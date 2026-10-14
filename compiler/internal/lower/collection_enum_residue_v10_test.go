package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const collectionEnumStructSourceV10 = `struct Pair:
    left: []u8
    right: []u8
enum Packet:
    case pair(Pair)
    case empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let pair: Pair = Pair{left: core.make_u8(8), right: core.make_u8(8)}
    let first: Packet = Packet.pair(pair)
    xs[0] = first
    let next: Packet = Packet.pair(Pair{left: core.make_u8(8), right: core.make_u8(8)})
    xs[0] = next
    let taken: Packet = xs[0]
    xs[0] = taken
    return 0
`

func TestCollectionEnumStructPayloadTransportV10(t *testing.T) {
	for _, mutation := range []string{"unchanged", "payload_offset", "token", "birth_transfer"} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, collectionEnumStructSourceV10)
			changed := mutation == "unchanged"
			for i := range fn.Instrs {
				instr := &fn.Instrs[i]
				if mutation == "birth_transfer" && instr.ReleaseTransferPlan.PlanID != "" &&
					proof.operations[instr.ReleaseTransferPlan.ActionID].CollectionEnumBirthV8 != nil {
					instr.Local++
					changed = true
					break
				}
				if instr.Kind != ir.IRCollectionTakeV1 || instr.CollectionEnumV7 == nil {
					continue
				}
				instr.CollectionEnumV7 = ir.CloneCollectionEnumV7(instr.CollectionEnumV7)
				switch mutation {
				case "payload_offset":
					instr.CollectionEnumV7.Leaves[0].ValueOffset += 8
				case "token":
					instr.CollectionTokenLocals = append([]int(nil), instr.CollectionTokenLocals...)
					instr.CollectionTokenLocals[0]++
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
				t.Fatalf("enum struct transport validator = %v", err)
			}
		})
	}
}

const collectionEnumSumSourceV10 = `enum Inner:
    case bytes([]u8)
    case pair([]u8, []u8)
    case empty
enum Packet:
    case value(Inner?)
    case empty
func makePacket(i: Int) -> Packet uses alloc, mem:
    if i % 5 == 0:
        let inner: Inner = Inner.bytes(core.make_u8(8))
        let present: Inner? = inner
        return Packet.value(present)
    if i % 5 == 1:
        let absent: Inner? = none
        return Packet.value(absent)
    if i % 5 == 2:
        let empty: Inner = Inner.empty
        let presentEmpty: Inner? = empty
        return Packet.value(presentEmpty)
    return Packet.empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let first: Packet = makePacket(0)
    xs[0] = first
    let taken: Packet = xs[0]
    xs[0] = taken
    xs[0] = makePacket(1)
    xs[0] = makePacket(2)
    return 0
`

const collectionEnumCopySourceV10 = `enum Packet:
    case bytes([]u8)
    case empty
func clone(value: borrow Packet) -> Packet uses alloc, mem:
    match value:
    case Packet.bytes(bytes):
        let owned: []u8 = bytes.copy()
        return Packet.bytes(owned)
    case Packet.empty:
        return Packet.empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    xs[0] = Packet.bytes(core.make_u8(8))
    let copied: Packet = clone(xs[0])
    xs[0] = Packet.empty
    let length: Int = match copied:
    case Packet.bytes(bytes):
        bytes.len
    case Packet.empty:
        0
    xs[1] = copied
    var i: Int = 0
    while i < 2:
        xs[i] = Packet.empty
        i = i + 1
    return length - 8
`

func TestCollectionEnumNestedGuardsAndCopyV10(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"nested_sum", collectionEnumSumSourceV10},
		{"copy_replace_dynamic_put", collectionEnumCopySourceV10},
	} {
		t.Run(test.name, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, test.source)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
		})
	}
}
