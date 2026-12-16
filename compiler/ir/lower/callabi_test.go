package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/ir/model"
)

func TestCallABIV3LoweringInjectsAuthenticatedBindingBeforeSourceValues(t *testing.T) {
	checked := checkCallableProgram(t, `
func callee(value: Int) -> Int
uses mem:
    return value

func caller(value: Int) -> Int
uses mem:
    return callee(value)

func main() -> Int
uses mem:
    return caller(7)
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("Lower CallABI v3: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	callee := findIRFuncByName(t, prog.Funcs, "callee")
	if !callee.RequiresMemDomain || callee.ParamSlots != 3 ||
		callee.MemoryDomainLocal != 0 || callee.AllocatorAuthorityLocal != 1 ||
		callee.CallABIDigest == "" || callee.LogicalCallABIDigest == "" ||
		callee.CallABIDigest == callee.LogicalCallABIDigest {
		t.Fatalf("callee CallABI v3 metadata = %#v", callee)
	}

	caller := findIRFuncByName(t, prog.Funcs, "caller")
	callIndex := -1
	for index, instr := range caller.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "callee" {
			callIndex = index
			if !instr.RequiresMemDomain || instr.ArgSlots != callee.ParamSlots ||
				instr.CallABIDigest != callee.CallABIDigest ||
				instr.LogicalCallABIDigest != callee.LogicalCallABIDigest ||
				instr.MemoryDomainLocal != caller.MemoryDomainLocal ||
				instr.AllocatorAuthorityLocal != caller.AllocatorAuthorityLocal {
				t.Fatalf("call identity = %#v, callee = %#v", instr, callee)
			}
		}
	}
	if callIndex < 3 {
		t.Fatalf("missing CallABI v3 call sequence: %#v", caller.Instrs)
	}
	wantLocals := []int{caller.MemoryDomainLocal, caller.AllocatorAuthorityLocal}
	for offset, want := range wantLocals {
		instr := caller.Instrs[callIndex-3+offset]
		if instr.Kind != ir.IRLoadLocal || instr.Local != want {
			t.Fatalf("call operand %d = %#v, want load local %d", offset, instr, want)
		}
	}
	if source := caller.Instrs[callIndex-1]; source.Kind != ir.IRLoadLocal ||
		source.Local == caller.MemoryDomainLocal ||
		source.Local == caller.AllocatorAuthorityLocal {
		t.Fatalf("source operand = %#v, want non-binding source scratch", source)
	} else if callIndex+2 >= len(caller.Instrs) ||
		caller.Instrs[callIndex+1].Kind != ir.IRConstI32 ||
		caller.Instrs[callIndex+1].Imm != 0 ||
		caller.Instrs[callIndex+2].Kind != ir.IRStoreLocal ||
		caller.Instrs[callIndex+2].Local != source.Local {
		t.Fatalf(
			"source scratch %d is not cleared after call: %#v",
			source.Local,
			caller.Instrs[callIndex:],
		)
	}

	tampered := *prog
	tampered.Funcs = append([]ir.IRFunc(nil), prog.Funcs...)
	for index := range tampered.Funcs {
		if tampered.Funcs[index].Name != "caller" {
			continue
		}
		tampered.Funcs[index].Instrs = append(
			[]ir.IRInstr(nil),
			tampered.Funcs[index].Instrs...,
		)
		for call := range tampered.Funcs[index].Instrs {
			if tampered.Funcs[index].Instrs[call].Kind == ir.IRCall &&
				tampered.Funcs[index].Instrs[call].Name == "callee" {
				tampered.Funcs[index].Instrs[call].MemoryDomainLocal =
					tampered.Funcs[index].AllocatorAuthorityLocal
			}
		}
	}
	if err := VerifyProgram(&tampered); err == nil ||
		!strings.Contains(err.Error(), "authenticated Memory CallABI v3 binding") {
		t.Fatalf("swapped/substituted binding verifier error = %v", err)
	}
}

func TestCallABIV3WideRecordLoadsSkipStaging(t *testing.T) {
	checked := checkCallableProgram(t, `
struct Frame:
    a: Int
    b: Int
    c: Int
    d: Int
    e: Int

func read(frame: Frame, flag: Bool) -> Int
uses mem:
    if flag:
        return frame.a
    return frame.e

func forward(frame: Frame, flag: Bool) -> Int
uses mem:
    return read(frame, flag)

func branch(frame: Frame, flag: Bool) -> Int
uses mem:
    return read(frame, flag || frame.b == 5)

func main() -> Int
uses mem:
    let row = Frame(a: 1, b: 5, c: 6, d: 7, e: 9)
    return forward(row, false) + branch(row, false) - 10
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"forward", "branch"} {
		fn := findIRFuncByName(t, prog.Funcs, name)
		at := -1
		for i, op := range fn.Instrs {
			if op.Kind == ir.IRCall && op.Name == "read" {
				at = i
				break
			}
		}
		if at < 8 || fn.Instrs[at].ArgSlots != 8 || !fn.Instrs[at].RequiresMemDomain {
			t.Fatalf("%s lost the two hidden words or the six source words", name)
		}
		for i := 0; i < 8; i++ {
			op := fn.Instrs[at-8+i]
			if op.Kind != ir.IRLoadLocal {
				t.Fatalf("%s call word %d is not a local load", name, i)
			}
			if i < 2 || name == "forward" {
				if op.Local != i {
					t.Fatalf("%s word %d loaded local %d", name, i, op.Local)
				}
			} else if op.Local < fn.ParamSlots {
				t.Fatalf("%s did not stage argument word %d across a branch", name, i)
			}
		}
		if name == "forward" && fn.LocalSlots != fn.ParamSlots {
			t.Fatalf("forward allocated %d extra slots", fn.LocalSlots-fn.ParamSlots)
		}
	}
}

