package lower

import (
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/sema/semantics"
)

// optionalRootTokenPairV16 moves one payload allocation token into the slot
// token of the same leaf under "value".
type optionalRootTokenPairV16 struct {
	fromToken      int
	fromPath       string
	fromDescriptor string
	to             canonicalReleaseLeaf
}

// A guarded optional root slot is a composite binding with one token per
// payload leaf. A slice payload has the one three-slot "value" leaf; an enum
// payload keeps every leaf under "value/".
func optionalRootSlotStorageV16(binding canonicalReleaseBinding) bool {
	if !binding.composite || binding.slots <= 0 || len(binding.leaves) == 0 {
		return false
	}
	if len(binding.leaves) == 1 && binding.leaves[0].path == "value" {
		return binding.slots == 3 && binding.leaves[0].tokenLocal >= 0
	}
	seen := map[int]bool{}
	for _, leaf := range binding.leaves {
		if leaf.tokenLocal < 0 || seen[leaf.tokenLocal] || !strings.HasPrefix(leaf.path, "value/") {
			return false
		}
		seen[leaf.tokenLocal] = true
	}
	return true
}

func optionalRootSlotLeafPathV16(path string) string {
	if path == "" {
		return "value"
	}
	return "value/" + path
}

// Pair every payload token with its slot token, in descriptor leaf order. The
// payload's tokens stay distinct from the slot's tokens.
func (f *canonicalReleaseFunction) optionalRootTokenPairsV16(
	from, to canonicalReleaseBinding, memberPath string,
) ([]optionalRootTokenPairV16, bool) {
	if f == nil || !optionalRootSlotStorageV16(to) {
		return nil, false
	}
	targets := map[int]bool{}
	for _, leaf := range to.leaves {
		targets[leaf.tokenLocal] = true
	}
	if !from.composite {
		path := "value"
		if memberPath != "" {
			if from.binding.TypeName != "[]u8" || to.slots != 3 {
				return nil, false
			}
			path = memberPath
		}
		token, found := f.tokenLocals[from.tokenValueID]
		if !found || from.storage != canonicalReleaseStorageAllocation || len(to.leaves) != 1 ||
			to.leaves[0].path != path || from.binding.DescriptorID != to.leaves[0].descriptorID ||
			targets[token] {
			return nil, false
		}
		return []optionalRootTokenPairV16{{fromToken: token, to: to.leaves[0]}}, true
	}
	if memberPath != "" {
		return nil, false
	}
	if from.binding.TypeName+"?" != to.binding.TypeName || len(from.leaves) != len(to.leaves) {
		return nil, false
	}
	pairs := make([]optionalRootTokenPairV16, len(from.leaves))
	for index, source := range from.leaves {
		target := to.leaves[index]
		if source.tokenLocal < 0 || targets[source.tokenLocal] ||
			optionalRootSlotLeafPathV16(source.path) != target.path ||
			source.descriptorID != target.descriptorID {
			return nil, false
		}
		pairs[index] = optionalRootTokenPairV16{
			fromToken: source.tokenLocal, fromPath: source.path,
			fromDescriptor: source.descriptorID, to: target,
		}
	}
	return pairs, true
}

// An empty birth stores literal zero into every root slot, then into every
// later leaf token, and last into the first leaf token that names the birth.
func optionalRootEmptyBirthAtV16(fn ir.IRFunc, index int, binding canonicalReleaseBinding) bool {
	later := len(binding.leaves) - 1
	start := index - 1 - 2*later - 2*binding.slots
	previous := fn.Instrs[index-1]
	if start < 0 || previous.Kind != ir.IRConstI32 || previous.Imm != 0 ||
		previous.ReleaseTransferPlan.PlanID != "" {
		return false
	}
	zeroed := func(at, local int) bool {
		constant, write := fn.Instrs[at], fn.Instrs[at+1]
		return constant.Kind == ir.IRConstI32 && constant.Imm == 0 &&
			write.Kind == ir.IRStoreLocal && write.Local == local &&
			write.ReleaseProducePlan.PlanID == ""
	}
	for slot := 0; slot < binding.slots; slot++ {
		if !zeroed(start+2*slot, binding.local+slot) {
			return false
		}
	}
	for offset, leaf := range binding.leaves[1:] {
		if !zeroed(start+2*binding.slots+2*offset, leaf.tokenLocal) {
			return false
		}
	}
	return true
}

