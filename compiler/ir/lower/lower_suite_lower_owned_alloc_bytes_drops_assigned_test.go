package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/ir/model"
)

func TestLowerOwnedAllocBytesDropsAssignedLocalEnumOwnedPayload(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case empty
    case owned(ptr)

func main() -> Int
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        result = PtrResult.owned(core.__alloc_bytes_internal(16))
    return 0
`)
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"main alloc_bytes count = %d, want 1: %#v",
			countInstrKind(mainFn, ir.IRAllocBytes),
			mainFn.Instrs,
		)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"assigned local enum owned payload must be dropped in owner scope: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsLocalEnumOwnedPayloadReturnInCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case owned(ptr)

func make_result() -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = PtrResult.owned(core.__alloc_bytes_internal(16))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result()
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"local enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned local enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsAssignedLocalEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case empty
    case owned(ptr)

func make_result() -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        result = PtrResult.owned(core.__alloc_bytes_internal(16))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result()
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"assigned local enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned assigned local enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsBranchAssignedLocalEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case empty
    case owned(ptr)

func make_result(flag: Bool) -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        if flag:
            result = PtrResult.owned(core.__alloc_bytes_internal(16))
        else:
            result = PtrResult.owned(core.__alloc_bytes_internal(32))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(true)
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 2: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"branch-assigned local enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned branch-assigned local enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsMatchAssignedLocalEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Choice:
    case left
    case right

enum PtrResult:
    case empty
    case owned(ptr)

func make_result(choice: Choice) -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        match choice:
        case Choice.left:
            result = PtrResult.owned(core.__alloc_bytes_internal(16))
        case _:
            result = PtrResult.owned(core.__alloc_bytes_internal(32))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(Choice.left)
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 2: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"match-assigned local enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned match-assigned local enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsConditionalBranchAssignedLocalEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case owned(ptr)
    case empty

func make_result(flag: Int) -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        if flag == 1:
            result = PtrResult.owned(core.__alloc_bytes_internal(16))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(1)
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"conditional branch-assigned local enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned conditional branch-assigned local enum payload re" +
				"turn must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsMatchResultEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case owned(ptr)

func make_result(flag: Int) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = match flag:
        case 0:
            PtrResult.owned(core.__alloc_bytes_internal(16))
        case _:
            PtrResult.owned(core.__alloc_bytes_internal(32))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(1)
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 2: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"match-result enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned match-result enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsGuardedMatchResultEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case owned(ptr)

func make_result(flag: Int, prefer: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = match flag:
        case 0 if prefer == true:
            PtrResult.owned(core.__alloc_bytes_internal(16))
        case _:
            PtrResult.owned(core.__alloc_bytes_internal(32))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(0, false)
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 2: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"guarded match-result enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned guarded match-result enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsMixedMatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case empty
    case owned(ptr)

func make_result(flag: Int) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = match flag:
        case 0:
            PtrResult.empty
        case _:
            PtrResult.owned(core.__alloc_bytes_internal(16))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(1)
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"mixed match-result enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned mixed match-result enum payload return must be dr" +
				"opped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocal(t, mainFn, 0)
}

func TestLowerOwnedAllocBytesDropsNonZeroFallbackMixedMatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case owned(ptr)
    case empty

func make_result(flag: Int) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = match flag:
        case 0:
            PtrResult.owned(core.__alloc_bytes_internal(16))
        case _:
            PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(0)
    return 0
`)
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"nonzero fallback mixed match-result enum payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned nonzero fallback mixed match-result enum payload " +
				"return must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesRejectsMultiOwnedEnumPayloadThrow(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
enum PairErr:
    case pair(ptr, ptr)

