package lower

import (
	"fmt"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestRawLoanV1NativeRecoveredOwnerStartsNewLoan(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw memory requires linux/amd64")
	}
	const source = `
func exercise(v: consume raw.Allocation, m: cap.mem) -> Int uses capability, mem:
    unsafe:
        let old = core.borrow_raw(v)
        let good = core.cap_mem()
        let result = core.free_raw(v, m)
        match result:
        case raw.FreeResult.freed:
            return 0
        case raw.FreeResult.rejected(recovered, error):
            let address = core.borrow_raw(recovered)
            let written = core.store_i32(address, 73, good)
            return written
func main() -> Int:
    return 0
`
	result := lowerRawAllocationTextV1(t, source)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	if fn.ParamSlots != 8 || fn.ReturnSlots != 1 {
		t.Fatalf("unexpected owned raw callee ABI: %d/%d", fn.ParamSlots, fn.ReturnSlots)
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, cap := range []uint64{0, 0xC11} {
		p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", LocalSlots: 12, ReturnSlots: 1}}
		p.emit(ir.IRInstr{Kind: ir.IRMemoryV2Init})
		p.equal(0)
		p.emit(ir.IRInstr{Kind: ir.IRMemoryV2ProcessBinding})
		p.store(11)
		p.store(10)
		p.word(1)
		p.load(10)
		p.word(0)
		p.word(0)
		p.word(1)
		p.call(runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, 5, 2)
		p.store(8)
		p.equal(0)
		p.word(19)
		p.word(8)
		p.load(10)
		p.load(11)
		p.emit(ir.IRInstr{Kind: ir.IRCapMem}, ir.IRInstr{Kind: ir.IRRawAllocateV1})
		p.save(0, 8)
		p.load(7)
		p.equal(0)
		p.load(10)
		p.load(11)
		p.owner(0)
		p.word(cap)
		for local := 0; local < 5; local++ {
			p.word(0)
			p.store(local)
		}
		p.call("exercise", 8, 1)
		want := uint64(0)
		if cap == 0 {
			want = 73
		}
		p.equal(want)
		p.load(8)
		p.word(1)
		p.call(runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1)
		p.equal(0)
		p.call(runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol, 0, 1)
		p.equal(0)
		main := p.result()
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("cap%x/opt%t", cap, optimized), func(t *testing.T) {
				assertNativeAggregateResultV1(t, []ir.IRFunc{main, fn},
					x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
			})
		}
	}
}
