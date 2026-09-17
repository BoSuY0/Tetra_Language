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

func TestRawAllocationSourceNativeCleanupAndExitV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw allocation requires linux/amd64")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, sizes := range [][2]int{{19, 8193}, {0, 8193}, {19, 0}} {
		for _, explicit := range []bool{false, true} {
			name := fmt.Sprintf("%d-%d/explicit%t", sizes[0], sizes[1], explicit)
			t.Run(name, func(t *testing.T) {
				source := strings.NewReplacer("bytes: 19", fmt.Sprint("bytes: ", sizes[0]),
					"bytes: 33", fmt.Sprint("bytes: ", sizes[1])).Replace(rawAllocationSourceV1)
				if explicit {
					source = strings.Replace(source, "    return 0", "        drop(second)\n"+
						"        drop(first)\n        drop(allocator)\n    return 0", 1)
				}
				result := lowerRawAllocationTextV1(t, source)
				fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
				f := result.releaseVerifier.function("exercise")
				born := map[string]bool{"allocator": true,
					"first": sizes[0] > 0, "second": sizes[0] > 0 && sizes[1] > 0}
				// Observe cleared owner locals only after verifying the production
				// function. Instrumentation does not form part of its release proof.
				observer := rawNativeProbeV1{fn: fn, label: 10000}
				observer.fn.Instrs = nil
				observer.fn.LocalSlots += 4
				for _, instr := range fn.Instrs {
					if instr.Kind == ir.IRReturn {
						observer.save(fn.LocalSlots, 4)
						for _, binding := range f.bindings {
							if !born[binding.localName] {
								continue
							}
							for i := 0; i < binding.slots; i++ {
								observer.load(binding.local + i)
								observer.emit(ir.IRInstr{Kind: ir.IRJmpIfZero,
									Label: observer.label})
								for _, word := range []uint64{101, 0, 0, 0} {
									observer.word(word)
								}
								observer.emit(ir.IRInstr{Kind: ir.IRReturn},
									ir.IRInstr{Kind: ir.IRLabel, Label: observer.label})
								observer.label++
							}
						}
						for i := 0; i < 4; i++ {
							observer.load(fn.LocalSlots + i)
						}
					}
					observer.emit(instr)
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
				status := uint64(0)
				if sizes[0] == 0 || sizes[1] == 0 {
					status = 1
				}
				for iteration := 0; iteration < 2; iteration++ {
					p.load(10)
					p.load(11)
					p.call("exercise", 2, 4)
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
				// Successful coordinated exit checks the provider's live-owner
				// accounting, rather than relying on ordinary process teardown.
				p.call(runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol, 0, 1)
				p.equal(0)
				main := p.result()
				for _, optimized := range []bool{false, true} {
					assertNativeAggregateResultV1(t, []ir.IRFunc{main, observer.fn},
						x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
				}
			})
		}
	}
}