// A composite payload transfer into a guarded optional root slot is proved by
// the slot's own produce check, which covers every token pair and slot copy.
func (f *canonicalReleaseFunction) optionalRootCompositeTransferAtV16(
	fn ir.IRFunc, index int, from canonicalReleaseBinding,
) bool {
	if f == nil || !from.composite || index+1 >= len(fn.Instrs) {
		return false
	}
	ref := fn.Instrs[index+1].ReleaseProducePlan
	produce, found := f.expected[ref.PlanID]
	site, slot := f.optionalRootSlotsV2[ref.ActionID]
	return found && slot && produce.Role == plir.ReleaseUseProduce &&
		site.transfer == from.binding.ID &&
		f.optionalRootProduceAtV2(fn, index+1, f.bindings[produce.BindingID], ref)
}

func (l *lowerer) publishOptionalRootTokensV16(root string, binding canonicalReleaseBinding) {
	if len(binding.leaves) == 1 && binding.leaves[0].path == "value" {
		l.islandSliceOwnerTokens[root+".value"] = binding.leaves[0].tokenLocal
		return
	}
	for _, leaf := range binding.leaves {
		l.islandSliceOwnerTokens[root+"."+leaf.path] = leaf.tokenLocal
	}
}

// A String payload is born inline by its copy, so the canonical produce check
// needs its two payload slots stored as one adjacent pair: local+1, then local.
// Every other payload keeps the plain slot-order copy.
func optionalRootPairedSlotCopyV16(from, to canonicalReleaseBinding) bool {
	return !from.composite && from.binding.TypeName == "str" && from.local == to.local &&
		from.slots == 2 && to.slots == 3
}

// The staged optional value is copied into the root slots in this exact order.
func optionalRootSlotCopyV16(staged, local, slots int, paired bool) []ir.IRInstr {
	load := func(at int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRLoadLocal, Local: at} }
	store := func(at int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRStoreLocal, Local: at} }
	var out []ir.IRInstr
	first := 0
	if paired && slots >= 2 {
		out = append(out, load(staged), load(staged+1), store(local+1), store(local))
		first = 2
	}
	for slot := first; slot < slots; slot++ {
		out = append(out, load(staged+slot), store(local+slot))
	}
	return out
}

func (l *lowerer) emitOptionalRootSlotCopyV16(
	staged int, to canonicalReleaseBinding, paired bool, pos frontend.Position,
) {
	for _, instr := range optionalRootSlotCopyV16(staged, to.local, to.slots, paired) {
		instr.Pos = pos
		l.emit(instr)
	}
}

func optionalRootSlotCopyAtV16(
	fn ir.IRFunc, next, staged int, to canonicalReleaseBinding, paired bool,
) bool {
	want := optionalRootSlotCopyV16(staged, to.local, to.slots, paired)
	if next < 0 || next+len(want) > len(fn.Instrs) {
		return false
	}
	for offset, instr := range want {
		got := fn.Instrs[next+offset]
		if got.Kind != instr.Kind || got.Local != instr.Local ||
			got.ReleasePlan.PlanID != "" || got.ReleaseProducePlan.PlanID != "" ||
			got.ReleaseTransferPlan.PlanID != "" {
			return false
		}
	}
	return true
}

type optionalRootSlotSiteV2 struct {
	root        string
	source      string
	empty       bool
	initial     bool
	reborn      bool
	builtin     bool
	memberPath  string
	produce     string
	transfer    string
	payloadBase int
}

