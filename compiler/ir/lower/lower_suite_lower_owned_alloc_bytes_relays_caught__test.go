package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/ir/model"
)

func TestLowerOwnedAllocBytesRelaysCaughtGuardedEnumOwnedPayloadOrFallbackToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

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
    case PtrError.owned(p) if prefer == true:
        p
    case PtrError.owned(p):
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
	if countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf("relay must keep same-case fallback arm lowering: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"same-case fallback arm must drop the original owned error payload exactly once: %#v",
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
			"caller-owned guarded fallback catch result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtGuardedEnumOwnedPayloadFallbackOrRelayToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)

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
    case PtrError.owned(p) if prefer == true:
        make_fallback()
    case PtrError.owned(p):
        p

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(true, true)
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
			"relay must keep guarded same-case fallback arm lowering: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"guarded same-case fallback arm must drop the original owned error payload exactly once: %#v",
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
			"caller-owned guarded fallback-or-relay catch result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtGuardedEnumNonOwnedFallbackToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrError:
    case owned(ptr)
    case fallback

func make_preferred() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(96)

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
    case PtrError.owned(p):
        p
    case PtrError.fallback if prefer == true:
        make_preferred()
    case PtrError.fallback:
        make_fallback()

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
	if countCallsNamed(relayFn.Instrs, "make_preferred") != 1 ||
		countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf(
			"relay must keep both guarded and unguarded fallback arms: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"guarded non-owned enum fallback relay must not drop owned result in relay callee: %#v",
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
			"caller-owned guarded non-owned enum fallback catch result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtOptionalOwnedPayloadToCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw p
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case some(p):
        p
    case none:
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
			"owned optional throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf(
			"relay must keep optional none fallback arm lowering: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"optional catch relay must not drop owned result in relay callee: %#v",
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
			"caller-owned optional catch-relayed result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtGuardedOptionalOwnedPayloadToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw p
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool, prefer: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case some(p) if prefer == true:
        p
    case some(p):
        p
    case none:
        make_fallback()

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
			"owned guarded optional throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf(
			"relay must keep guarded optional none fallback arm lowering: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"guarded optional catch relay must not drop owned result in relay callee: %#v",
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
			"caller-owned guarded optional catch-relayed result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtGuardedOptionalOwnedPayloadOrFallbackToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw p
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool, prefer: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case some(p) if prefer == true:
        p
    case some(p):
        make_fallback()
    case none:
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
			"owned guarded optional throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_fallback") != 2 {
		t.Fatalf(
			"relay must keep optional some and none fallback arm lowering: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"same-some fallback arm must drop the original owned optional payload exactly once: %#v",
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
			"caller-owned guarded optional fallback catch result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtGuardedOptionalOwnedPayloadFallbackOrRelayToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw p
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool, prefer: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case some(p) if prefer == true:
        make_fallback()
    case some(p):
        p
    case none:
        make_fallback()

func main() -> Int
uses alloc, mem:
    unsafe:
        let q: ptr = relay(true, true)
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
			"owned guarded optional throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_fallback") != 2 {
		t.Fatalf(
			"relay must keep guarded optional some and none fallback arm lowering: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"guarded same-some fallback arm must drop the original owned optional payload exactly once: %#v",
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
			"caller-owned guarded optional fallback-or-relay catch result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysGuardedOptionalOwnedPayloadOrDefaultFallbackToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw p
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool, prefer: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case some(p) if prefer == true:
        make_fallback()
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
			"owned guarded optional throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_fallback") != 2 {
		t.Fatalf(
			"relay must keep guarded optional and default fallback arm lowering: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 2 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			"guarded optional default fallback arms must each drop the original owned optional payload: %#v",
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
			"caller-owned guarded optional default fallback catch result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRelaysCaughtGuardedOptionalNoneFallbackToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func make_preferred() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(96)

func maybe(flag: Bool) -> ptr throws ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw p
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool, prefer: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case some(p):
        p
    case none if prefer == true:
        make_preferred()
    case none:
        make_fallback()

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
			"owned optional throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_preferred") != 1 ||
		countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf(
			"relay must keep both guarded and unguarded none fallback arms: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"guarded optional none fallback relay must not drop owned result in relay callee: %#v",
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
			"caller-owned guarded none fallback catch result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsCaughtOptionalPayloadInDefaultFallbackToCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func make_none() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(48)

func make_fallback() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(64)

func maybe(flag: Bool) -> ptr throws ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            throw p
    unsafe:
        return core.__alloc_bytes_internal(32)

func relay(flag: Bool) -> ptr
uses alloc, mem:
    return catch maybe(flag):
    case none:
        make_none()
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
			"owned optional throw/success transfers must not be dropped in throwing callee: %#v",
			maybeFn.Instrs,
		)
	}
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "maybe") != 1 {
		t.Fatalf("relay must call maybe once: %#v", relayFn.Instrs)
	}
	if countCallsNamed(relayFn.Instrs, "make_none") != 1 ||
		countCallsNamed(relayFn.Instrs, "make_fallback") != 1 {
		t.Fatalf(
			"relay must keep explicit none and default fallback arms: %#v",
			relayFn.Instrs,
		)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"default fallback must drop the original owned optional payload exactly once: %#v",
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
			"caller-owned optional default fallback result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsMultiOwnedInlineAggregateThrow(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PairBox:
    left: ptr
    right: ptr

func fail() -> Int throws PairBox
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        throw PairBox(left: left, right: right)

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "inline owned throw") {
		t.Fatalf("LowerWithOptions error = %v, want inline owned throw diagnostic", err)
	}
}

func TestLowerOwnedAllocBytesClearsMovedFieldMarkerAfterAggregateOverwrite(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

func ret() -> PtrBox
uses alloc, mem:
    var box: PtrBox = PtrBox(tag: 1, raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
        let q: ptr = box.raw
        box = PtrBox(tag: 2, raw: 0)
        return box

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "ret")
	if countInstrKind(fn, ir.IRDropOwned) != 1 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"moved field owner must be cleaned up after aggregate overwrite: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterLocalStoreReturn(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func ret() -> ptr
uses alloc, mem:
    var q: ptr = 0
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        q = p
    return q

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "ret")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"ret alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"locally stored returned owned pointer must not be dropped in callee: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsOverwrittenOwnedLocalBeforeBorrowedReturn(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func relay(borrowed: ptr) -> ptr
uses alloc, mem:
    var q: ptr = make()
    q = borrowed
    return q

func main() -> Int
uses alloc, mem:
    unsafe:
        let borrowed: ptr = 0
        let r: ptr = relay(borrowed)
    return 0
`)
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "make") != 1 {
		t.Fatalf("relay must call make once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 1 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"overwritten owned local must be dropped before borrowed overwrite/return: %#v",
			relayFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "relay") != 1 {
		t.Fatalf("main must call relay once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 0 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"borrowed relay result must not be summarized as caller-owned: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsAssignedReturnedOwnedCallResultInCaller(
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
    var q: ptr = 0
    q = make()
    return q

func main() -> Int
uses alloc, mem:
    unsafe:
        let r: ptr = relay()
    return 0
`)
	relayFn := findIRFunc(t, prog, "relay")
	if countCallsNamed(relayFn.Instrs, "make") != 1 {
		t.Fatalf("relay must call make once: %#v", relayFn.Instrs)
	}
	if countInstrKind(relayFn, ir.IRDropOwned) != 0 ||
		countInstrKind(relayFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"relay must not drop assigned owned pointer it returns: %#v",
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
			"caller-owned assigned relay result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterGlobalStore(t *testing.T) {
	prog := lowerOwnedAllocDropFileProgram(t, `
var leaked: ptr = 0

func store() -> Int
uses alloc, capability, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        leaked = p
    return 0

func main() -> Int
uses alloc, capability, mem:
    return store()
`)
	fn := findIRFunc(t, prog, "store")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"store alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRStoreGlobal) == 0 {
		t.Fatalf(
			"store must write the transferred pointer to global storage: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"global-stored owned pointer must not be dropped in source scope: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterReturnedOwnedCallStoredInGlobal(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropFileProgram(t, `
var leaked: ptr = 0

func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func store() -> Int
uses alloc, capability, mem:
    leaked = make()
    return 0

func main() -> Int
uses alloc, capability, mem:
    return store()
`)
	fn := findIRFunc(t, prog, "store")
	if countCallsNamed(fn.Instrs, "make") != 1 {
		t.Fatalf("store must call make once: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRStoreGlobal) == 0 {
		t.Fatalf(
			"store must write the returned owned pointer to global storage: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"global-stored returned owned pointer must not be dropped in source scope: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterGlobalFieldStore(t *testing.T) {
	prog := lowerOwnedAllocDropFileProgram(t, `
struct PtrBox:
    raw: ptr

var box: PtrBox

func store() -> Int
uses alloc, capability, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return 0

func main() -> Int
uses alloc, capability, mem:
    return store()
`)
	fn := findIRFunc(t, prog, "store")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"store alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRStoreGlobal) == 0 {
		t.Fatalf(
			"store must write the transferred pointer to global field storage: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"global-field-stored owned pointer must not be dropped in source scope: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterReturnedOwnedCallStoredInGlobalField(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropFileProgram(t, `
struct PtrBox:
    raw: ptr

var box: PtrBox

func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func store() -> Int
uses alloc, capability, mem:
    box.raw = make()
    return 0

func main() -> Int
uses alloc, capability, mem:
    return store()
`)
	fn := findIRFunc(t, prog, "store")
	if countCallsNamed(fn.Instrs, "make") != 1 {
		t.Fatalf("store must call make once: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRStoreGlobal) == 0 {
		t.Fatalf(
			"store must write the returned owned pointer to global field storage: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"global-field-stored returned owned pointer must not be dropped in source scope: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterNestedInlineAggregateGlobalStore(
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

func store() -> Int
uses alloc, capability, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        saved = Holder(head: 1, box: PtrBox(tag: 2, raw: p))
    return 0

func main() -> Int
uses alloc, capability, mem:
    return store()
`)
	fn := findIRFunc(t, prog, "store")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"store alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRStoreGlobal) == 0 {
		t.Fatalf(
			"store must write the nested aggregate to global storage: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"global-stored nested aggregate owned field must not be dropped in source scope: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterNestedInlineDirectAllocAggregateGlobalStore(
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

func store() -> Int
uses alloc, capability, mem:
    unsafe:
        saved = Holder(head: 1, box: PtrBox(tag: 2, raw: core.__alloc_bytes_internal(16)))
    return 0

func main() -> Int
uses alloc, capability, mem:
    return store()
`)
	fn := findIRFunc(t, prog, "store")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"store alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRStoreGlobal) == 0 {
		t.Fatalf(
			"store must write the direct nested aggregate to global storage: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"global-stored nested direct aggregate owned field must not be dropped in source scope: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterNestedInlineOwnedReturnCallAggregateGlobalStore(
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

func make_raw() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(16)

func store() -> Int
uses alloc, capability, mem:
    saved = Holder(head: 1, box: PtrBox(tag: 2, raw: make_raw()))
    return 0

func main() -> Int
uses alloc, capability, mem:
    return store()
`)
	makeRawFn := findIRFunc(t, prog, "make_raw")
	if countInstrKind(makeRawFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_raw alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeRawFn, ir.IRAllocBytes),
			makeRawFn.Instrs,
		)
	}
	if countInstrKind(makeRawFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeRawFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"raw factory must not drop returned pointer in callee: %#v",
			makeRawFn.Instrs,
		)
	}
	fn := findIRFunc(t, prog, "store")
	if countCallsNamed(fn.Instrs, "make_raw") != 1 {
		t.Fatalf("store must call make_raw once: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRStoreGlobal) == 0 {
		t.Fatalf(
			"store must write the owned-return nested aggregate to global storage: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"global-stored nested owned-return aggregate field must not be dropped in source scope: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsNestedInlineLocalLiteralSourceReturn(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

func ret() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        let holder: Holder = Holder(head: 1, box: PtrBox(tag: 2, raw: p))
        return p

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "use after move") {
		t.Fatalf(
			"LowerWithOptions error = %v, want nested local literal source use-after-move diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesDropsNestedInlineDirectAllocLocalLiteralInCallee(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

func store() -> Int
uses alloc, mem:
    unsafe:
        let holder: Holder = Holder(head: 1, box: PtrBox(tag: 2, raw: core.__alloc_bytes_internal(16)))
    return 0

func main() -> Int
uses alloc, mem:
    return store()
`)
	fn := findIRFunc(t, prog, "store")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"store alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 1 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"nested direct local literal owned field must be dropped in callee: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsAssignedNestedInlineOwnedReturnCallLocalLiteralInCallee(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

func make_raw() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(16)

func store() -> Int
uses alloc, mem:
    var holder: Holder = Holder(head: 0, box: PtrBox(tag: 0, raw: 0))
    holder = Holder(head: 1, box: PtrBox(tag: 2, raw: make_raw()))
    return 0

func main() -> Int
uses alloc, mem:
    return store()
`)
	makeRawFn := findIRFunc(t, prog, "make_raw")
	if countInstrKind(makeRawFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_raw alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeRawFn, ir.IRAllocBytes),
			makeRawFn.Instrs,
		)
	}
	if countInstrKind(makeRawFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeRawFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"raw factory must not drop returned pointer in callee: %#v",
			makeRawFn.Instrs,
		)
	}
	fn := findIRFunc(t, prog, "store")
	if countCallsNamed(fn.Instrs, "make_raw") != 1 {
		t.Fatalf("store must call make_raw once: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 1 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"assigned nested owned-return local literal field must be dropped in callee: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterLocalFieldStoreReturn(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func ret() -> ptr
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return box.raw

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "ret")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"ret alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRStoreLocal) == 0 {
		t.Fatalf(
			"ret must write the transferred pointer to local field storage: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"local-field-returned owned pointer must not be dropped in callee: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedOwnedLocalFieldResultInCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func ret() -> ptr
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
    return box.raw

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = ret()
    return 0
`)
	retFn := findIRFunc(t, prog, "ret")
	if countInstrKind(retFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"ret alloc_bytes count = %d, want 1: %#v",
			countInstrKind(retFn, ir.IRAllocBytes),
			retFn.Instrs,
		)
	}
	if countInstrKind(retFn, ir.IRDropOwned) != 0 ||
		countInstrKind(retFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"local-field-returned owned pointer must not be dropped in callee: %#v",
			retFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "ret") != 1 {
		t.Fatalf("main must call ret once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned local-field result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedOwnedCallStoredInLocalFieldInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func ret() -> ptr
uses alloc, mem:
    var box: PtrBox = PtrBox(raw: 0)
    box.raw = make()
    return box.raw

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = ret()
    return 0
`)
	retFn := findIRFunc(t, prog, "ret")
	if countCallsNamed(retFn.Instrs, "make") != 1 {
		t.Fatalf("ret must call make once: %#v", retFn.Instrs)
	}
	if countInstrKind(retFn, ir.IRDropOwned) != 0 ||
		countInstrKind(retFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"local-field returned owned call result must not be dropped in callee: %#v",
			retFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "ret") != 1 {
		t.Fatalf("main must call ret once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned local-field call result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedOwnedSingleSlotAggregateInCaller(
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
			"returned single-slot aggregate must not be dropped in callee: %#v",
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
			"caller-owned single-slot aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsInlineStructLiteralOwnedAggregateInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        let box: PtrBox = PtrBox(raw: p)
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
			"inline literal returned aggregate must not be dropped in callee: %#v",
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
			"caller-owned inline literal aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsAssignedInlineStructLiteralOwnedAggregateInCaller(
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
			"assigned inline literal returned aggregate must not be dropped in callee: %#v",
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
			"caller-owned assigned inline literal aggregate result must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}
