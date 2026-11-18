package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const heapEnumOptionalStructLowerV12 = `struct Box:
    text: String?
    data: []u8
enum Frame:
    case box(Box)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func step() -> Int uses alloc, mem:
    let value: Box = Box(text: "abcd".copy(), data: fill())
    let frame: Frame = Frame.box(value)
    match frame:
    case Frame.box(box):
        if let text = box.text:
            return text.len + box.data.len
        return 0
    case Frame.empty:
        return 0
func main() -> Int uses alloc, mem:
    return step() - 12
`

const heapEnumOptionalConsumedLowerV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Outer:
    case value(Inner?)
    case empty
func measure(value: consume Outer) -> Int:
    match value:
    case Outer.value(maybe):
        if let inner = maybe:
            match inner:
            case Inner.bytes(bytes):
                return bytes.len
            case Inner.empty:
                return 0
        return 0
    case Outer.empty:
        return 0
func main() -> Int uses alloc, mem:
    let inner: Inner = Inner.bytes(core.make_u8(8))
    let maybe: Inner? = inner
    let frame: Outer = Outer.value(maybe)
    return measure(frame) - 8
`

const heapEnumNestedForwardLowerV12 = `enum Inner:
    case text(String)
    case empty
enum Outer:
    case value(Inner)
    case empty
func forward(value: consume Outer) -> Outer:
    return value
func main() -> Int uses alloc, mem:
    let inner: Inner = Inner.text("abc".copy())
    let first: Outer = Outer.value(inner)
    let second: Outer = forward(first)
    match second:
    case Outer.value(value):
        match value:
        case Inner.text(text):
            return text.len - 3
        case Inner.empty:
            return 1
    case Outer.empty:
        return 1
`

func TestHeapEnumOptionalAndConsumedFramesLowerV12(t *testing.T) {
	for _, row := range []struct {
		name, source string
		functions    []string
	}{
		{"optional_struct", heapEnumOptionalStructLowerV12, []string{"step", "main"}},
		{"optional_consumed", heapEnumOptionalConsumedLowerV12, []string{"measure", "main"}},
		{"nested_forward", heapEnumNestedForwardLowerV12, []string{"forward", "main"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, name := range row.functions {
				proof, fn := heapSumFrameIRV10c(t, row.source, name)
				if err := proof.validateIR(fn); err != nil {
					t.Fatalf("%s physical proof: %v", name, err)
				}
			}
		})
	}
}

func TestHeapEnumOptionalTransportMutationsV12(t *testing.T) {
	for _, row := range []struct {
		name, source, function string
		mutate                 func(*testing.T, *canonicalReleaseFunction, *ir.IRFunc)
	}{
		{
			name: "optional-call-token", source: heapEnumOptionalConsumedLowerV12,
			function: "main",
			mutate: func(t *testing.T, proof *canonicalReleaseFunction, fn *ir.IRFunc) {
				tokenLocal := -1
				for _, local := range proof.tokenLocals {
					if tokenLocal >= 0 {
						t.Fatal("optional source has ambiguous owner tokens")
					}
					tokenLocal = local
				}
				for index, instr := range fn.Instrs {
					if instr.Kind != ir.IRCall || instr.Name != "measure" {
						continue
					}
					handled, valid := proof.heapEnumConstructorCallTokensV12(
						*fn, index, instr.ReleaseConsumePlan,
					)
					if !handled || !valid {
						t.Fatalf(
							"optional constructor validator missing: handled=%v valid=%v ref=%+v op=%+v",
							handled, valid, instr.ReleaseConsumePlan,
							proof.operations[instr.ReleaseConsumePlan.ActionID],
						)
					}
					if index == 0 || tokenLocal < 0 ||
						fn.Instrs[index-1].Kind != ir.IRLoadLocal ||
						fn.Instrs[index-1].Local != tokenLocal {
						t.Fatal("optional call lost its checked owner token")
					}
					fn.Instrs[index-1].Local++
					return
				}
				t.Fatal("optional consume call was not lowered")
			},
		},
		{
			name: "nested-forward-token", source: heapEnumNestedForwardLowerV12,
			function: "forward",
			mutate: func(t *testing.T, _ *canonicalReleaseFunction, fn *ir.IRFunc) {
				for index, instr := range fn.Instrs {
					if instr.Kind != ir.IRReturn || index == 0 ||
						fn.Instrs[index-1].Kind != ir.IRLoadLocal {
						continue
					}
					fn.Instrs[index-1].Local = 0
					return
				}
				t.Fatal("nested forward return token was not lowered")
			},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(t, row.source, row.function)
			row.mutate(t, proof, &fn)
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("changed optional transport was accepted")
			}
		})
	}
}
