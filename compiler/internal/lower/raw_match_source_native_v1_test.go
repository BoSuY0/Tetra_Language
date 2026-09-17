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

func TestRawMatchSourceNativeRetryV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw match requires linux/amd64")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		size    int
		variant string
	}{{19, "plain"}, {8193, "plain"}, {8193, "implicit"}, {19, "reversed"}, {19, "failure"}} {
		size := scenario.size
		for _, caps := range [][2]uint64{{0xC11, 0}, {0, 0xC11}, {0x100000C11, 0}, {0, 0x100000C11}} {
			name := fmt.Sprintf("%s/size%d/caps%x-%x", scenario.variant, size, caps[0], caps[1])
			t.Run(name, func(t *testing.T) {
				source := strings.Replace(rawMatchVariantSourceV1(scenario.variant),
					"bytes: 19", fmt.Sprint("bytes: ", size), 1)
				result := lowerRawAllocationTextV1(t, source)
				fn := observeRawMatchPublicationV1(t, result)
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
				want, status := uint64(17), uint64(0)
				if caps[0] == 0xC11 {
					want = 7
				} else if caps[1] == 0xC11 {
					want = 11
				}
				if scenario.variant == "failure" && caps[0] != 0xC11 {
					want, status = 0, 1
				}
				for iteration := 0; iteration < 2; iteration++ {
					p.load(10)
					p.load(11)
					p.word(caps[0])
					p.word(caps[1])
					p.call("exercise", 4, 4)
					p.save(0, 4)
					for i, word := range []uint64{want, 0, 0, status} {
						p.load(i)
						p.equal(word)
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

func observeRawMatchPublicationV1(t *testing.T, result *ProgramResult) ir.IRFunc {
	t.Helper()
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	f := result.releaseVerifier.function("exercise")
	starts := map[int]canonicalRawMatchGroupV1{}
	publications := map[int]canonicalRawMatchGroupV1{}
	bodies := map[int]canonicalRawMatchGroupV1{}
	for i, instr := range fn.Instrs {
		if group, ok := f.rawMatchGroupsV1[instr.ReleaseConsumePlan.PlanID]; ok {
			starts[i-group.consumeOffset] = group
			publications[i-group.consumeOffset+group.produceOffset] = group
			for _, label := range group.bodyLabels {
				bodies[label] = group
			}
		}
	}
	// Production IR was verified before these test-only observations. The
	// snapshot preserves exact 64-bit owner identity across both nested matches.
	p := rawNativeProbeV1{fn: fn, label: 10000}
	p.fn.Instrs = nil
	p.fn.LocalSlots += 5
	checkZero := func() {
		p.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: p.label})
		for _, word := range []uint64{101, 0, 0, 0} {
			p.word(word)
		}
		p.emit(ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: p.label})
		p.label++
	}
	for i, instr := range fn.Instrs {
		if group, ok := starts[i]; ok {
			parent := f.bindings[group.consumed]
			for offset := 0; offset < 5; offset++ {
				p.load(parent.local + 1 + offset)
				p.store(fn.LocalSlots + offset)
			}
		}
		p.emit(instr)
		if group, ok := bodies[instr.Label]; ok && instr.Kind == ir.IRLabel {
			parent := f.bindings[group.consumed]
			for offset := 0; offset < 7; offset++ {
				p.load(parent.local + offset)
				checkZero()
				p.load(group.scratch + offset)
				checkZero()
			}
		}
		if group, ok := publications[i]; ok {
			parent, child := f.bindings[group.consumed], f.bindings[group.produced]
			p.load(fn.Instrs[i-5].Local) // Separate raw.FreeError payload word.
			checkZero()
			for offset := 0; offset < 7; offset++ {
				p.load(parent.local + offset)
				checkZero()
				p.load(group.scratch + offset)
				checkZero()
			}
			for offset := 0; offset < 5; offset++ {
				p.load(child.local + offset)
				p.load(fn.LocalSlots + offset)
				p.emit(ir.IRInstr{Kind: ir.IRCmpEqI64})
				p.word(0)
				p.emit(ir.IRInstr{Kind: ir.IRCmpEqI64})
				checkZero()
			}
		}
	}
	return p.fn
}