// Bind every slot marker to its checked source statement. Empty births can
// only come from literal none; payload births need the exact source transfer.
func optionalRootSlotSourceSitesV2(
	checked semantics.CheckedFunc, prog plir.Function, types map[string]*semantics.TypeInfo,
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
	nominal, nominalSource := semantics.NominalOptionalCollectionSourceV4(
		checked.Decl, types, checked.Module, checked.Imports,
	)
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
			value, site.reborn = stmt.Value, plir.OptionalRootRebornV17(op)
		default:
			continue
		}
		_, none := value.(*frontend.NoneLitExpr)
		if none != empty {
			continue
		}
		if plir.OptionalRootInitialNominalMemberV4(op) {
			decl, local := statements[op.Source].(*frontend.LetStmt)
			if !nominalSource || !site.initial || empty || !local || !nominal.IsPresentBirth(decl) {
				continue
			}
			site.memberPath = "value/" + nominal.Member
		} else if !empty {
			call, direct := value.(*frontend.CallExpr)
			if !direct {
				continue
			}
			site.builtin = optionalRootBuiltinMakeV18(call.Name)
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
	if binding.localName != site.root || !optionalRootSlotStorageV16(binding) {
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
	for slot := 0; slot < binding.slots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + slot, Pos: pos})
	}
	// Later leaf tokens are zeroed first; the first leaf's store names the birth.
	for _, later := range binding.leaves[1:] {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: later.tokenLocal, Pos: pos})
	}
	leaf := binding.leaves[0]
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	l.emit(ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: leaf.tokenLocal, Pos: pos,
		ReleaseProducePlan: releasePlanIRRef(produce), ReleaseLeafPath: leaf.path,
		ReleaseLeafDescriptor: leaf.descriptorID, OwnerTokenLocal: leaf.tokenLocal, HasOwnerToken: true,
	})
	l.publishOptionalRootTokensV16(site.root, binding)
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
	if site.reborn {
		if len(drops) != 0 || !site.empty {
			return true, canonicalReleaseUnsupported(f.name, "optional root reborn slot")
		}
		return true, l.emitOptionalRootEmptyBirthV2(site, stmt.At)
	}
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
	if slots != f.bindings[site.produce].slots || slots <= 0 {
		return true, canonicalReleaseUnsupported(f.name, "optional root staged RHS slots")
	}
	staged := l.allocScratchSlots(slots)
	for slot := slots - 1; slot >= 0; slot-- {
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
	produce, to, err := l.takeOptionalRootProduceV2(site, stmt.At)
	if err != nil {
		return true, err
	}
	pairs, paired := f.optionalRootTokenPairsV16(f.bindings[site.transfer], to, site.memberPath)
	if !paired {
		return true, canonicalReleaseUnsupported(f.name, "optional root distinct payload token")
	}
	l.emitOptionalRootTokenPairsV17(pairs, transfers[0], produce, stmt.At)
	pairedCopy := optionalRootPairedSlotCopyV16(f.bindings[site.transfer], to)
	l.emitOptionalRootSlotCopyV16(staged, to, pairedCopy, stmt.At)
	site.payloadBase = staged
	f.optionalRootSlotsV2[id] = site
	delete(f.transferBySource, source)
	l.publishOptionalRootTokensV16(site.root, to)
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
		!optionalRootSlotStorageV16(binding) || index < 1 {
		return false
	}
	leaf := binding.leaves[0]
	store := fn.Instrs[index]
	previous := fn.Instrs[index-1]
	if store.Kind != ir.IRStoreLocal || store.Local != leaf.tokenLocal ||
		!store.HasOwnerToken || store.OwnerTokenLocal != leaf.tokenLocal ||
		store.ReleaseLeafPath != leaf.path || store.ReleaseLeafDescriptor != leaf.descriptorID ||
		store.ReleaseProducePlan != ref || releaseSource(store.Pos) != site.source {
		return false
	}
	if site.empty {
		return optionalRootEmptyBirthAtV16(fn, index, binding)
	}
	transfer, transferOK := f.expected[previous.ReleaseTransferPlan.PlanID]
	pairs, paired := f.optionalRootTokenPairsV16(f.bindings[site.transfer], binding, site.memberPath)
	if !transferOK || !paired || transfer.BindingID != site.transfer ||
		transfer.ActionID != ref.ActionID ||
		previous.ReleaseTransferPlan != releasePlanIRRef(transfer) ||
		previous.Kind != ir.IRLoadLocal || previous.Local != pairs[0].fromToken ||
		!previous.HasOwnerToken || previous.OwnerTokenLocal != pairs[0].fromToken ||
		previous.ReleaseLeafPath != pairs[0].fromPath ||
		previous.ReleaseLeafDescriptor != pairs[0].fromDescriptor ||
		pairs[0].to.tokenLocal != leaf.tokenLocal || site.payloadBase < 0 ||
		index+2*(len(pairs)-1)+2*binding.slots >= len(fn.Instrs) {
		return false
	}
	next := index + 1
	for _, pair := range pairs[1:] {
		load, write := fn.Instrs[next], fn.Instrs[next+1]
		if load.Kind != ir.IRLoadLocal || load.Local != pair.fromToken ||
			write.Kind != ir.IRStoreLocal || write.Local != pair.to.tokenLocal ||
			load.ReleaseTransferPlan.PlanID != "" || write.ReleaseProducePlan.PlanID != "" {
			return false
		}
		next += 2
	}
	pairedCopy := optionalRootPairedSlotCopyV16(f.bindings[site.transfer], binding)
	return optionalRootSlotCopyAtV16(fn, next, site.payloadBase, binding, pairedCopy)
}
