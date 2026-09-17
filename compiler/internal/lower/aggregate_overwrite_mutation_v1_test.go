package lower

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

func TestAggregateOverwriteRejectsBrokenContinuity(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t,
		AggregateLocalReinitSourceForTest("    drop(pair.first)\n"))
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	var original plir.Function
	for _, fn := range program.Funcs {
		if fn.Name == "exercise" {
			original = fn
		}
	}
	for _, change := range []string{
		"valid", "missing-marker", "origin", "constructor", "install", "install-source",
		"claim-origin", "claim-generation", "duplicate-claim",
	} {
		t.Run(change, func(t *testing.T) {
			data, err := json.Marshal(original.Ops)
			if err != nil {
				t.Fatal(err)
			}
			fn := original
			fn.Ops = nil
			if err := json.Unmarshal(data, &fn.Ops); err != nil {
				t.Fatal(err)
			}
			index := -1
			for i, op := range fn.Ops {
				if op.AggregateOverwriteOrigin != "" {
					index = i
					break
				}
			}
			if index < 0 {
				t.Fatal("source has no overwrite proof")
			}
			op := &fn.Ops[index]
			switch change {
			case "missing-marker":
				op.AggregateOverwriteOrigin = ""
			case "origin":
				op.AggregateOverwriteOrigin = "unrelated"
			case "constructor":
				fn.Ops[index-1].Outputs[0] = "unrelated"
			case "install":
				fn.Ops[index+1].Kind = plir.OpAggregate
			case "install-source":
				fn.Ops[index+1].Source = "unrelated"
			case "claim-origin", "claim-generation", "duplicate-claim":
				for i := index + 2; i < len(fn.Ops); i++ {
					claim := &fn.Ops[i]
					if claim.AggregateOrigin != op.AggregateOverwriteOrigin {
						continue
					}
					if change == "claim-origin" {
						claim.AggregateOrigin = "unrelated"
					} else if change == "duplicate-claim" {
						fn.Ops = append(fn.Ops, *claim)
					} else {
						for j := range claim.ReleaseUses {
							if claim.ReleaseUses[j].Role == plir.ReleaseUseProduce {
								claim.ReleaseUses[j].BindingID = op.ReleaseUses[0].BindingID
							}
						}
					}
					break
				}
			}
			candidate := *program
			candidate.Funcs = append([]plir.Function(nil), program.Funcs...)
			for i := range candidate.Funcs {
				if candidate.Funcs[i].Name == fn.Name {
					candidate.Funcs[i] = fn
				}
			}
			err = plir.VerifyProgram(&candidate)
			if (err == nil) != (change == "valid") {
				t.Fatalf("%s continuity result: %v", change, err)
			}
		})
	}
}

func TestAggregateOverwriteRejectsChangedNativeInstallation(t *testing.T) {
	for _, prior := range []string{"", "    drop(pair.first)\n", "    drop(pair)\n"} {
		for _, change := range []string{"stage", "install", "missing", "duplicate"} {
			t.Run(prior+change, func(t *testing.T) {
				source := AggregateLocalReinitSourceForTest(prior)
				result, _ := AggregateLocalSourcePipelineForTest(t, source)
				proof := result.releaseVerifier.function("exercise")
				var expected []ir.IRInstr
				for _, group := range proof.aggregateOverwriteGroupsV1 {
					expected = group
				}
				changed := false
				for i := range result.Program.Funcs {
					fn := &result.Program.Funcs[i]
					if fn.Name != "exercise" {
						continue
					}
					for start := 0; start+len(expected) <= len(fn.Instrs); start++ {
						if len(expected) == 0 || !reflect.DeepEqual(fn.Instrs[start:start+len(expected)], expected) {
							continue
						}
						switch change {
						case "stage":
							for offset, instr := range expected {
								if instr.Kind == ir.IRStoreLocal {
									fn.Instrs[start+offset].Local--
									break
								}
							}
						case "install":
							fn.Instrs[start+len(expected)-1].Local++
						case "missing":
							fn.Instrs = append(fn.Instrs[:start], fn.Instrs[start+len(expected):]...)
						case "duplicate":
							fn.Instrs = append(fn.Instrs, expected...)
						}
						changed = true
						break
					}
				}
				if !changed {
					t.Fatal("no native installation group found")
				}
				if err := result.VerifyCanonicalReleaseV1(); err == nil {
					t.Fatalf("changed native installation verification result: %v", err)
				}
				for _, fn := range result.Program.Funcs {
					if fn.Name == "exercise" {
						err := proof.verifyAggregateOverwriteGroupsV1(fn)
						if err == nil || !strings.Contains(err.Error(), "source-bound installation") {
							t.Fatalf("changed installation group verification result: %v", err)
						}
					}
				}
				checked, state := aggregateLocalSourceInputV1(t, source)
				_, err := LowerPlannedProgramIncrementalFunctions(checked, state.Plan, Options{
					Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
				}, result, map[string]bool{}, nil)
				if err == nil {
					t.Fatalf("changed cached installation result: %v", err)
				}
			})
		}
	}
}
