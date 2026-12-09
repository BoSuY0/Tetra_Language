package memoryfacts_test

import (
	"tetra_language/compiler/ir/allocplan"
	memoryfacts "tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/memoryfacts/fromallocplan"
	"tetra_language/compiler/ir/memoryfacts/fromplir"
	"tetra_language/compiler/ir/memoryfacts/fromvalidation"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/validation"
)

func BuildGraphFromPLIRAndPlan(
	programID string,
	prog *plir.Program,
	plan *allocplan.Plan,
) (*memoryfacts.Graph, error) {
	graph, err := fromplir.Build(programID, prog)
	if err != nil {
		return nil, err
	}
	if err := fromallocplan.AddFacts(graph, prog, plan); err != nil {
		return nil, err
	}
	if err := graph.Validate(); err != nil {
		return nil, err
	}
	return graph, nil
}

func AddBoundsProofFacts(
	graph *memoryfacts.Graph,
	report validation.ProofReport,
) error {
	return fromvalidation.AddBoundsProofFacts(graph, report)
}

func AddBoundsProofRejectionFact(
	graph *memoryfacts.Graph,
	functionID string,
	siteID string,
	reason string,
) error {
	return fromvalidation.AddBoundsProofRejectionFact(graph, functionID, siteID, reason)
}
