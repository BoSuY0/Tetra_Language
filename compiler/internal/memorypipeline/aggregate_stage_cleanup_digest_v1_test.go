package memorypipeline

import (
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/plir"
)

func TestAggregateStageCleanupDigestAndClone(t *testing.T) {
	fn := plir.Function{Name: "fixture", CleanupPlan: []plir.CleanupAction{{
		Kind: "owned_value", Source: "return", OwnerPath: "root",
		ReleaseBindingID: "old", ReleaseDescriptorID: "descriptor",
		AggregateFieldCleanup: []plir.AggregateRestoreStageV1{{
			OperationID: "stage", BindingID: "incoming", LeafPath: "first",
		}},
	}}}
	digest := func(fn plir.Function) string {
		t.Helper()
		id, err := programIDForPLIR("linux-x64", allocplan.Options{},
			&plir.Program{Funcs: []plir.Function{fn}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := digest(fn)
	for _, change := range []string{"stage", "binding", "path", "scope", "missing"} {
		copy := cloneFunction(fn)
		switch change {
		case "stage":
			copy.CleanupPlan[0].AggregateFieldCleanup[0].OperationID = "other"
		case "binding":
			copy.CleanupPlan[0].AggregateFieldCleanup[0].BindingID = "other"
		case "path":
			copy.CleanupPlan[0].AggregateFieldCleanup[0].LeafPath = "second"
		case "scope":
			copy.CleanupPlan[0].LeafPath = "second"
		case "missing":
			copy.CleanupPlan[0].AggregateFieldCleanup = nil
		}
		if digest(copy) == before || digest(fn) != before {
			t.Fatalf("%s did not change the digest independently of the original", change)
		}
	}
}

func TestAggregateStageDropDigestAndClone(t *testing.T) {
	fn := plir.Function{Name: "fixture", Ops: []plir.Operation{{
		ID: "drop", Kind: plir.OpRelease,
		AggregateStageDrop: &plir.AggregateStageDropV1{
			PreviousBindingID: "root",
			Stage: plir.AggregateRestoreStageV1{
				OperationID: "stage", BindingID: "incoming", LeafPath: "field",
			},
		},
	}}}
	digest := func(fn plir.Function) string {
		t.Helper()
		id, err := programIDForPLIR("linux-x64", allocplan.Options{},
			&plir.Program{Funcs: []plir.Function{fn}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := digest(fn)
	for _, change := range []string{"root", "stage", "binding", "path", "missing"} {
		copy := cloneFunction(fn)
		drop := copy.Ops[0].AggregateStageDrop
		switch change {
		case "root":
			drop.PreviousBindingID = "other"
		case "stage":
			drop.Stage.OperationID = "other"
		case "binding":
			drop.Stage.BindingID = "other"
		case "path":
			drop.Stage.LeafPath = "other"
		case "missing":
			copy.Ops[0].AggregateStageDrop = nil
		}
		if digest(copy) == before || digest(fn) != before {
			t.Fatalf("%s did not change the digest independently of the original", change)
		}
	}
}
