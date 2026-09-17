package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLowerInheritedMemoryCallABIV3ForwardsBindingBeforeSourceValues(
	t *testing.T,
) {
	checked := checkCallableProgram(t, `
func child(value: Int) -> Int uses mem:
    let copied: Int = value
    return copied

func pure(value: Int) -> Int:
    return value

func parent(value: Int) -> Int uses mem:
    return child(value)

func main() -> Int uses mem:
    return parent(7)
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		InheritedMemoryCallABIV3: true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}

	child := findIRFuncByName(t, prog.Funcs, "child")
	if child.ParamSlots != 3 || !child.RequiresCallABIDigest ||
		child.CallABIDigest == "" {
		t.Fatalf("child CallABI v3 layout = %#v", child)
	}
	if child.LocalSlots < 4 || !hasLoadLocal(child.Instrs, 2) ||
		!hasLoadLocal(child.Instrs, 3) || !hasStoreLocal(child.Instrs, 3) {
		t.Fatalf(
			"child source locals were not shifted after inherited binding: %#v",
			child.Instrs,
		)
	}

	pure := findIRFuncByName(t, prog.Funcs, "pure")
	if pure.ParamSlots != 1 || pure.RequiresCallABIDigest {
		t.Fatalf("pure function changed ABI = %#v", pure)
	}
	parent := findIRFuncByName(t, prog.Funcs, "parent")
	for _, fn := range []ir.IRFunc{child, parent, findIRFuncByName(t, prog.Funcs, "main")} {
		if containsInstrKind(fn.Instrs, ir.IRMemoryV2ProcessBinding) {
			t.Fatalf("ordinary source function materialized process binding: %#v", fn)
		}
	}
	if parent.ParamSlots != 3 {
		t.Fatalf("parent binding source = %#v", parent)
	}
	callIndex := firstCallIndexByName(parent.Instrs, "child")
	if callIndex < 4 || parent.Instrs[callIndex].ArgSlots != 3 {
		t.Fatalf("parent child call = %#v", parent.Instrs)
	}
	spilledSource := parent.Instrs[callIndex-4]
	if spilledSource.Kind != ir.IRStoreLocal || spilledSource.Local != 3 {
		t.Fatalf(
			"parent did not spill its source argument before the inherited binding: %#v",
			parent.Instrs[:callIndex],
		)
	}
	for offset, want := range []int{0, 1, 3} {
		got := parent.Instrs[callIndex-3+offset]
		if got.Kind != ir.IRLoadLocal || got.Local != want {
			t.Fatalf(
				"parent call operands = %#v, want inherited domain, authority, source",
				parent.Instrs[callIndex-3:callIndex],
			)
		}
	}
}

func TestLowerInheritedMemoryCallABIV3AllowsLocalAllocationAndCleanup(t *testing.T) {
	checked := checkCallableProgram(t, `
func memory_body() -> Int uses alloc, mem:
    let payload: []u8 = core.make_u8(1)
    return payload.len - 1

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		InheritedMemoryCallABIV3: true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, prog.Funcs, "memory_body")
	if fn.ParamSlots != 2 || fn.LocalSlots < 4 || !fn.RequiresCallABIDigest ||
		!fn.UsesInheritedMemoryBindingV3 {
		t.Fatalf("v3 allocation function layout = %#v", fn)
	}
	if containsInstrKind(fn.Instrs, ir.IRMemoryV2ProcessBinding) {
		t.Fatalf("v3 allocation function emitted a process binding accessor: %#v", fn.Instrs)
	}
	for _, kind := range []ir.IRInstrKind{
		ir.IRMakeSliceU8,
		ir.IRDropOwned,
		ir.IRReleaseAllocation,
	} {
		if !containsInstrKind(fn.Instrs, kind) {
			t.Fatalf("v3 allocation function is missing %v: %#v", kind, fn.Instrs)
		}
	}
}

