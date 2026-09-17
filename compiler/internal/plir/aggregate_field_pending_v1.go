package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// This is a new header generation of an unclaimed constructor. It does not
// transfer a partial aggregate or revive the binding of the replaced leaf.
type AggregateFieldDeltaV1 struct {
	PreviousOrigin string `json:"previous_origin"`
	LeafPath       string `json:"leaf_path"`
	DropOperation  string `json:"drop_operation"`
}

func (b *builder) walkPendingAggregateFieldReplacementV1(stmt *frontend.AssignStmt) bool {
	if !stmt.AllocationFieldWriteV1 || b.funcs[b.fn.Name].ReleaseLifecycleUnsupported != "" {
		return false
	}
	path := exprPath(stmt.Target)
	root, suffix, field := strings.Cut(path, ".")
	incoming, named := stmt.Value.(*frontend.IdentExpr)
	previous, pending := b.aggregateReleaseCandidates[root]
	if !field || !named || !pending || b.fn.LocalReleaseDescriptors[root] == nil {
		b.setReleaseError("plir: allocation field replacement lacks an unclaimed local constructor")
		return true
	}
	leaf := ""
	for _, part := range strings.Split(suffix, ".") {
		leaf = releasecontract.AppendReleasePathSegmentV1(leaf, part)
	}
	old, exists := previous.leaves[leaf]
	next, available := b.releaseBindingForValue(incoming.Name)
	if !exists || !available || len(next.Tokens) != 1 || next.Tokens[0].LeafPath != "" ||
		next.DescriptorID != old.DescriptorID || next.ID == old.ID {
		b.setReleaseError("plir: allocation field replacement lacks distinct exact leaf authority")
		return true
	}
	for _, sibling := range previous.leaves {
		live, ok := b.releaseBindingForValue(sibling.ValueID)
		if !ok || live.ID != sibling.ID || sibling.ID == next.ID {
			b.setReleaseError("plir: allocation field replacement has stale or overlapping authority")
			return true
		}
	}
	use, ok := b.terminalReleaseUseForValue(old.ValueID, ReleaseUseDrop, old.DescriptorID)
	if !ok {
		return true
	}
	drop := b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		ReleaseUses: []ReleaseUseV1{use}, Note: "retire replaced unclaimed allocation leaf",
	})
	candidate := aggregateReleaseCandidateV1{
		typeName: previous.typeName, leaves: map[string]ReleaseBindingV1{},
		origins: map[string]ReleaseAggregateTransferV1{},
	}
	for path, source := range previous.leaves {
		candidate.leaves[path] = source
		candidate.origins[path] = ReleaseAggregateTransferV1{
			SourceOrigin: previous.origin, SourceLeafPath: path,
		}
	}
	candidate.leaves[leaf] = next
	delete(candidate.origins, leaf)
	b.aggregateReleaseCandidates[root] = candidate
	b.addOperation(Operation{
		Kind: OpAggregate, Source: sourceString(stmt.At),
		Inputs:  []string{root, next.ValueID},
		Outputs: []string{root},
		AggregateFieldReplacement: &AggregateFieldDeltaV1{
			PreviousOrigin: previous.origin, LeafPath: leaf, DropOperation: drop.ID,
		},
		Note: "install one fresh leaf and preserve unclaimed sibling authority",
	})
	b.recordStructReleaseOriginV1(root, len(b.ops)-1)
	b.invalidateActiveProofForLocal(root)
	return true
}

func (p *cleanupPlanBuilder) markPendingFieldReplacementDropV1(
	stmt *frontend.AssignStmt, state *cleanupPlanState,
) {
	if !stmt.AllocationFieldWriteV1 || p.builder == nil || state == nil {
		return
	}
	for _, op := range p.builder.ops {
		if op.Source != sourceString(stmt.At) || op.Kind != OpRelease {
			continue
		}
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseDrop {
				if state.claimedBindings == nil {
					state.claimedBindings = map[string]bool{}
				}
				state.claimedBindings[use.BindingID] = true
			}
		}
	}
}
