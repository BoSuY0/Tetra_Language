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

func TestRawFreeResultSourceNativeLifecycleV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw free result requires linux/amd64")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, explicit := range []bool{false, true} {
		for _, size := range []int{8193, 0} {
			for _, capability := range []uint64{0xC11, 0, 0x100000C11} {
				name := fmt.Sprintf("explicit%t/second%d/cap%x", explicit, size, capability)
				t.Run(name, func(t *testing.T) {
					source := strings.NewReplacer("func exercise()", "func exercise(denied: cap.mem)",
						"core.free_raw(first, mem)", "core.free_raw(first, denied)",
						"bytes: 33", fmt.Sprint("bytes: ", size)).Replace(rawFreeResultSourceV1(explicit))
					result := lowerRawAllocationTextV1(t, source)
					fn := observeRawFreeResultPublicationV1(t, result, capability != 0xC11)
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
					status := uint64(0)
					if size == 0 {
						status = 1
					}
					for iteration := 0; iteration < 2; iteration++ {
						p.load(10)
						p.load(11)
						p.word(capability)
						p.call("exercise", 3, 4)
						p.save(0, 4)
						for i, want := range []uint64{0, 0, 0, status} {
							p.load(i)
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
	}
}

func observeRawFreeResultPublicationV1(
	t *testing.T, result *ProgramResult, rejected bool,
) ir.IRFunc {
	t.Helper()
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	f := result.releaseVerifier.function("exercise")
	start, publication, transport := -1, -1, -1
	var input, output canonicalReleaseBinding
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRRawFreeV1 {
			group := f.rawFreeGroupsV1[instr.ReleasePlan.PlanID]
			start = i - group.nativeOffset
			publication = start + len(group.instrs) + 6
			transport = fn.Instrs[i+6].Local
			input, _, _ = f.bindingForRef(instr.ReleaseConsumePlan)
			output, _, _ = f.bindingForRef(instr.ReleasePlan)
		}
	}
	if start < 0 || publication < 0 {
		t.Fatal("missing canonical source free group")
	}
	// Inspect only after the uninstrumented production function has passed its
	// canonical proof. Saved owner words are test observations, never new owners.
	p := rawNativeProbeV1{fn: fn, label: 10000}
	p.fn.Instrs = nil
	p.fn.LocalSlots += 9
	check := func() {
		p.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: p.label})
		for _, word := range []uint64{101, 0, 0, 0} {
			p.word(word)
		}
		p.emit(ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: p.label})
		p.label++
	}
	for i, instr := range fn.Instrs {
		if i == start {
			for offset := 0; offset < 5; offset++ {
				p.load(input.local + offset)
				p.store(fn.LocalSlots + offset)
			}
		}
		if instr.Kind == ir.IRReturn {
			p.save(fn.LocalSlots+5, 4)
			// All tested paths pass the first allocation and free. The later
			// allocation may fail, but the wrapper must be cleared on either exit.
			for offset := 0; offset < 7; offset++ {
				p.load(output.local + offset)
				check()
			}
			for offset := 0; offset < 4; offset++ {
				p.load(fn.LocalSlots + 5 + offset)
			}
		}
		p.emit(instr)
		if i == publication {
			for offset := 0; offset < 6; offset++ {
				p.load(transport + offset)
				check()
			}
			for offset := 0; offset < 5; offset++ {
				p.load(input.local + offset)
				check()
			}
			p.load(output.local)
			if rejected {
				p.word(1)
				p.emit(ir.IRInstr{Kind: ir.IRSubI32})
			}
			check()
			p.load(output.local + 6)
			check()
			for offset := 0; offset < 5; offset++ {
				p.load(output.local + 1 + offset)
				if rejected {
					p.load(fn.LocalSlots + offset)
					p.emit(ir.IRInstr{Kind: ir.IRCmpEqI64})
					p.word(0)
					p.emit(ir.IRInstr{Kind: ir.IRCmpEqI64})
				}
				check()
			}
		}
	}
	return p.fn
}