func TestLowerInheritedMemoryCallABIV3RejectsProcessBoundMemoryBody(t *testing.T) {
	for name, instr := range map[string]ir.IRInstr{
		"untyped allocate":       {Kind: ir.IRMakeSliceU8},
		"untyped drop":           {Kind: ir.IRDropOwned},
		"direct release":         {Kind: ir.IRReleaseAllocation, ReleaseKind: ir.IRReleaseKindLinuxMmap},
		"raw allocate":           {Kind: ir.IRAllocBytes},
		"island allocate":        {Kind: ir.IRIslandMakeSliceU8},
		"binding accessor":       {Kind: ir.IRMemoryV2ProcessBinding},
		"binding initialization": {Kind: ir.IRMemoryV2Init},
	} {
		t.Run(name, func(t *testing.T) {
			err := rejectInheritedMemoryCallABIV3Body(
				"memory_body",
				[]ir.IRInstr{instr},
			)
			if err == nil || !strings.Contains(err.Error(), "process-bound, raw, or island") {
				t.Fatalf("body guard error = %v, want process-bound memory rejection", err)
			}
		})
	}
	for _, kind := range []ir.IRInstrKind{
		ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
		ir.IRDropOwned, ir.IRReleaseAllocation,
	} {
		if err := rejectInheritedMemoryCallABIV3Body("memory_body", []ir.IRInstr{{
			Kind: kind, ReleaseKind: ir.IRReleaseKindWorkerSpanHeapV2,
		}}); err != nil {
			t.Fatalf("body guard rejected inherited worker-span operation %v: %v", kind, err)
		}
	}
}

func TestLowerInheritedMemoryCallABIV3RejectsNonMemoryCaller(t *testing.T) {
	checked := checkCallableProgram(t, `
func child(value: Int) -> Int uses mem:
    return value

func parent(value: Int) -> Int uses mem:
    return child(value)

func main() -> Int uses mem:
    return parent(7)
`)
	parent := checked.FuncSigs["parent"]
	parent.Effects = nil
	checked.FuncSigs["parent"] = parent
	_, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		InheritedMemoryCallABIV3: true,
		CanonicalReleaseLowering: true,
	})
	if err == nil || !strings.Contains(err.Error(), "requires a memory-effect caller") {
		t.Fatalf("Lower error = %v, want v3 non-memory caller rejection", err)
	}
}

func TestInheritedMemoryCallABIV3ForwardsDomainPairNatively(t *testing.T) {
	checked := checkCallableProgram(t, `
func child(value: Int) -> Int uses mem:
    return value

func parent(value: Int) -> Int uses mem:
    return child(value)

func main() -> Int uses mem:
    return parent(7)
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		InheritedMemoryCallABIV3: true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	parent := findIRFuncByName(t, prog.Funcs, "parent")
	child := findIRFuncByName(t, prog.Funcs, "child")
	const domain uint64 = 0x8123456789abcdef
	const authority uint64 = 0xfedcba9876543210
	child.Instrs = []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: 0},
		{Kind: ir.IRConstU64, ImmU64: domain},
		{Kind: ir.IRCmpEqI64},
		{Kind: ir.IRJmpIfZero, Label: 90},
		{Kind: ir.IRLoadLocal, Local: 1},
		{Kind: ir.IRConstU64, ImmU64: authority},
		{Kind: ir.IRCmpEqI64},
		{Kind: ir.IRJmpIfZero, Label: 90},
		{Kind: ir.IRLoadLocal, Local: 2},
		{Kind: ir.IRConstI32, Imm: 7},
		{Kind: ir.IRCmpEqI32},
		{Kind: ir.IRJmpIfZero, Label: 90},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRReturn},
		{Kind: ir.IRLabel, Label: 90},
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRReturn},
	}
	entry := ir.IRFunc{
		Name: "main", ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstU64, ImmU64: domain},
			{Kind: ir.IRConstU64, ImmU64: authority},
			{Kind: ir.IRConstI32, Imm: 7},
			{Kind: ir.IRCall, Name: "parent", ArgSlots: 3, RetSlots: 1},
			{Kind: ir.IRReturn},
		},
	}
	funcs := []ir.IRFunc{entry, parent, child}
	for _, fn := range funcs {
		if err := VerifyFunc(fn); err != nil {
			t.Fatal(err)
		}
	}
	obj, err := linux_x64.CodegenObjectLinuxX64WithOptions(funcs, x64.CodegenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, reloc := range obj.Relocs {
		if reloc.Name == runtimeabi.MemoryRuntimeV2ProcessBindingSymbol {
			t.Fatalf("inherited binding caller emitted process accessor relocation: %#v", reloc)
		}
	}
	assertNativeAggregateResultV1(t, funcs, x64.CodegenOptions{}, 0)
	for _, test := range []struct {
		name  string
		index int
	}{
		{"domain-high-bit", 0}, {"authority-high-bit", 1}, {"source-value", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			wrongEntry := entry
			wrongEntry.Instrs = append([]ir.IRInstr(nil), entry.Instrs...)
			if test.index < 2 {
				wrongEntry.Instrs[test.index].ImmU64 ^= 1 << 63
			} else {
				wrongEntry.Instrs[test.index].Imm++
			}
			assertNativeAggregateResultV1(t,
				[]ir.IRFunc{wrongEntry, parent, child}, x64.CodegenOptions{}, 1)
		})
	}
}

func TestLowerInheritedMemoryCallABIV3LeavesDefaultV2Unchanged(t *testing.T) {
	checked := checkCallableProgram(t, `
func memory_body() -> Int uses alloc, mem:
    let payload: []u8 = core.make_u8(1)
    return payload.len - 1

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("default CallABI v2 lower failed: %v", err)
	}
	memoryBody := findIRFuncByName(t, prog.Funcs, "memory_body")
	if memoryBody.ParamSlots != 0 || memoryBody.RequiresCallABIDigest {
		t.Fatalf("default CallABI v2 memory function changed ABI: %#v", memoryBody)
	}
}

