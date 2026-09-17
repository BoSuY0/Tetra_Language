package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkMemoryRawSource(t *testing.T, source string) (*CheckedProgram, error) {
	t.Helper()
	program, err := frontend.Parse([]byte(source))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return Check(program)
}

func TestMemoryRawV1PreludeShapes(t *testing.T) {
	types := baseTypes()
	cases := []struct {
		name          string
		kind          string
		slots         int
		physicalSlots int
		opaque        bool
	}{
		{memoryRawLayoutType, memoryRawKindLayout, 2, 2, false},
		{memoryRawAllocatorType, memoryRawKindAllocator, 2, 2, true},
		{memoryRawAllocationType, memoryRawKindAllocation, 5, 5, true},
		{memoryRawAllocateErrorType, memoryRawKindAllocError, 2, 0, false},
		{memoryRawFreeErrorType, memoryRawKindFreeError, 1, 0, false},
		{memoryRawFreeResultType, memoryRawKindFreeResult, 7, 6, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info := types[tc.name]
			if info == nil || info.MemoryRawKind != tc.kind || info.SlotCount != tc.slots ||
				info.MemoryRawPhysicalSlots != tc.physicalSlots {
				t.Fatalf("wrong frozen raw type metadata: %+v", info)
			}
			actualOpaque := info.RuntimeOwned && !info.UserConstructible && !info.UserAssignable
			if tc.name == memoryRawFreeResultType {
				actualOpaque = isMemoryRawOpaqueOrContaining(tc.name, types)
			}
			if tc.opaque != actualOpaque {
				t.Fatalf("wrong opacity metadata: %+v", info)
			}
		})
	}
	if info := types[memoryRawFreeResultType]; info.ActorSendable {
		t.Fatal("raw.FreeResult must not be SendableV1")
	}
}

func TestMemoryRawV1BuiltinContracts(t *testing.T) {
	sigs, err := builtinFuncSigs(baseTypes())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		params      []string
		ownership   []string
		result      string
		throws      string
		effects     []string
		needsUnsafe bool
		resultSlots int
	}{
		{
			memoryRawAllocatorIntrinsic,
			[]string{"cap.mem"},
			nil,
			memoryRawAllocatorType,
			"",
			[]string{"mem"},
			true,
			2,
		},
		{
			memoryRawAllocateIntrinsic,
			[]string{memoryRawLayoutType, memoryRawAllocatorType, "cap.mem"},
			[]string{"", "borrow", ""},
			memoryRawAllocationType,
			memoryRawAllocateErrorType,
			[]string{"mem"},
			true,
			5,
		},
		{
			memoryRawBorrowIntrinsic,
			[]string{memoryRawAllocationType},
			[]string{"borrow"},
			"ptr",
			"",
			nil,
			true,
			1,
		},
		{
			memoryRawFreeIntrinsic,
			[]string{memoryRawAllocationType, "cap.mem"},
			[]string{"consume", ""},
			memoryRawFreeResultType,
			"",
			[]string{"mem"},
			true,
			7,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sig, ok := sigs[tc.name]
			if !ok {
				t.Fatalf("missing frozen intrinsic")
			}
			if strings.Join(sig.ParamTypes, ",") != strings.Join(tc.params, ",") ||
				strings.Join(sig.ParamOwnership, ",") != strings.Join(tc.ownership, ",") ||
				sig.ReturnType != tc.result || sig.ThrowsType != tc.throws ||
				strings.Join(sig.Effects, ",") != strings.Join(tc.effects, ",") ||
				sig.ReturnSlots != tc.resultSlots {
				t.Fatalf("wrong frozen intrinsic contract: %+v", sig)
			}
			if builtinNeedsUnsafe(tc.name, nil) != tc.needsUnsafe {
				t.Fatalf("unsafe requirement mismatch for %s", tc.name)
			}
		})
	}
	if got := sigs[memoryRawFreeIntrinsic].ReturnResourceSummary; len(got) != 1 {
		t.Fatalf("free_raw must expose only rejected allocation provenance: %#v", got)
	}
}

