package lower

import (
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

type optionalRootSlotSiteV2 struct {
	root        string
	source      string
	empty       bool
	initial     bool
	produce     string
	transfer    string
	payloadBase int
}

// Bind every slot marker to its checked source statement. Empty births can
// only come from literal none; payload births need the exact source transfer.
func optionalRootSlotSourceSitesV2(
	checked semantics.CheckedFunc, prog plir.Function,
) map[string]optionalRootSlotSiteV2 {
	if !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil {
		return nil
	}
	statements := map[string]frontend.Stmt{}
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, stmt := range body {
			statements[releaseSource(stmt.Pos())] = stmt
			switch s := stmt.(type) {
			case *frontend.IfStmt:
				walk(s.Then)
				walk(s.Else)
			case *frontend.IfLetStmt:
				walk(s.Then)
				walk(s.Else)
			case *frontend.MatchStmt:
				for _, arm := range s.Cases {
					walk(arm.Body)
				}
			case *frontend.WhileStmt:
				walk(s.Body)
			case *frontend.ForRangeStmt:
				walk(s.Body)
			case *frontend.UnsafeStmt:
				walk(s.Body)
			case *frontend.IslandStmt:
				walk(s.Body)
			}
		}
	}
	walk(checked.Decl.Body)
	out := map[string]optionalRootSlotSiteV2{}
	for _, op := range prog.Ops {
		root, empty, marked := plir.OptionalRootSlotOperationV2(op)
		if !marked {
			continue
		}
		site := optionalRootSlotSiteV2{root: root, source: op.Source, empty: empty, payloadBase: -1}
		var value frontend.Expr
		switch stmt := statements[op.Source].(type) {
		case *frontend.LetStmt:
			if stmt.Name != root || !empty && !plir.OptionalRootInitialPayloadV4(op) {
				continue
			}
			site.initial, value = true, stmt.Value
		case *frontend.AssignStmt:
			id, direct := stmt.Target.(*frontend.IdentExpr)
			if !direct || id.Name != root {
				continue
			}
			value = stmt.Value
		default:
			continue
		}
		_, none := value.(*frontend.NoneLitExpr)
		if none != empty {
			continue
		}
		if !empty {
			if _, direct := value.(*frontend.CallExpr); !direct {
				continue
			}
		}
		for _, use := range op.ReleaseUses {
			if use.Role == plir.ReleaseUseProduce {
				site.produce = use.BindingID
			} else if use.Role == plir.ReleaseUseTransfer {
				site.transfer = use.BindingID
			}
		}
		out[op.ID] = site
	}
	return out
}

func (f *canonicalReleaseFunction) optionalRootSiteAtV2(
	pos frontend.Position, initial bool,
) (string, optionalRootSlotSiteV2, bool) {
	if f != nil {
		for id, site := range f.optionalRootSlotsV2 {
			if site.source == releaseSource(pos) && site.initial == initial {
				return id, site, true
			}
		}
	}
	return "", optionalRootSlotSiteV2{}, false
}

func (l *lowerer) emitOptionalRootLetV2(stmt *frontend.LetStmt) (bool, error) {
	id, site, proved := l.canonicalRelease.optionalRootSiteAtV2(stmt.At, true)
	if !proved {
		return false, nil
	}
	if !site.empty {
		return true, l.emitOptionalPayloadRootLetV4(stmt, id, site)
	}
	return true, l.emitOptionalRootEmptyBirthV2(site, stmt.At)
}

func (l *lowerer) takeOptionalRootProduceV2(
	site optionalRootSlotSiteV2, pos frontend.Position,
) (allocplan.ReleasePlanV1, canonicalReleaseBinding, error) {
	f := l.canonicalRelease
	source := releaseSource(pos)
	plans := f.produceBySource[source]
	if len(plans) != 1 || plans[0].BindingID != site.produce {
		return allocplan.ReleasePlanV1{}, canonicalReleaseBinding{}, canonicalReleaseUnsupported(
			f.name, "optional root exact produce",
		)
	}
	binding := f.bindings[plans[0].BindingID]
	if binding.localName != site.root || !binding.composite || binding.slots != 3 ||
		len(binding.leaves) != 1 || binding.leaves[0].path != "value" ||
		binding.leaves[0].tokenLocal < 0 {
		return allocplan.ReleasePlanV1{}, canonicalReleaseBinding{}, canonicalReleaseUnsupported(
			f.name, "optional root exact storage",
		)
	}
	delete(f.produceBySource, source)
	return plans[0], binding, nil
}

func (l *lowerer) emitOptionalRootEmptyBirthV2(
	site optionalRootSlotSiteV2, pos frontend.Position,
) error {
	produce, binding, err := l.takeOptionalRootProduceV2(site, pos)
	if err != nil {
		return err
	}
	for slot := 0; slot < 3; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + slot, Pos: pos})
	}
	leaf := binding.leaves[0]
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	l.emit(ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: leaf.tokenLocal, Pos: pos,
		ReleaseProducePlan: releasePlanIRRef(produce), ReleaseLeafPath: leaf.path,
		ReleaseLeafDescriptor: leaf.descriptorID, OwnerTokenLocal: leaf.tokenLocal, HasOwnerToken: true,
	})
	l.islandSliceOwnerTokens[site.root+".value"] = leaf.tokenLocal
	return nil
}

