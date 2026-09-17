package lower

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const rawAllocatorBorrowSourceV3 = `
func exercise(allocator: borrow raw.Allocator, mem: cap.mem, bytes: Int) -> Int
throws raw.AllocateError uses mem:
    unsafe:
        let layout = raw.Layout{bytes: bytes, alignment: 8}
        let allocation = try core.allocate_raw(layout, allocator, mem)
    return 0
func main() -> Int:
    return 0
`

func TestRawAllocatorBorrowSourceV3(t *testing.T) {
	result := lowerRawAllocationTextV1(t, rawAllocatorBorrowSourceV3)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	if fn.ParamSlots != 6 || !fn.UsesInheritedMemoryBindingV3 {
		t.Fatalf("borrowed allocator parameters: slots=%d inherited=%t",
			fn.ParamSlots, fn.UsesInheritedMemoryBindingV3)
	}
	allocations, drops := 0, 0
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRRawAllocateV1:
			allocations++
		case ir.IRRawDropV1:
			drops++
		case ir.IRRawAllocatorV1, ir.IRRawAllocatorDropV1:
			t.Fatal("borrowed allocator was created or retired by the callee")
		}
	}
	if allocations != 1 || drops != 1 {
		t.Fatalf("allocation lifecycle: births=%d drops=%d", allocations, drops)
	}
}

func TestRawAllocatorBorrowSourceRejectsParameterWritesV3(t *testing.T) {
	for _, local := range []int{2, 3} {
		result := lowerRawAllocationTextV1(t, rawAllocatorBorrowSourceV3)
		fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
		fn.Instrs = append([]ir.IRInstr{{Kind: ir.IRConstU64},
			{Kind: ir.IRStoreLocal, Local: local}}, fn.Instrs...)
		err := result.releaseVerifier.function("exercise").validateIR(fn)
		if err == nil || !strings.Contains(err.Error(), "modifies a borrowed raw allocator") {
			t.Fatalf("borrowed parameter write at %d escaped validation: %v", local, err)
		}
	}
}

func TestRawAllocatorBorrowSourceRetainsIndirectAndImportGuardsV3(t *testing.T) {
	checked := checkCallableProgram(t, rawAllocatorBorrowSourceV3)
	sig := checked.FuncSigs["exercise"]
	if err := rejectMemoryRawCalleeLoweringWithErrorV3("exercise", sig,
		checked.Types, checked.FuncSigs, true); err != nil {
		t.Fatal(err)
	}
	if err := rejectMemoryRawFunctionSymbolLoweringV1("exercise",
		checked.Types, checked.FuncSigs); err == nil {
		t.Fatal("borrowed allocator escaped indirect callable guard")
	}
	sig.ReleaseContractLocal = false
	if err := rejectMemoryRawCalleeLoweringWithErrorV3("exercise", sig,
		checked.Types, checked.FuncSigs, true); err == nil {
		t.Fatal("borrowed allocator escaped imported function guard")
	}
}

func TestRawAllocatorBorrowSourceNativeExplicitPairV3(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native allocator borrowing requires linux/amd64")
	}
	result := lowerRawAllocationTextV1(t, rawAllocatorBorrowSourceV3)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", LocalSlots: 12, ReturnSlots: 1}}
	p.emit(ir.IRInstr{Kind: ir.IRMemoryV2Init})
	p.equal(0)
	p.emit(ir.IRInstr{Kind: ir.IRMemoryV2ProcessBinding})
	p.save(10, 2)
	p.word(1)
	p.load(10)
	p.word(0)
	p.word(0)
	p.word(1)
	p.call(runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, 5, 2)
	p.store(8)
	p.equal(0)
	for _, size := range []uint64{8193, 0, 19} {
		// The hidden binding deliberately differs from the authentic explicit
		// allocator. Allocation must use the borrowed pair, never substitute TLS
		// or the caller's hidden binding. The caller retains the pair for reuse.
		p.word(0x8123456789ABCDEF)
		p.word(0xFEDCBA9876543210)
		p.load(10)
		p.load(11)
		p.emit(ir.IRInstr{Kind: ir.IRCapMem})
		p.word(size)
		p.call("exercise", 6, 4)
		p.save(0, 4)
		status := uint64(0)
		if size == 0 {
			status = 1
		}
		for local, want := range []uint64{0, 0, 0, status} {
			p.load(local)
			p.equal(want)
		}
	}
	p.load(8)
	p.word(1)
	p.call(runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1)
	p.equal(0)
	p.call(runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol, 0, 1)
	p.equal(0)
	main := p.result()
	for _, optimized := range []bool{false, true} {
		assertNativeAggregateResultV1(t, []ir.IRFunc{main, fn},
			x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
	}
}
