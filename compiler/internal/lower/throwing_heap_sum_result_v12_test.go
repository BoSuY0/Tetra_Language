package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func lowerThrowingHeapSumFrameV12(t *testing.T, source string) ir.IRFunc {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "throwing-heap-sum-result-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", PhysicalOwnerTokenABI: true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	return findIRFuncByName(t, result.Program.Funcs, "work")
}

func TestThrowingHeapSumFrameResultStoresEveryLeafV12(t *testing.T) {
	for _, row := range []struct {
		name, source         string
		wantSlots, wantDrops int
	}{
		{
			name: "flat enum", wantSlots: 9, wantDrops: 2,
			source: `enum Fault:
    case failed
enum Packet:
    case pair([]u8, []u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> Packet throws Fault uses alloc, mem:
    let left: []u8 = fill()
    let right: []u8 = fill()
    if fail:
        throw Fault.failed
    return Packet.pair(left, right)
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let value: Packet = try make(fail)
    match value:
    case Packet.pair(left, right):
        return left.len + right.len - 128
    case Packet.empty:
        return 1
func main() -> Int:
    return 0
`,
		},
		{
			name: "optional flat struct", wantSlots: 9, wantDrops: 2,
			source: `enum Fault:
    case failed
struct Pair:
    data: []u8
    text: String
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> Pair? throws Fault uses alloc, mem:
    let pair: Pair = Pair(data: fill(), text: "abc".copy())
    if fail:
        throw Fault.failed
    let value: Pair? = pair
    return value
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let value: Pair? = try make(fail)
    if let pair = value:
        return pair.data.len + pair.text.len - 67
    return 1
func main() -> Int:
    return 0
`,
		},
		{
			name: "optional String", wantSlots: 6, wantDrops: 1,
			source: `enum Fault:
    case failed
func make(fail: Bool) -> String? throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    let text: String = "abc".copy()
    let value: String? = text
    return value
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let value: String? = try make(fail)
    if let text = value:
        return text.len - 3
    return 0
func main() -> Int:
    return 0
`,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			work := lowerThrowingHeapSumFrameV12(t, row.source)
			callIndex := -1
			for index, instr := range work.Instrs {
				if instr.Kind == ir.IRCall && instr.Name == "make" {
					callIndex = index
					if instr.RetSlots != row.wantSlots {
						t.Fatalf(
							"physical result slots = %d, want %d",
							instr.RetSlots, row.wantSlots,
						)
					}
					break
				}
			}
			if callIndex < 0 {
				t.Fatal("throwing call is missing")
			}
			dropTokens := map[int]bool{}
			for _, instr := range work.Instrs[callIndex+1:] {
				if instr.Kind == ir.IRDropOwned && instr.HasOwnerToken {
					dropTokens[instr.OwnerTokenLocal] = true
				}
			}
			if len(dropTokens) != row.wantDrops {
				t.Fatalf(
					"result drop tokens = %v, want %d", dropTokens, row.wantDrops,
				)
			}
		})
	}
}

func TestThrowingHeapSumFrameAdditionalFormsLowerV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{
			name: "consume argument anchor",
			source: `enum Fault:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func count(value: consume []u8) -> Int:
    return value.len
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    return count(try make(fail)) - 64
func main() -> Int:
    return 0
`,
		},
		{
			name: "owned String catch",
			source: `enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "made".copy()
func work(fail: Bool) -> Int uses alloc, mem:
    let text: String = catch make(fail):
    case Fault.failed:
        "fallback".copy()
    return text.len - 4
func main() -> Int:
    return 0
`,
		},
		{
			name: "optional flat struct replacement",
			source: `enum Fault:
    case failed
struct Pair:
    first: []u8
    second: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    var frame: Pair? = Pair(first: fill(), second: fill())
    frame = Pair(first: fill(), second: try make(fail))
    if let value = frame:
        return value.first.len + value.second.len - 128
    return 1
func main() -> Int:
    return 0
`,
		},
		{
			name: "direct nested owner",
			source: `enum Fault:
    case failed
struct Inner:
    bytes: []u8
enum Frame:
    case packet([]u8, Inner, []u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.packet(
        fill(), Inner(bytes: fill()), try make(fail)
    )
    match frame:
    case Frame.packet(first, inner, last):
        return first.len + inner.bytes.len + last.len - 192
    case Frame.empty:
        return 1
func main() -> Int:
    return 0
`,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			work := lowerThrowingHeapSumFrameV12(t, row.source)
			for _, instr := range work.Instrs {
				if instr.Kind == ir.IRCall && instr.Name == "make" {
					return
				}
			}
			t.Fatal("lowered work function has no throwing make call")
		})
	}
}
