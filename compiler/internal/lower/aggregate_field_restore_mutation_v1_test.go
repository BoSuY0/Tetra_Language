package lower

import (
	"encoding/json"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

func TestAggregateFieldRestoreRequiresCompleteAuthority(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t, AggregateFieldRestoreSourceForTest())
	original, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"valid", "missing-marker", "previous-binding", "replacement-binding", "wrong-leaf",
		"missing-drop", "wrong-prior-drop", "whole-prior-drop", "missing-transfer",
		"duplicate-transfer", "wrong-output", "wrong-input", "old-token-id",
		"retired-allocation", "sibling-allocation", "old-state", "clear-state", "old-birth",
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
				ops, _ := json.Marshal(fn.Ops)
				bindings, _ := json.Marshal(fn.ReleaseBindings)
				fn.Ops, fn.ReleaseBindings = nil, nil
				if err := json.Unmarshal(ops, &fn.Ops); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(bindings, &fn.ReleaseBindings); err != nil {
					t.Fatal(err)
				}
				for index := range fn.Ops {
					op := &fn.Ops[index]
					restore := op.AggregateFieldRestore
					if restore == nil {
						continue
					}
					found = true
					var old, next, target *plir.ReleaseBindingV1
					for j := range fn.ReleaseBindings {
						binding := &fn.ReleaseBindings[j]
						switch binding.ID {
						case restore.PreviousBindingID:
							old = binding
						case restore.ReplacementBindingID:
							next = binding
						}
						if binding.BirthID == op.ID+":output:0" {
							target = binding
						}
					}
					if old == nil || next == nil || target == nil {
						t.Fatal("fixture lacks exact restoration bindings")
					}
					switch change {
					case "missing-marker":
						op.AggregateFieldRestore = nil
					case "previous-binding":
						restore.PreviousBindingID = target.ID
					case "replacement-binding":
						restore.ReplacementBindingID = old.ID
					case "wrong-leaf":
						restore.LeafPath = "second"
					case "missing-drop", "wrong-prior-drop", "whole-prior-drop":
						for j := 0; j < index; j++ {
							prior := &fn.Ops[j]
							if prior.Kind != plir.OpRelease || len(prior.ReleaseUses) != 1 ||
								prior.ReleaseUses[0].BindingID != old.ID {
								continue
							}
							if change == "missing-drop" {
								prior.ReleaseUses = nil
							} else if change == "wrong-prior-drop" {
								prior.ReleaseUses[0].LeafPath = "second"
							} else {
								prior.ReleaseUses[0].LeafPath = ""
							}
						}
					case "missing-transfer":
						op.ReleaseUses = op.ReleaseUses[1:]
					case "duplicate-transfer":
						op.ReleaseUses[1] = op.ReleaseUses[0]
					case "wrong-output":
						op.Outputs[0] = next.ValueID
					case "wrong-input":
						op.Inputs[1] = old.ValueID
					case "old-token-id":
						target.Tokens[0].TokenValueID = old.Tokens[0].TokenValueID
					case "retired-allocation", "sibling-allocation":
						for j := range target.Tokens {
							if change == "retired-allocation" && target.Tokens[j].LeafPath == restore.LeafPath {
								target.Tokens[j].Allocation = old.Tokens[j].Allocation
							} else if change == "sibling-allocation" &&
								target.Tokens[j].LeafPath != restore.LeafPath {
								target.Tokens[j].Allocation = next.Tokens[0].Allocation
							}
						}
					case "old-state":
						target.DropFlags[0].StateValueID = old.DropFlags[0].StateValueID
					case "clear-state":
						target.DropFlags[0].Mode = releasecontract.ReleaseDropFlagAlwaysClear
					case "old-birth":
						target.BirthID = old.BirthID
					}
					break
				}
				if change != "missing-marker" {
					err := plir.VerifyAggregateFieldRestoresV1(*fn, candidate.ReleaseDescriptorPool)
					if (err == nil) != (change == "valid") {
						t.Fatalf("%s isolated field restoration proof: %v", change, err)
					}
				}
			}
			if !found {
				t.Fatal("fixture did not restore a field")
			}
			err := plir.VerifyProgram(&candidate)
			if (err == nil) != (change == "valid") {
				t.Fatalf("%s complete field restoration proof: %v", change, err)
			}
		})
	}
}

func TestAggregateFieldRestoreRejectsChangedNativeState(t *testing.T) {
	changes := []string{"header", "source-token", "target-token", "state", "old-transfer"}
	for _, change := range changes {
		t.Run(change, func(t *testing.T) {
			source := AggregateFieldRestoreSourceForTest()
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			changed := false
			for i := range result.Program.Funcs {
				fn := &result.Program.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				for j := range fn.Instrs {
					instr := &fn.Instrs[j]
					if instr.ReleaseInstallSource == "" {
						continue
					}
					switch {
					case change == "header" && instr.Kind == ir.IRStoreLocal && !instr.HasOwnerToken:
						instr.Local++
					case change == "source-token" && instr.Kind == ir.IRLoadLocal && instr.HasOwnerToken:
						instr.Local++
					case change == "target-token" && instr.Kind == ir.IRStoreLocal && instr.HasOwnerToken:
						instr.Local++
					case change == "state" && instr.Kind == ir.IRConstU64:
						instr.ImmU64 = 0
					case change == "old-transfer" && instr.Kind == ir.IRStoreLocal &&
						instr.ReleaseTransferPlan.PlanID != "":
						instr.ReleaseTransferPlan = ir.IRReleasePlanRefV1{}
					default:
						continue
					}
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("no matching native restoration instruction")
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("final proof accepted corrupted field restoration")
			}
			checked, state := aggregateLocalSourceInputV1(t, source)
			_, err := LowerPlannedProgramIncrementalFunctions(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			}, result, map[string]bool{}, nil)
			if err == nil {
				t.Fatal("cache proof accepted corrupted field restoration")
			}
		})
	}
}

func TestAggregateFieldRestoreConsumeRequiresPrecedingClaim(t *testing.T) {
	source := AggregateFieldRestoreCasesForTest()["consume"]
	result, _ := AggregateLocalSourcePipelineForTest(t, source)
	proof := result.releaseVerifier.function("exercise")
	var expected []ir.IRInstr
	for _, claim := range proof.aggregateClaimsV1 {
		if claim.restore != nil {
			expected = claim.inputs
		}
	}
	if len(expected) == 0 {
		t.Fatal("fixture lacks its restoration claim")
	}
	for _, original := range result.Program.Funcs {
		if original.Name != "exercise" {
			continue
		}
		fn := original
		fn.Instrs = append([]ir.IRInstr(nil), original.Instrs...)
		moved := false
		for start := 0; start+len(expected) <= len(fn.Instrs); start++ {
			if reflect.DeepEqual(fn.Instrs[start:start+len(expected)], expected) {
				fn.Instrs = append(fn.Instrs[:start], fn.Instrs[start+len(expected):]...)
				fn.Instrs = append(fn.Instrs, expected...)
				moved = true
				break
			}
		}
		if !moved {
			t.Fatal("native claim group not found")
		}
		for index, instr := range fn.Instrs {
			if instr.Kind == ir.IRCall && instr.Name == "dispose" {
				if proof.validCompositeCallMetadataV1(fn, index, instr.ReleaseConsumePlan.PlanID) {
					t.Fatal("consume metadata accepted a restoration claim after the call")
				}
				return
			}
		}
	}
	t.Fatal("fixture has no consume call")
}
