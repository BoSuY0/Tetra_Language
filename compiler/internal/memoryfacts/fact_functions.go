package memoryfacts

import "fmt"

// EachFactFunction checks the graph as Snapshot does and returns the same
// error when the check fails. Otherwise it calls yield with the ID and the
// function of every fact, in the order Snapshot lists the facts. It copies no
// fact, so it suits a caller that needs nothing else of them.
func (g *Graph) EachFactFunction(yield func(id FactID, functionID string)) error {
	if g == nil {
		return fmt.Errorf("memoryfacts: nil graph")
	}
	if err := g.Validate(); err != nil {
		return err
	}
	for _, id := range g.order {
		// The ID is the fact's own, as in Snapshot, not the key it is kept by.
		yield(g.facts[id].ID, g.facts[id].FunctionID)
	}
	return nil
}
