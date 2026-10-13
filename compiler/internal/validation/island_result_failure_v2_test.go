package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandResultFailureProofChecksAllReachableReturnsV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "first-status", "second-status", "first-capability", "second-capability",
		"unknown-status", "wrong-status-slot", "missing-results", "missing-label", "recursive-call",
	} {
		t.Run(mutation, func(t *testing.T) {
			fn := ir.IRFunc{Name: "fail", LocalSlots: 1, ParamSlots: 1, ReturnSlots: 3,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRJmpIfZero, Label: 1},
					{Kind: ir.IRConstI32}, {Kind: ir.IRConstI32, Imm: 17},
					{Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRReturn},
					{Kind: ir.IRLabel, Label: 1},
					{Kind: ir.IRConstI32}, {Kind: ir.IRConstI32, Imm: 33},
					{Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRReturn},
				}}
			results := []ir.IRIslandResultPlanV2{{Slot: 0, StatusSlot: 2}}
			switch mutation {
			case "first-status":
				fn.Instrs[4].Imm = 0
			case "second-status":
				fn.Instrs[9].Imm = 0
			case "first-capability":
				fn.Instrs[2].Imm = 7
			case "second-capability":
				fn.Instrs[7].Imm = 7
			case "unknown-status":
				fn.Instrs[9] = ir.IRInstr{Kind: ir.IRLoadLocal}
			case "wrong-status-slot":
				results[0].StatusSlot = 1
			case "missing-results":
				results = nil
			case "missing-label":
				fn.Instrs[1].Label = 9
			case "recursive-call":
				fn.Instrs = []ir.IRInstr{{Kind: ir.IRCall, Name: "fail", RetSlots: 3},
					{Kind: ir.IRReturn}}
			}
			if got := islandResultFailureOnlyV2(fn, results); got != (mutation == "none") {
				t.Fatalf("failure-only result proof = %t", got)
			}
		})
	}
}

func TestIslandFailureProofJoinsIrrelevantBranchValuesV2(t *testing.T) {
	const branches = 48
	fn := ir.IRFunc{Name: "fail", ParamSlots: 1, LocalSlots: branches + 1, ReturnSlots: 3}
	for index := 0; index < branches; index++ {
		other, join := index*2+1, index*2+2
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: other},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 7}, ir.IRInstr{Kind: ir.IRStoreLocal, Local: index + 1},
			ir.IRInstr{Kind: ir.IRJmp, Label: join}, ir.IRInstr{Kind: ir.IRLabel, Label: other},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 9}, ir.IRInstr{Kind: ir.IRStoreLocal, Local: index + 1},
			ir.IRInstr{Kind: ir.IRLabel, Label: join})
	}
	fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRConstI32},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 17}, ir.IRInstr{Kind: ir.IRConstI32, Imm: 1},
		ir.IRInstr{Kind: ir.IRReturn})
	if !islandResultFailureOnlyV2(fn, []ir.IRIslandResultPlanV2{{Slot: 0, StatusSlot: 2}}) {
		t.Fatal("irrelevant branch values prevented the failure-only proof")
	}
}

func TestValidateFailureOnlyIslandResultV2(t *testing.T) {
	source := strings.Replace(throwingIslandResultValidationSourceV2,
		"        let box: Box = Box(owner: core.island_new(64))\n"+
			"        if fail:\n            throw 1\n        return box",
		"        throw 1", 1)
	for _, mutation := range []string{"none", "status", "capability", "missing-plan", "call-status"} {
		t.Run(mutation, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, source)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatal(err)
			}
			changed := mutation == "none"
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				for index := range fn.Instrs {
					instr := &fn.Instrs[index]
					if fn.Name == "make" && instr.Kind == ir.IRConstI32 {
						if mutation == "status" && instr.Imm == 1 {
							instr.Imm, changed = 0, true
						}
						if mutation == "capability" && instr.Imm == 0 {
							instr.Imm, changed = 7, true
						}
					}
					if instr.Kind == ir.IRCall && instr.Name == "make" {
						if len(instr.IslandResultPlansV2) != 1 {
							t.Fatal("missing caller result authority")
						}
						if mutation == "missing-plan" {
							instr.ReleaseProducePlan = ir.IRReleasePlanRefV1{}
							instr.IslandResultPlansV2 = nil
							changed = true
						}
						if mutation == "call-status" {
							instr.IslandResultPlansV2[0].StatusSlot = 0
							changed = true
						}
					}
				}
			}
			if !changed {
				t.Fatal("mutation did not find its operand")
			}
			err := ValidateAllocationLowering(plan, program)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("failure-only result validation: %v", err)
			}
		})
	}
}

func TestFailedIslandCallDoesNotRevivePriorLifetimeV2(t *testing.T) {
	for _, failureOnly := range []bool{false, true} {
		source := throwingIslandResultValidationSourceV2
		if failureOnly {
			source = strings.Replace(source,
				"        if fail:\n            throw 1\n        return box", "        throw 1", 1)
		}
		plan, program := islandCallLifetimeProgramV2(t, source)
		calls := newIslandCallLifetimesV2(plan, program)
		var fn ir.IRFunc
		for _, candidate := range program.Funcs {
			if candidate.Name == "inspect" {
				fn = candidate
			}
		}
		found := false
		for index, instr := range fn.Instrs {
			if instr.Kind != ir.IRCall || instr.Name != "make" {
				continue
			}
			found = true
			tag := islandResultHandleTagV2(fn.Name, index, instr.IslandResultPlansV2[0].Slot)
			cur := islandLifetimeState{idx: index, stack: make([]string, instr.ArgSlots),
				locals: make([]string, fn.LocalSlots), freed: map[string]bool{tag: true}}
			next, err := stepExplicitIslandLifetimeState(fn, cur, nil, nil, nil, calls)
			want := 2
			if failureOnly {
				want = 1
			}
			if err != nil || len(next) != want {
				t.Fatalf("call outcomes: %d, %v", len(next), err)
			}
			for _, state := range next {
				status, known := islandI32ConstValue(state.stack[instr.RetSlots-1])
				if !known || state.freed[tag] != (status == 1) {
					t.Fatalf("prior lifetime: status=%d known=%t freed=%t", status, known, state.freed[tag])
				}
			}
		}
		if !found {
			t.Fatal("missing result call")
		}
	}
}
