package validation

import (
	"fmt"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
)

func borrowedIslandFieldExpectationsV10(
	plan *allocplan.Plan, fn ir.IRFunc, tracked map[string]islandExpectation,
) (map[string]islandExpectation, error) {
	out := make(map[string]islandExpectation, len(tracked))
	for allocation, expectation := range tracked {
		slot, proved, err := allocplan.IslandBorrowedParamSlotV10(plan, fn, allocation)
		if err != nil {
			return nil, err
		}
		if proved {
			if expectation.handleParamSlotKnown {
				return nil, fmt.Errorf("borrowed Island source: duplicate parameter authority")
			}
			expectation.handleParamSlotKnown, expectation.handleParamSlot = true, slot
		}
		out[allocation] = expectation
	}
	return out, nil
}