func TestMemoryRawV1AllocateBorrowDrop(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
func inspect(value: borrow ptr) -> Int:
    return 0

func worker() -> Int throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let address: ptr = core.borrow_raw(allocation)
        let current: ptr = address
        let seen: Int = inspect(current)
        drop(allocation)
        drop(allocator)
    return 0

func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestMemoryRawV1RejectsFreeRejectionOwnerEscape(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
func worker() -> raw.FreeResult throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        drop(allocator)
        return result

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "cannot escape or transfer") {
		t.Fatalf("rejected owner escaped its call frame: %v", err)
	}
}

func TestMemoryRawV1RejectsWrappedFreeRejectionOwnerEscape(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
struct ResultBox:
    result: raw.FreeResult

func worker() -> ResultBox throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        let boxed: ResultBox = ResultBox{result: result}
        drop(allocator)
        return boxed

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "cannot escape or transfer") {
		t.Fatalf("wrapped rejected owner escaped its call frame: %v", err)
	}
}

func TestMemoryRawV1RejectsFreeRejectionOwnerTransfer(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
struct ResultBox:
    result: raw.FreeResult

func consume_box(value: ResultBox) -> Int:
    return 0

func worker() -> Int throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        let boxed: ResultBox = ResultBox{result: result}
        let ignored: Int = consume_box(boxed)
        drop(allocator)
        return ignored

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "cannot escape or transfer") {
		t.Fatalf("wrapped rejected owner transferred from its call frame: %v", err)
	}
}

func TestMemoryRawV1AcceptsInvalidLiteralForCaughtRuntimeError(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
func attempt(allocator: borrow raw.Allocator, mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocation: raw.Allocation = try core.allocate_raw(`+
		`raw.Layout{bytes: 0, alignment: 3}, allocator, mem)
        drop(allocation)
    return 0

func worker() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let result: Int = catch attempt(allocator, mem):
        case raw.AllocateError.invalid_layout:
            1
        case raw.AllocateError.resource_exhausted:
            2
        case raw.AllocateError.os_error(code):
            code
        drop(allocator)
        return result

func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatalf("invalid layout must remain observable through catch: %v", err)
	}
}

func TestMemoryRawV1MovesThroughLocalFunction(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
func allocator_identity(value: raw.Allocator) -> raw.Allocator:
    return value
func identity(value: consume raw.Allocation) -> raw.Allocation:
    return value
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestMemoryRawV1FreedResultValue(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
func result() -> raw.FreeResult:
    return raw.FreeResult.freed
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestMemoryRawV1RejectsUnsafeAndForgery(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "unsafe boundary",
			src: `
func main() -> Int uses capability, mem:
    let mem: cap.mem = core.cap_mem()
    let allocator: raw.Allocator = core.memrt_allocator(mem)
    return 0
`,
			want: "unsafe block",
		},
		{
			name: "opaque construction",
			src: `
func main() -> Int:
    let allocator: raw.Allocator = raw.Allocator{}
    return 0
`,
			want: "opaque raw memory type",
		},
		{
			name: "opaque comparison",
			src: `
func main() -> Int:
    let left: raw.Allocator = raw.Allocator{}
    let right: raw.Allocator = raw.Allocator{}
    let equal: Bool = left == right
    return 0
`,
			want: "opaque raw memory type",
		},
		{
			name: "forged rejection",
			src: `
func worker() -> Int throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let result: raw.FreeResult = raw.FreeResult.rejected(` +
				`allocation, raw.FreeError.capability_denied)
        drop(allocator)
    return 0
func main() -> Int:
    return 0
`,
			want: "can only be produced by 'core.free_raw'",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkMemoryRawSource(t, tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}

func TestMemoryRawV1RejectsPointerEscape(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
func leak() -> ptr throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let address: ptr = core.borrow_raw(allocation)
        drop(allocation)
        drop(allocator)
        return address
func main() -> Int:
    return 0
`)
	if err == nil ||
		(!strings.Contains(err.Error(), "borrow") &&
			!strings.Contains(err.Error(), "region") &&
			!strings.Contains(err.Error(), "dropped")) {
		t.Fatalf("raw pointer escaped its allocation: %v", err)
	}
}

func TestMemoryRawV1RejectsBorrowAfterOwnerConsumption(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "drop",
			src: `
func inspect(value: borrow ptr) -> Int:
    return 0

func worker() -> Int throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let address: ptr = core.borrow_raw(allocation)
        let alias: ptr = address
        drop(allocation)
        let after: Int = inspect(alias)
        drop(allocator)
        return 0
func main() -> Int:
    return 0
`,
		},
		{
			name: "free",
			src: `
func inspect(value: borrow ptr) -> Int:
    return 0

func worker() -> Int throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let address: ptr = core.borrow_raw(allocation)
        let alias: ptr = address
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        let after: Int = inspect(alias)
        drop(allocator)
        return 0
func main() -> Int:
    return 0
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkMemoryRawSource(t, tc.src)
			if err == nil ||
				(!strings.Contains(err.Error(), "consumed") &&
					!strings.Contains(err.Error(), "finalized") &&
					!strings.Contains(err.Error(), "dropped")) {
				t.Fatalf("borrowed pointer remained usable after owner consumption: %v", err)
			}
		})
	}
}