func TestVerifyInheritedMemoryBindingV3ProtectsHiddenLocals(t *testing.T) {
	base := ir.IRFunc{
		Name: "memory_body", ParamSlots: 2, LocalSlots: 3, ReturnSlots: 1,
		UsesInheritedMemoryBindingV3: true, RequiresCallABIDigest: true,
		CallABIDigest: "sha256:" + strings.Repeat("1", 64),
		Instrs:        []ir.IRInstr{{Kind: ir.IRConstI32}, {Kind: ir.IRReturn}},
	}
	if err := VerifyFunc(base); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*ir.IRFunc){
		"missing-digest":      func(fn *ir.IRFunc) { fn.CallABIDigest = "" },
		"digest-not-required": func(fn *ir.IRFunc) { fn.RequiresCallABIDigest = false },
		"missing-authority":   func(fn *ir.IRFunc) { fn.ParamSlots = 1 },
		"domain-write": func(fn *ir.IRFunc) {
			fn.Instrs = append([]ir.IRInstr{
				{Kind: ir.IRConstI32}, {Kind: ir.IRStoreLocal, Local: 0},
			}, fn.Instrs...)
		},
		"authority-write": func(fn *ir.IRFunc) {
			fn.Instrs = append([]ir.IRInstr{
				{Kind: ir.IRConstI32}, {Kind: ir.IRStoreLocal, Local: 1},
			}, fn.Instrs...)
		},
	} {
		t.Run(name, func(t *testing.T) {
			fn := base
			fn.Instrs = append([]ir.IRInstr(nil), base.Instrs...)
			change(&fn)
			if err := VerifyFunc(fn); err == nil {
				t.Fatal("verifier accepted invalid inherited memory binding")
			}
		})
	}
}

func containsInstrKind(instrs []ir.IRInstr, want ir.IRInstrKind) bool {
	for _, instr := range instrs {
		if instr.Kind == want {
			return true
		}
	}
	return false
}

func hasLoadLocal(instrs []ir.IRInstr, want int) bool {
	for _, instr := range instrs {
		if instr.Kind == ir.IRLoadLocal && instr.Local == want {
			return true
		}
	}
	return false
}

func hasStoreLocal(instrs []ir.IRInstr, want int) bool {
	for _, instr := range instrs {
		if instr.Kind == ir.IRStoreLocal && instr.Local == want {
			return true
		}
	}
	return false
}

func firstCallIndexByName(instrs []ir.IRInstr, name string) int {
	for index, instr := range instrs {
		if instr.Kind == ir.IRCall && instr.Name == name {
			return index
		}
	}
	return -1
}
