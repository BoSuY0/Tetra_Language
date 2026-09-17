package lower

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
)

func rawAllocatorSourceV1(explicit bool) string {
	drop := ""
	if explicit {
		drop = "        drop(allocator)\n"
	}
	return "func exercise() -> Int uses capability, mem:\n" +
		"    unsafe:\n        let mem = core.cap_mem()\n" +
		"        let allocator = core.memrt_allocator(mem)\n" + drop +
		"    return 0\nfunc main() -> Int:\n    return 0\n"
}

func TestRawAllocatorSourceNativeInheritedPairAndLocalZeroization(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native inherited allocator requires linux/amd64")
	}
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			checked := checkCallableProgram(t, rawAllocatorSourceV1(explicit))
			program, err := lowerTestProgramWithOptions(checked, Options{
				Target: "linux-x64", PhysicalOwnerTokenABI: true,
				InheritedMemoryCallABIV3: true, CanonicalReleaseLowering: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, program.Funcs, "exercise")
			births, drops, owner := 0, 0, -1
			for index, instr := range fn.Instrs {
				if instr.Kind == ir.IRRawAllocatorV1 {
					births++
					owner = fn.Instrs[index+2].Local
				}
				if instr.Kind == ir.IRRawAllocatorDropV1 {
					drops++
				}
			}
			if births != 1 || drops != 1 || owner < 2 || !fn.UsesInheritedMemoryBindingV3 {
				t.Fatalf("wrong allocator lifecycle: %+v", fn)
			}
			// Instrument the source-generated function at the birth and return
			// boundaries. No opaque fields are exposed to source code.
			const domain, authority = 0x8123456789ABCDEF, 0xFEDCBA9876543210
			p := rawNativeProbeV1{fn: fn, label: 10000}
			p.fn.Instrs = nil
			for index, instr := range fn.Instrs {
				if instr.Kind == ir.IRReturn {
					p.store(p.fn.LocalSlots)
					for _, local := range []int{owner, owner + 1} {
						p.load(local)
						p.equal(0)
					}
					p.load(0)
					p.equal(domain)
					p.load(1)
					p.equal(authority)
					p.load(p.fn.LocalSlots)
				}
				p.emit(instr)
				if index >= 2 && fn.Instrs[index-2].Kind == ir.IRRawAllocatorV1 {
					p.load(owner)
					p.equal(domain)
					p.load(owner + 1)
					p.equal(authority)
				}
			}
			p.fn.LocalSlots++
			main := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", ReturnSlots: 1}}
			main.word(domain)
			main.word(authority)
			main.call("exercise", 2, 1)
			main.emit(ir.IRInstr{Kind: ir.IRReturn})
			for _, optimize := range []bool{false, true} {
				assertNativeAggregateResultV1(t, []ir.IRFunc{main.fn, p.fn},
					x64.CodegenOptions{ReleaseOptimize: optimize}, 0)
			}
		})
	}
}

func TestRawAllocatorSourceCanonicalMutationRejection(t *testing.T) {
	for _, change := range []string{
		"birth-kind", "birth-local", "birth-root", "drop-kind", "drop-root",
		"clear-word", "clear-local", "omit-clear", "omit-drop", "hidden-store", "hidden-marker",
	} {
		t.Run(change, func(t *testing.T) {
			checked := checkCallableProgram(t, rawAllocatorSourceV1(false))
			options := Options{Target: "linux-x64", PhysicalOwnerTokenABI: true,
				InheritedMemoryCallABIV3: true, CanonicalReleaseLowering: true}
			state, err := memorypipeline.Build(checked,
				memorypipeline.Options{AllocPlan: allocationPlannerOptions(options)})
			if err != nil {
				t.Fatal(err)
			}
			result, err := LowerPlannedProgram(checked, state.Plan, options)
			if err != nil {
				t.Fatal(err)
			}
			if err := result.VerifyCanonicalReleaseV1(); err != nil {
				t.Fatal(err)
			}
			for fi := range result.Program.Funcs {
				fn := &result.Program.Funcs[fi]
				if fn.Name != "exercise" {
					continue
				}
				birth, drop := -1, -1
				for i, instr := range fn.Instrs {
					if instr.Kind == ir.IRRawAllocatorV1 {
						birth = i
					}
					if instr.Kind == ir.IRRawAllocatorDropV1 {
						drop = i
					}
				}
				if birth < 0 || drop < 0 {
					t.Fatal("source allocator lifecycle is missing")
				}
				switch change {
				case "birth-kind":
					fn.Instrs[birth].Kind = ir.IRMemoryV2ProcessBinding
				case "birth-local":
					fn.Instrs[birth+1].Local--
				case "birth-root":
					fn.Instrs[birth].ReleasePlan.DescriptorID = "forged"
				case "drop-kind":
					fn.Instrs[drop].Kind = ir.IRRawDropV1
				case "drop-root":
					fn.Instrs[drop].ReleasePlan = fn.Instrs[birth].ReleasePlan
				case "clear-word":
					fn.Instrs[drop+1].ImmU64 = 1
				case "clear-local":
					fn.Instrs[drop+2].Local++
				case "omit-clear":
					fn.Instrs = append(fn.Instrs[:drop+1], fn.Instrs[drop+5:]...)
				case "omit-drop":
					fn.Instrs = append(fn.Instrs[:drop], fn.Instrs[drop+1:]...)
				case "hidden-store":
					fn.Instrs = append([]ir.IRInstr{{Kind: ir.IRConstU64},
						{Kind: ir.IRStoreLocal, Local: 0}}, fn.Instrs...)
				case "hidden-marker":
					fn.UsesInheritedMemoryBindingV3 = false
				}
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("changed source allocator lifecycle passed final verification")
			}
		})
	}
}

func TestRawAllocatorSourceRejectsUnplannedNativeOwnership(t *testing.T) {
	checked := checkCallableProgram(t, rawAllocatorSourceV1(false))
	options := Options{Target: "linux-x64", PhysicalOwnerTokenABI: true,
		InheritedMemoryCallABIV3: true, CanonicalReleaseLowering: true}
	state, err := memorypipeline.Build(checked,
		memorypipeline.Options{AllocPlan: allocationPlannerOptions(options)})
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, options)
	if err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	for _, kind := range []ir.IRInstrKind{ir.IRRawAllocateV1, ir.IRRawDropV1, ir.IRRawFreeV1} {
		changed := fn
		changed.Instrs = append(append([]ir.IRInstr(nil), fn.Instrs...), ir.IRInstr{Kind: kind})
		// Even unreachable ownership instructions need a source-bound plan.
		err := result.releaseVerifier.function("exercise").validateIR(changed)
		if err == nil || !strings.Contains(err.Error(), "unannotated owned IR") {
			t.Fatalf("unplanned native ownership kind %v escaped canonical verification: %v", kind, err)
		}
	}
}