func TestCallABIV3TransportsBorrowedRawPointerBoundsAcrossDirectCall(t *testing.T) {
	checked := checkCallableProgram(t, `
func score_cell(base: borrow ptr, memory_cap: cap.mem) -> Int
uses mem:
    unsafe:
        let cell: ptr = core.ptr_add(base, 4, memory_cap)
        return core.load_i32(cell, memory_cap)
    return 0

func probe() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let memory_cap = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(memory_cap)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 8, alignment: 16),
            allocator,
            memory_cap
        )
        let base: ptr = core.borrow_raw(allocation)
        return score_cell(base, memory_cap)
    return 0

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI:    true,
	})
	if err != nil {
		t.Fatalf("Lower raw-bounds CallABI v3: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram raw-bounds CallABI v3: %v", err)
	}

	score := findIRFuncByName(t, prog.Funcs, "score_cell")
	if score.SourceValueBaseLocal != 4 || score.ParamSlots != 6 {
		t.Fatalf("raw-bounds callee layout = %#v", score)
	}
	foundRawAccess := false
	for _, instr := range score.Instrs {
		if instr.Kind != ir.IRPtrAdd && instr.Kind != ir.IRMemReadI32Offset {
			continue
		}
		if !instr.HasMemoryRawBounds || instr.MemoryRawBaseLocal != 2 ||
			instr.MemoryRawUsableLocal != 3 {
			t.Fatalf("callee raw access bounds = %#v", instr)
		}
		foundRawAccess = true
	}
	if !foundRawAccess {
		t.Fatalf("callee has no exact raw access: %#v", score.Instrs)
	}

	probe := findIRFuncByName(t, prog.Funcs, "probe")
	for index, instr := range probe.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != "score_cell" {
			continue
		}
		if instr.ArgSlots != score.ParamSlots || index < 6 {
			t.Fatalf("raw-bounds direct call = %#v", instr)
		}
		wantPrefix := []int{
			probe.MemoryDomainLocal,
			probe.AllocatorAuthorityLocal,
		}
		for offset, want := range wantPrefix {
			operand := probe.Instrs[index-6+offset]
			if operand.Kind != ir.IRLoadLocal || operand.Local != want {
				t.Fatalf(
					"raw-bounds call prefix[%d] = %#v, want local %d",
					offset,
					operand,
					want,
				)
			}
		}
		for offset := 2; offset < 6; offset++ {
			if probe.Instrs[index-6+offset].Kind != ir.IRLoadLocal {
				t.Fatalf(
					"raw-bounds call operand[%d] = %#v",
					offset,
					probe.Instrs[index-6+offset],
				)
			}
		}
		return
	}
	t.Fatalf("probe has no score_cell call: %#v", probe.Instrs)
}

func TestCallABIV3TransportsBorrowedStructPointerBounds(t *testing.T) {
	checked := checkCallableProgram(t, `
struct PtrBox:
    raw: ptr

func score_box(box: borrow PtrBox, offset: Int) -> Int
uses capability, mem:
    unsafe:
        let memory_cap = core.cap_mem()
        let cell: ptr = core.ptr_add(box.raw, offset, memory_cap)
        return core.load_i32(cell, memory_cap)
    return 0

func probe() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let memory_cap = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(memory_cap)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 8, alignment: 16),
            allocator,
            memory_cap
        )
        let base: ptr = core.borrow_raw(allocation)
        return score_box(PtrBox(raw: base), 4)
    return 0

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI:    true,
	})
	if err != nil {
		t.Fatalf("Lower aggregate raw-bounds CallABI v3: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram aggregate raw-bounds CallABI v3: %v", err)
	}

	score := findIRFuncByName(t, prog.Funcs, "score_box")
	if score.SourceValueBaseLocal != 4 || score.ParamSlots != 6 {
		t.Fatalf("aggregate raw-bounds callee layout = %#v", score)
	}
	foundRawAccess := false
	for _, instr := range score.Instrs {
		if instr.Kind != ir.IRPtrAdd && instr.Kind != ir.IRMemReadI32Offset {
			continue
		}
		if !instr.HasMemoryRawBounds || instr.MemoryRawBaseLocal != 2 ||
			instr.MemoryRawUsableLocal != 3 {
			t.Fatalf("aggregate callee raw access bounds = %#v", instr)
		}
		foundRawAccess = true
	}
	if !foundRawAccess {
		t.Fatalf("aggregate callee has no exact raw access: %#v", score.Instrs)
	}
}

