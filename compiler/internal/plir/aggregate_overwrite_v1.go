package plir

import "tetra_language/compiler/internal/frontend"

func (b *builder) walkLocalAggregateOverwriteV1(stmt *frontend.AssignStmt) bool {
	root, named := stmt.Target.(*frontend.IdentExpr)
	_, constructed := stmt.Value.(*frontend.StructLitExpr)
	if !named || !constructed || b.fn.LocalReleaseDescriptors[root.Name] == nil ||
		b.funcs[b.fn.Name].ReleaseLifecycleUnsupported != "" {
		return false
	}
	if !b.localAggregateHasTerminalUseV1(root.Name, b.fn.LocalReleaseDescriptors[root.Name]) {
		b.materializeLocalAggregateDropV1(root.Name, stmt.At)
	}
	old, live := b.releaseBindingForValue(root.Name)
	if b.releaseErr != nil {
		return true
	}
	// The constructor evaluates the replacement before destruction. The native
	// lowering stages these headers separately until the old root is released.
	b.walkExpr(stmt.Value, root.Name)
	if live {
		use, ok := b.terminalReleaseUseForValue(root.Name, ReleaseUseDrop, old.DescriptorID)
		if !ok {
			return true
		}
		b.addOperation(Operation{
			Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
			ReleaseUses: []ReleaseUseV1{use}, Note: "aggregate overwrite after RHS evaluation",
			AggregateOverwriteOrigin: b.aggregateReleaseCandidates[root.Name].origin,
		})
	}
	// Keep the installation boundary explicit even though the logical path is
	// unchanged. It separates destruction from the next ownership generation.
	b.addOperation(Operation{
		Kind: OpAssign, Source: sourceString(stmt.At),
		Inputs: []string{root.Name}, Outputs: []string{root.Name},
		Note: "install aggregate replacement after old-root destruction",
	})
	b.rememberLocalProofMetadata(root.Name, stmt.Value)
	b.rememberAliasMetadata(root.Name, stmt.Value)
	b.invalidateActiveProofForLocal(root.Name)
	return true
}

func (p *cleanupPlanBuilder) markAggregateOverwriteTransfersV1(
	stmt *frontend.AssignStmt, state *cleanupPlanState,
) {
	root, named := stmt.Target.(*frontend.IdentExpr)
	if p.builder == nil || state == nil || !named {
		return
	}
	for _, op := range p.builder.ops {
		if op.Source != sourceString(stmt.At) || len(op.Outputs) != 1 ||
			!releaseOperationValueMatches(op.Outputs[0], root.Name) {
			continue
		}
		for _, transfer := range op.AggregateTransfers {
			if state.claimedBindings == nil {
				state.claimedBindings = map[string]bool{}
			}
			state.claimedBindings[transfer.SourceBindingID] = true
		}
	}
}
