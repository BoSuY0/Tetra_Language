package lower

import (
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

func TestAggregateFieldsRestoreRequiresExactStages(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t, AggregateFieldsRestoreCasesForTest()["wide-65"])
	original, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"valid", "missing-marker", "stage-input", "stage-output", "stage-root", "stage-leaf",
		"stage-releases", "missing-stage", "duplicate-stage", "stage-reference", "stage-binding",
		"stage-order", "stage-after-claim", "missing-transfer", "claim-input", "claim-old-root",
		"duplicate-allocation", "duplicate-token",
	} {
		t.Run(change, func(t *testing.T) {
			candidate := *original
			candidate.Funcs = append([]plir.Function(nil), original.Funcs...)
			found := false
			for i := range candidate.Funcs {
				fn := &candidate.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				data, err := json.Marshal(fn.Ops)
				if err != nil {
					t.Fatal(err)
				}
				fn.Ops = nil
				if err := json.Unmarshal(data, &fn.Ops); err != nil {
					t.Fatal(err)
				}
				data, err = json.Marshal(fn.ReleaseBindings)
				if err != nil {
					t.Fatal(err)
				}
				fn.ReleaseBindings = nil
				if err := json.Unmarshal(data, &fn.ReleaseBindings); err != nil {
					t.Fatal(err)
				}
				stageIndex, claimIndex := -1, -1
				for j, op := range fn.Ops {
					if op.AggregateFieldStage != nil && stageIndex < 0 {
						stageIndex = j
					}
					if op.AggregateFieldRestore != nil && len(op.AggregateFieldRestore.Stages) == 2 {
						claimIndex = j
					}
				}
				if stageIndex < 0 || claimIndex < 0 {
					t.Fatal("fixture lacks two preceding stages and their complete claim")
				}
				found = true
				stage, claim := &fn.Ops[stageIndex], &fn.Ops[claimIndex]
				restore := claim.AggregateFieldRestore
				switch change {
				case "missing-marker":
					stage.AggregateFieldStage = nil
				case "stage-input":
					stage.Inputs[1] = stage.Inputs[0]
				case "stage-output":
					stage.Outputs[0] = "unrelated"
				case "stage-root":
					stage.AggregateFieldStage.PreviousBindingID = restore.ReplacementBindingID
				case "stage-leaf":
					stage.AggregateFieldStage.LeafPath = "f12"
				case "stage-releases":
					stage.ReleaseUses = append(stage.ReleaseUses, claim.ReleaseUses[0])
				case "missing-stage":
					restore.Stages = restore.Stages[:1]
				case "duplicate-stage":
					restore.Stages[1] = restore.Stages[0]
				case "stage-reference":
					restore.Stages[0].OperationID = claim.ID
				case "stage-binding":
					restore.Stages[0].BindingID = restore.ReplacementBindingID
				case "stage-order":
					restore.Stages[0], restore.Stages[1] = restore.Stages[1], restore.Stages[0]
				case "stage-after-claim":
					fn.Ops[stageIndex], fn.Ops[claimIndex] = fn.Ops[claimIndex], fn.Ops[stageIndex]
				case "missing-transfer":
					claim.ReleaseUses = claim.ReleaseUses[1:]
				case "claim-input":
					claim.Inputs[2] = claim.Inputs[1]
				case "claim-old-root":
					restore.PreviousBindingID = restore.ReplacementBindingID
				case "duplicate-allocation", "duplicate-token":
					var first, second *plir.ReleaseBindingV1
					for j := range fn.ReleaseBindings {
						binding := &fn.ReleaseBindings[j]
						if binding.ID == restore.Stages[0].BindingID {
							first = binding
						} else if binding.ID == restore.Stages[1].BindingID {
							second = binding
						}
					}
					if first == nil || second == nil {
						t.Fatal("fixture lacks distinct staged bindings")
					}
					if change == "duplicate-allocation" {
						second.Tokens[0].Allocation = first.Tokens[0].Allocation
					} else {
						second.Tokens[0].TokenValueID = first.Tokens[0].TokenValueID
					}
				}
				err = plir.VerifyAggregateFieldRestoresV1(*fn, candidate.ReleaseDescriptorPool)
				if (err == nil) != (change == "valid") {
					t.Fatalf("%s isolated staged restoration proof: %v", change, err)
				}
			}
			if !found {
				t.Fatal("fixture has no restoration function")
			}
			err := plir.VerifyProgram(&candidate)
			if (err == nil) != (change == "valid") {
				t.Fatalf("%s complete staged restoration proof: %v", change, err)
			}
		})
	}
}

func TestAggregateFieldsRestoreRejectsChangedNativeStage(t *testing.T) {
	for _, change := range []string{"source", "destination", "missing", "unprotected"} {
		t.Run(change, func(t *testing.T) {
			source := AggregateFieldsRestoreSourceForTest()
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			proof := result.releaseVerifier.function("exercise")
			stageSource := ""
			for key := range proof.fieldStagesV1 {
				stageSource = key
			}
			changed := false
			for i := range result.Program.Funcs {
				fn := &result.Program.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				for j := range fn.Instrs {
					instr := &fn.Instrs[j]
					if stageSource == "" || instr.ReleaseInstallSource != stageSource {
						continue
					}
					switch {
					case change == "source" && instr.Kind == ir.IRLoadLocal:
						instr.Local++
					case change == "destination" && instr.Kind == ir.IRStoreLocal:
						instr.Local++
					case change == "missing":
						fn.Instrs = append(fn.Instrs[:j], fn.Instrs[j+1:]...)
					case change == "unprotected":
						instr.ReleaseInstallSource = ""
					default:
						continue
					}
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("fixture has no matching staged installation instruction")
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("final proof accepted a corrupt intermediate field write")
			}
			checked, state := aggregateLocalSourceInputV1(t, source)
			_, err := LowerPlannedProgramIncrementalFunctions(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			}, result, map[string]bool{}, nil)
			if err == nil {
				t.Fatal("cache proof accepted a corrupt intermediate field write")
			}
		})
	}
}
