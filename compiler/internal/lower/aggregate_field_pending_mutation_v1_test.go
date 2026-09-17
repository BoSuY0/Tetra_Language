package lower

import (
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

func TestAggregateFieldPendingRejectsChangedProvenance(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t, AggregateFieldPendingSourceForTest())
	original, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"valid", "missing-marker", "old-origin", "leaf", "drop-operation", "drop-binding",
		"drop-source", "drop-role", "missing-drop", "source-input", "destination", "sibling-token",
		"sibling-origin", "sibling-path", "missing-sibling", "duplicate-leaf", "replacement-token",
		"replacement-origin", "replacement-old-binding", "claim-before-install", "old-token",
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
				for index := range fn.Ops {
					op := &fn.Ops[index]
					if op.AggregateFieldReplacement == nil {
						continue
					}
					found = true
					drop := &fn.Ops[index-1]
					switch change {
					case "old-token":
						for j := range fn.Ops {
							if fn.Ops[j].ID == op.AggregateFieldReplacement.PreviousOrigin {
								fn.Ops[j].AggregateConstructor[0].SourceTokenValueID = "unrelated"
							}
						}
					case "missing-marker":
						op.AggregateFieldReplacement = nil
					case "old-origin":
						op.AggregateFieldReplacement.PreviousOrigin = op.ID
					case "leaf":
						op.AggregateFieldReplacement.LeafPath = "second"
					case "drop-operation":
						op.AggregateFieldReplacement.DropOperation = "unrelated"
					case "drop-binding":
						drop.ReleaseUses[0].BindingID = op.AggregateConstructor[1].SourceBindingID
					case "drop-source":
						drop.Source = "unrelated"
					case "drop-role":
						drop.ReleaseUses[0].Role = plir.ReleaseUseTransfer
					case "source-input":
						op.Inputs[1] = op.Inputs[0]
					case "destination":
						op.Outputs[0] = "unrelated"
					case "sibling-token":
						op.AggregateConstructor[1].SourceTokenValueID = "unrelated"
					case "sibling-origin":
						op.AggregateConstructor[1].SourceOrigin = ""
					case "sibling-path":
						op.AggregateConstructor[1].SourceLeafPath = "first"
					case "missing-sibling":
						op.AggregateConstructor = op.AggregateConstructor[:1]
					case "duplicate-leaf":
						op.AggregateConstructor[1] = op.AggregateConstructor[0]
					case "replacement-token":
						op.AggregateConstructor[0].SourceTokenValueID = "unrelated"
					case "replacement-origin":
						op.AggregateConstructor[0].SourceOrigin = op.AggregateFieldReplacement.PreviousOrigin
					case "replacement-old-binding":
						op.AggregateConstructor[0].SourceBindingID = drop.ReleaseUses[0].BindingID
					}
					// Keep the downstream claim in sync. The constructor-delta proof
					// must reject forged provenance even when the claim repeats it.
					for j := index + 1; j < len(fn.Ops); j++ {
						if fn.Ops[j].AggregateOrigin == op.ID {
							for k, row := range fn.Ops[j].AggregateTransfers {
								for _, constructed := range op.AggregateConstructor {
									if constructed.TargetLeafPath == row.TargetLeafPath {
										fn.Ops[j].AggregateTransfers[k] = constructed
									}
								}
							}
							if change == "claim-before-install" {
								fn.Ops[j], fn.Ops[index] = fn.Ops[index], fn.Ops[j]
							}
							break
						}
					}
					if change == "missing-drop" {
						fn.Ops = append(fn.Ops[:index-1], fn.Ops[index:]...)
					}
					break
				}
			}
			if !found {
				t.Fatal("source has no field replacement proof")
			}
			err := plir.VerifyProgram(&candidate)
			if (err == nil) != (change == "valid") {
				t.Fatalf("%s field continuity proof: %v", change, err)
			}
		})
	}
}

func TestAggregateFieldPendingRejectsChangedNativeWriteback(t *testing.T) {
	for _, change := range []string{"stage", "destination", "missing", "drop-token", "reorder"} {
		t.Run(change, func(t *testing.T) {
			source := AggregateFieldPendingSourceForTest()
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			found := false
			for i := range result.Program.Funcs {
				fn := &result.Program.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				var positions []int
				for j, instr := range fn.Instrs {
					if instr.ReleaseInstallSource != "" {
						positions = append(positions, j)
					}
				}
				if len(positions) == 0 {
					t.Fatal("field writeback has no source-bound native group")
				}
				found = true
				first, last := positions[0], positions[len(positions)-1]
				switch change {
				case "stage":
					fn.Instrs[first].Local++
				case "destination":
					fn.Instrs[last].Local++
				case "missing":
					fn.Instrs = append(fn.Instrs[:last], fn.Instrs[last+1:]...)
				case "reorder":
					fn.Instrs[first], fn.Instrs[last] = fn.Instrs[last], fn.Instrs[first]
				case "drop-token":
					for j := first; j <= last; j++ {
						if fn.Instrs[j].Kind == ir.IRDropOwned {
							fn.Instrs[j].OwnerTokenLocal++
							break
						}
					}
				}
			}
			if !found {
				t.Fatal("source function absent")
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("final verification accepted corrupt field writeback")
			}
			checked, state := aggregateLocalSourceInputV1(t, source)
			_, err := LowerPlannedProgramIncrementalFunctions(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			}, result, map[string]bool{}, nil)
			if err == nil {
				t.Fatal("cached verification accepted corrupt field writeback")
			}
		})
	}
}