func TestMemoryRawV1RejectsAsyncOpaqueStorage(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
async func bad(value: borrow raw.Allocator) -> Int:
    return 0
func main() -> Int:
    return 0
`)
	if err == nil ||
		!strings.Contains(err.Error(), "async function cannot carry opaque raw memory type") {
		t.Fatalf("opaque raw allocator crossed async boundary: %v", err)
	}
}

func TestMemoryRawV1RejectsOpaqueClosureCapture(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
func touch(value: borrow raw.Allocator) -> Int:
    return 0
func main() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let callback: fn() -> Int = fn() -> Int:
            return touch(allocator)
        drop(allocator)
    return callback()
`)
	if err == nil ||
		(!strings.Contains(err.Error(), "capture") &&
			!strings.Contains(err.Error(), "raw")) {
		t.Fatalf("opaque raw allocator crossed closure boundary: %v", err)
	}
}

func TestMemoryRawV1RejectsExportedOpaqueValue(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
@export("raw_allocator")
func ffi(value: raw.Allocator) -> Int:
    return 0
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "cannot expose opaque raw memory type") {
		t.Fatalf("opaque raw allocator crossed export boundary: %v", err)
	}
}

func TestMemoryRawV1RejectsExportedMemoryEffect(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
@export("ffi_mem")
func ffi(value: Int) -> Int
uses mem:
    return value
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "cannot use effect 'mem'") {
		t.Fatalf("ordinary FFI export used mem effect: %v", err)
	}
}

func TestMemoryRawV1AllowsSurfaceWebExportMemoryEffect(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
@export("tetra_surface_web_step")
func web_step() -> Int
uses mem:
    return 0
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatalf("Surface web host entry point rejected mem effect: %v", err)
	}
}

func TestMemoryRawV1PublicMemoryEffectRemainsValid(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
pub func ordinary(value: Int) -> Int
uses mem:
    return value
func main() -> Int uses mem:
    return ordinary(1)
`)
	if err != nil {
		t.Fatalf("Public function with mem effect must remain valid: %v", err)
	}
}

func TestMemoryRawV1RejectsOpaqueComparison(t *testing.T) {
	_, err := checkMemoryRawSource(t, `
func same(left: borrow raw.Allocator, right: borrow raw.Allocator) -> Bool:
    return left == right
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "cannot compare") {
		t.Fatalf("opaque raw allocator became comparable: %v", err)
	}
}

func TestMemoryRawV1ReservesPreludeNames(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Layout:
    bytes: Int
`))
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{
		Files: []*frontend.FileAST{{Module: "raw", Structs: program.Structs}},
	}
	if err := validateMemoryRawPreludeDeclarationsV1(world); err == nil ||
		!strings.Contains(err.Error(), "MEMORY_RAW_V1") {
		t.Fatalf("raw prelude redeclaration was accepted: %v", err)
	}
}
