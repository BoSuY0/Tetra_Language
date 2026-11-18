package memoryfacts

import (
	"fmt"
	"reflect"
	"testing"
)

type factFunctionForTest struct {
	ID       FactID
	Function string
}

// factFunctionsOfSnapshotForTest reads the IDs and functions off the facts a
// snapshot returns: what EachFactFunction must give without the snapshot.
func factFunctionsOfSnapshotForTest(graph *Graph) ([]factFunctionForTest, error) {
	snapshot, err := graph.Snapshot()
	if err != nil {
		return nil, err
	}
	var out []factFunctionForTest
	for _, fact := range snapshot.Facts() {
		out = append(out, factFunctionForTest{fact.ID, fact.FunctionID})
	}
	return out, nil
}

func eachFactFunctionForTest(graph *Graph) ([]factFunctionForTest, error) {
	var out []factFunctionForTest
	err := graph.EachFactFunction(func(id FactID, function string) {
		out = append(out, factFunctionForTest{id, function})
	})
	return out, err
}

func graphOfFunctionsForTest(t *testing.T, functions ...string) *Graph {
	t.Helper()
	graph := NewGraph("program")
	for number, function := range functions {
		if _, err := graph.AddFact(Fact{
			ID:              FactID(fmt.Sprintf("fact:%02d", len(functions)-number)),
			FunctionID:      function,
			ValueID:         "v",
			SourceStage:     StagePLIR,
			ProvenanceClass: ProvenanceSafeKnown,
			UnsafeClass:     UnsafeSafe,
			Claim:           ClaimProvenanceKnown,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return graph
}

func TestEachFactFunctionListsTheFactsOfTheSnapshot(t *testing.T) {
	renamed := graphOfFunctionsForTest(t, "main", "helper")
	// A fact is listed by its own ID, whatever key the graph keeps it by.
	held := renamed.facts["fact:01"]
	held.ID = "fact:own"
	renamed.facts["fact:01"] = held

	for name, graph := range map[string]*Graph{
		"empty":        NewGraph("program"),
		"one":          graphOfFunctionsForTest(t, "main"),
		"several":      graphOfFunctionsForTest(t, "main", "helper", "main", "", "helper", "main"),
		"no function":  graphOfFunctionsForTest(t, "", ""),
		"renamed fact": renamed,
	} {
		want, err := factFunctionsOfSnapshotForTest(graph)
		if err != nil {
			t.Fatalf("%s: Snapshot: %v", name, err)
		}
		got, err := eachFactFunctionForTest(graph)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, error %v, want %v", name, got, err, want)
		}
		if len(want) != len(graph.order) {
			t.Fatalf("%s: the snapshot lists %d of %d facts", name, len(want), len(graph.order))
		}
	}
}

func TestEachFactFunctionFailsAsSnapshotDoes(t *testing.T) {
	unknownStage := graphOfFunctionsForTest(t, "main", "helper")
	held := unknownStage.facts["fact:01"]
	held.SourceStage = "no such stage"
	unknownStage.facts["fact:01"] = held

	missing := graphOfFunctionsForTest(t, "main", "helper")
	delete(missing.facts, "fact:02")

	for name, graph := range map[string]*Graph{
		"nil graph":     nil,
		"unknown stage": unknownStage,
		"missing fact":  missing,
	} {
		_, want := factFunctionsOfSnapshotForTest(graph)
		if want == nil {
			t.Fatalf("%s: Snapshot accepts the graph", name)
		}
		got, err := eachFactFunctionForTest(graph)
		if err == nil || err.Error() != want.Error() {
			t.Errorf("%s: error %v, want %v", name, err, want)
		}
		if len(got) != 0 {
			t.Errorf("%s: %d facts were listed before the error", name, len(got))
		}
	}
}
