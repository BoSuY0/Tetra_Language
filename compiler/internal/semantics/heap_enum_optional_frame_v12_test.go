package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const heapEnumOptionalStructFrameV12 = `struct Box:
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

const heapEnumOptionalConsumedFrameV12 = `enum Inner:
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

const heapEnumNestedForwardFrameV12 = `enum Inner:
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

func checkHeapEnumOptionalSourceV12(t *testing.T, source string) *CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "heap-enum-optional-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestHeapEnumOptionalFrameDataflowV12(t *testing.T) {
	checked := checkHeapEnumOptionalSourceV12(t, heapEnumOptionalStructFrameV12)
	if marker := checked.FuncSigs["step"].ReleaseLifecycleUnsupported; marker != "" {
		t.Fatalf("optional frame retained release marker %q", marker)
	}
	if !heapEnumGuardedPayloadTypeV12("Frame", checked.Types) {
		t.Fatal("optional struct payload did not select the guarded constructor proof")
	}
}

func TestHeapEnumConsumedAndForwardDataflowV12(t *testing.T) {
	for _, row := range []struct {
		name, source, function, root string
	}{
		{"optional", heapEnumOptionalConsumedFrameV12, "measure", "Outer"},
		{"forward", heapEnumNestedForwardFrameV12, "forward", "Outer"},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked := checkHeapEnumOptionalSourceV12(t, row.source)
			if !guardedHeapConsumedSumV12(row.root, checked.Types) {
				t.Fatal("guarded heap consumed-sum proof was not selected")
			}
			if marker := checked.FuncSigs[row.function].ReleaseLifecycleUnsupported; marker != "" {
				t.Fatalf("consumed sum retained release marker %q", marker)
			}
			if marker := checked.FuncSigs["main"].ReleaseLifecycleUnsupported; marker != "" {
				t.Fatalf("caller retained release marker %q", marker)
			}
		})
	}
}

func TestHeapEnumConsumedSumKeepsIslandBoundaryV12(t *testing.T) {
	checked := checkHeapEnumOptionalSourceV12(t, `enum Frame:
    case held(island)
    case empty
func sink(value: consume Frame) -> Int:
    return 0
func main() -> Int:
    return 0
`)
	if guardedHeapConsumedSumV12("Frame", checked.Types) {
		t.Fatal("Island leaf entered the heap-token consumed-sum proof")
	}
}