func fail() -> Int throws PairErr
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        throw PairErr.pair(left, right)

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsNestedMultiOwnedEnumPayloadThrow(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PairBox:
    left: ptr
    right: ptr

enum PairErr:
    case pair(PairBox)

func fail() -> Int throws PairErr
uses alloc, mem:
    var pair: PairBox = PairBox(left: 0, right: 0)
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        pair.left = left
        pair.right = right
        throw PairErr.pair(pair)

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsStaticallyMultiOwnedEnumPayloadThrowWithOneTrackedSlot(
	t *testing.T,
) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PairBox:
    left: ptr
    right: ptr

enum PairErr:
    case pair(PairBox)

func fail() -> Int throws PairErr
uses alloc, mem:
    var pair: PairBox = PairBox(left: 0, right: 0)
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        pair.left = left
        throw PairErr.pair(pair)

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsLocalStagedMultiOwnedEnumPayloadReturn(
	t *testing.T,
) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PairBox:
    left: ptr
    right: ptr

enum PairResult:
    case pair(PairBox)

func make_result() -> PairResult
uses alloc, mem:
    var pair: PairBox = PairBox(left: 0, right: 0)
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        pair.left = left
        let result: PairResult = PairResult.pair(pair)
        return result

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsAssignedMultiOwnedEnumPayloadReturn(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PairBox:
    left: ptr
    right: ptr

enum PairResult:
    case pair(PairBox)

func make_result() -> PairResult
uses alloc, mem:
    var pair: PairBox = PairBox(left: 0, right: 0)
    var result: PairResult = PairResult.pair(PairBox(left: 0, right: 0))
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        pair.left = left
        result = PairResult.pair(pair)
        return result

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsGlobalAssignedMultiOwnedEnumPayload(t *testing.T) {
	err := lowerOwnedAllocDropFileProgramError(t, `
struct PairBox:
    left: ptr
    right: ptr

enum PairResult:
    case pair(PairBox)

var saved: PairResult

func store() -> Int
uses alloc, mem:
    var pair: PairBox = PairBox(left: 0, right: 0)
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        pair.left = left
        saved = PairResult.pair(pair)
    return 0

func main() -> Int
uses alloc, mem:
    return store()
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsGlobalFieldAssignedMultiOwnedEnumPayload(
	t *testing.T,
) {
	err := lowerOwnedAllocDropFileProgramError(t, `
struct PairBox:
    left: ptr
    right: ptr

enum PairResult:
    case pair(PairBox)

struct Saved:
    result: PairResult

var saved: Saved

func store() -> Int
uses alloc, mem:
    var pair: PairBox = PairBox(left: 0, right: 0)
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        pair.left = left
        saved.result = PairResult.pair(pair)
    return 0

func main() -> Int
uses alloc, mem:
    return store()
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsMatchExprMultiOwnedEnumPayload(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
enum PairResult:
    case pair(ptr, ptr)

func take_left() -> ptr
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        return match PairResult.pair(left, right):
        case PairResult.pair(payload_left, payload_right):
            left

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsMatchStmtMultiOwnedEnumPayload(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
enum PairResult:
    case pair(ptr, ptr)

func take_left() -> ptr
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        match PairResult.pair(left, right):
        case PairResult.pair(payload_left, payload_right):
            return left

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsCallArgMultiOwnedEnumPayload(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
enum PairResult:
    case pair(ptr, ptr)

func relay(result: PairResult) -> PairResult:
    return result

func make_result() -> PairResult
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        return relay(PairResult.pair(left, right))

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsStoredCallArgMultiOwnedEnumPayload(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
enum PairResult:
    case pair(ptr, ptr)

func relay(result: PairResult) -> PairResult:
    return result

func make_result() -> PairResult
uses alloc, mem:
    let cb: fn(PairResult) -> PairResult = relay
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        return cb(PairResult.pair(left, right))

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsFunctionParamCallArgMultiOwnedEnumPayload(
	t *testing.T,
) {
	err := lowerOwnedAllocDropProgramError(t, `
enum PairResult:
    case pair(ptr, ptr)

func relay(result: PairResult) -> PairResult:
    return result

func apply(cb: fn(PairResult) -> PairResult) -> PairResult
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        return cb(PairResult.pair(left, right))

func make_result() -> PairResult
uses alloc, mem:
    return apply(relay)

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsMatchResultMultiOwnedEnumPayloadLocalReturn(
	t *testing.T,
) {
	err := lowerOwnedAllocDropProgramError(t, `
enum PairResult:
    case empty
    case pair(ptr, ptr)

func make_result(flag: Int) -> PairResult
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        let result: PairResult = match flag:
        case 0:
            PairResult.pair(left, right)
        case _:
            PairResult.empty
        return result

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsCatchResultMultiOwnedEnumPayloadLocalReturn(
	t *testing.T,
) {
	err := lowerOwnedAllocDropProgramError(t, `
enum Err:
    case bad

enum PairResult:
    case empty
    case pair(ptr, ptr)

func fail() -> PairResult throws Err:
    throw Err.bad

func make_result() -> PairResult
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        let result: PairResult = catch fail():
        case Err.bad:
            PairResult.pair(left, right)
        return result

func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "multiple owned enum payload slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned enum payload slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesDropsCatchResultEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

enum PtrResult:
    case owned(ptr)

func fail() -> PtrResult throws PtrError
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        throw PtrError.owned(p)

func make_result() -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch fail():
        case PtrError.owned(p):
            PtrResult.owned(core.__alloc_bytes_internal(32))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result()
    return 0
`)
	failFn := findIRFunc(t, prog, "fail")
	if countInstrKind(failFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"fail alloc_bytes count = %d, want 1: %#v",
			countInstrKind(failFn, ir.IRAllocBytes),
			failFn.Instrs,
		)
	}
	if countInstrKind(failFn, ir.IRDropOwned) != 0 ||
		countInstrKind(failFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"thrown enum payload must not drop in throwing callee: %#v",
			failFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 1 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"catch result local return must only drop the original thrown payload in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned catch-result enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsNonOwnedErrorCatchResultEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Err:
    case bad

enum PtrResult:
    case owned(ptr)

func maybe(flag: Bool) -> PtrResult throws Err
uses alloc, mem:
    if flag:
        throw Err.bad
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(16))

func make_result(flag: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case _:
            PtrResult.owned(core.__alloc_bytes_internal(32))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(true)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 1: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned success transfer must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"returned non-owned-error catch result must transfer without callee drop: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned non-owned-error catch-result enum payload must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsGuardedNonOwnedErrorCatchResultEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Err:
    case bad

enum PtrResult:
    case owned(ptr)

func maybe(flag: Bool) -> PtrResult throws Err
uses alloc, mem:
    if flag:
        throw Err.bad
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(16))

func make_result(flag: Bool, prefer: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case Err.bad if prefer == true:
            PtrResult.owned(core.__alloc_bytes_internal(32))
        case _:
            PtrResult.owned(core.__alloc_bytes_internal(48))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(true, false)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 1: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned success transfer must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 2: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"guarded non-owned-error catch result must transfer without callee drop: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned guarded non-owned-error catch-result enum payload must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsMixedNonOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Err:
    case bad

enum PtrResult:
    case empty
    case owned(ptr)

func maybe(flag: Bool) -> PtrResult throws Err
uses alloc, mem:
    if flag:
        throw Err.bad
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(16))

func make_result(flag: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case _:
            PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(false)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 1: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned success transfer must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"mixed non-owned-error catch result must transfer without callee drop: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned mixed non-owned-error catch-result enum payload m" +
				"ust be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocal(t, mainFn, 0)
}

func TestLowerOwnedAllocBytesDropsNonZeroFallbackMixedNonOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Err:
    case bad

enum PtrResult:
    case owned(ptr)
    case empty

func maybe(flag: Bool) -> PtrResult throws Err
uses alloc, mem:
    if flag:
        throw Err.bad
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(16))

func make_result(flag: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case _:
            PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(false)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 1: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned success transfer must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"nonzero-fallback mixed non-owned-error catch result must transfer without callee drop: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned nonzero-fallback mixed non-owned-error catch-resu" +
				"lt enum payload must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsConditionalOwnedCallRecoveryNonOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Err:
    case bad

enum PtrResult:
    case owned(ptr)
    case empty

func maybe(flag: Bool) -> PtrResult throws Err
uses alloc, mem:
    if flag:
        throw Err.bad
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(16))

func replacement(prefer: Bool) -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        if prefer == true:
            result = PtrResult.owned(core.__alloc_bytes_internal(32))
        return result

func make_result(flag: Bool, prefer: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case Err.bad if prefer == true:
            replacement(prefer)
        case _:
            PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(true, true)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 1: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned success transfer must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	replacementFn := findIRFunc(t, prog, "replacement")
	if countInstrKind(replacementFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"replacement alloc_bytes count = %d, want 1: %#v",
			countInstrKind(replacementFn, ir.IRAllocBytes),
			replacementFn.Instrs,
		)
	}
	if countInstrKind(replacementFn, ir.IRDropOwned) != 0 ||
		countInstrKind(replacementFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"conditional replacement result must transfer to caller, not drop in callee: %#v",
			replacementFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countCallsNamed(makeFn.Instrs, "replacement") != 1 {
		t.Fatalf("make_result must call replacement once: %#v", makeFn.Instrs)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"conditional owned-call non-owned-error catch result must transfer without callee drop: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned conditional owned-call non-owned-error catch-resu" +
				"lt enum payload must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsConditionalBranchAssignedNonOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Err:
    case bad

enum PtrResult:
    case owned(ptr)
    case empty

func maybe(flag: Bool) -> PtrResult throws Err
uses alloc, mem:
    if flag:
        throw Err.bad
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(16))

func make_result(flag: Bool, catch_flag: Bool) -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        if flag == true:
            result = catch maybe(catch_flag):
            case _:
                PtrResult.owned(core.__alloc_bytes_internal(32))
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(true, true)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 1: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned success transfer must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result recovery alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"branch-assigned non-owned-error catch result must transfer without callee drop: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned branch-assigned non-owned-error catch-result enum" +
				" payload must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsConditionalBranchAssignedMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

enum PtrResult:
    case owned(ptr)
    case empty

func maybe(flag: Bool) -> PtrResult throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(32))

func make_result(flag: Bool, catch_flag: Bool) -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        if flag == true:
            result = catch maybe(catch_flag):
            case PtrError.owned(p):
                PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(true, false)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 2: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned error/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRDropOwned) != 1 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("branch-assigned mixed owned-error catch result drop/release = " +
				"%d/%d, want 1/1 for original caught payload recovery only: %#v"),
			countInstrKind(makeFn, ir.IRDropOwned),
			countInstrKind(makeFn, ir.IRReleaseAllocation),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned branch-assigned mixed owned-error catch-result en" +
				"um payload must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsMatchAssignedMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum Choice:
    case left
    case right

enum PtrError:
    case owned(ptr)

enum PtrResult:
    case owned(ptr)
    case empty

func maybe(flag: Bool) -> PtrResult throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(32))

func make_result(choice: Choice, catch_flag: Bool) -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        match choice:
        case Choice.left:
            result = catch maybe(catch_flag):
            case PtrError.owned(p):
                PtrResult.empty
        case _:
            result = PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(Choice.left, false)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 2: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned error/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRDropOwned) != 1 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("match-assigned mixed owned-error catch result drop/release = %" +
				"d/%d, want 1/1 for original caught payload recovery only: %#v"),
			countInstrKind(makeFn, ir.IRDropOwned),
			countInstrKind(makeFn, ir.IRReleaseAllocation),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned match-assigned mixed owned-error catch-result enu" +
				"m payload must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

enum PtrResult:
    case owned(ptr)
    case empty

func maybe(flag: Bool) -> PtrResult throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(32))

func make_result(flag: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case PtrError.owned(p):
            PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(false)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 2: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned error/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRDropOwned) != 1 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"owned-error mixed catch result must drop original caught payload exactly once: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned mixed owned-error catch-result enum payload must " +
				"be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsGuardedMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

enum PtrResult:
    case owned(ptr)
    case empty

func maybe(flag: Bool) -> PtrResult throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(32))

func make_result(flag: Bool, prefer: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case PtrError.owned(p) if prefer == true:
            PtrResult.empty
        case PtrError.owned(p):
            PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(false, true)
    return 0
`)
	maybeFn := findIRFunc(t, prog, "maybe")
	if countInstrKind(maybeFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 2: %#v",
			countInstrKind(maybeFn, ir.IRAllocBytes),
			maybeFn.Instrs,
		)
	}
	if countInstrKind(maybeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(maybeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned error/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countInstrKind(makeFn, ir.IRDropOwned) != 2 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			("guarded owned-error mixed catch result must drop original caug" +
				"ht payload on guarded and fallback paths: %#v"),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned guarded mixed owned-error catch-result enum paylo" +
				"ad must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}
