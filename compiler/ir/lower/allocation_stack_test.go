package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func lowerStackAllocationProgram(t *testing.T, src string) *ir.IRProgram {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	out, err := lowerTestProgramWithOptions(
		checked,
		Options{StackAllocationLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerWithOptions: %v", err)
	}
	return out
}

func lowerFunctionTempRegionProgram(t *testing.T, src string) *ir.IRProgram {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	out, err := lowerTestProgramWithOptions(
		checked,
		Options{StackAllocationLowering: true, FunctionTempRegionLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerWithOptions: %v", err)
	}
	return out
}

func lowerOwnedAllocDropProgram(t *testing.T, src string) *ir.IRProgram {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	out, err := lowerTestProgramWithOptions(
		checked,
		Options{OwnedAllocDropLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerWithOptions: %v", err)
	}
	return out
}

func lowerOwnedAllocDropProgramError(t *testing.T, src string) error {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	_, err = lowerTestProgramWithOptions(checked, Options{OwnedAllocDropLowering: true})
	return err
}

func lowerOwnedAllocDropFileProgram(t *testing.T, src string) *ir.IRProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(src), "owned_alloc_drop.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &module.World{
		EntryModule: "",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"": file},
	}
	checked, err := semantics.CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	out, err := lowerTestProgramWithOptions(
		checked,
		Options{OwnedAllocDropLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerWithOptions: %v", err)
	}
	return out
}

func lowerOwnedAllocDropFileProgramError(t *testing.T, src string) error {
	t.Helper()
	file, err := frontend.ParseFile([]byte(src), "owned_alloc_drop.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &module.World{
		EntryModule: "",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"": file},
	}
	checked, err := semantics.CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	_, err = lowerTestProgramWithOptions(checked, Options{OwnedAllocDropLowering: true})
	return err
}

func TestLowerStackAllocationForFixedNoEscapeSlice(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(4)
    xs[0] = 10
    xs[1] = 11
    return xs[0] + xs[1]
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRStackSliceI32) != 1 {
		t.Fatalf(
			"main stack slice count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRStackSliceI32),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRMakeSliceI32) != 0 {
		t.Fatalf("main still contains heap make slice: %#v", fn.Instrs)
	}
}