func (l *lowerer) emitOptionalRootReplacementV2(stmt *frontend.AssignStmt) (bool, error) {
	id, site, proved := l.canonicalRelease.optionalRootSiteAtV2(stmt.At, false)
	if !proved {
		return false, nil
	}
	f := l.canonicalRelease
	source := releaseSource(stmt.At)
	drops := f.dropBySource[source]
	if len(drops) != 1 || f.bindings[drops[0].BindingID].localName != site.root ||
		!f.bindings[drops[0].BindingID].composite {
		return true, canonicalReleaseUnsupported(f.name, "optional root exact old release")
	}
	if site.empty {
		if err := l.emitAggregateOverwriteDropsV1(stmt.At); err != nil {
			return true, err
		}
		return true, l.emitOptionalRootEmptyBirthV2(site, stmt.At)
	}
	local := l.locals[site.root]
	slots, err := l.lowerExprAs(stmt.Value, local.TypeName)
	if err != nil {
		return true, err
	}
	if slots != 3 {
		return true, canonicalReleaseUnsupported(f.name, "optional root staged RHS slots")
	}
	staged := l.allocScratchSlots(3)
	for slot := 2; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: staged + slot, Pos: stmt.At})
	}
	// Never publish the new presence flag or token before retiring the old
	// payload. The staged call result has a separate allocation token.
	if err := l.emitAggregateOverwriteDropsV1(stmt.At); err != nil {
		return true, err
	}
	transfers := f.transferBySource[source]
	if len(transfers) != 1 || transfers[0].BindingID != site.transfer {
		return true, canonicalReleaseUnsupported(f.name, "optional root exact payload transfer")
	}
	from := f.bindings[site.transfer]
	fromToken, tokenOK := f.tokenLocals[from.tokenValueID]
	produce, to, err := l.takeOptionalRootProduceV2(site, stmt.At)
	if err != nil {
		return true, err
	}
	leaf := to.leaves[0]
	if !tokenOK || from.composite || from.storage != canonicalReleaseStorageAllocation ||
		from.binding.DescriptorID != leaf.descriptorID || fromToken == leaf.tokenLocal {
		return true, canonicalReleaseUnsupported(f.name, "optional root distinct payload token")
	}
	l.emit(ir.IRInstr{
		Kind: ir.IRLoadLocal, Local: fromToken, Pos: stmt.At,
		ReleaseTransferPlan: releasePlanIRRef(transfers[0]),
		OwnerTokenLocal:     fromToken, HasOwnerToken: true,
	})
	l.emit(ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: leaf.tokenLocal, Pos: stmt.At,
		ReleaseProducePlan: releasePlanIRRef(produce), ReleaseLeafPath: leaf.path,
		ReleaseLeafDescriptor: leaf.descriptorID, OwnerTokenLocal: leaf.tokenLocal, HasOwnerToken: true,
	})
	for slot := 0; slot < 3; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: staged + slot, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: to.local + slot, Pos: stmt.At})
	}
	site.payloadBase = staged
	f.optionalRootSlotsV2[id] = site
	delete(f.transferBySource, source)
	l.islandSliceOwnerTokens[site.root+".value"] = leaf.tokenLocal
	return true, nil
}

// Validate the new source-backed birth in addition to the ordinary plan
// identity and count checks. An empty birth must store a literal zero into
// every root slot and its token. A payload birth must move the child's exact
// token and then publish the staged three-slot optional value.
func (f *canonicalReleaseFunction) optionalRootProduceAtV2(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	site, found := f.optionalRootSlotsV2[ref.ActionID]
	if !found || site.produce != binding.binding.ID || site.root != binding.localName ||
		!binding.composite || len(binding.leaves) != 1 || binding.slots != 3 || index < 1 {
		return false
	}
	leaf := binding.leaves[0]
	store := fn.Instrs[index]
	previous := fn.Instrs[index-1]
	if store.Kind != ir.IRStoreLocal || store.Local != leaf.tokenLocal ||
		!store.HasOwnerToken || store.OwnerTokenLocal != leaf.tokenLocal ||
		store.ReleaseLeafPath != "value" || store.ReleaseLeafDescriptor != leaf.descriptorID ||
		store.ReleaseProducePlan != ref || releaseSource(store.Pos) != site.source {
		return false
	}
	if site.empty {
		if index < 7 || previous.Kind != ir.IRConstI32 || previous.Imm != 0 ||
			previous.ReleaseTransferPlan.PlanID != "" {
			return false
		}
		for slot := 0; slot < 3; slot++ {
			constant, write := fn.Instrs[index-7+2*slot], fn.Instrs[index-6+2*slot]
			if constant.Kind != ir.IRConstI32 || constant.Imm != 0 ||
				write.Kind != ir.IRStoreLocal || write.Local != binding.local+slot {
				return false
			}
		}
		return true
	}
	transfer, transferOK := f.expected[previous.ReleaseTransferPlan.PlanID]
	from := f.bindings[site.transfer]
	token, tokenOK := f.tokenLocals[from.tokenValueID]
	if !transferOK || transfer.BindingID != site.transfer || transfer.ActionID != ref.ActionID ||
		previous.ReleaseTransferPlan != releasePlanIRRef(transfer) || !tokenOK ||
		from.composite || from.binding.DescriptorID != leaf.descriptorID || token == leaf.tokenLocal ||
		previous.Kind != ir.IRLoadLocal || previous.Local != token ||
		!previous.HasOwnerToken || previous.OwnerTokenLocal != token ||
		site.payloadBase < 0 || index+6 >= len(fn.Instrs) {
		return false
	}
	for slot := 0; slot < 3; slot++ {
		load, write := fn.Instrs[index+1+2*slot], fn.Instrs[index+2+2*slot]
		if load.Kind != ir.IRLoadLocal || load.Local != site.payloadBase+slot ||
			write.Kind != ir.IRStoreLocal || write.Local != binding.local+slot {
			return false
		}
	}
	return true
}
