package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const islandEnumNamedNestedLowerV12 = `enum Inner:
    case held(island)
    case empty
enum Frame:
    case value(Inner)
    case empty
func sink(value: consume Frame) -> Int:
    return 0
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let inner: Inner = Inner.held(core.island_new(64))
        let frame: Frame = Frame.value(inner)
        return sink(frame)
`

func TestIslandEnumNamedNestedTransportV12(t *testing.T) {
	proof, fn := heapSumFrameIRV10c(t, islandEnumNamedNestedLowerV12, "main")
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	found := 0
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != "sink" {
			continue
		}
		witness := instr.GuardedConsumeTransportV2
		if !instr.HasGuardedConsumeTransportV2 ||
			!ir.VerifyGuardedConsumeTransportV2(fn, index, witness) {
			t.Fatal("named nested Island call lacks exact physical transport")
		}
		found++
		for _, mutation := range []struct {
			name   string
			change func(*ir.IRFunc)
		}{
			{
				name: "root-load",
				change: func(bad *ir.IRFunc) {
					bad.Instrs[witness.SourceLoadIndex].Local++
				},
			},
			{
				name: "root-descriptor",
				change: func(bad *ir.IRFunc) {
					bad.Instrs[index].GuardedConsumeTransportV2.RootDescriptor = "changed"
				},
			},
		} {
			t.Run(mutation.name, func(t *testing.T) {
				bad := cloneIRFunc(fn)
				mutation.change(&bad)
				if err := proof.validateIR(bad); err == nil {
					t.Fatal("changed named nested Island transport was accepted")
				}
			})
		}
	}
	if found != 1 {
		t.Fatalf("guarded calls=%d, want 1", found)
	}
}
