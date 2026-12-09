package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func TestLowerOwnedAllocBytesSuppressesDropForUnsafeNestedAssignedInlineStructLiteralReturn(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box = PtrBox(raw: p)
        return box

func main() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box()
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_box alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeBoxFn, ir.IRAllocBytes),
			makeBoxFn.Instrs,
		)
	}
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"unsafe nested returned aggregate must not be dropped in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_box") != 1 {
		t.Fatalf("main must call make_box once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned unsafe nested aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterDefaultMatchReturn(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Choice:
    case left
    case right

struct PtrBox:
    raw: ptr

func make_box(choice: Choice) -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box = PtrBox(raw: p)
    match choice:
    case Choice.left:
        return box
    case _:
        return box

func main() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box(Choice.left)
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_box alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeBoxFn, ir.IRAllocBytes),
			makeBoxFn.Instrs,
		)
	}
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"default match returned aggregate must not be dropped in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_box") != 1 {
		t.Fatalf("main must call make_box once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned default match aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterCompleteEnumMatchReturn(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Choice:
    case left
    case right

struct PtrBox:
    raw: ptr

func make_box(choice: Choice) -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box = PtrBox(raw: p)
    match choice:
    case Choice.left:
        return box
    case Choice.right:
        return box

func main() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box(Choice.left)
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_box alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeBoxFn, ir.IRAllocBytes),
			makeBoxFn.Instrs,
		)
	}
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"complete enum match returned aggregate must not be dropped in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_box") != 1 {
		t.Fatalf("main must call make_box once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned complete enum match aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterCompleteOptionalMatchReturn(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_box(choice: Bool?) -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box = PtrBox(raw: p)
    match choice:
    case some(flag):
        return box
    case none:
        return box

func main() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box(true)
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_box alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeBoxFn, ir.IRAllocBytes),
			makeBoxFn.Instrs,
		)
	}
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"complete optional match returned aggregate must not be dropped in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_box") != 1 {
		t.Fatalf("main must call make_box once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned complete optional match aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsInlineStructLiteralDirectAllocAggregateInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    unsafe:
        let box: PtrBox = PtrBox(raw: core.__alloc_bytes_internal(16))
        return box

func main() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box()
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_box alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeBoxFn, ir.IRAllocBytes),
			makeBoxFn.Instrs,
		)
	}
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"direct inline literal returned aggregate must not be dropped in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_box") != 1 {
		t.Fatalf("main must call make_box once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned direct inline literal aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsAssignedInlineStructLiteralDirectAllocAggregateInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    unsafe:
        box = PtrBox(raw: core.__alloc_bytes_internal(16))
    return box

func main() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box()
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_box alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeBoxFn, ir.IRAllocBytes),
			makeBoxFn.Instrs,
		)
	}
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"assigned direct inline literal returned aggregate must not be dropped in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_box") != 1 {
		t.Fatalf("main must call make_box once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned assigned direct inline literal aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsInlineStructLiteralOwnedReturnCallAggregateInCallee(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_raw() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func store() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = PtrBox(raw: make_raw())
    return 0

func main() -> Int
uses alloc, mem:
    return store()
`)
	makeRawFn := findIRFunc(t, prog, "make_raw")
	if countInstrKind(makeRawFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeRawFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned-return field source must not be dropped in producer callee: %#v",
			makeRawFn.Instrs,
		)
	}
	storeFn := findIRFunc(t, prog, "store")
	if countCallsNamed(storeFn.Instrs, "make_raw") != 1 {
		t.Fatalf("store must call make_raw once: %#v", storeFn.Instrs)
	}
	if countInstrKind(storeFn, ir.IRDropOwned) != 1 ||
		countInstrKind(storeFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"inline literal owned-return field must be dropped in storing callee: %#v",
			storeFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsAssignedInlineStructLiteralOwnedReturnCallAggregateInCallee(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_raw() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func store() -> Int
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    unsafe:
        box = PtrBox(raw: make_raw())
    return 0

func main() -> Int
uses alloc, mem:
    return store()
`)
	makeRawFn := findIRFunc(t, prog, "make_raw")
	if countInstrKind(makeRawFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeRawFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"assigned owned-return field source must not be dropped in producer callee: %#v",
			makeRawFn.Instrs,
		)
	}
	storeFn := findIRFunc(t, prog, "store")
	if countCallsNamed(storeFn.Instrs, "make_raw") != 1 {
		t.Fatalf("store must call make_raw once: %#v", storeFn.Instrs)
	}
	if countInstrKind(storeFn, ir.IRDropOwned) != 1 ||
		countInstrKind(storeFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"assigned inline literal owned-return field must be dropped in storing callee: %#v",
			storeFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedOwnedMultiSlotAggregateInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(tag: 1, raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return box

func main() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box()
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_box alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeBoxFn, ir.IRAllocBytes),
			makeBoxFn.Instrs,
		)
	}
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned multi-slot aggregate must not be dropped in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_box") != 1 {
		t.Fatalf("main must call make_box once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned multi-slot aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterMultiSlotAggregateLocalMoveReturn(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(tag: 1, raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return box

func relay() -> PtrBox
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box()
        let moved: PtrBox = box
        return moved

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrBox = relay()
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned multi-slot aggregate factory must not drop in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "make_box") != 1 {
		t.Fatalf("relay must call make_box once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"moved multi-slot aggregate returned from relay must not be dropped in relay: %#v",
			relayFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "relay") != 1 {
		t.Fatalf("main must call relay once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned moved multi-slot aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterMultiSlotAggregateLocalAssignReturn(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(tag: 1, raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return box

func relay() -> PtrBox
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box()
        var moved: PtrBox = PtrBox(tag: 0, raw: 0)
        moved = box
        return moved

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrBox = relay()
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned multi-slot aggregate factory must not drop in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "make_box") != 1 {
		t.Fatalf("relay must call make_box once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"assigned multi-slot aggregate returned from relay must not be dropped in relay: %#v",
			relayFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "relay") != 1 {
		t.Fatalf("main must call relay once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned assigned multi-slot aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterMultiSlotAggregateGlobalFieldStore(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropFileProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

var saved: Holder

func make_box() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(tag: 1, raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return box

func store() -> Int
uses alloc, capability, mem:
    unsafe:
        let box: PtrBox = make_box()
        saved.box = box
    return 0

func main() -> Int
uses alloc, capability, mem:
    return store()
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned multi-slot aggregate factory must not drop in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	storeFn := findIRFunc(t, prog, "store")
	if countCallsNamed(storeFn.Instrs, "make_box") != 1 {
		t.Fatalf("store must call make_box once: %#v", storeFn.Instrs)
	}
	if countInstrKind(storeFn, ir.IRStoreGlobal) == 0 {
		t.Fatalf(
			"store must write the transferred multi-slot aggregate to global field storage: %#v",
			storeFn.Instrs,
		)
	}
	if countInstrKind(storeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(storeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"global-field-stored multi-slot aggregate must not be dropped in source scope: %#v",
			storeFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedOwnedNestedAggregateInCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

func make_holder() -> Holder
uses alloc, mem:
    var holder: Holder = Holder(head: 1, box: PtrBox(tag: 2, raw: 0))
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        holder.box.raw = p
    return holder

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: Holder = make_holder()
    return 0
`)
	makeHolderFn := findIRFunc(t, prog, "make_holder")
	if countInstrKind(makeHolderFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeHolderFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned nested aggregate factory must not drop in callee: %#v",
			makeHolderFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_holder") != 1 {
		t.Fatalf("main must call make_holder once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned nested aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedOwnedNestedAggregateAssignedFieldInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

func make_box() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(tag: 2, raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return box

func make_holder() -> Holder
uses alloc, mem:
    var holder: Holder = Holder(head: 1, box: PtrBox(tag: 0, raw: 0))
    unsafe:
        let box: PtrBox = make_box()
        holder.box = box
    return holder

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: Holder = make_holder()
    return 0
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned nested field source factory must not drop in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	makeHolderFn := findIRFunc(t, prog, "make_holder")
	if countCallsNamed(makeHolderFn.Instrs, "make_box") != 1 {
		t.Fatalf("make_holder must call make_box once: %#v", makeHolderFn.Instrs)
	}
	if countInstrKind(makeHolderFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeHolderFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned nested aggregate assigned field must not drop in callee: %#v",
			makeHolderFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_holder") != 1 {
		t.Fatalf("main must call make_holder once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned nested aggregate assigned field result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedOwnedAggregateAssignedToNestedFieldBeforeReturn(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

func make_box() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(tag: 2, raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return box

func store() -> Int
uses alloc, mem:
    var holder: Holder = Holder(head: 1, box: PtrBox(tag: 0, raw: 0))
    unsafe:
        holder.box = make_box()
    return 0

func main() -> Int
uses alloc, mem:
    return store()
`)
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned nested field source factory must not drop in callee: %#v",
			makeBoxFn.Instrs,
		)
	}
	storeFn := findIRFunc(t, prog, "store")
	if countCallsNamed(storeFn.Instrs, "make_box") != 1 {
		t.Fatalf("store must call make_box once: %#v", storeFn.Instrs)
	}
	if countInstrKind(storeFn, ir.IRDropOwned) != 1 ||
		countInstrKind(storeFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"nested field assigned owned-return aggregate must be dropped before return: %#v",
			storeFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesCallerDropAfterConsumeCall(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func sink(raw: consume ptr) -> Int:
    return 0

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return sink(p)
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"main alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countCallsNamed(fn.Instrs, "sink") != 1 {
		t.Fatalf("main must pass the owned pointer to sink: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"consume-call transferred owned pointer must not be dropped in caller: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDoesNotInferConsumeParamAuthority(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func sink(raw: consume ptr) -> Int:
    return 0

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return sink(p)
`)
	fn := findIRFunc(t, prog, "sink")
	if len(fn.OwnedParams) != 0 {
		t.Fatalf("consume ptr inferred owned parameters: %#v", fn.OwnedParams)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"consume ptr inferred Linux mmap cleanup: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedOwnedCallResultInCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = make()
    return 0
`)
	makeFn := findIRFunc(t, prog, "make")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned owned pointer must not be dropped in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make") != 1 {
		t.Fatalf("main must call make once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned returned pointer must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsDirectInlineAllocReturnInCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(16)

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = make()
    return 0
`)
	makeFn := findIRFunc(t, prog, "make")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"direct inline alloc return must not be dropped in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make") != 1 {
		t.Fatalf("main must call make once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned direct inline alloc return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsRelayedReturnedOwnedCallResultInCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func relay() -> ptr
uses alloc, mem:
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay()
    return 0
`)
	makeFn := findIRFunc(t, prog, "make")
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"direct factory must not drop returned owned pointer in callee: %#v",
			makeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "make") != 1 {
		t.Fatalf("relay must call make once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"relay must not drop owned pointer it returns to caller: %#v",
			relayFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "relay") != 1 {
		t.Fatalf("main must call relay once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned relayed pointer must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsLocalRelayedReturnedOwnedCallResultInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func relay() -> ptr
uses alloc, mem:
    let q: ptr = make()
    return q

func main() -> Int
uses alloc, mem:
    unsafe:
        let r: ptr = relay()
    return 0
`)
	makeFn := findIRFunc(t, prog, "make")
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"direct factory must not drop returned owned pointer in callee: %#v",
			makeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "make") != 1 {
		t.Fatalf("relay must call make once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"relay must not drop owned pointer stored in q and returned: %#v",
			relayFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "relay") != 1 {
		t.Fatalf("main must call relay once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned local-relayed pointer must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsMovedFromLocalReturnInCallerContext(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
func ret() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        let q: ptr = p
        return p

func main() -> Int
uses alloc, mem:
    unsafe:
        let r: ptr = ret()
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "use after move") {
		t.Fatalf("LowerWithOptions error = %v, want use after move", err)
	}
}

func TestLowerOwnedAllocBytesDoesNotSummarizeMixedBranchReturnAsOwned(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(flag: Bool, borrowed: ptr) -> ptr
uses alloc, mem:
    if flag:
        return borrowed
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let borrowed: ptr = 0
        let r: ptr = choose(true, borrowed)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 1 {
		t.Fatalf("choose must call make on the owned path: %#v", chooseFn.Instrs)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"choose must not drop either returned path in callee: %#v",
			chooseFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 0 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"mixed borrowed/owned branch return must not be summarized as caller-owned: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDoesNotSummarizeMixedIfLetReturnAsOwned(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(value: Int?, borrowed: ptr) -> ptr
uses alloc, mem:
    if let some(x) = value:
        return borrowed
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let borrowed: ptr = 0
        let r: ptr = choose(1, borrowed)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 1 {
		t.Fatalf(
			"choose must call make on the owned if-let fallthrough path: %#v",
			chooseFn.Instrs,
		)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"choose must not drop either returned if-let path in callee: %#v",
			chooseFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 0 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"mixed borrowed/owned if-let return must not be summarized as caller-owned: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSummarizesAllOwnedIfLetReturns(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(value: Int?) -> ptr
uses alloc, mem:
    if let some(x) = value:
        return make()
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let r: ptr = choose(1)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 2 {
		t.Fatalf("choose must call make on both if-let paths: %#v", chooseFn.Instrs)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf("choose must not drop owned pointers it returns: %#v", chooseFn.Instrs)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"all-owned if-let return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSummarizesAllOwnedBranchReturns(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(flag: Bool) -> ptr
uses alloc, mem:
    if flag:
        return make()
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let r: ptr = choose(false)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 2 {
		t.Fatalf("choose must call make on both paths: %#v", chooseFn.Instrs)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf("choose must not drop owned pointers it returns: %#v", chooseFn.Instrs)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"all-owned branch return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDoesNotSummarizeMixedMatchReturnAsOwned(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Choice:
    case borrowed
    case owned

func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(choice: Choice, borrowed: ptr) -> ptr
uses alloc, mem:
    match choice:
    case Choice.borrowed:
        return borrowed
    case Choice.owned:
        return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let borrowed: ptr = 0
        let r: ptr = choose(Choice.borrowed, borrowed)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 1 {
		t.Fatalf("choose must call make on the owned match path: %#v", chooseFn.Instrs)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"choose must not drop either returned match path in callee: %#v",
			chooseFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 0 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"mixed borrowed/owned match return must not be summarized as caller-owned: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSummarizesAllOwnedMatchReturns(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Choice:
    case left
    case right

func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(choice: Choice) -> ptr
uses alloc, mem:
    match choice:
    case Choice.left:
        return make()
    case Choice.right:
        return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let r: ptr = choose(Choice.left)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 2 {
		t.Fatalf("choose must call make on both match paths: %#v", chooseFn.Instrs)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf("choose must not drop owned pointers it returns: %#v", chooseFn.Instrs)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf("all-owned match return must be dropped in caller: %#v", mainFn.Instrs)
	}
}

func TestLowerOwnedAllocBytesDoesNotSummarizeMixedWhileReturnAsOwned(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(flag: Bool, borrowed: ptr) -> ptr
uses alloc, mem:
    while flag:
        return borrowed
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let borrowed: ptr = 0
        let r: ptr = choose(true, borrowed)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 1 {
		t.Fatalf(
			"choose must call make on the owned fallthrough path: %#v",
			chooseFn.Instrs,
		)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"choose must not drop either returned path in callee: %#v",
			chooseFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 0 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"mixed borrowed/owned while return must not be summarized as caller-owned: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSummarizesAllOwnedWhileReturns(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(flag: Bool) -> ptr
uses alloc, mem:
    while flag:
        return make()
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let r: ptr = choose(false)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 2 {
		t.Fatalf(
			"choose must call make on loop and fallthrough paths: %#v",
			chooseFn.Instrs,
		)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf("choose must not drop owned pointers it returns: %#v", chooseFn.Instrs)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf("all-owned while return must be dropped in caller: %#v", mainFn.Instrs)
	}
}

func TestLowerOwnedAllocBytesDoesNotSummarizeMixedForRangeReturnAsOwned(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose(borrowed: ptr) -> ptr
uses alloc, mem:
    for i in 0..<1:
        return borrowed
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let borrowed: ptr = 0
        let r: ptr = choose(borrowed)
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 1 {
		t.Fatalf(
			"choose must call make on the owned for-range fallthrough path: %#v",
			chooseFn.Instrs,
		)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"choose must not drop either returned for-range path in callee: %#v",
			chooseFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 0 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"mixed borrowed/owned for-range return must not be summarized as caller-owned: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSummarizesAllOwnedForRangeReturns(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func choose() -> ptr
uses alloc, mem:
    for i in 0..<1:
        return make()
    return make()

func main() -> Int
uses alloc, mem:
    unsafe:
        let r: ptr = choose()
    return 0
`)
	chooseFn := findIRFunc(t, prog, "choose")
	if countCallsNamed(chooseFn.Instrs, "make") != 2 {
		t.Fatalf(
			"choose must call make on loop and fallthrough paths: %#v",
			chooseFn.Instrs,
		)
	}
	if countInstrKind(chooseFn, ir.IRDropOwned) != 0 ||
		countInstrKind(chooseFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf("choose must not drop owned pointers it returns: %#v", chooseFn.Instrs)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "choose") != 1 {
		t.Fatalf("main must call choose once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"all-owned for-range return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerExplicitIslandMakeSliceCarriesAllocationName(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    island(64) as isl:
        var xs: []u16 = core.island_make_u16(isl, 2)
        xs[0] = 7
        return xs[0]
    return 0
`)
	fn := findIRFunc(t, prog, "main")
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRIslandMakeSliceU16 {
			if instr.Name != "xs" {
				t.Fatalf(
					"island make slice allocation name = %q, want xs: %#v",
					instr.Name,
					fn.Instrs,
				)
			}
			return
		}
	}
	t.Fatalf("main missing island make slice: %#v", fn.Instrs)
}

func TestLowerDropIslandEmitsExactlyOneIslandFree(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func make_island() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)

func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    drop(isl)
    return 0
`)
	mainFn := findIRFunc(t, prog, "main")
	if got := countInstrKind(mainFn, ir.IRIslandFree); got != 1 {
		t.Fatalf("drop island free count = %d, want 1: %#v", got, mainFn.Instrs)
	}
}

func TestLowerScopedIslandDropGuardsAutomaticCleanup(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        drop(isl)
    return 0
`)
	mainFn := findIRFunc(t, prog, "main")
	if got := countInstrKind(mainFn, ir.IRIslandFree); got != 2 {
		t.Fatalf(
			"scoped drop free sites = %d, want explicit plus guarded cleanup: %#v",
			got,
			mainFn.Instrs,
		)
	}
	if got := countInstrKind(mainFn, ir.IRJmpIfZero); got < 2 {
		t.Fatalf("scoped drop is missing live-flag guards: %#v", mainFn.Instrs)
	}
}

func TestLowerScopedLegacyIslandFreeGuardsAutomaticCleanup(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        unsafe:
            drop(isl)
    return 0
`)
	mainFn := findIRFunc(t, prog, "main")
	if got := countInstrKind(mainFn, ir.IRIslandFree); got != 2 {
		t.Fatalf(
			"scoped legacy free sites = %d, want explicit plus guarded cleanup: %#v",
			got,
			mainFn.Instrs,
		)
	}
	if got := countInstrKind(mainFn, ir.IRJmpIfZero); got < 2 {
		t.Fatalf("scoped legacy free is missing live-flag guards: %#v", mainFn.Instrs)
	}
}

func TestLowerDropIslandClearsNestedAggregateSliceAliases(t *testing.T) {
	parsed, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        drop(isl)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	box := checked.Funcs[checked.MainIndex].Locals["box"]
	boxType := checked.Types[box.TypeName]
	field := boxType.FieldMap["bytes"]
	prog, err := lowerTestProgramWithOptions(
		checked,
		Options{StackAllocationLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerWithOptions: %v", err)
	}
	mainFn := findIRFunc(t, prog, "main")
	for slot := 0; slot < field.SlotCount; slot++ {
		local := box.Base + field.Offset + slot
		stores := 0
		for _, instr := range mainFn.Instrs {
			if instr.Kind == ir.IRStoreLocal && instr.Local == local {
				stores++
			}
		}
		if stores < 2 {
			t.Fatalf(
				"box.bytes slot %d store count = %d, want initialization plus drop clear: %#v",
				local,
				stores,
				mainFn.Instrs,
			)
		}
	}
}

func TestLowerDropIslandConditionallyClearsReboundSliceAlias(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func cleanup(flag: Bool) -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        var alias: []u8 = first_bytes
        if flag:
            alias = second_bytes
        drop(second)
        drop(first)
        return 0

func main() -> Int:
    return 0
	`)
	fn := findIRFunc(t, prog, "cleanup")
	if got := countInstrKind(fn, ir.IRCmpEqI64); got < 2 {
		t.Fatalf(
			"conditional island alias cleanup comparisons = %d, want at least 2: %#v",
			got,
			fn.Instrs,
		)
	}
}

func TestLowerDropIslandClearsFunctionValueBorrowReturnAlias(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let cb: fn(borrow []u8) -> borrow []u8 = view
        let alias: []u8 = cb(bytes)
        drop(isl)
    return 0
	`)
	fn := findIRFunc(t, prog, "main")
	if got := countInstrKind(fn, ir.IRCmpEqI64); got < 2 {
		t.Fatalf(
			"function-valued borrowed alias cleanup comparisons = %d, want at least 2: %#v",
			got,
			fn.Instrs,
		)
	}
}
