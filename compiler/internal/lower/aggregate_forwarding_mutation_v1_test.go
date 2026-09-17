package lower

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/plir"
)

func TestAggregateReinitNestedRequiresExactForwardingProof(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t,
		AggregateReinitNestedSourceForTest("    drop(pair.first)\n"))
	original, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"valid", "missing-chain", "wrong-leaf", "wrong-token", "split-subtree",
		"partial-subtree", "missing-output", "claim-output", "parent-kind", "old-generation",
		"claim-position", "missing-transfer", "duplicate-produce",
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
				child, oldBinding := "", ""
				for _, op := range fn.Ops {
					if op.AggregateOverwriteOrigin != "" {
						child, oldBinding = op.AggregateOverwriteOrigin, op.ReleaseUses[0].BindingID
					}
				}
				parentIndex, claimIndex := -1, -1
				for j, op := range fn.Ops {
					for _, row := range op.AggregateConstructor {
						if row.SourceOrigin == child {
							parentIndex = j
						}
					}
				}
				if parentIndex >= 0 {
					for j, op := range fn.Ops {
						if op.AggregateOrigin == fn.Ops[parentIndex].ID {
							claimIndex = j
						}
					}
				}
				if parentIndex < 0 || claimIndex < 0 {
					t.Fatal("source has no forwarded generation")
				}
				parent, claim := &fn.Ops[parentIndex], &fn.Ops[claimIndex]
				firstPath := parent.AggregateConstructor[0].TargetLeafPath
				switch change {
				case "missing-chain":
					parent.AggregateConstructor[0].SourceOrigin = ""
				case "wrong-leaf":
					parent.AggregateConstructor[0].SourceLeafPath = "unknown"
				case "wrong-token":
					parent.AggregateConstructor[0].SourceTokenValueID = "unknown"
				case "split-subtree":
					parent.AggregateConstructor[0].TargetLeafPath =
						strings.Replace(firstPath, "value/", "other/", 1)
				case "missing-output":
					parent.Outputs = nil
				case "claim-output":
					claim.Outputs[0] = "unrelated"
				case "parent-kind":
					parent.Kind = plir.OpAssign
				case "old-generation":
					for j := range claim.ReleaseUses {
						if claim.ReleaseUses[j].Role == plir.ReleaseUseProduce {
							claim.ReleaseUses[j].BindingID = oldBinding
						}
					}
				case "missing-transfer":
					for j, use := range claim.ReleaseUses {
						if use.Role == plir.ReleaseUseTransfer {
							claim.ReleaseUses = append(claim.ReleaseUses[:j], claim.ReleaseUses[j+1:]...)
							break
						}
					}
				case "duplicate-produce":
					for _, use := range claim.ReleaseUses {
						if use.Role == plir.ReleaseUseProduce {
							claim.ReleaseUses = append(claim.ReleaseUses, use)
							break
						}
					}
				}
				for j := range claim.AggregateTransfers {
					if claim.AggregateTransfers[j].TargetLeafPath == firstPath {
						claim.AggregateTransfers[j] = parent.AggregateConstructor[0]
					}
				}
				if change == "partial-subtree" {
					parent.AggregateConstructor = parent.AggregateConstructor[1:]
					var kept []plir.ReleaseAggregateTransferV1
					for _, row := range claim.AggregateTransfers {
						if row.TargetLeafPath != firstPath {
							kept = append(kept, row)
						}
					}
					claim.AggregateTransfers = kept
				}
				if change == "claim-position" {
					fn.Ops[parentIndex], fn.Ops[claimIndex] = fn.Ops[claimIndex], fn.Ops[parentIndex]
				}
				err = plir.VerifyAggregateOverwriteContinuityV1(*fn)
				if (err == nil) != (change == "valid") {
					t.Fatalf("%s forwarding proof: %v", change, err)
				}
				found = true
			}
			if !found {
				t.Fatal("no source function found")
			}
			err = plir.VerifyProgram(&candidate)
			if (err == nil) != (change == "valid") {
				t.Fatalf("%s complete program proof: %v", change, err)
			}
		})
	}
}
