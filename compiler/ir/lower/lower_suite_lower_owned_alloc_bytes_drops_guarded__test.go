package lower

import (
	"testing"
	"tetra_language/compiler/ir/model"
)

func TestLowerOwnedAllocBytesDropsGuardedOwnedRecoveryMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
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
            PtrResult.owned(core.__alloc_bytes_internal(64))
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
	if countInstrKind(makeFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"guarded recovery alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeFn, ir.IRAllocBytes),
			makeFn.Instrs,
		)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 2 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			("guarded owned-result recovery must drop original caught payloa" +
				"d on guarded and fallback paths only: %#v"),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned guarded owned-result mixed catch-result enum payl" +
				"oad must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesRelaysGuardedOwnedErrorPayloadIntoMixedCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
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
            PtrResult.owned(p)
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
	if countInstrKind(makeFn, ir.IRDropOwned) != 1 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("guarded payload relay mixed catch-result drop/release = %d/%d," +
				" want 1/1; original caught payload must be dropped only on fal" +
				"lback path: %#v"),
			countInstrKind(makeFn, ir.IRDropOwned),
			countInstrKind(makeFn, ir.IRReleaseAllocation),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned guarded payload relay mixed catch-result enum pay" +
				"load must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsGuardedConditionalOwnedCallRecoveryMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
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

func replacement(prefer: Bool) -> PtrResult
uses alloc, mem:
    var result: PtrResult = PtrResult.empty
    unsafe:
        if prefer == true:
            result = PtrResult.owned(core.__alloc_bytes_internal(64))
        return result

func make_result(flag: Bool, prefer: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case PtrError.owned(p) if prefer == true:
            replacement(prefer)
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
	if countInstrKind(makeFn, ir.IRDropOwned) != 2 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			("guarded conditional owned-call recovery drop/release = %d/%d, " +
				"want 2/2; original caught payload must be dropped on guarded a" +
				"nd fallback paths: %#v"),
			countInstrKind(makeFn, ir.IRDropOwned),
			countInstrKind(makeFn, ir.IRReleaseAllocation),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned guarded conditional owned-call mixed catch-result" +
				" enum payload must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsGuardedOwnedCallRecoveryMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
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

func replacement() -> PtrResult
uses alloc, mem:
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(64))

func make_result(flag: Bool, prefer: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(flag):
        case PtrError.owned(p) if prefer == true:
            replacement()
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
			"replacement owned result must transfer to caller, not drop in callee: %#v",
			replacementFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countCallsNamed(makeFn.Instrs, "replacement") != 1 {
		t.Fatalf("make_result must call replacement once: %#v", makeFn.Instrs)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 2 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			("guarded owned-call recovery must drop original caught payload " +
				"on guarded and fallback paths only: %#v"),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned guarded owned-call mixed catch-result enum payloa" +
				"d must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsGuardedOwnedCallRecoveryMultiCaseMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)
    case timeout

enum PtrResult:
    case owned(ptr)
    case empty

func maybe(mode: Int) -> PtrResult throws PtrError
uses alloc, mem:
    if mode == 1:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    if mode == 2:
        throw PtrError.timeout
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(32))

func replacement() -> PtrResult
uses alloc, mem:
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(64))

func make_result(mode: Int, prefer: Bool) -> PtrResult
uses alloc, mem:
    unsafe:
        let result: PtrResult = catch maybe(mode):
        case PtrError.owned(p) if prefer == true:
            replacement()
        case PtrError.owned(p):
            PtrResult.empty
        case PtrError.timeout:
            PtrResult.empty
        return result

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = make_result(0, true)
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
			"replacement owned result must transfer to caller, not drop in callee: %#v",
			replacementFn.Instrs,
		)
	}
	makeFn := findIRFunc(t, prog, "make_result")
	if countCallsNamed(makeFn.Instrs, "replacement") != 1 {
		t.Fatalf("make_result must call replacement once: %#v", makeFn.Instrs)
	}
	if countInstrKind(makeFn, ir.IRDropOwned) != 2 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			("multi-case guarded owned-call recovery drop/release = %d/%d, w" +
				"ant 2/2; original caught owned payload must be dropped on guar" +
				"ded and fallback paths only: %#v"),
			countInstrKind(makeFn, ir.IRDropOwned),
			countInstrKind(makeFn, ir.IRReleaseAllocation),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned multi-case guarded owned-call mixed catch-result " +
				"enum payload must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsMultiCaseMixedOwnedErrorCatchResultEnumOwnedPayloadReturnInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)
    case timeout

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
        case PtrError.timeout:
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
			("multi-case owned-error mixed catch result must drop only the o" +
				"riginal owned caught payload: %#v"),
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			("caller-owned multi-case mixed owned-error catch-result enum pa" +
				"yload must be dropped in caller when present: %#v"),
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocalEq(t, mainFn, 0, 0)
}

