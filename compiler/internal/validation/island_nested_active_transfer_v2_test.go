package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
)

const islandNestedActiveTransferSourceV2 = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        if let inner = value:
            return 1
        return 0
`

func TestIslandNestedActiveTransferAdmissionV2(t *testing.T) {
	plan, program := islandCallLifetimeProgramV2(t, islandNestedActiveTransferSourceV2)
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatal(err)
	}
}

const islandNestedActiveEarlyTransferSourceV2 = `enum Inner:
    case empty
    case held(island)
func choose(early: bool) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        if early:
            return 7
        value = Inner.held(core.island_new(128))
        if let inner = value:
            return 0
        return 1
func main() -> Int
uses alloc, islands, mem:
    return choose(false)
`

func nestedIslandActiveEarlyTransferFixtureV2(t *testing.T, sources ...string) (
	*allocplan.Plan, *ir.IRProgram, int, int,
) {
	t.Helper()
	source := islandNestedActiveEarlyTransferSourceV2
	if len(sources) != 0 {
		source = sources[0]
	}
	plan, program := islandCallLifetimeProgramV2(t, source)
	for index := range program.Funcs {
		fn := &program.Funcs[index]
		if fn.Name != "choose" {
			continue
		}
		for at, instr := range fn.Instrs {
			if instr.Kind == ir.IRStoreLocal &&
				instr.ReleaseProducePlan.DescriptorAction == nestedIslandActiveActionV2 {
				for load := 0; load < at-5; load++ {
					if fn.Instrs[load].Kind == ir.IRLoadLocal &&
						fn.Instrs[load].Local == instr.Local &&
						load+1 < len(fn.Instrs) &&
						fn.Instrs[load+1].Kind == ir.IRDropOwned &&
						strings.HasPrefix(fn.Instrs[load+1].ReleasePlan.ActionID, "cleanup:") {
						return plan, program, index, load
					}
				}
			}
		}
	}
	t.Fatal("missing checked early old cleanup and active transfer")
	return nil, nil, -1, -1
}

func nestedIslandActiveStoreIndexV2(fn ir.IRFunc) int {
	for at, instr := range fn.Instrs {
		if instr.Kind == ir.IRStoreLocal &&
			instr.ReleaseProducePlan.DescriptorAction == nestedIslandActiveActionV2 {
			return at
		}
	}
	return -1
}

func TestIslandNestedActiveEarlyTransferAdmissionV2(t *testing.T) {
	plan, program, fnIndex, earlyLoad := nestedIslandActiveEarlyTransferFixtureV2(t)
	fn := program.Funcs[fnIndex]
	store := nestedIslandActiveStoreIndexV2(fn)
	calls := newIslandCallLifetimesV2(plan, program)
	if _, valid := calls.nestedIslandActiveTransferSiteV2(fn, store); !valid ||
		!calls.nestedIslandActiveOldCleanupLoadV2(
			fn, earlyLoad, store, fn.Instrs[store].Local,
			fn.Instrs[store-4].ReleasePlan.BindingID,
		) {
		t.Fatal("valid terminating old cleanup lost transfer authority")
	}
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatal(err)
	}
}

func TestIslandNestedActiveEarlyWrongHeldOrdinalV2(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"empty-first", islandNestedActiveEarlyTransferSourceV2},
		{"held-first", strings.Replace(
			islandNestedActiveEarlyTransferSourceV2,
			"case empty\n    case held(island)",
			"case held(island)\n    case empty", 1,
		)},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, program, fnIndex, earlyLoad := nestedIslandActiveEarlyTransferFixtureV2(t, test.source)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatal(err)
			}
			fn := &program.Funcs[fnIndex]
			constant := &fn.Instrs[earlyLoad-3]
			if constant.Kind != ir.IRConstI32 || (constant.Imm != 0 && constant.Imm != 1) {
				t.Fatalf("missing checked held ordinal at early guard: %+v", *constant)
			}
			constant.Imm = 1 - constant.Imm
			if err := ValidateAllocationLowering(plan, program); err == nil {
				t.Fatal("affine validation accepted a changed early held ordinal")
			}
		})
	}
}

func TestIslandNestedActiveEarlyTransferMutationsV2(t *testing.T) {
	plan, program, fnIndex, earlyLoad := nestedIslandActiveEarlyTransferFixtureV2(t)
	base := program.Funcs[fnIndex]
	calls := newIslandCallLifetimesV2(plan, program)
	insert := func(fn *ir.IRFunc, at int, instrs ...ir.IRInstr) {
		fn.Instrs = append(fn.Instrs[:at], append(instrs, fn.Instrs[at:]...)...)
	}
	for _, test := range []struct {
		name   string
		change func(*ir.IRFunc)
	}{
		{"early-rejoins-transfer", func(fn *ir.IRFunc) {
			for at := earlyLoad + 3; at < len(fn.Instrs)-1; at++ {
				if fn.Instrs[at].Kind == ir.IRReturn {
					fn.Instrs[at].Kind = ir.IRJmp
					fn.Instrs[at].Label = fn.Instrs[at+1].Label
					return
				}
			}
			t.Fatal("missing early return")
		}},
		{"early-spins-after-free", func(fn *ir.IRFunc) {
			for at := earlyLoad + 3; at < len(fn.Instrs)-1; at++ {
				if fn.Instrs[at].Kind == ir.IRReturn {
					fn.Instrs[at].Kind = ir.IRJmp
					fn.Instrs[at].Label = fn.Instrs[earlyLoad+3].Label
					return
				}
			}
			t.Fatal("missing early return")
		}},
		{"old-capability-reuse", func(fn *ir.IRFunc) {
			old := fn.Instrs[nestedIslandActiveStoreIndexV2(*fn)].Local
			scratch := fn.LocalSlots
			fn.LocalSlots++
			insert(fn, earlyLoad+4, ir.IRInstr{Kind: ir.IRLoadLocal, Local: old},
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch})
		}},
		{"old-capability-address-escape", func(fn *ir.IRFunc) {
			old := fn.Instrs[nestedIslandActiveStoreIndexV2(*fn)].Local
			scratch := fn.LocalSlots
			fn.LocalSlots++
			insert(fn, earlyLoad+4, ir.IRInstr{Kind: ir.IRLocalAddr, Local: old},
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch})
		}},
		{"wrong-guard-target", func(fn *ir.IRFunc) {
			fn.Instrs[earlyLoad-5].Label++
		}},
		{"wrong-cleanup-plan", func(fn *ir.IRFunc) {
			fn.Instrs[earlyLoad+1].ReleasePlan.PlanID += "forged"
		}},
		{"missing-early-free", func(fn *ir.IRFunc) {
			fn.Instrs[earlyLoad+2].Kind = ir.IRConstI32
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := base
			bad.Instrs = append([]ir.IRInstr(nil), base.Instrs...)
			test.change(&bad)
			store := nestedIslandActiveStoreIndexV2(bad)
			if _, valid := calls.nestedIslandActiveTransferSiteV2(bad, store); valid {
				t.Fatal("forged early cleanup retained active transfer authority")
			}
		})
	}
}

func nestedIslandActiveTransferIRV2(t *testing.T) (*ir.IRProgram, *ir.IRFunc, int) {
	t.Helper()
	_, program := islandCallLifetimeProgramV2(t, islandNestedActiveTransferSourceV2)
	for index := range program.Funcs {
		fn := &program.Funcs[index]
		if fn.Name != "main" {
			continue
		}
		for at, instr := range fn.Instrs {
			if instr.Kind == ir.IRStoreLocal &&
				instr.ReleaseProducePlan.DescriptorAction == nestedIslandActiveActionV2 {
				return program, fn, at
			}
		}
	}
	t.Fatal("missing checked nested Island target store")
	return nil, nil, -1
}

func TestIslandNestedActiveTransferMutationsV2(t *testing.T) {
	tests := []struct {
		name string
		edit func(*ir.IRFunc, int)
	}{
		{"wrong-source-local", func(fn *ir.IRFunc, at int) { fn.Instrs[at-1].Local++ }},
		{"wrong-target-local", func(fn *ir.IRFunc, at int) { fn.Instrs[at].Local++ }},
		{
			"wrong-transfer-plan",
			func(fn *ir.IRFunc, at int) { fn.Instrs[at-1].ReleaseTransferPlan.PlanID += "forged" },
		},
		{
			"wrong-produce-plan",
			func(fn *ir.IRFunc, at int) { fn.Instrs[at].ReleaseProducePlan.PlanID += "forged" },
		},
		{
			"wrong-action",
			func(fn *ir.IRFunc, at int) { fn.Instrs[at-1].ReleaseTransferPlan.ActionID += "forged" },
		},
		{
			"wrong-source",
			func(fn *ir.IRFunc, at int) { fn.Instrs[at].ReleaseProducePlan.ActionSource += "forged" },
		},
		{"wrong-binding", func(fn *ir.IRFunc, at int) {
			fn.Instrs[at].ReleaseProducePlan.BindingID = fn.Instrs[at-1].ReleaseTransferPlan.BindingID
		}},
		{
			"missing-transfer",
			func(fn *ir.IRFunc, at int) { fn.Instrs[at-1].ReleaseTransferPlan = ir.IRReleasePlanRefV1{} },
		},
		{
			"duplicate-transfer",
			func(
				fn *ir.IRFunc,
				at int,
			) {
				fn.Instrs[at+1].ReleaseTransferPlan = fn.Instrs[at-1].ReleaseTransferPlan
			},
		},
		{
			"duplicate-produce",
			func(
				fn *ir.IRFunc,
				at int,
			) {
				fn.Instrs[at+1].ReleaseProducePlan = fn.Instrs[at].ReleaseProducePlan
			},
		},
		{
			"reordered-move",
			func(
				fn *ir.IRFunc,
				at int,
			) {
				fn.Instrs[at-1], fn.Instrs[at-2] = fn.Instrs[at-2], fn.Instrs[at-1]
			},
		},
		{"stale-scratch", func(fn *ir.IRFunc, at int) { fn.Instrs[at+11].Local = fn.Instrs[at-1].Local }},
		{
			"ordinary-local-copy",
			func(fn *ir.IRFunc, at int) { fn.Instrs[at].ReleaseProducePlan = ir.IRReleasePlanRefV1{} },
		},
		{"old-alias", func(fn *ir.IRFunc, at int) {
			alias := fn.LocalSlots
			fn.LocalSlots++
			old := fn.Instrs[at].Local
			copyPair := []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: old},
				{Kind: ir.IRStoreLocal, Local: alias},
			}
			fn.Instrs = append(fn.Instrs[:9], append(copyPair, fn.Instrs[9:]...)...)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, fn, at := nestedIslandActiveTransferIRV2(t)
			test.edit(fn, at)
			// Run the affine validator directly so an earlier structural verifier
			// cannot be mistaken for this transfer proof.
			plan, original := islandCallLifetimeProgramV2(t, islandNestedActiveTransferSourceV2)
			_ = original
			program := &ir.IRProgram{Funcs: []ir.IRFunc{*fn}}
			err := validateExplicitIslandLifetimes(plan, program, program, nil)
			if err == nil {
				t.Fatal("accepted mutated nested Island transfer")
			}
			if !strings.Contains(err.Error(), "Island") && !strings.Contains(err.Error(), "island") {
				t.Fatalf("unrelated mutation refusal: %v", err)
			}
		})
	}
}
