package memoryfacts

// Clone returns an independent graph for a staged compiler transaction. The
// private clone copies the fact map, order and every mutable fact collection.
func (g *Graph) Clone() *Graph {
	return g.clone()
}