func TestCallABIV3SRetKeepsBackendBufferBeforeHiddenBinding(t *testing.T) {
	checked := checkCallableProgram(t, `
struct Eleven:
    a: Int
    b: Int
    c: Int
    d: Int
    e: Int
    f: Int
    g: Int
    h: Int
    i: Int
    j: Int
    k: Int

func large(value: Int) -> Eleven
uses mem:
    return Eleven(a: value, b: 2, c: 3, d: 4, e: 5, f: 6, g: 7, h: 8, i: 9, j: 10, k: 11)

func main() -> Int
uses mem:
    let result: Eleven = large(1)
    return result.k
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("Lower sret CallABI v3: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	large := findIRFuncByName(t, prog.Funcs, "large")
	if large.ParamSlots != 3 || large.ReturnSlots != 11 ||
		large.MemoryDomainLocal != 0 || large.AllocatorAuthorityLocal != 1 {
		t.Fatalf("sret callee normalized IR layout = %#v", large)
	}
	main := findIRFuncByName(t, prog.Funcs, "main")
	for index, instr := range main.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != "large" {
			continue
		}
		if instr.ArgSlots != large.ParamSlots || instr.RetSlots != large.ReturnSlots ||
			!instr.RequiresMemDomain || instr.MemoryDomainLocal != 0 ||
			instr.AllocatorAuthorityLocal != 1 {
			t.Fatalf("sret call normalized IR layout = %#v", instr)
		}
		if index < 3 || main.Instrs[index-3].Kind != ir.IRLoadLocal ||
			main.Instrs[index-3].Local != 0 ||
			main.Instrs[index-2].Kind != ir.IRLoadLocal ||
			main.Instrs[index-2].Local != 1 {
			t.Fatalf("sret call hidden binding order = %#v", main.Instrs)
		}
		return
	}
	t.Fatalf("main has no sret CallABI v3 call: %#v", main.Instrs)
}

func TestCallABIV3LoweringRejectsTargetWithoutPhysicalAdapter(t *testing.T) {
	checked := checkCallableProgram(t, `
func main() -> Int
uses mem:
    return 0
`)
	_, err := lowerTestProgramWithOptions(checked, Options{Target: "wasm32-wasi"})
	if err == nil || !strings.Contains(err.Error(), "no physical adapter") {
		t.Fatalf("unsupported target error = %v", err)
	}
}

func TestCallABIV3KnownIndirectCallableUsesCallerBindingNotCapturedState(t *testing.T) {
	checked := checkCallableProgram(t, `
func identity(value: Int) -> Int
uses mem:
    return value

func apply(value: Int, callback: fn(Int) -> Int uses mem) -> Int
uses mem:
    return callback(value)

func main() -> Int
uses mem:
    return apply(9, identity)
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("Lower indirect CallABI v3: %v", err)
	}
	apply := findIRFuncByName(t, prog.Funcs, "apply")
	identity := findIRFuncByName(t, prog.Funcs, "identity")
	for _, instr := range apply.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != "identity" {
			continue
		}
		if !instr.RequiresMemDomain ||
			instr.MemoryDomainLocal != apply.MemoryDomainLocal ||
			instr.AllocatorAuthorityLocal != apply.AllocatorAuthorityLocal ||
			instr.CallABIDigest != identity.CallABIDigest ||
			instr.LogicalCallABIDigest != identity.LogicalCallABIDigest {
			t.Fatalf("indirect callable CallABI v3 identity = %#v", instr)
		}
		return
	}
	t.Fatalf("apply lacks authenticated identity call: %#v", apply.Instrs)
}

