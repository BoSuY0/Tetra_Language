package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const heapEnumNestedFrameV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Frame:
    case nested(Inner)
    case empty
enum IslandFrame:
    case held(island)
    case empty
enum OptionalFrame:
    case held([]u8?)
    case empty
enum DirectPacket:
    case bytes([]u8)
    case empty
enum DirectCollectionFrame:
    case packets([]DirectPacket)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    if i % 2 == 0:
        let inner: Inner = Inner.bytes(core.make_u8(8))
        frame = Frame.nested(inner)
    match frame:
    case Frame.nested(value):
        match value:
        case Inner.bytes(bytes):
            return bytes.len - 8
        case Inner.empty:
            return 0
    case Frame.empty:
        return 0
func main() -> Int uses alloc, mem:
    return step(0)
`

const heapEnumRecursiveCollectionFrameV12 = `enum Packet:
    case bytes([]u8)
    case empty
enum Group:
    case children([]Packet)
    case empty
enum Frame:
    case groups([]Group)
    case empty
func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    var i: Int = 0
    while i < 2:
        var groups: []Group = core.collection_new<Group>(2)
        var packets: []Packet = core.collection_new<Packet>(2)
        let packet: Packet = Packet.bytes(core.make_u8(8))
        packets[0] = packet
        let group: Group = Group.children(packets)
        groups[0] = group
        if i % 2 == 0:
            frame = Frame.groups(groups)
        else:
            frame = Frame.empty
        i = i + 1
    return 0
`

const heapEnumRecursiveGuardedCollectionFrameV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Packet:
    case nested(Inner)
    case empty
enum Frame:
    case packets([]Packet)
    case empty
func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    var i: Int = 0
    while i < 2:
        var packets: []Packet = core.collection_new<Packet>(2)
        let inner: Inner = Inner.bytes(core.make_u8(8))
        let packet: Packet = Packet.nested(inner)
        packets[0] = packet
        if i % 2 == 0:
            frame = Frame.packets(packets)
        else:
            frame = Frame.empty
        i = i + 1
    return 0
`

func checkHeapEnumFrameSourceV12(t *testing.T, source string) *CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "heap-enum-frame-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestHeapEnumFrameSuccessorsV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{"nested_guard", heapEnumNestedFrameV12},
		{"collection_holding_collection", heapEnumRecursiveCollectionFrameV12},
		{"collection_holding_enum", heapEnumRecursiveGuardedCollectionFrameV12},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked := checkHeapEnumFrameSourceV12(t, row.source)
			selected := false
			for _, fn := range checked.Funcs {
				for name := range fn.Locals {
					selected = selected || HeapEnumFrameRootV10c(fn, name, checked.Types)
				}
			}
			if !selected {
				t.Fatal("successor source did not select a guarded frame")
			}
		})
	}
}

func TestHeapEnumFrameRefusalsV12(t *testing.T) {
	prefix := `enum Inner:
    case bytes([]u8)
    case empty
enum Frame:
    case nested(Inner)
    case empty
`
	for _, row := range []struct {
		name string
		body string
		want string
	}{
		{"borrowed_nested_leaf", `func observe(xs: borrow []u8) -> Int:
    var frame: Frame = Frame.empty
    if true:
        let inner: Inner = Inner.bytes(xs)
        frame = Frame.nested(inner)
    return 0
func main() -> Int:
    return 0
`, "requires owned allocation authority"},
		{"mutable_nested_sum", `func main() -> Int uses alloc, mem:
    var inner: Inner = Inner.bytes(core.make_u8(8))
    var frame: Frame = Frame.empty
    if true:
        inner = Inner.empty
        frame = Frame.nested(inner)
    return 0
`, "exact nested constructor birth"},
		{"reused_nested_sum", `func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    if true:
        let inner: Inner = Inner.bytes(core.make_u8(8))
        frame = Frame.nested(inner)
        match inner:
        case Inner.bytes(bytes):
            return bytes.len
        case Inner.empty:
            return 0
    return 0
`, "consumed value"},
	} {
		t.Run(row.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(prefix+row.body), "heap-enum-refusal-v12.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckWorldOpt(&module.World{
				EntryModule: file.Module,
				Files:       []*frontend.FileAST{file},
				ByModule:    map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("refusal = %v, want %q", err, row.want)
			}
		})
	}
}

func TestHeapEnumFrameContextAndLeafBoundariesV12(t *testing.T) {
	checked := checkHeapEnumFrameSourceV12(t, heapEnumNestedFrameV12)
	if heapEnumFrameTypeV10c("IslandFrame", checked.Types) {
		t.Fatal("Island leaf entered the heap enum frame successor")
	}
	if !heapEnumFrameTypeV10c("OptionalFrame", checked.Types) {
		t.Fatal("optional heap leaf did not enter the guarded frame successor")
	}
	if heapEnumFrameTypeV10c("DirectCollectionFrame", checked.Types) {
		t.Fatal("flat enum collection entered the recursive collection successor")
	}
	var step CheckedFunc
	for _, fn := range checked.Funcs {
		if fn.Name == "step" {
			step = fn
		}
	}
	if !HeapEnumFrameRootV10c(step, "frame", checked.Types) {
		t.Fatal("source needs a selected nested guarded frame")
	}
	throwing := step
	throwing.ThrowsType = "Failure"
	if HeapEnumFrameRootV10c(throwing, "frame", checked.Types) {
		t.Fatal("throwing frame entered the nonthrowing successor")
	}
	closure := step
	decl := *step.Decl
	decl.Closure = true
	closure.Decl = &decl
	if HeapEnumFrameRootV10c(closure, "frame", checked.Types) {
		t.Fatal("closure frame entered the nonclosure successor")
	}
}
