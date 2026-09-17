package lower

import (
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

func TestAggregateStageCleanupRequiresExactPlan(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t, aggregateStageCleanupSourceV1)
	original, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"valid", "missing-marker", "missing-stage", "duplicate-stage", "stage-order",
		"stage-binding", "stage-operation", "stage-path", "missing-leaf", "wrong-leaf",
		"missing-terminal", "wrong-source", "wrong-owner", "wrong-descriptor",
		"leaf-order", "after-terminal", "duplicate-cleanup", "missing-stage-operation",
	} {
		t.Run(change, func(t *testing.T) {
			candidate := *original
			candidate.Funcs = append([]plir.Function(nil), original.Funcs...)
			for i := range candidate.Funcs {
				fn := &candidate.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				data, marshalErr := json.Marshal(struct {
					Ops     []plir.Operation
					Cleanup []plir.CleanupAction
				}{fn.Ops, fn.CleanupPlan})
				if marshalErr != nil {
					t.Fatal(marshalErr)
				}
				var copy struct {
					Ops     []plir.Operation
					Cleanup []plir.CleanupAction
				}
				if err := json.Unmarshal(data, &copy); err != nil {
					t.Fatal(err)
				}
				fn.Ops, fn.CleanupPlan = copy.Ops, copy.Cleanup
				if len(fn.CleanupPlan) != 5 || len(fn.CleanupPlan[4].AggregateFieldCleanup) != 2 {
					t.Fatal("fixture does not have exact mixed cleanup")
				}
				root := &fn.CleanupPlan[4]
				switch change {
				case "missing-marker":
					root.AggregateFieldCleanup = nil
				case "missing-stage":
					root.AggregateFieldCleanup = root.AggregateFieldCleanup[:1]
				case "duplicate-stage":
					root.AggregateFieldCleanup[1] = root.AggregateFieldCleanup[0]
				case "stage-order":
					root.AggregateFieldCleanup[0], root.AggregateFieldCleanup[1] =
						root.AggregateFieldCleanup[1], root.AggregateFieldCleanup[0]
				case "stage-binding":
					root.AggregateFieldCleanup[0].BindingID = root.ReleaseBindingID
				case "stage-operation":
					root.AggregateFieldCleanup[0].OperationID = "missing"
				case "stage-path":
					root.AggregateFieldCleanup[0].LeafPath = "third"
				case "missing-leaf":
					fn.CleanupPlan = append(fn.CleanupPlan[:2], fn.CleanupPlan[3:]...)
				case "wrong-leaf":
					fn.CleanupPlan[2].LeafPath = "third"
				case "missing-terminal":
					fn.CleanupPlan = fn.CleanupPlan[:4]
				case "wrong-source":
					fn.CleanupPlan[2].Source = "block@other:1:1"
				case "wrong-owner":
					fn.CleanupPlan[2].OwnerPath = "outside"
				case "wrong-descriptor":
					fn.CleanupPlan[2].ReleaseDescriptorID = fn.CleanupPlan[1].ReleaseDescriptorID
				case "leaf-order":
					fn.CleanupPlan[1], fn.CleanupPlan[3] = fn.CleanupPlan[3], fn.CleanupPlan[1]
				case "after-terminal":
					fn.CleanupPlan[3], fn.CleanupPlan[4] = fn.CleanupPlan[4], fn.CleanupPlan[3]
				case "duplicate-cleanup":
					fn.CleanupPlan = append(fn.CleanupPlan, fn.CleanupPlan[1])
				case "missing-stage-operation":
					for j := range fn.Ops {
						if fn.Ops[j].AggregateFieldStage != nil {
							fn.Ops[j].AggregateFieldStage = nil
							break
						}
					}
				}
				// Recompute the digest so rejection must come from the ownership proof.
				for j := range fn.CleanupPlan {
					fn.CleanupPlan[j].Order = j
				}
				fn.CleanupDigest, err = plir.CleanupPlanDigest(fn.CleanupPlan)
				if err != nil {
					t.Fatal(err)
				}
				proofErr := plir.VerifyAggregateFieldRestoresV1(*fn, candidate.ReleaseDescriptorPool)
				if change != "duplicate-cleanup" && (proofErr == nil) != (change == "valid") {
					t.Fatalf("%s isolated cleanup proof: %v", change, proofErr)
				}
			}
			verifyErr := plir.VerifyProgram(&candidate)
			if (verifyErr == nil) != (change == "valid") {
				t.Fatalf("%s complete cleanup proof: %v", change, verifyErr)
			}
		})
	}
}

func TestAggregateStageCleanupRejectsChangedNativeCleanup(t *testing.T) {
	for _, change := range []string{"state", "staged-token", "leaf-order"} {
		t.Run(change, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, aggregateStageCleanupSourceV1)
			proof := result.releaseVerifier.function("exercise")
			changed := false
			for i := range result.Program.Funcs {
				fn := &result.Program.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				first, last := -1, -1
				for j := range fn.Instrs {
					instr := &fn.Instrs[j]
					plan := proof.expected[instr.ReleasePlan.PlanID]
					if instr.Kind != ir.IRDropOwned {
						continue
					}
					if change == "state" && plan.ActionID == "cleanup:2" {
						for k := j - 1; k >= 0; k-- {
							if fn.Instrs[k].Kind == ir.IRClearBitI64 {
								fn.Instrs[k].Imm = (fn.Instrs[k].Imm + 1) % 64
								changed = true
								break
							}
						}
						break
					}
					if plan.ActionID == "cleanup:1" {
						first = j - 1
						if change == "staged-token" {
							instr.OwnerTokenLocal++
							changed = true
							break
						}
					} else if plan.ActionID == "cleanup:3" {
						last = j - 1
					}
				}
				if change == "leaf-order" && first >= 0 && last >= 0 {
					for offset := 0; offset < 3; offset++ {
						fn.Instrs[first+offset], fn.Instrs[last+offset] =
							fn.Instrs[last+offset], fn.Instrs[first+offset]
					}
					changed = true
				}
			}
			if !changed {
				t.Fatal("fixture lacks native cleanup mutation target")
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("final verifier accepted corrupted staged cleanup")
			}
			checked, state := aggregateLocalSourceInputV1(t, aggregateStageCleanupSourceV1)
			_, err := LowerPlannedProgramIncrementalFunctions(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			}, result, map[string]bool{}, nil)
			if err == nil {
				t.Fatal("cache verifier accepted corrupted staged cleanup")
			}
		})
	}
}