func TestLowerOwnedAllocBytesDropsThrownEnumOwnedPayloadInCatch(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func fail() -> Int throws PtrError
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        throw PtrError.owned(p)

func main() -> Int
uses alloc, mem:
    return catch fail():
    case PtrError.owned(p):
        7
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
		t.Fatalf("enum owned payload throw must not drop in callee: %#v", failFn.Instrs)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "fail") != 1 {
		t.Fatalf("main must call fail once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 2 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			"caught enum owned payload must be dropped on case and unmatched catch paths: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsLocalEnumOwnedPayloadThrowInCatch(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func fail() -> Int throws PtrError
uses alloc, mem:
    unsafe:
        let err: PtrError = PtrError.owned(core.__alloc_bytes_internal(16))
        throw err

func main() -> Int
uses alloc, mem:
    return catch fail():
    case PtrError.owned(p):
        7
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
		t.Fatalf("local enum payload throw must not drop in callee: %#v", failFn.Instrs)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 2 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			"caught local enum payload must be dropped on case and unmatched catch paths: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsAssignedLocalEnumOwnedPayloadThrowInCatch(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case empty
    case owned(ptr)

func fail() -> Int throws PtrError
uses alloc, mem:
    var err: PtrError = PtrError.empty
    unsafe:
        err = PtrError.owned(core.__alloc_bytes_internal(16))
        throw err

func main() -> Int
uses alloc, mem:
    return catch fail():
    case PtrError.owned(p):
        7
    case PtrError.empty:
        0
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
			"assigned local enum payload throw must not drop in callee: %#v",
			failFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) < 2 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) < 2 {
		t.Fatalf(
			"caught assigned local enum payload must be dropped on catch paths: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtEnumOwnedPayloadToCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func fail() -> ptr throws PtrError
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        throw PtrError.owned(p)

func relay() -> ptr
uses alloc, mem:
    return catch fail():
    case PtrError.owned(p):
        p

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay()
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
			"owned thrown payload must not be dropped in throwing callee: %#v",
			failFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "fail") != 1 {
		t.Fatalf("relay must call fail once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"relayed caught payload must not be dropped in relay callee: %#v",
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
			"caller-owned catch-relayed payload must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysMultiSourceCaughtEnumOwnedPayloadToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func fail(which: Bool) -> ptr throws PtrError
uses alloc, mem:
    if which:
        unsafe:
            let left: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(left)
    unsafe:
        let right: ptr = core.__alloc_bytes_internal(32)
        throw PtrError.owned(right)

func relay(which: Bool) -> ptr
uses alloc, mem:
    return catch fail(which):
    case PtrError.owned(p):
        p

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(true)
    return 0
`)
	failFn := findIRFunc(t, prog, "fail")
	if countInstrKind(failFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"fail alloc_bytes count = %d, want 2: %#v",
			countInstrKind(failFn, ir.IRAllocBytes),
			failFn.Instrs,
		)
	}
	if countInstrKind(failFn, ir.IRDropOwned) != 0 ||
		countInstrKind(failFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"owned thrown payloads must not be dropped in throwing callee: %#v",
			failFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "fail") != 1 {
		t.Fatalf("relay must call fail once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"multi-source catch relay must not drop owned result in relay callee: %#v",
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
			"caller-owned multi-source catch-relayed payload must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysPreallocatedLocalCatchRecoveryToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func fail() -> ptr throws PtrError
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        throw PtrError.owned(p)

func relay() -> ptr
uses alloc, mem:
    unsafe:
        let fallback: ptr = core.__alloc_bytes_internal(64)
        return catch fail():
        case PtrError.owned(p):
            fallback

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay()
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
			"owned thrown payload must not be dropped in throwing callee: %#v",
			failFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countInstrKind(relayFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"relay fallback alloc_bytes count = %d, want 1: %#v",
			countInstrKind(relayFn, ir.IRAllocBytes),
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"relay must drop original caught payload only, not transferred fallback: %#v",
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
			"caller-owned preallocated catch recovery must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysGuardedPreallocatedLocalCatchRecoveryToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func fail() -> ptr throws PtrError
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        throw PtrError.owned(p)

func relay(prefer: Bool) -> ptr
uses alloc, mem:
    unsafe:
        let fallback: ptr = core.__alloc_bytes_internal(64)
        return catch fail():
        case PtrError.owned(p) if prefer == true:
            fallback
        case PtrError.owned(p):
            fallback

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(true)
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
			"owned thrown payload must not be dropped in throwing callee: %#v",
			failFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countInstrKind(relayFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"relay fallback alloc_bytes count = %d, want 1: %#v",
			countInstrKind(relayFn, ir.IRAllocBytes),
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 2 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			("guarded relay must drop original caught payload on guarded/fal" +
				"lback paths only, not transferred fallback: %#v"),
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
			"caller-owned guarded preallocated catch recovery must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysSuccessOrErrorPreallocatedLocalCatchRecoveryToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func maybe(flag: Bool) -> ptr throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool) -> ptr
uses alloc, mem:
    unsafe:
        let fallback: ptr = core.__alloc_bytes_internal(64)
        return catch maybe(flag):
        case PtrError.owned(p):
            fallback

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(false)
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
			"owned throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countInstrKind(relayFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"relay fallback alloc_bytes count = %d, want 1: %#v",
			countInstrKind(relayFn, ir.IRAllocBytes),
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 2 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			"relay must clean unused fallback on success and original caught payload on error only: %#v",
			relayFn.Instrs,
		)
	}
	assertReleaseLayoutInFirstCatchSuccessBranch(
		t,
		relayFn,
		"layout:core.__alloc_bytes_internal:fallback",
	)
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "relay") != 1 {
		t.Fatalf("main must call relay once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned success-or-error preallocated catch recovery must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysDifferentPreallocatedLocalCatchRecoveryToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case left(ptr)
    case right(ptr)

func fail(which: Bool) -> ptr throws PtrError
uses alloc, mem:
    unsafe:
        let payload: ptr = core.__alloc_bytes_internal(16)
        if which:
            throw PtrError.left(payload)
        throw PtrError.right(payload)

func relay(which: Bool) -> ptr
uses alloc, mem:
    unsafe:
        let leftFallback: ptr = core.__alloc_bytes_internal(64)
        let rightFallback: ptr = core.__alloc_bytes_internal(96)
        return catch fail(which):
        case PtrError.left(p):
            leftFallback
        case PtrError.right(p):
            rightFallback

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(true)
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
			"owned thrown payloads must not be dropped in throwing callee: %#v",
			failFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countInstrKind(relayFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"relay fallback alloc_bytes count = %d, want 2: %#v",
			countInstrKind(relayFn, ir.IRAllocBytes),
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 4 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 4 {
		t.Fatalf(
			"relay must clean original caught payload and the unselected fallback on each error path: %#v",
			relayFn.Instrs,
		)
	}
	assertReleaseLayoutInCatchCaseBranch(
		t,
		relayFn,
		0,
		"layout:core.__alloc_bytes_internal:rightFallback",
	)
	assertReleaseLayoutInCatchCaseBranch(
		t,
		relayFn,
		1,
		"layout:core.__alloc_bytes_internal:leftFallback",
	)
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "relay") != 1 {
		t.Fatalf("main must call relay once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned different-local preallocated catch recovery must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysGuardedDefaultPreallocatedLocalCatchRecoveryToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)
    case timeout

func fail(mode: Int) -> ptr throws PtrError
uses alloc, mem:
    if mode == 1:
        unsafe:
            let payload: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(payload)
    throw PtrError.timeout

func relay(mode: Int, prefer: Bool) -> ptr
uses alloc, mem:
    unsafe:
        let guardedFallback: ptr = core.__alloc_bytes_internal(64)
        let defaultFallback: ptr = core.__alloc_bytes_internal(96)
        return catch fail(mode):
        case PtrError.owned(p) if prefer == true:
            guardedFallback
        case _:
            defaultFallback

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(1, false)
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
			"owned thrown payload must not be dropped in throwing callee: %#v",
			failFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countInstrKind(relayFn, ir.IRAllocBytes) != 2 {
		t.Fatalf(
			"relay fallback alloc_bytes count = %d, want 2: %#v",
			countInstrKind(relayFn, ir.IRAllocBytes),
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 4 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 4 {
		t.Fatalf(
			("relay must clean original caught payload only on owned default" +
				" paths and unused fallbacks per path: %#v"),
			relayFn.Instrs,
		)
	}
	assertReleaseLayoutInCatchCaseBranch(
		t,
		relayFn,
		0,
		"layout:core.__alloc_bytes_internal:defaultFallback",
	)
	assertReleaseLayoutInAnyCatchCaseBranch(
		t,
		relayFn,
		"layout:core.__alloc_bytes_internal:guardedFallback",
	)
	assertReleaseLayoutGuardedByTagEqInAnyBranch(
		t,
		relayFn,
		"layout:throw:fail:payload",
		0,
	)
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "relay") != 1 {
		t.Fatalf("main must call relay once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned guarded default preallocated catch recovery must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtEnumOwnedPayloadOrSuccessToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func maybe(flag: Bool) -> ptr throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case PtrError.owned(p):
        p

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(false)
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
			"owned throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"catch relay must not drop owned throw/success result in relay callee: %#v",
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
			"caller-owned catch-relayed throw/success result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtMultiCaseEnumOwnedPayloadToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)
    case fallback

func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case PtrError.owned(p):
        p
    case PtrError.fallback:
        make_fallback()

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(false)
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
			"owned throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf(
			"relay must keep exhaustive fallback arm lowering: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"multi-case catch relay must not drop owned result in relay callee: %#v",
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
			"caller-owned multi-case catch-relayed result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtDefaultEnumOwnedPayloadToCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)
    case fallback
    case timeout

func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case PtrError.owned(p):
        p
    case _:
        make_fallback()

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(false)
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
			"owned throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf("relay must keep default fallback arm lowering: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"default catch relay must not drop owned result in relay callee: %#v",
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
			"caller-owned default catch-relayed result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsCaughtOwnedPayloadInSingleOwnedDefaultFallbackToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)
    case timeout

func make_timeout() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(48)

func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case PtrError.timeout:
        make_timeout()
    case _:
        make_fallback()

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(true)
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
			"owned throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_timeout") != 1 ||
		countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf(
			"relay must keep explicit non-owned and default fallback arms: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"default fallback must drop the original owned enum payload exactly once: %#v",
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
			"caller-owned single-owned-default fallback result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysGuardedEnumOwnedPayloadOrDefaultFallbackToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)
    case timeout

func make_timeout() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(48)

func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool, prefer: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case PtrError.timeout:
        make_timeout()
    case PtrError.owned(p) if prefer == true:
        p
    case _:
        make_fallback()

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(true, false)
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
			"owned throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_timeout") != 1 ||
		countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf(
			"relay must keep explicit non-owned and default fallback arms: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"default fallback must drop the original guarded owned enum payload exactly once: %#v",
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
			"caller-owned guarded-default fallback result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtGuardedEnumOwnedPayloadToCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

func maybe(flag: Bool) -> ptr throws PtrError
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw PtrError.owned(p)
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool, prefer: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case PtrError.owned(p) if prefer == true:
        p
    case PtrError.owned(p):
        p

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(false, true)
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
			"owned throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"guarded catch relay must not drop owned result in relay callee: %#v",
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
			"caller-owned guarded catch-relayed result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}
