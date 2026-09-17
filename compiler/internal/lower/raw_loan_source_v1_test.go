package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
)

func TestRawLoanV1RejectsForgedInstructionGroups(t *testing.T) {
	for _, mutation := range []string{
		"base-slot", "usable-slot", "pointer-slot", "capability", "legacy-opcode",
		"missing-marker", "erased-markers", "projection-input", "alias-input",
		"alias-output", "clear-value", "clear-local", "missing-clear", "duplicate-group",
		"unplanned-read", "unplanned-write", "unplanned-access", "hidden-marker",
	} {
		t.Run(mutation, func(t *testing.T) {
			result := lowerRawAllocationTextV1(t, rawLoanSourceV1)
			fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
			f := result.releaseVerifier.function(fn.Name)
			access, projection, alias, clear := -1, -1, -1, -1
			for index, instr := range fn.Instrs {
				if instr.RawLoanGroupV1 == "" {
					continue
				}
				group := f.rawLoanGroupsV1[instr.RawLoanGroupV1]
				if instr.Kind.IsRawScalarAccessV1() && access < 0 {
					access = index
				}
				if instr.Kind == ir.IRLoadLocal && group.birth != "" {
					if f.rawLoansV1[group.birth].parent == "" {
						projection = index
					} else {
						alias = index
					}
				}
				if instr.Kind == ir.IRConstU64 && group.clear != "" {
					clear = index
				}
			}
			if access < 0 || projection < 0 || alias < 0 || clear < 0 {
				t.Fatal("incomplete source loan fixture")
			}
			start := access + 1 - len(f.rawLoanGroupsV1[fn.Instrs[access].RawLoanGroupV1].instrs)
			loan := f.rawLoansV1["local:address"]
			switch mutation {
			case "base-slot":
				fn.Instrs[start].Local++
			case "usable-slot":
				fn.Instrs[start+1].Local++
			case "pointer-slot":
				fn.Instrs[start+2].Local++
			case "capability":
				fn.Instrs[access-1].Local++
			case "legacy-opcode":
				fn.Instrs[access].Kind = ir.IRMemReadI32
			case "missing-marker":
				fn.Instrs[start].RawLoanGroupV1 = ""
			case "erased-markers":
				for i := range fn.Instrs {
					fn.Instrs[i].RawLoanGroupV1 = ""
				}
			case "projection-input":
				fn.Instrs[projection].Local++
			case "alias-input":
				fn.Instrs[alias].Local++
			case "alias-output":
				fn.Instrs[alias+1].Local++
			case "clear-value":
				fn.Instrs[clear].ImmU64 = 1
			case "clear-local":
				fn.Instrs[clear+1].Local++
			case "missing-clear":
				fn.Instrs = append(fn.Instrs[:clear], fn.Instrs[clear+2:]...)
			case "duplicate-group":
				copy := append([]ir.IRInstr(nil), fn.Instrs[projection:projection+2]...)
				fn.Instrs = append(fn.Instrs, copy...)
			case "unplanned-read":
				fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: loan.local})
			case "unplanned-write":
				fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRStoreLocal, Local: loan.local})
			case "unplanned-access":
				fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRRawLoadI32V1})
			case "hidden-marker":
				fn.UsesInheritedMemoryBindingV3 = false
			}
			if err := f.validateIR(fn); err == nil {
				t.Fatal("forged raw loan passed source-bound instruction validation")
			}
			for i := range result.Program.Funcs {
				if result.Program.Funcs[i].Name == fn.Name {
					result.Program.Funcs[i] = fn
				}
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("forged raw loan passed final program verification")
			}
		})
	}
}

func TestRawLoanV1IncrementalReconstructsSourceWitness(t *testing.T) {
	for _, forged := range []bool{false, true} {
		previous := lowerRawAllocationTextV1(t, rawLoanSourceV1)
		if forged {
			for i := range previous.Program.Funcs {
				fn := &previous.Program.Funcs[i]
				for j := range fn.Instrs {
					if fn.Instrs[j].Kind.IsRawScalarAccessV1() {
						fn.Instrs[j-1].Local++
						break
					}
				}
			}
		}
		checked := checkCallableProgram(t, rawLoanSourceV1)
		options := Options{Target: "linux-x64", PhysicalOwnerTokenABI: true,
			InheritedMemoryCallABIV3: true, CanonicalReleaseLowering: true}
		state, err := memorypipeline.Build(checked,
			memorypipeline.Options{AllocPlan: allocationPlannerOptions(options)})
		if err != nil {
			t.Fatal(err)
		}
		result, err := LowerPlannedProgramIncrementalFunctions(
			checked, state.Plan, options, previous, map[string]bool{}, nil,
		)
		if forged {
			if err == nil {
				t.Fatal("cached raw loan IR supplied its own forged capability witness")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(previous.Program, result.Program) {
			t.Fatal("unchanged raw loan source did not preserve cached IR")
		}
		if err := result.VerifyCanonicalReleaseV1(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRawLoanV1CFGCannotMoveIntactClearingAfterOwnerCleanup(t *testing.T) {
	result := lowerRawAllocationTextV1(t, rawLoanSourceV1)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	f := result.releaseVerifier.function(fn.Name)
	var kept, moved []ir.IRInstr
	for _, instr := range fn.Instrs {
		if strings.HasPrefix(instr.RawLoanGroupV1, "raw-loan-clear:return:") ||
			strings.HasPrefix(instr.RawLoanGroupV1, "raw-loan-clear:owner-drop:") {
			moved = append(moved, instr)
		} else {
			kept = append(kept, instr)
		}
	}
	if len(moved) != 8 {
		t.Fatalf("expected return and owner loan clear groups, got %d instructions", len(moved))
	}
	fn.Instrs = append(kept, moved...)
	if _, err := f.verifyRawLoanGroupsV1(fn); err != nil {
		t.Fatalf("mutation should preserve each group and their relative order: %v", err)
	}
	if err := f.verifyRawOwnerIRCFGV1(fn); err == nil ||
		!strings.Contains(err.Error(), "owner cleanup precedes loan clearing") {
		t.Fatalf("CFG accepted intact loan clearing after owner cleanup: %v", err)
	}
}
