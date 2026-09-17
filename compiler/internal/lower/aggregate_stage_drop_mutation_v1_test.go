package lower

import (
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

func TestAggregateStageDropRequiresExactRetirement(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t, AggregateStageDropCasesForTest()["repeat"])
	original, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"valid", "missing-marker", "old-root", "stage-id", "stage-binding", "stage-leaf",
		"input", "output", "kind", "role", "binding", "leaf-scope", "missing-use",
		"before-stage", "after-restage", "duplicate-drop",
	} {
		t.Run(change, func(t *testing.T) {
			candidate := *original
			candidate.Funcs = append([]plir.Function(nil), original.Funcs...)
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
				dropIndex, stageIndex, nextStage := -1, -1, -1
				for j, op := range fn.Ops {
					if op.AggregateStageDrop != nil && dropIndex < 0 {
						dropIndex = j
					}
				}
				if dropIndex < 0 {
					t.Fatal("fixture lacks stage retirement")
				}
				op := &fn.Ops[dropIndex]
				drop := op.AggregateStageDrop
				for j, prior := range fn.Ops {
					if prior.ID == drop.Stage.OperationID {
						stageIndex = j
					}
					if j > dropIndex && nextStage < 0 && prior.AggregateFieldStage != nil &&
						prior.AggregateFieldStage.LeafPath == drop.Stage.LeafPath {
						nextStage = j
					}
				}
				if stageIndex < 0 || nextStage < 0 {
					t.Fatal("fixture lacks stages on both sides of retirement")
				}
				switch change {
				case "missing-marker":
					op.AggregateStageDrop = nil
				case "old-root":
					drop.PreviousBindingID = drop.Stage.BindingID
				case "stage-id":
					drop.Stage.OperationID = fn.Ops[nextStage].ID
				case "stage-binding":
					drop.Stage.BindingID = drop.PreviousBindingID
				case "stage-leaf":
					drop.Stage.LeafPath = "fourth"
				case "input":
					op.Inputs[0] = "value.first"
				case "output":
					op.Outputs = []string{op.Inputs[0]}
				case "kind":
					op.Kind = plir.OpAggregate
				case "role":
					op.ReleaseUses[0].Role = plir.ReleaseUseTransfer
				case "binding":
					op.ReleaseUses[0].BindingID = drop.PreviousBindingID
				case "leaf-scope":
					op.ReleaseUses[0].LeafPath = drop.Stage.LeafPath
				case "missing-use":
					op.ReleaseUses = nil
				case "before-stage":
					fn.Ops[stageIndex], fn.Ops[dropIndex] = fn.Ops[dropIndex], fn.Ops[stageIndex]
				case "after-restage":
					fn.Ops[dropIndex], fn.Ops[nextStage] = fn.Ops[nextStage], fn.Ops[dropIndex]
				case "duplicate-drop":
					duplicate := *op
					duplicate.ID += ":duplicate"
					fn.Ops = append(fn.Ops, duplicate)
				}
				proofErr := plir.VerifyAggregateFieldRestoresV1(*fn, candidate.ReleaseDescriptorPool)
				if (proofErr == nil) != (change == "valid") {
					t.Fatalf("%s isolated stage retirement proof: %v", change, proofErr)
				}
			}
			verifyErr := plir.VerifyProgram(&candidate)
			if (verifyErr == nil) != (change == "valid") {
				t.Fatalf("%s complete stage retirement proof: %v", change, verifyErr)
			}
		})
	}
}

func TestAggregateStageDropRejectsChangedNativeRetirement(t *testing.T) {
	for _, change := range []string{"pointer", "token", "missing", "unprotected"} {
		t.Run(change, func(t *testing.T) {
			source := AggregateStageDropSourceForTest()
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			proof := result.releaseVerifier.function("exercise")
			dropSource := ""
			for key := range proof.stageDropsV1 {
				dropSource = key
			}
			changed := false
			for i := range result.Program.Funcs {
				fn := &result.Program.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				for j := range fn.Instrs {
					instr := &fn.Instrs[j]
					if dropSource == "" || instr.ReleaseInstallSource != dropSource {
						continue
					}
					switch {
					case change == "pointer" && instr.Kind == ir.IRLoadLocal:
						instr.Local++
					case change == "token" && instr.Kind == ir.IRDropOwned:
						instr.OwnerTokenLocal++
					case change == "missing" && instr.Kind == ir.IRReleaseAllocation:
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
				t.Fatal("fixture lacks exact native staged retirement")
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("final verifier accepted corrupted staged retirement")
			}
			checked, state := aggregateLocalSourceInputV1(t, source)
			_, err := LowerPlannedProgramIncrementalFunctions(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			}, result, map[string]bool{}, nil)
			if err == nil {
				t.Fatal("cache verifier accepted corrupted staged retirement")
			}
		})
	}
}