func TestCallABIV3IntrinsicLoweringDoesNotLeakHiddenBindingSlots(t *testing.T) {
	checked := checkCallableProgram(t, `
func main() -> Int
uses alloc, mem:
    let values: []i32 = core.make_i32(9)
    if values.len != 9:
        return 1
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("Lower intrinsic in Memory CallABI v3 function: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("intrinsic leaked hidden Memory CallABI v3 slots: %v", err)
	}
}

func TestCallABIV3OwnedInlineReturnUsesCanonicalTransferToken(t *testing.T) {
	checked := checkCallableProgram(t, `
func owned(xs: borrow []u8) -> []u8
uses alloc, mem:
    return xs.copy()

func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(2)
    let copied: []u8 = owned(xs)
    return copied.len
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI:    true,
	})
	if err != nil {
		t.Fatalf("Lower owned CallABI v3 return: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	owned := findIRFuncByName(t, prog.Funcs, "owned")
	for index, instr := range owned.Instrs {
		if instr.Kind != ir.IRReturn {
			continue
		}
		if !instr.HasOwnerToken || index == 0 ||
			owned.Instrs[index-1].Kind != ir.IRLoadLocal ||
			owned.Instrs[index-1].Local != instr.OwnerTokenLocal {
			t.Fatalf("owned return token transport = %#v", owned.Instrs)
		}
		return
	}
	t.Fatalf("owned function has no return: %#v", owned.Instrs)
}

func TestCallABIV3MemoryThrowExpandsAndNormalizesStatusLastResult(t *testing.T) {
	checked := checkCallableProgram(t, `
enum Failure:
    case failed

func might_fail(flag: Bool) -> Int throws Failure
uses mem:
    if flag:
        throw Failure.failed
    return 7

func relay(flag: Bool) -> Int throws Failure
uses mem:
    return try might_fail(flag)

func main() -> Int
uses mem:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("Lower throwing CallABI v3: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	mightFail := findIRFuncByName(t, prog.Funcs, "might_fail")
	relay := findIRFuncByName(t, prog.Funcs, "relay")
	if mightFail.ReturnSlots != 3 || relay.ReturnSlots != 3 {
		t.Fatalf(
			"throwing physical return slots = %d/%d, want 3/3",
			mightFail.ReturnSlots,
			relay.ReturnSlots,
		)
	}
	for _, instr := range relay.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "might_fail" {
			if instr.RetSlots != 3 || !instr.RequiresMemDomain {
				t.Fatalf("throwing CallABI v3 call = %#v", instr)
			}
			return
		}
	}
	t.Fatalf("relay has no throwing physical call: %#v", relay.Instrs)
}
