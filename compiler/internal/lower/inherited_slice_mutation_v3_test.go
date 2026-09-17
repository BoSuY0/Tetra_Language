package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestInheritedSliceResultV3RejectsChangedLifecycle(t *testing.T) {
	for _, mutation := range []string{"birth-token", "birth-header", "return-header", "return-token",
		"callee", "call-width", "hidden-domain", "capture-token", "capture-header",
		"return-plan", "erase-marker", "missing-instruction", "duplicate-instruction"} {
		t.Run(mutation, func(t *testing.T) {
			result := inheritedAggregatePipelineV3(t, inheritedSliceResultSourceV3)
			target := "produce"
			if mutation == "callee" || mutation == "call-width" || mutation == "hidden-domain" ||
				mutation == "capture-token" || mutation == "capture-header" {
				target = "exercise"
			}
			var fn *ir.IRFunc
			for index := range result.Program.Funcs {
				if result.Program.Funcs[index].Name == target {
					fn = &result.Program.Funcs[index]
				}
			}
			if fn == nil {
				t.Fatal("missing mutation target")
			}
			changed := false
			for index := 0; index < len(fn.Instrs) && !changed; index++ {
				instr := &fn.Instrs[index]
				marked := strings.HasPrefix(instr.ReleaseInstallSource, "slice-lifecycle:")
				switch mutation {
				case "birth-token":
					if instr.Kind == ir.IRMakeSliceU8 {
						instr.OwnerTokenLocal++
						changed = true
					}
				case "birth-header", "capture-header":
					if instr.Kind == ir.IRStoreLocal && marked &&
						(index == 0 || fn.Instrs[index-1].Kind != ir.IRCall) {
						instr.Local++
						changed = true
					}
				case "return-header":
					if marked && instr.Kind == ir.IRLoadLocal {
						instr.Local++
						changed = true
					}
				case "return-token":
					if instr.Kind == ir.IRReturn && instr.HasOwnerToken && index > 0 {
						fn.Instrs[index-1].Local++
						changed = true
					}
				case "callee", "call-width", "capture-token":
					if instr.Kind == ir.IRCall && instr.Name == "forward" {
						switch mutation {
						case "callee":
							instr.Name = "forged"
						case "call-width":
							instr.RetSlots--
						case "capture-token":
							fn.Instrs[index+1].Local++
						}
						changed = true
					}
				case "hidden-domain":
					if marked && instr.Kind == ir.IRLoadLocal && instr.Local == 0 {
						instr.Local = 1
						changed = true
					}
				case "return-plan":
					if instr.Kind == ir.IRReturn && instr.HasOwnerToken {
						instr.ReleaseTransferPlan.BindingID = "forged"
						changed = true
					}
				case "erase-marker", "missing-instruction", "duplicate-instruction":
					if marked {
						switch mutation {
						case "erase-marker":
							instr.ReleaseInstallSource = ""
						case "missing-instruction":
							fn.Instrs = append(fn.Instrs[:index], fn.Instrs[index+1:]...)
						case "duplicate-instruction":
							prefix := append([]ir.IRInstr(nil), fn.Instrs[:index]...)
							prefix = append(prefix, *instr)
							fn.Instrs = append(prefix, fn.Instrs[index:]...)
						}
						changed = true
					}
				}
			}
			if !changed {
				t.Fatal("mutation did not change a lifecycle instruction")
			}
			if result.releaseVerifier.function(target).validateIR(*fn) == nil {
				t.Fatal("independent verifier accepted changed result ownership")
			}
			if result.VerifyCanonicalReleaseV1() == nil {
				t.Fatal("final verifier accepted changed result ownership")
			}
		})
	}
}

func TestInheritedSliceResultV3IncrementalWitness(t *testing.T) {
	prior := inheritedAggregatePipelineV3(t, inheritedSliceResultSourceV3)
	source := strings.ReplaceAll(inheritedSliceResultSourceV3, ") -> Int:", ") -> Int uses mem:")
	checked, state := aggregateLocalSourceInputV1(t, source)
	options := Options{Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true, InheritedMemoryCallABIV3: true}
	reused, err := LowerPlannedProgramIncrementalFunctions(
		checked, state.Plan, options, prior, map[string]bool{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(prior.Program.Funcs, reused.Program.Funcs) {
		t.Fatal("incremental lowering changed unchanged source")
	}
	if err := reused.VerifyCanonicalReleaseV1(); err != nil {
		t.Fatal(err)
	}
	for fi := range prior.Program.Funcs {
		for ii := range prior.Program.Funcs[fi].Instrs {
			instr := &prior.Program.Funcs[fi].Instrs[ii]
			if instr.Kind == ir.IRStoreLocal &&
				strings.HasPrefix(instr.ReleaseInstallSource, "slice-lifecycle:") {
				instr.Local++
				checked, state = aggregateLocalSourceInputV1(t, source)
				_, err = LowerPlannedProgramIncrementalFunctions(
					checked, state.Plan, options, prior, map[string]bool{}, nil)
				if err == nil {
					t.Fatal("incremental lowering reused forged result headers")
				}
				return
			}
		}
	}
	t.Fatal("missing result header publication")
}
