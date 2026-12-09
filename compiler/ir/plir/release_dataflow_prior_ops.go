package plir

// releaseDataflowPriorOpsV1 answers which operation sits one place and two
// places before an operation in its block. It keeps the neighbours by ID and
// reads the operation from ops when asked, so ops must not change while it is
// in use. An operation that opens its block, or that no block lists, has the
// zero operation before it; so has one whose neighbour ID is not in ops. When
// several blocks list one ID, the last listing in block order decides.
type releaseDataflowPriorOpsV1 struct {
	ops            map[string]Operation
	previous       map[string]string
	beforePrevious map[string]string
}

func newReleaseDataflowPriorOpsV1(
	blocks []BasicBlock, ops map[string]Operation,
) releaseDataflowPriorOpsV1 {
	placed := 0
	for index := range blocks {
		placed += len(blocks[index].Ops)
	}
	prior := releaseDataflowPriorOpsV1{
		ops:            ops,
		previous:       make(map[string]string, placed),
		beforePrevious: make(map[string]string, placed),
	}
	for index := range blocks {
		listed := blocks[index].Ops
		for at := 1; at < len(listed); at++ {
			prior.previous[listed[at]] = listed[at-1]
			if at > 1 {
				prior.beforePrevious[listed[at]] = listed[at-2]
			}
		}
	}
	return prior
}

// previousOf returns the operation one place before id in its block.
func (p *releaseDataflowPriorOpsV1) previousOf(id string) Operation {
	if neighbour, placed := p.previous[id]; placed {
		return p.ops[neighbour]
	}
	return Operation{}
}

// beforePreviousOf returns the operation two places before id in its block.
func (p *releaseDataflowPriorOpsV1) beforePreviousOf(id string) Operation {
	if neighbour, placed := p.beforePrevious[id]; placed {
		return p.ops[neighbour]
	}
	return Operation{}
}
