package lower

import (
	"testing"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/releasecontract"
)

const collectionEnumSourceV7 = `enum Packet:
    case bytes([]u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(32768)
    let first: Packet = Packet.bytes(fill())
    xs[0] = first
    let second: Packet = Packet.empty
    xs[1] = second
    let replaced: Packet = Packet.empty
    xs[0] = replaced
    let fresh: Packet = Packet.bytes(fill())
    xs[0] = fresh
    return xs.len - 32768
`

func TestCollectionEnumSourceGuardV7(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "missing_guard", "case_tag", "active_values", "leaf_case",
		"guard_branch", "source_tag", "value_transport", "token_transport", "descriptor_guard",
		"birth_word",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, collectionEnumSourceV7)
			changed := mutation == "unchanged"
			if mutation == "birth_word" {
				for index, instr := range fn.Instrs {
					birth, found := proof.collectionEnumBirthsV7[instr.ReleaseProducePlan.PlanID]
					if !found {
						continue
					}
					for i := index - birth.InstructionCount + 1; i < index; i++ {
						if fn.Instrs[i].Kind == ir.IRConstI32 && fn.Instrs[i].Imm == 0 {
							fn.Instrs[i].Imm = 1
							changed = true
							break
						}
					}
					break
				}
			}
			for index := range fn.Instrs {
				instr := &fn.Instrs[index]
				if instr.Kind != ir.IRCollectionPutV1 || instr.CollectionEnumV7 == nil {
					continue
				}
				instr.CollectionEnumV7 = ir.CloneCollectionEnumV7(instr.CollectionEnumV7)
				switch mutation {
				case "missing_guard":
					instr.CollectionEnumV7 = nil
				case "case_tag":
					instr.CollectionEnumV7.Cases[0].Ordinal = 1
				case "active_values":
					instr.CollectionEnumV7.Cases[0].ValueOffsets = nil
				case "leaf_case":
					instr.CollectionEnumV7.Leaves[0].Ordinal = 1
				case "guard_branch", "source_tag":
					stage := proof.collectionEnumSitesV7[index].Stage
					kind := ir.IRJmpIfZero
					if mutation == "source_tag" {
						kind = ir.IRLoadLocal
					}
					for i := index - len(stage); i < index; i++ {
						if fn.Instrs[i].Kind == kind {
							if kind == ir.IRJmpIfZero {
								fn.Instrs[i].Kind = ir.IRJmp
							} else {
								fn.Instrs[i].Local++
							}
							break
						}
					}
				case "value_transport":
					instr.CollectionValueLocals = append([]int(nil), instr.CollectionValueLocals...)
					instr.CollectionValueLocals[0]++
				case "token_transport":
					instr.CollectionTokenLocals = append([]int(nil), instr.CollectionTokenLocals...)
					instr.CollectionTokenLocals[0]++
				case "descriptor_guard":
					binding := proof.bindings[instr.ReleaseTransferPlan.BindingID]
					descriptor := proof.descriptors[binding.binding.DescriptorID]
					descriptor.Children = append([]releasecontract.ReleaseChildV1(nil), descriptor.Children...)
					for i := range descriptor.Children {
						if len(descriptor.Children[i].Guards) == 0 {
							continue
						}
						guard := append([]releasecontract.ReleaseGuardV1(nil), descriptor.Children[i].Guards...)
						wrong := int32(1)
						guard[0].ExpectedOrdinal = &wrong
						descriptor.Children[i].Guards = guard
						break
					}
					proof.descriptors[descriptor.ID] = descriptor
				}
				changed = true
				break
			}
			if !changed {
				t.Fatal("enum source mutation did not run")
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("enum guard check = %v", err)
			}
		})
	}
}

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
