package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
)

const nestedIslandActiveChainSourceV3 = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        if let inner = value:
            return 1
        return 0
`

func nestedIslandActiveChainFixtureV3(
	t *testing.T,
	heldFirst bool,
) (*allocplan.Plan, *ir.IRProgram, int) {
	t.Helper()
	source := nestedIslandActiveChainSourceV3
	if heldFirst {
		source = strings.Replace(source,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)
	}
	plan, program := islandCallLifetimeProgramV2(t, source)
	for index, fn := range program.Funcs {
		if fn.Name == "main" {
			return plan, program, index
		}
	}
	t.Fatal("missing checked main function")
	return nil, nil, -1
}

func TestNestedIslandActiveChainPhysicalV3(t *testing.T) {
	for _, test := range []struct {
		name      string
		heldFirst bool
	}{
		{"held-last", false}, {"held-first", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, program, index := nestedIslandActiveChainFixtureV3(t, test.heldFirst)
			calls := newIslandCallLifetimesV2(plan, program)
			chain, found, err := calls.nestedIslandActiveChainV3(program.Funcs[index])
			if err != nil {
				t.Fatal(err)
			}
			if !found || chain.firstStore >= chain.secondStore ||
				chain.firstTarget != chain.secondOld {
				t.Fatalf("missing authenticated generation chain: %+v", chain)
			}
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatalf("final allocation validation rejected checked chain: %v", err)
			}
		})
	}
}

func cloneNestedIslandActiveChainProgramV3(program *ir.IRProgram, index int) *ir.IRProgram {
	copyProgram := *program
	copyProgram.Funcs = append([]ir.IRFunc(nil), program.Funcs...)
	copyProgram.Funcs[index].Instrs = append([]ir.IRInstr(nil), program.Funcs[index].Instrs...)
	return &copyProgram
}

func TestNestedIslandActiveChainPhysicalMutationsV3(t *testing.T) {
	plan, program, index := nestedIslandActiveChainFixtureV3(t, false)
	fn := program.Funcs[index]
	calls := newIslandCallLifetimesV2(plan, program)
	chain, found, err := calls.nestedIslandActiveChainV3(fn)
	if err != nil || !found {
		t.Fatalf("missing genuine chain: %+v, %v", chain, err)
	}
	for _, test := range []struct {
		name   string
		change func(*ir.IRFunc)
	}{
		{"missing-second-produce", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondStore].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
		}},
		{"duplicate-second-produce", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondStore+2].ReleaseProducePlan =
				fn.Instrs[chain.secondStore].ReleaseProducePlan
		}},
		{"duplicate-second-transfer", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondStore+1].ReleaseTransferPlan =
				fn.Instrs[chain.secondStore-1].ReleaseTransferPlan
		}},
		{"reused-g0-as-second-old", func(fn *ir.IRFunc) {
			ref := fn.Instrs[chain.firstStore-4].ReleasePlan
			fn.Instrs[chain.secondStore-4].ReleasePlan = ref
			fn.Instrs[chain.secondStore-3].ReleasePlan = ref
		}},
		{"wrong-second-root", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondStore].Local = chain.rootLocal + 1
		}},
		{"wrong-second-descriptor", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondStore].ReleaseProducePlan.DescriptorID += "forged"
		}},
		{"wrong-held-ordinal", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondBirth-4].Imm = 1 - chain.heldOrdinal
		}},
		{"scratch-alias", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondBirth+3].Local = chain.firstScratch
		}},
		{"missing-g1-free", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondStore-3].Kind = ir.IRStoreLocal
		}},
		{"reordered-g1-cleanup", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondStore-4], fn.Instrs[chain.secondStore-3] =
				fn.Instrs[chain.secondStore-3], fn.Instrs[chain.secondStore-4]
		}},
		{"post-transfer-scratch-use", func(fn *ir.IRFunc) {
			at := chain.secondStore + 11
			newLocal := fn.LocalSlots
			fn.LocalSlots++
			fn.Instrs = append(fn.Instrs[:at], append([]ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: chain.firstScratch},
				{Kind: ir.IRStoreLocal, Local: newLocal},
			}, fn.Instrs[at:]...)...)
		}},
		{"post-second-root-tag-clobber", func(fn *ir.IRFunc) {
			at := chain.secondStore + 11
			fn.Instrs = append(fn.Instrs[:at], append([]ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1 - chain.heldOrdinal},
				{Kind: ir.IRStoreLocal, Local: chain.rootLocal - 1},
			}, fn.Instrs[at:]...)...)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := fn
			bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			test.change(&bad)
			if _, valid, err := calls.nestedIslandActiveChainV3(bad); valid && err == nil {
				t.Fatal("independent final chain proof accepted changed IR")
			}
		})
	}
}

func TestNestedIslandActiveChainCFGMutationsV3(t *testing.T) {
	plan, program, index := nestedIslandActiveChainFixtureV3(t, false)
	fn := program.Funcs[index]
	chain, found, err := newIslandCallLifetimesV2(plan, program).nestedIslandActiveChainV3(fn)
	if err != nil || !found {
		t.Fatalf("missing genuine chain: %+v, %v", chain, err)
	}
	for _, test := range []struct {
		name         string
		from, target int
	}{
		{"bypass-second-generation", chain.firstStore + 11, chain.secondStore + 11},
		{"backedge-to-first-cleanup", chain.firstStore + 11, chain.firstStore - 2},
		{"side-entry-past-first-birth", chain.firstBirth - 4, chain.firstStore - 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := fn
			bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			label := -1
			for at, instr := range bad.Instrs {
				if at >= test.target && instr.Kind == ir.IRLabel {
					label = instr.Label
					break
				}
			}
			if label < 0 {
				t.Fatal("missing genuine branch target")
			}
			bad.Instrs[test.from] = ir.IRInstr{Kind: ir.IRJmp, Label: label}
			if nestedIslandActiveChainCFGV3(bad, chain) {
				t.Fatal("independent final CFG accepted bypass/backedge")
			}
		})
	}
}

func TestNestedIslandActiveChainTerminalCleanupV3(t *testing.T) {
	plan, program, index := nestedIslandActiveChainFixtureV3(t, false)
	fn := program.Funcs[index]
	chain, found, err := newIslandCallLifetimesV2(plan, program).nestedIslandActiveChainV3(fn)
	if err != nil || !found {
		t.Fatalf("missing genuine chain: %+v, %v", chain, err)
	}
	cleanup := -1
	for at, instr := range fn.Instrs {
		if instr.Kind == ir.IRIslandFree && instr.ReleasePlan.BindingID == chain.secondTarget {
			cleanup = at
			break
		}
	}
	if cleanup < 0 {
		t.Fatal("missing final generation cleanup")
	}
	for _, test := range []struct {
		name, want string
		change     func(*ir.IRFunc)
	}{
		{"missing-one-return-cleanup", "nested Island generation", func(fn *ir.IRFunc) {
			local := fn.LocalSlots
			fn.LocalSlots++
			fn.Instrs[cleanup] = ir.IRInstr{Kind: ir.IRStoreLocal, Local: local}
		}},
		{"duplicate-one-return-cleanup", "double free", func(fn *ir.IRFunc) {
			load := ir.IRInstr{Kind: ir.IRLoadLocal, Local: chain.rootLocal, Pos: fn.Instrs[cleanup].Pos}
			drop := fn.Instrs[cleanup-1]
			free := fn.Instrs[cleanup]
			fn.Instrs = append(
				fn.Instrs[:cleanup+1],
				append([]ir.IRInstr{load, drop, free}, fn.Instrs[cleanup+1:]...)...,
			)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := cloneNestedIslandActiveChainProgramV3(program, index)
			test.change(&bad.Funcs[index])
			if err := lower.VerifyProgram(bad); err != nil {
				t.Fatalf("mutation failed structural IR before final lifetime proof: %v", err)
			}
			if err := ValidateAllocationLowering(plan, bad); err == nil {
				t.Fatal("public final allocation validation accepted changed cleanup")
			} else if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("mutation stopped before intended lifetime check: %v", err)
			}
		})
	}
}

func TestNestedIslandActiveChainPublicPlanAndSummaryV3(t *testing.T) {
	plan, program, index := nestedIslandActiveChainFixtureV3(t, false)
	fn := program.Funcs[index]
	chain, found, err := newIslandCallLifetimesV2(plan, program).nestedIslandActiveChainV3(fn)
	if err != nil || !found {
		t.Fatalf("missing genuine chain: %+v, %v", chain, err)
	}
	t.Run("missing-second-marker-cannot-downgrade", func(t *testing.T) {
		bad := cloneNestedIslandActiveChainProgramV3(program, index)
		bad.Funcs[index].Instrs[chain.secondStore].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
		if err := lower.VerifyProgram(bad); err != nil {
			t.Fatalf("annotation mutation failed structural IR: %v", err)
		}
		if err := ValidateAllocationLowering(plan, bad); err == nil ||
			!strings.Contains(err.Error(), "generation plan/IR count differs") {
			t.Fatalf("two-step plan downgraded after physical marker removal: %v", err)
		}
	})
	t.Run("changed-summary-physical-case", func(t *testing.T) {
		summary := cloneNestedIslandActiveChainProgramV3(program, index)
		summary.Funcs[index].Instrs[chain.secondBirth-4].Imm = 1 - chain.heldOrdinal
		if err := lower.VerifyProgram(summary); err != nil {
			t.Fatalf("summary mutation failed structural IR: %v", err)
		}
		if err := ValidateAllocationLoweringWithSummaryProgram(plan, program, summary); err == nil ||
			!strings.Contains(err.Error(), "generation chain has an invalid physical path") {
			t.Fatalf("changed summary body retained generation authority: %v", err)
		}
	})
	t.Run("missing-actual-function", func(t *testing.T) {
		missing := &ir.IRProgram{MainName: program.MainName}
		if err := validateExplicitIslandLifetimes(plan, missing, program, nil); err == nil ||
			!strings.Contains(err.Error(), "plan has no validated IR function") {
			t.Fatalf("missing physical function retained chain plan authority: %v", err)
		}
	})
}

func TestNestedIslandActiveChainPublicPhysicalMutationsV3(t *testing.T) {
	plan, program, index := nestedIslandActiveChainFixtureV3(t, false)
	fn := program.Funcs[index]
	chain, found, err := newIslandCallLifetimesV2(plan, program).nestedIslandActiveChainV3(fn)
	if err != nil || !found {
		t.Fatalf("missing genuine chain: %+v, %v", chain, err)
	}
	for _, test := range []struct {
		name, want string
		change     func(*ir.IRFunc)
	}{
		{"wrong-g1-predecessor", "second nested Island generation", func(fn *ir.IRFunc) {
			ref := fn.Instrs[chain.firstStore-4].ReleasePlan
			fn.Instrs[chain.secondStore-4].ReleasePlan = ref
			fn.Instrs[chain.secondStore-3].ReleasePlan = ref
		}},
		{"wrong-g2-case", "invalid physical path", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondBirth-4].Imm = 1 - chain.heldOrdinal
		}},
		{"wrong-second-target-slot", "second nested Island generation", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondStore].Local = chain.rootLocal + 1
		}},
		{"scratch-alias", "first nested Island generation", func(fn *ir.IRFunc) {
			fn.Instrs[chain.secondBirth+3].Local = chain.firstScratch
		}},
		{"missing-g1-free", "second nested Island generation", func(fn *ir.IRFunc) {
			local := fn.LocalSlots
			fn.LocalSlots++
			fn.Instrs[chain.secondStore-3] = ir.IRInstr{Kind: ir.IRStoreLocal, Local: local}
		}},
		{"post-second-root-tag-clobber", "invalid physical path", func(fn *ir.IRFunc) {
			at := chain.secondStore + 11
			fn.Instrs = append(fn.Instrs[:at], append([]ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1 - chain.heldOrdinal},
				{Kind: ir.IRStoreLocal, Local: chain.rootLocal - 1},
			}, fn.Instrs[at:]...)...)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := cloneNestedIslandActiveChainProgramV3(program, index)
			test.change(&bad.Funcs[index])
			if err := lower.VerifyProgram(bad); err != nil {
				t.Fatalf("mutation failed structural IR before final proof: %v", err)
			}
			if err := ValidateAllocationLowering(plan, bad); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("public final validation missed changed physical chain: %v", err)
			}
		})
	}
}

func TestNestedIslandActiveChainPrebirthScratchAddressV3(t *testing.T) {
	plan, program, index := nestedIslandActiveChainFixtureV3(t, false)
	fn := program.Funcs[index]
	chain, found, err := newIslandCallLifetimesV2(plan, program).nestedIslandActiveChainV3(fn)
	if err != nil || !found {
		t.Fatalf("missing genuine chain: %+v, %v", chain, err)
	}
	bad := cloneNestedIslandActiveChainProgramV3(program, index)
	mutated := &bad.Funcs[index]
	addressLocal, resultLocal := mutated.LocalSlots, mutated.LocalSlots+1
	mutated.LocalSlots += 2
	mutated.Instrs = append([]ir.IRInstr{
		{Kind: ir.IRLocalAddr, Local: chain.secondScratch},
		{Kind: ir.IRStoreLocal, Local: addressLocal},
	}, mutated.Instrs...)
	at := chain.firstStore + 11 + 2
	write := []ir.IRInstr{
		{Kind: ir.IRCapMem},
		{Kind: ir.IRLoadLocal, Local: addressLocal},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRMemWritePtr},
		{Kind: ir.IRStoreLocal, Local: resultLocal},
	}
	mutated.Instrs = append(mutated.Instrs[:at], append(write, mutated.Instrs[at:]...)...)
	if err := lower.VerifyProgram(bad); err != nil {
		t.Fatalf("prebirth address/write mutation failed structural IR: %v", err)
	}
	if err := ValidateAllocationLowering(plan, bad); err == nil ||
		!strings.Contains(err.Error(), "invalid physical path") {
		t.Fatalf("public final validation accepted prebirth scratch address and write: %v", err)
	}
}
