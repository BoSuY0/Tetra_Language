package fromplir

import (
	"testing"

	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
)

func TestBuildProjectsReleaseOperationIntoMemoryFacts(t *testing.T) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name: "dispose",
		Ops: []plir.Operation{{
			ID:     "op0",
			Kind:   plir.OpRelease,
			Source: "line 2:5",
			Inputs: []string{"isl"},
		}},
	}}}
	graph, err := Build("program", prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, fact := range graph.Facts() {
		if fact.FunctionID == "dispose" && fact.Claim == memoryfacts.ClaimMayRelease {
			if fact.OwnerID != "isl" || fact.DomainKind != memoryfacts.DomainIsland {
				t.Fatalf("release fact = %#v, want island owner isl", fact)
			}
			return
		}
	}
	t.Fatalf("missing may_release fact: %#v", graph.Facts())
}
