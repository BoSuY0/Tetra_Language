package lower

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestRawOwnedEntryNativeV3(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		size       int
		capability uint64
		later      int
	}{
		{19, 0xC11, -1}, {8193, 0, -1}, {19, 0x100000C11, -1},
		{8193, 0xC11, 33}, {19, 0xC11, 0},
		{19, 0xC11, -2}, {8193, 0, -2}, {19, 0x100000C11, -2},
	} {
		name := fmt.Sprintf("size%d/cap%x/later%d", scenario.size, scenario.capability, scenario.later)
		t.Run(name, func(t *testing.T) {
			source := rawOwnedEntrySourceV3
			if scenario.later == -2 {
				source = strings.Replace(source, "        drop(result)\n    return 0", `        match result:
            case raw.FreeResult.freed:
                return 0
            case raw.FreeResult.rejected(returned, error):
                let retry = core.free_raw(returned, m)
                match retry:
                    case raw.FreeResult.freed:
                        return 0
                    case raw.FreeResult.rejected(returned_again, error_again):
                        drop(returned_again)
                        return 0`, 1)
			}
			if scenario.later >= 0 {
				source = strings.Replace(source, "-> Int uses mem:",
					"-> Int throws raw.AllocateError uses mem:", 1)
				allocation := fmt.Sprintf("        let second = try core.allocate_raw(\n"+
					"            raw.Layout{bytes: %d, alignment: 8}, a, m)\n", scenario.later)
				source = strings.Replace(source, "        let result =", allocation+"        let result =", 1)
			}
			result := lowerRawAllocationTextV1(t, source)
			fn := observeRawOwnedEntryClearingV3(t, result)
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
			for iteration := 0; iteration < 2; iteration++ {
				p.word(uint64(scenario.size))
				p.word(8)
				p.load(10)
				p.load(11)
				p.word(0xC11)
				p.emit(ir.IRInstr{Kind: ir.IRRawAllocateV1})
				p.save(0, 8)
				p.load(7)
				p.equal(0)
				// The callee must use its explicit incoming owner records. These
				// intentionally different hidden words cannot replace their authority.
				p.word(0xF123456789ABCDEF)
				p.word(0xE123456789ABCDEF)
				for offset := 0; offset < 5; offset++ {
					p.load(offset)
				}
				p.load(10)
				p.load(11)
				p.word(scenario.capability)
				for offset := 0; offset < 5; offset++ {
					p.word(0)
					p.store(offset)
				}
				p.call("exercise", 10, fn.ReturnSlots)
				p.save(0, fn.ReturnSlots)
				for offset := 0; offset < fn.ReturnSlots; offset++ {
					want := uint64(0)
					if scenario.later == 0 && offset == fn.ReturnSlots-1 {
						want = 1
					}
					p.load(offset)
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
		})
	}
}

func observeRawOwnedEntryClearingV3(t *testing.T, result *ProgramResult) ir.IRFunc {
	t.Helper()
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	f := result.releaseVerifier.function("exercise")
	p := rawNativeProbeV1{fn: fn, label: 10000}
	p.fn.Instrs = nil
	p.fn.LocalSlots += fn.ReturnSlots
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRReturn {
			p.save(fn.LocalSlots, fn.ReturnSlots)
			for _, param := range fn.OwnedParams {
				binding := f.bindings[param.ReleaseBinding.BindingID]
				for offset := 0; offset < binding.slots; offset++ {
					p.load(binding.local + offset)
					p.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: p.label})
					p.word(101)
					for i := 1; i < fn.ReturnSlots; i++ {
						p.word(0)
					}
					p.emit(ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: p.label})
					p.label++
				}
			}
			for offset := 0; offset < fn.ReturnSlots; offset++ {
				p.load(fn.LocalSlots + offset)
			}
		}
		p.emit(instr)
	}
	return p.fn
}
