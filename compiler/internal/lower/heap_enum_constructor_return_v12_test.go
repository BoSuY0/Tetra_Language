package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const heapEnumConstructorReturnLowerV12 = `struct Bundle:
    marks: []i32
    data: []u8
enum Packet:
    case bundle(Bundle)
    case empty
func make_packet() -> Packet uses alloc, mem:
    let bundle: Bundle = Bundle(
        marks: core.make_i32(4),
        data: core.make_u8(32)
    )
    return Packet.bundle(bundle)
func measure(value: consume Packet) -> Int:
    match value:
    case Packet.bundle(bundle):
        return bundle.marks.len + bundle.data.len
    case Packet.empty:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    let value: Packet = make_packet()
    return measure(value) - 36
func main() -> Int uses alloc, mem:
    return step(0)
`

func TestHeapEnumConstructorReturnTokensV12(t *testing.T) {
	for _, row := range []struct {
		name     string
		mutation string
	}{
		{name: "make_packet", mutation: "unchanged"},
		{name: "make_packet", mutation: "primary_return_token"},
		{name: "make_packet", mutation: "secondary_return_token"},
		{name: "step", mutation: "unchanged"},
		{name: "step", mutation: "consume_token"},
	} {
		t.Run(row.name+"/"+row.mutation, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(
				t, heapEnumConstructorReturnLowerV12, row.name,
			)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			changed := row.mutation == "unchanged"
			for index := range fn.Instrs {
				instr := &fn.Instrs[index]
				if row.mutation == "primary_return_token" &&
					instr.Kind == ir.IRReturn && instr.HasOwnerToken {
					instr.OwnerTokenLocal = 0
					changed = true
					break
				}
				if row.mutation == "secondary_return_token" &&
					instr.Kind == ir.IRReturn && index >= fn.ReturnSlots {
					for stackIndex := index - fn.ReturnSlots; stackIndex < index; stackIndex++ {
						stack := &fn.Instrs[stackIndex]
						if stack.Kind == ir.IRLoadLocal &&
							stack.Local != instr.OwnerTokenLocal &&
							proof.ownsTokenLocal(stack.Local) {
							stack.Local = instr.OwnerTokenLocal
							changed = true
							break
						}
					}
					break
				}
				if row.mutation == "consume_token" && instr.Kind == ir.IRCall &&
					instr.Name == "measure" && index > 0 {
					fn.Instrs[index-1].Local = 0
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("source-backed token mutation did not run")
			}
			if err := proof.validateIR(fn); (err == nil) != (row.mutation == "unchanged") {
				t.Fatalf("heap enum token validator = %v", err)
			}
		})
	}
}