func TestLowerSliceSumLargeNoEscapeI32SliceUsesStack(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, mem:
    let n: Int = 4096
    var xs: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    var r: Int = 0
    while r < 64:
        i = 0
        while i < n:
            total = total + xs[i]
            i = i + 1
        r = r + 1
    if total > 0:
        return 0
    return 1
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRStackSliceI32) != 1 {
		t.Fatalf(
			"slice_sum stack slice count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRStackSliceI32),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRMakeSliceI32) != 0 {
		t.Fatalf("slice_sum still contains heap make_i32: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRAllocBytes) != 0 {
		t.Fatalf(
			"slice_sum emitted allocator IR for stack-lowered i32 slice: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerStackAllocationForImmutableLengthReadOnlyLocalCall(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func lookup(keys: []i32, values: []i32, n: Int, key: Int) -> Int
uses mem:
    var i: Int = 0
    while i < n:
        if keys[i] == key:
            return values[i]
        i = i + 1
    return 0

func main() -> Int
uses alloc, mem:
    let n: Int = 4
    var keys: []i32 = make_i32(n)
    var values: []i32 = make_i32(n)
    return lookup(keys, values, n, 2)
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRStackSliceI32) != 2 {
		t.Fatalf(
			"main stack slice count = %d, want 2: %#v",
			countInstrKind(fn, ir.IRStackSliceI32),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRMakeSliceI32) != 0 {
		t.Fatalf("main still contains heap make slice: %#v", fn.Instrs)
	}
}

func TestLowerKeepsEscapingAllocationOnHeap(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func ret() -> []i32
uses alloc, mem:
    var xs: []i32 = make_i32(4)
    return xs

func main() -> Int
uses alloc, mem:
    var xs: []i32 = ret()
    return xs.len
`)
	fn := findIRFunc(t, prog, "ret")
	if countInstrKind(fn, ir.IRStackSliceI32) != 0 {
		t.Fatalf("escaping allocation stack-lowered: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRMakeSliceI32) != 1 {
		t.Fatalf(
			"escaping allocation make slice count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRMakeSliceI32),
			fn.Instrs,
		)
	}
}

func TestLowerBorrowedViewOverStackAllocationHasNoNewAllocation(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(4)
    xs[1] = 20
    xs[2] = 22
    let mid: []i32 = xs.window(1, 2).borrow()
    return mid[0] + mid[1]
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRStackSliceI32) != 1 {
		t.Fatalf(
			"main stack slice count = %d, want 1 backing allocation: %#v",
			countInstrKind(fn, ir.IRStackSliceI32),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRMakeSliceI32) != 0 ||
		countInstrKind(fn, ir.IRAllocBytes) != 0 {
		t.Fatalf("borrowed view introduced allocation IR: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRSliceWindow) != 1 {
		t.Fatalf(
			"borrowed window count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRSliceWindow),
			fn.Instrs,
		)
	}
}

func TestLowerNonEscapingCopyOfStackViewUsesStackStorage(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(4)
    xs[0] = 20
    xs[1] = 22
    let copied: []u8 = xs.window(0, 2).copy()
    return copied[0] + copied[1]
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRStackSliceU8) != 1 {
		t.Fatalf(
			("main u8 stack slice count = %d, want only source stack slice " +
				"after copy scalar replacement: %#v"),
			countInstrKind(fn, ir.IRStackSliceU8),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRMakeSliceU8) != 0 {
		t.Fatalf("copy still heap-lowers through make_u8: %#v", fn.Instrs)
	}
}

func TestLowerCopyScalarReplacementRequiresDirectConstantUses(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(4)
    xs[0] = 20
    xs[1] = 22
    let copied: []u8 = xs.window(0, 2).copy()
    let alias: []u8 = copied
    return alias[0]
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRStackSliceU8) != 2 {
		t.Fatalf(
			"aliased copy u8 stack slice count = %d, want source plus copied stack storage: %#v",
			countInstrKind(fn, ir.IRStackSliceU8),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRMakeSliceU8) != 0 {
		t.Fatalf(
			"aliased copy fell back to heap make_u8 instead of stack fallback: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerUnusedCopyEliminatesFreshAllocation(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(4)
    xs[0] = 20
    let unused: []u8 = xs.copy()
    return xs[0]
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRStackSliceU8) != 1 {
		t.Fatalf(
			"main u8 stack slice count = %d, want only source stack slice: %#v",
			countInstrKind(fn, ir.IRStackSliceU8),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRMakeSliceU8) != 0 ||
		countInstrKind(fn, ir.IRAllocBytes) != 0 {
		t.Fatalf("unused copy still emitted fresh allocation IR: %#v", fn.Instrs)
	}
}

func TestLowerFunctionTempRegionCopyEmitsEnterMakeAndReset(t *testing.T) {
	prog := lowerFunctionTempRegionProgram(t, `
func main() -> Int
uses alloc, mem:
    let n: Int = 2
    var xs: []u8 = make_u8(8)
    xs[0] = 20
    let copied: []u8 = xs.window(0, n).copy()
    return copied.len
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRRegionEnter) != 1 {
		t.Fatalf(
			"main region enter count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRRegionEnter),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRRegionMakeSliceU8) != 1 {
		t.Fatalf(
			"main region make slice count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRRegionMakeSliceU8),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRRegionReset) != 1 {
		t.Fatalf(
			"main region reset count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRRegionReset),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRMakeSliceU8) != 0 {
		t.Fatalf("region copy still heap-lowers through make_u8: %#v", fn.Instrs)
	}
	resetAt := firstInstrKind(fn, ir.IRRegionReset)
	returnAt := firstInstrKind(fn, ir.IRReturn)
	if resetAt < 0 || returnAt < 0 || resetAt > returnAt {
		t.Fatalf(
			"region reset must dominate return: reset=%d return=%d instrs=%#v",
			resetAt,
			returnAt,
			fn.Instrs,
		)
	}
}

func TestLowerFunctionTempRegionCopyResetsBeforeBranchReturns(t *testing.T) {
	prog := lowerFunctionTempRegionProgram(t, `
func branchy(flag: Bool) -> Int
uses alloc, mem:
    let n: Int = 2
    var xs: []u8 = make_u8(8)
    xs[0] = 20
    let copied: []u8 = xs.window(0, n).copy()
    if flag:
        return copied.len
    return copied[0]

func main() -> Int
uses alloc, mem:
    return branchy(true)
`)
	fn := findIRFunc(t, prog, "branchy")
	if countInstrKind(fn, ir.IRRegionEnter) != 1 ||
		countInstrKind(fn, ir.IRRegionMakeSliceU8) != 1 {
		t.Fatalf(
			"main missing function-temp region enter/make evidence: %#v",
			fn.Instrs,
		)
	}
	assertRegionResetImmediatelyBeforeEveryReturn(t, fn)
}

func TestLowerFunctionTempRegionCopyResetsBeforeThrow(t *testing.T) {
	prog := lowerFunctionTempRegionProgram(t, `
enum E:
    case bad

func fail(flag: Bool) -> Int throws E
uses alloc, mem:
    let n: Int = 2
    var xs: []u8 = make_u8(8)
    xs[0] = 20
    let copied: []u8 = xs.window(0, n).copy()
    if flag:
        throw E.bad
    return copied.len

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "fail")
	if countInstrKind(fn, ir.IRRegionEnter) != 1 ||
		countInstrKind(fn, ir.IRRegionMakeSliceU8) != 1 {
		t.Fatalf(
			"fail missing function-temp region enter/make evidence: %#v",
			fn.Instrs,
		)
	}
	assertRegionResetImmediatelyBeforeEveryReturn(t, fn)
}

func TestLowerOwnedAllocBytesDropsBeforeReturn(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func main() -> Int
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(16)
        let _stored: Int = core.store_i32(p, 42, mem)
    return 0
`)
	fn := findIRFunc(t, prog, "main")

	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"main alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 1 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf("main missing owned drop/release before return: %#v", fn.Instrs)
	}
	assertOwnedReleaseBeforeFirstReturnValue(t, fn)
}

func TestLowerOwnedAllocBytesInBranchDropsBeforeJoin(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func maybe(flag: Bool) -> Int
uses alloc, capability, mem:
    if flag:
        unsafe:
            let mem: cap.mem = core.cap_mem()
            let p: ptr = core.__alloc_bytes_internal(16)
            let _stored: Int = core.store_i32(p, 42, mem)
    return 0

func main() -> Int
uses alloc, capability, mem:
    return maybe(false)
`)
	fn := findIRFunc(t, prog, "maybe")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"maybe alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 1 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf("maybe missing owned drop/release in branch: %#v", fn.Instrs)
	}
	assertOwnedReleaseBeforeFirstJmpIfZeroTarget(t, fn)
}

func TestLowerOwnedAllocBytesSuppressesDropForReturnedPointer(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func ret() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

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
		t.Fatalf("returned owned pointer must not be dropped in callee: %#v", fn.Instrs)
	}
}

func TestLowerOwnedAllocBytesDropsAlwaysSomeReturnedOptionalOwnedPayloadInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func maybe() -> ptr?
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return p

func main() -> Int
uses alloc, mem:
    let q: ptr? = maybe()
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
			"returned optional owned payload must not be dropped in callee: %#v",
			maybeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "maybe") != 1 {
		t.Fatalf("main must call maybe once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned optional payload must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsMixedReturnedOptionalOwnedPayloadInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func maybe(flag: Bool) -> ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            return p
    return none

func main() -> Int
uses alloc, mem:
    let q: ptr? = maybe(true)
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
			"returned optional owned payload must not be dropped in callee: %#v",
			maybeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "maybe") != 1 {
		t.Fatalf("main must call maybe once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned optional payload must be dropped in caller when present: %#v",
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocal(t, mainFn, 1)
}

func TestLowerOwnedAllocBytesDropsRelayedMixedReturnedOptionalOwnedPayloadInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func maybe(flag: Bool) -> ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            return p
    return none

func relay(flag: Bool) -> ptr?
uses alloc, mem:
    return maybe(flag)

func main() -> Int
uses alloc, mem:
    let q: ptr? = relay(true)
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
			"returned optional owned payload must not be dropped in source callee: %#v",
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
			"relayed optional owned payload must not be dropped in relay callee: %#v",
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
			"caller-owned relayed optional payload must be dropped in caller when present: %#v",
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocal(t, mainFn, 1)
}

func TestLowerOwnedAllocBytesDropsLocalRelayedMixedReturnedOptionalOwnedPayloadInCallerWhenPresent(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
func maybe(flag: Bool) -> ptr?
uses alloc, mem:
    if flag:
        unsafe:
            let p: ptr = core.__alloc_bytes_internal(16)
            return p
    return none

func relay(flag: Bool) -> ptr?
uses alloc, mem:
    let q: ptr? = maybe(flag)
    return q

func main() -> Int
uses alloc, mem:
    let q: ptr? = relay(true)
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
			"returned optional owned payload must not be dropped in source callee: %#v",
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
			"local relayed optional owned payload must not be dropped in relay callee: %#v",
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
			"caller-owned local relayed optional payload must be dropped in caller when present: %#v",
			mainFn.Instrs,
		)
	}
	assertOwnedReleaseGuardedByLocal(t, mainFn, 1)
}

func TestLowerOwnedAllocBytesSuppressesDropForThrownPointer(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func fail() -> Int throws ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        throw p

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "fail")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"fail alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 0 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"thrown owned pointer must not be dropped in throwing callee: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsBeforeTryPropagationReturn(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum E:
    case bad

func fail(flag: Bool) -> Int throws E:
    if flag:
        throw E.bad
    return 7

func caller(flag: Bool) -> Int throws E
uses alloc, capability, mem:
    var p: ptr = 0
    unsafe:
        let mem: cap.mem = core.cap_mem()
        p = core.__alloc_bytes_internal(16)
        let _stored: Int = core.store_i32(p, 42, mem)
    return try fail(flag)

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "caller")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"caller alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 2 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf(
			"try propagation and success returns must both drop/release owned allocation: %#v",
			fn.Instrs,
		)
	}
	assertOwnedReleaseBeforeEveryReturn(t, fn)
}

func TestLowerOwnedAllocBytesDropsPartialInlineAggregateBeforeTryPropagation(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum E:
    case bad

struct FailableBox:
    raw: ptr
    code: Int

func fail(flag: Bool) -> Int throws E:
    if flag:
        throw E.bad
    return 7

func make_box(flag: Bool) -> FailableBox throws E
uses alloc, mem:
    unsafe:
        return FailableBox(raw: core.__alloc_bytes_internal(16), code: try fail(flag))

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "make_box")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_box alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 1 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"partial aggregate try failure must drop/release initialized owned field: %#v",
			fn.Instrs,
		)
	}
	assertOwnedReleaseBeforeFirstReturn(t, fn)
}

func TestLowerOwnedAllocBytesDropsNestedPartialInlineAggregateBeforeTryPropagation(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum E:
    case bad

struct PtrBox:
    raw: ptr
    code: Int

struct Holder:
    head: Int
    box: PtrBox

func fail(flag: Bool) -> Int throws E:
    if flag:
        throw E.bad
    return 7

func make_holder(flag: Bool) -> Holder throws E
uses alloc, mem:
    unsafe:
        return Holder(head: 1, box: PtrBox(raw: core.__alloc_bytes_internal(16), code: try fail(flag)))

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "make_holder")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_holder alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 1 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"nested partial aggregate try failure must drop/release initialized owned field: %#v",
			fn.Instrs,
		)
	}
	assertOwnedReleaseBeforeFirstReturn(t, fn)
}

func TestLowerOwnedAllocBytesDropsPartialInlineEnumPayloadBeforeTryPropagation(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum E:
    case bad

enum PtrResult:
    case owned(ptr, Int)

func fail(flag: Bool) -> Int throws E:
    if flag:
        throw E.bad
    return 7

func make_result(flag: Bool) -> PtrResult throws E
uses alloc, mem:
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(16), try fail(flag))

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "make_result")
	if countInstrKind(fn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_result alloc_bytes count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRAllocBytes),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRDropOwned) != 1 ||
		countInstrKind(fn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"partial enum payload try failure must drop/release initialized owned payload: %#v",
			fn.Instrs,
		)
	}
	assertOwnedReleaseBeforeFirstReturn(t, fn)
}

func TestLowerOwnedAllocBytesDropsPartialInlineAggregateThrowBeforeTryPropagation(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct FailableBox:
    raw: ptr
    code: Int

func fail_code(flag: Bool) -> Int throws FailableBox:
    if flag:
        throw FailableBox(raw: 0, code: 1)
    return 7

func fail(flag: Bool) -> Int throws FailableBox
uses alloc, mem:
    unsafe:
        throw FailableBox(raw: core.__alloc_bytes_internal(16), code: try fail_code(flag))

func main() -> Int
uses alloc, mem:
    return catch fail(true):
    case _:
        9
`)
	failFn := findIRFunc(t, prog, "fail")
	if countInstrKind(failFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"fail alloc_bytes count = %d, want 1: %#v",
			countInstrKind(failFn, ir.IRAllocBytes),
			failFn.Instrs,
		)
	}
	if countInstrKind(failFn, ir.IRDropOwned) != 1 ||
		countInstrKind(failFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"partial aggregate throw try failure must drop/release initialized owned field: %#v",
			failFn.Instrs,
		)
	}
	assertOwnedReleaseBeforeFirstReturn(t, failFn)
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "fail") != 1 {
		t.Fatalf("main must call fail once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caught partial aggregate throw must be dropped in catch path: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsNestedPartialInlineAggregateThrowBeforeTryPropagation(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr
    code: Int

struct Holder:
    head: Int
    box: PtrBox

func fail_box(flag: Bool) -> Int throws Holder:
    if flag:
        throw Holder(head: 0, box: PtrBox(raw: 0, code: 1))
    return 7

func fail(flag: Bool) -> Int throws Holder
uses alloc, mem:
    unsafe:
        throw Holder(head: 1, box: PtrBox(raw: core.__alloc_bytes_internal(16), code: try fail_box(flag)))

func main() -> Int
uses alloc, mem:
    return catch fail(true):
    case _:
        9
`)
	failFn := findIRFunc(t, prog, "fail")
	if countInstrKind(failFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"fail alloc_bytes count = %d, want 1: %#v",
			countInstrKind(failFn, ir.IRAllocBytes),
			failFn.Instrs,
		)
	}
	if countInstrKind(failFn, ir.IRDropOwned) != 1 ||
		countInstrKind(failFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"nested partial aggregate throw try failure must drop/release initialized owned field: %#v",
			failFn.Instrs,
		)
	}
	assertOwnedReleaseBeforeFirstReturn(t, failFn)
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "fail") != 1 {
		t.Fatalf("main must call fail once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caught nested partial aggregate throw must be dropped in catch path: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesSuppressesDropAfterLocalMoveReturn(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
func ret() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        let q: ptr = p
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
			"moved returned owned pointer must not be dropped in callee: %#v",
			fn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsMovedFromLocalReturn(t *testing.T) {
	src := `
func ret() -> ptr
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        let q: ptr = p
        return p

func main() -> Int:
    return 0
`
	err := lowerOwnedAllocDropProgramError(t, src)
	if err == nil {
		prog := lowerOwnedAllocDropProgram(t, src)
		retFn := findIRFunc(t, prog, "ret")
		t.Fatalf(
			"LowerWithOptions error = <nil>, want use after move; ret IR: %#v",
			retFn.Instrs,
		)
	}
	if !strings.Contains(err.Error(), "use after move") {
		t.Fatalf("LowerWithOptions error = %v, want use after move", err)
	}
}

func TestLowerOwnedAllocBytesRejectsAggregateUseAfterFieldMove(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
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
        return box

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "use after move") {
		t.Fatalf("LowerWithOptions error = %v, want use after move", err)
	}
}

func TestLowerOwnedAllocBytesRejectsMultiOwnedAggregateReturn(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PairBox:
    left: ptr
    right: ptr

func make_pair() -> PairBox
uses alloc, mem:
    var pair: PairBox = PairBox(left: 0, right: 0)
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        pair.left = left
        pair.right = right
    return pair

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "multiple owned return slots") {
		t.Fatalf(
			"LowerWithOptions error = %v, want multiple owned return slots diagnostic",
			err,
		)
	}
}

func TestLowerOwnedAllocBytesRejectsOwnedAggregateIndexStore(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PtrBox:
    raw: ptr

func store_index(seed: [2]PtrBox) -> Int
uses alloc, mem:
    var boxes: [2]PtrBox = seed
    unsafe:
        var box: PtrBox = PtrBox(raw: 0)
        let p: ptr = core.__alloc_bytes_internal(16)
        box.raw = p
        boxes[0] = box
    return 0

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "index store") {
		t.Fatalf("LowerWithOptions error = %v, want index store diagnostic", err)
	}
}

func TestLowerOwnedAllocBytesRejectsCaughtOwnedPayloadIndexStore(t *testing.T) {
	err := lowerOwnedAllocDropProgramError(t, `
struct PtrBox:
    raw: ptr

enum PtrError:
    case owned(ptr)

func fail() -> PtrBox throws PtrError
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        throw PtrError.owned(p)

func store_index(seed: [2]PtrBox) -> Int
uses alloc, mem:
    var boxes: [2]PtrBox = seed
    unsafe:
        boxes[0] = catch fail():
        case PtrError.owned(p):
            PtrBox(raw: p)
    return 0

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "index store") {
		t.Fatalf("LowerWithOptions error = %v, want index store diagnostic", err)
	}
}

func TestLowerOwnedAllocBytesDropsInlineOwnedAggregateReturnInCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return PtrBox(raw: p)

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
			"inline owned aggregate return must not drop in callee: %#v",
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
			"caller-owned inline aggregate return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsInlineDirectAllocAggregateReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_box() -> PtrBox
uses alloc, mem:
    unsafe:
        return PtrBox(raw: core.__alloc_bytes_internal(16))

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
			"inline direct allocation aggregate return must not drop in callee: %#v",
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
			"caller-owned inline direct allocation aggregate return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsInlineOwnedReturnCallAggregateReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func make_raw() -> ptr
uses alloc, mem:
    unsafe:
        return core.__alloc_bytes_internal(16)

func make_box() -> PtrBox
uses alloc, mem:
    return PtrBox(raw: make_raw())

func main() -> Int
uses alloc, mem:
    unsafe:
        let box: PtrBox = make_box()
    return 0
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
	makeBoxFn := findIRFunc(t, prog, "make_box")
	if countCallsNamed(makeBoxFn.Instrs, "make_raw") != 1 {
		t.Fatalf("make_box must call make_raw once: %#v", makeBoxFn.Instrs)
	}
	if countInstrKind(makeBoxFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeBoxFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"inline owned-return call aggregate return must not drop in wrapper: %#v",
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
			"caller-owned inline owned-return call aggregate return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsNestedInlineOwnedAggregateReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

func make_holder() -> Holder
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return Holder(head: 1, box: PtrBox(tag: 2, raw: p))

func main() -> Int
uses alloc, mem:
    unsafe:
        let holder: Holder = make_holder()
    return 0
`)
	makeHolderFn := findIRFunc(t, prog, "make_holder")
	if countInstrKind(makeHolderFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_holder alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeHolderFn, ir.IRAllocBytes),
			makeHolderFn.Instrs,
		)
	}
	if countInstrKind(makeHolderFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeHolderFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"nested inline owned aggregate return must not drop in callee: %#v",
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
			"caller-owned nested inline aggregate return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsNestedInlineDirectAllocAggregateReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    tag: Int
    raw: ptr

struct Holder:
    head: Int
    box: PtrBox

func make_holder() -> Holder
uses alloc, mem:
    unsafe:
        return Holder(head: 1, box: PtrBox(tag: 2, raw: core.__alloc_bytes_internal(16)))

func main() -> Int
uses alloc, mem:
    unsafe:
        let holder: Holder = make_holder()
    return 0
`)
	makeHolderFn := findIRFunc(t, prog, "make_holder")
	if countInstrKind(makeHolderFn, ir.IRAllocBytes) != 1 {
		t.Fatalf(
			"make_holder alloc_bytes count = %d, want 1: %#v",
			countInstrKind(makeHolderFn, ir.IRAllocBytes),
			makeHolderFn.Instrs,
		)
	}
	if countInstrKind(makeHolderFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeHolderFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"nested inline direct allocation aggregate return must not drop in callee: %#v",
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
			"caller-owned nested inline direct allocation aggregate return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsNestedInlineOwnedReturnCallAggregateReturnInCaller(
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

func make_holder() -> Holder
uses alloc, mem:
    return Holder(head: 1, box: PtrBox(tag: 2, raw: make_raw()))

func main() -> Int
uses alloc, mem:
    unsafe:
        let holder: Holder = make_holder()
    return 0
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
	makeHolderFn := findIRFunc(t, prog, "make_holder")
	if countCallsNamed(makeHolderFn.Instrs, "make_raw") != 1 {
		t.Fatalf("make_holder must call make_raw once: %#v", makeHolderFn.Instrs)
	}
	if countInstrKind(makeHolderFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeHolderFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf(
			"nested inline owned-return call aggregate return must not drop in wrapper: %#v",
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
			"caller-owned nested inline owned-return call aggregate return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsInlineOwnedAggregateThrowInCatch(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
struct PtrBox:
    raw: ptr

func fail() -> Int throws PtrBox
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        throw PtrBox(raw: p)

func main() -> Int
uses alloc, mem:
    return catch fail():
    case _:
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
		t.Fatalf(
			"inline owned aggregate throw must not drop in callee: %#v",
			failFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "fail") != 1 {
		t.Fatalf("main must call fail once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caught inline owned aggregate throw must be dropped in catch path: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsReturnedEnumOwnedPayloadInCaller(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case owned(ptr)

func make_result() -> PtrResult
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return PtrResult.owned(p)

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
			"enum owned payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countCallsNamed(mainFn.Instrs, "make_result") != 1 {
		t.Fatalf("main must call make_result once: %#v", mainFn.Instrs)
	}
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsInlineAllocEnumOwnedPayloadReturnInCaller(
	t *testing.T,
) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case owned(ptr)

func make_result() -> PtrResult
uses alloc, mem:
    unsafe:
        return PtrResult.owned(core.__alloc_bytes_internal(16))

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
			"inline enum owned payload return must not drop in callee: %#v",
			makeFn.Instrs,
		)
	}
	mainFn := findIRFunc(t, prog, "main")
	if countInstrKind(mainFn, ir.IRDropOwned) != 1 ||
		countInstrKind(mainFn, ir.IRReleaseAllocation) != 1 {
		t.Fatalf(
			"caller-owned inline enum payload return must be dropped in caller: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerOwnedAllocBytesDropsLocalEnumOwnedPayload(t *testing.T) {
	prog := lowerOwnedAllocDropProgram(t, `
enum PtrResult:
    case owned(ptr)

func main() -> Int
uses alloc, mem:
    unsafe:
        let result: PtrResult = PtrResult.owned(core.__alloc_bytes_internal(16))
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
			"local enum owned payload must be dropped in owner scope: %#v",
			mainFn.Instrs,
		)
	}
}
