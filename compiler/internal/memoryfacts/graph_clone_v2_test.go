package memoryfacts

import "testing"

func TestGraphCloneV2IsolatesLoweringFactState(t *testing.T) {
	budget := uint64(81)
	original := NewGraph("clone-v2")
	original.facts["one"] = Fact{
		ID:              "one",
		BudgetBytes:     &budget,
		DerivedFactIDs:  []FactID{"child"},
		ReleaseGuardIDs: []string{"guard"},
	}
	original.order = []FactID{"one"}
	cloned := original.Clone()
	if cloned == nil || cloned == original || cloned.facts["one"].BudgetBytes ==
		original.facts["one"].BudgetBytes {
		t.Fatal("Graph.Clone retained shared graph or budget pointer")
	}
	fact := cloned.facts["one"]
	*fact.BudgetBytes = 82
	fact.DerivedFactIDs[0] = "other"
	fact.ReleaseGuardIDs[0] = "other"
	cloned.facts["one"] = fact
	cloned.order[0] = "other"
	got := original.facts["one"]
	if *got.BudgetBytes != 81 || got.DerivedFactIDs[0] != "child" ||
		got.ReleaseGuardIDs[0] != "guard" || original.order[0] != "one" {
		t.Fatalf("Graph.Clone changed source fact: %+v", got)
	}
	if (*Graph)(nil).Clone() != nil {
		t.Fatal("nil Graph.Clone must remain nil")
	}
}
