package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const closureCollectionRecordSourceV12 = `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = holder
    let moved: Holder = values[0]
    let result: Int = moved.cb()
    values[0] = moved
    drop(values)
    return result
`

func TestClosureCollectionRecordTransportV12(t *testing.T) {
	for _, mutation := range []string{"unchanged", "token", "guard", "stage"} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, closureCollectionRecordSourceV12)
			changed := mutation == "unchanged"
			for index := range fn.Instrs {
				instr := &fn.Instrs[index]
				if instr.Kind != ir.IRCollectionPutV1 || instr.CollectionEnumV7 == nil ||
					len(instr.CollectionEnumV7.Cases) != 0 ||
					len(proof.leafPlanSites[index].leaves) == 0 {
					continue
				}
				if !proof.closureCollectionRecordLeafPutAtV12(
					fn, index, proof.collectionNestedSourceLayoutV7(*instr),
				) {
					t.Fatal("record leaf put lost its exact source proof")
				}
				switch mutation {
				case "token":
					instr.CollectionTokenLocals = append([]int(nil), instr.CollectionTokenLocals...)
					instr.CollectionTokenLocals[0]++
				case "guard":
					instr.CollectionEnumV7 = ir.CloneCollectionEnumV7(instr.CollectionEnumV7)
					instr.CollectionEnumV7.Leaves[0].GuardsV10[0].Expected++
				case "stage":
					stage := proof.collectionEnumSitesV7[index].Stage
					if len(stage) == 0 || index == 0 {
						t.Fatal("record put has no staged value sequence")
					}
					fn.Instrs[index-1].Local++
				default:
					continue
				}
				changed = true
				break
			}
			if !changed {
				t.Fatal("record transport mutation did not run")
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("record transport validator = %v", err)
			}
		})
	}
}

const closureCollectionMapSourceV12 = `struct CallbackMap:
    keys: []Int
    values: [](fn() -> Int)
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let keys: []Int = core.make_i32(1)
    var values: [](fn() -> Int) = core.collection_new<fn() -> Int>(1)
    values[0] = f
    var callbacks: CallbackMap = CallbackMap { keys: keys, values: values }
    let moved: fn() -> Int = callbacks.values[0]
    let result: Int = moved()
    callbacks.values[0] = moved
    return result
`

func TestClosureCollectionMapFieldTransportV12(t *testing.T) {
	for _, mutation := range []string{"unchanged", "take_token", "put_guard"} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, closureCollectionMapSourceV12)
			changed := mutation == "unchanged"
			seenTake, seenPut := false, false
			for index := range fn.Instrs {
				instr := &fn.Instrs[index]
				if instr.CollectionEnumV7 == nil {
					continue
				}
				ref := instr.ReleaseProducePlan
				if instr.Kind == ir.IRCollectionPutV1 {
					ref = instr.ReleaseTransferPlan
				}
				op := proof.operations[ref.ActionID]
				if len(op.Inputs) < 1 || op.Inputs[0] != "callbacks.values" {
					continue
				}
				switch instr.Kind {
				case ir.IRCollectionTakeV1:
					seenTake = true
					if mutation == "take_token" {
						instr.CollectionTokenLocals = append([]int(nil), instr.CollectionTokenLocals...)
						instr.CollectionTokenLocals[0]++
						changed = true
					}
				case ir.IRCollectionPutV1:
					seenPut = true
					if mutation == "put_guard" {
						instr.CollectionEnumV7 = ir.CloneCollectionEnumV7(instr.CollectionEnumV7)
						instr.CollectionEnumV7.Leaves[0].Ordinal++
						changed = true
					}
				}
			}
			if !seenTake || !seenPut || !changed {
				t.Fatalf("map transport sites: take=%t put=%t changed=%t", seenTake, seenPut, changed)
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") ||
				mutation != "unchanged" && !strings.Contains(err.Error(), "enum collection") {
				t.Fatalf("map transport validator = %v", err)
			}
		})
	}
}
