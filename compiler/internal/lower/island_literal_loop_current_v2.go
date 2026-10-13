package lower

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func literalIslandLoopSourceForLoweringV2(
	checked semantics.CheckedFunc, fn plir.Function, program *plir.Program,
	plan *allocplan.Plan, candidate semantics.LoopCurrentOwnerCandidateV1,
) (*allocplan.LoopCurrentOwnerPhiPlanV1, error) {
	if !checked.ExplicitMemoryRuntimeV2 || !fn.ExplicitMemoryRuntimeV2 || candidate.LiteralV2 == nil {
		return nil, fmt.Errorf("lower: literal Island loop lacks explicit checked policy")
	}
	rows, err := plir.CheckedLoopCurrentOwnerPhisV1(program)
	if err != nil || len(rows) != 1 {
		return nil, fmt.Errorf("lower: literal Island loop PLIR is not verified: %v", err)
	}
	source, planned := rows[0], plan.LoopCurrentOwnerPhisV1[0]
	if err := allocplan.VerifyPlanned(plan); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(
		source, planned.Source) || source.Module != checked.Module || source.FunctionID != checked.Name ||
		source.WhileSource != releaseSource(
			candidate.While.At) || source.ExitCleanupSource != "return@"+releaseSource(candidate.Exit.At) ||
		source.RootName != candidate.
			RootName || source.RootType != candidate.RootType || source.EnumType != candidate.EnumType ||
		source.HeldOrdinal !=
			candidate.HeldOrdinal || source.IndexLocal != candidate.IndexName || source.LimitParam != "" ||
		!plir.EqualLiteralIslandLoopCheckedSourceV2(candidate, source) {
		return nil, fmt.Errorf("lower: literal Island loop plan differs from checked AST")
	}
	copy := allocplan.CloneLoopCurrentOwnerPhiPlanV1(planned)
	return &copy, nil
}

func literalIslandLoopPlannedActionsV2(
	fn plir.Function, planned allocplan.FunctionPlan, row plir.LoopCurrentOwnerPhiV1) error {
	if err := plir.VerifyLiteralIslandLoopPhiV2(fn, nil); err != nil {
		return err
	}
	if _, err := allocplan.LiteralIslandLoopReleaseReferencesV2(planned, row); err != nil {
		return err
	}
	if len(fn.CleanupPlan) != 1 || len(planned.ReleaseBindings) != 2+2*len(row.LiteralV2.Transitions) {
		return fmt.Errorf("lower: literal Island loop binding census differs")
	}
	bindings := map[string]releasecontract.ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for _, binding := range planned.ReleaseBindings {
		want, found := bindings[binding.ID]
		if !found || binding.
			Digest != want.Digest || binding.BirthID != want.BirthID || binding.ValueID != want.ValueID ||
			binding.
				DescriptorID != row.DescriptorID || len(binding.Tokens) != 0 || len(binding.DropFlags) != 0 {
			return fmt.Errorf("lower: literal Island loop binding identity differs")
		}
		delete(bindings, binding.ID)
	}
	if len(bindings) != 0 {
		return fmt.Errorf("lower: literal Island loop omitted a binding")
	}
	return nil
}

func literalIslandLoopBindingCountsV2(row plir.LoopCurrentOwnerPhiV1, id string) (int, int, bool) {
	if row.LiteralV2 == nil || len(row.Incoming) != 2 {
		return 0, 0, false
	}
	if id == row.CurrentBindingID {
		return 0, 2, true
	}
	if id == row.Incoming[0].BindingID {
		return 1, 1, true
	}
	for _, tr := range row.LiteralV2.Transitions {
		if id == tr.FreshBindingID || id == tr.TargetBindingID {
			return 1, 1, true
		}
	}
	return 0, 0, false
}

func literalIslandLoopMoveBirthV2(
	fn plir.Function, op plir.Operation, binding releasecontract.ReleaseBindingV1) bool {
	if len(fn.LoopCurrentOwnerPhisV1) != 1 || fn.LoopCurrentOwnerPhisV1[0].LiteralV2 == nil ||
		plir.VerifyLiteralIslandLoopPhiV2(fn, nil) != nil {
		return false
	}
	row := fn.LoopCurrentOwnerPhisV1[0]
	for _, tr := range row.LiteralV2.Transitions {
		if tr.TransferProduceOpID ==
			op.ID && tr.TargetBindingID == binding.ID && binding.BirthID == op.ID+":output:0" &&
			binding.ValueID == row.LeafValueID && binding.DescriptorID == row.DescriptorID {
			return true
		}
	}
	return false
}

func literalIslandLoopStagedBindingV2(
	fn plir.Function, binding releasecontract.ReleaseBindingV1) bool {
	if len(fn.LoopCurrentOwnerPhisV1) != 1 || fn.LoopCurrentOwnerPhisV1[0].LiteralV2 == nil ||
		plir.VerifyLiteralIslandLoopPhiV2(fn, nil) != nil {
		return false
	}
	for _, tr := range fn.LoopCurrentOwnerPhisV1[0].LiteralV2.Transitions {
		if tr.FreshBindingID == binding.ID && binding.BirthID == tr.FreshProduceOpID+":output:0" {
			return true
		}
	}
	return false
}

func (l *lowerer) emitLiteralIslandLoopAssignmentV2(
	stmt *frontend.AssignStmt, target lvalueInfo) (bool, error) {
	f := l.canonicalRelease
	if f == nil || f.loopCurrentOwnerV1 == nil || f.loopCurrentOwnerV1.Source.LiteralV2 == nil ||
		f.loopCurrentOwnerV1.Source.RootType != "island" ||
		stmt == nil || target.Global || target.TypeName != "island" || target.SlotCount != 1 {
		return false, nil
	}
	matched := false
	for _, site := range f.loopCurrentSourceV1.LiteralV2.Replacements {
		if site == stmt {
			matched = true
		}
	}
	if !matched {
		return false, nil
	}
	source := releaseSource(stmt.At)
	drops, transfers,
		produces := f.dropBySource[source], f.transferBySource[source], f.produceBySource[source]
	if len(drops) != 1 || len(transfers) != 1 || len(produces) != 1 {
		return true, canonicalReleaseUnsupported(f.name, "literal Island loop replacement schedule")
	}
	old, staged, next := f.bindings[drops[0].
		BindingID], f.bindings[transfers[0].BindingID], f.bindings[produces[0].BindingID]
	if target.Base != old.local ||
		next.local != old.local || staged.local != -1 || old.storage != canonicalReleaseStorageIsland ||
		staged.
			storage != canonicalReleaseStorageIsland || next.storage != canonicalReleaseStorageIsland ||
		old.binding.ID ==
			staged.binding.ID || old.binding.ID == next.binding.ID || staged.binding.ID == next.binding.ID ||
		old.binding.DescriptorID !=
			staged.binding.DescriptorID || next.binding.DescriptorID != old.binding.DescriptorID {
		return true,
			canonicalReleaseUnsupported(f.name, "literal Island loop physical generation bindings")
	}
	staged.local = l.allocScratchSlots(1)
	f.bindings[staged.binding.ID] = staged
	slots, err := l.lowerExprAs(stmt.Value, target.TypeName)
	if err != nil {
		return true, err
	}
	if slots != 1 {
		return true, canonicalReleaseUnsupported(f.name, "literal Island loop RHS slot count")
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: staged.local, Pos: stmt.At})
	if err := l.emitAggregateOverwriteDropsV1(stmt.At); err != nil {
		return true, err
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal,
		Local: staged.local, ReleaseTransferPlan: releasePlanIRRef(transfers[0]), Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal,
		Local: target.Base, ReleaseProducePlan: releasePlanIRRef(produces[0]), Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: staged.local, Pos: stmt.At})
	delete(f.transferBySource, source)
	delete(f.produceBySource, source)
	return true, nil
}

func (f *canonicalReleaseFunction) literalIslandLoopPhysicalRowV2(
	fn ir.IRFunc) (allocplan.LoopCurrentOwnerPhysicalV1, error) {
	bad := func(reason string) (allocplan.LoopCurrentOwnerPhysicalV1, error) {
		return allocplan.LoopCurrentOwnerPhysicalV1{},
			canonicalReleaseUnsupported(f.name, "literal Island loop physical "+reason)
	}
	if f == nil || f.loopCurrentOwnerV1 ==
		nil || f.loopCurrentOwnerV1.Source.LiteralV2 == nil || !fn.ExplicitMemoryRuntimeV2 {
		return bad("missing explicit checked source")
	}
	source := f.loopCurrentOwnerV1.Source
	if !plir.EqualLiteralIslandLoopCheckedSourceV2(f.loopCurrentSourceV1, source) {
		return bad("checked AST changed")
	}
	planned := allocplan.FunctionPlan{Name: f.name}
	for _, release := range f.expected {
		planned.Releases = append(planned.Releases, release)
	}
	p, err := allocplan.LiteralIslandLoopReleaseReferencesV2(planned, source)
	if err != nil {
		return bad(err.Error())
	}
	w, capOffset := 1, 0
	if source.RootType != "island" {
		w, capOffset = 3, 1
	}
	current, found := f.bindings[source.CurrentBindingID]
	if !found || current.local != 2+capOffset {
		return bad("current owner root coordinate")
	}
	p.RootBase = 2
	p.InitialSize = 3 + w
	for i, tr := range source.LiteralV2.Transitions {
		staged, found := f.bindings[tr.FreshBindingID]
		target, targetFound := f.bindings[tr.TargetBindingID]
		base := p.InitialSize + 1 + i*(w+1)
		if !found || !targetFound || staged.local != base+capOffset || target.local != current.local {
			return bad("staging coordinate")
		}
		p.ScratchBases = append(p.ScratchBases, base)
		p.SizeLocals = append(p.SizeLocals, base+w)
	}
	var labels []int
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			labels = append(labels, instr.Label)
		}
	}
	if w == 1 {
		if len(labels) != 2 {
			return bad("bare label census")
		}
		p.HeaderLabel, p.AfterLabel, p.ExitLabel = labels[0], labels[1], -1
		for range p.Sites {
			p.DropLabels = append(p.DropLabels, -1)
		}
	} else {
		if len(labels) != len(p.Sites)+3 {
			return bad("guarded label census")
		}
		p.HeaderLabel, p.AfterLabel, p.ExitLabel = labels[0], labels[len(labels)-2], labels[len(labels)-1]
		p.DropLabels = append([]int(nil), labels[1:len(labels)-2]...)
	}
	wire, err := json.Marshal(fn)
	if err != nil {
		return bad("function wire")
	}
	digest, err := allocplan.LoopCurrentOwnerIRFuncDigestV1(fn)
	if err != nil {
		return bad("function digest")
	}
	row := allocplan.LoopCurrentOwnerPhysicalV1{
		Schema: allocplan.LoopCurrentOwnerPhysicalSchemaV1, SourcePlanDigest: f.loopCurrentOwnerV1.Digest,
		ReleaseABI: f.loopCurrentReleaseABIV1,
		Module:     source.Module, Function: source.FunctionID, WhileSource: source.WhileSource,
		PreOptIRFuncWire:   wire,
		PreOptIRFuncDigest: digest, IndexLocal: 2 + w, LimitLocal: -1, LiteralV2: &p}
	want, err := allocplan.LiteralIslandLoopInstructionsV2(source, row)
	if err != nil {
		return bad(err.Error())
	}
	if !reflect.DeepEqual(fn.Instrs, want) {
		for i := 0; i < len(fn.Instrs) && i < len(want); i++ {
			if !reflect.DeepEqual(fn.Instrs[i], want[i]) {
				return bad(fmt.Sprintf("instruction %d: got %+v want %+v", i, fn.Instrs[i], want[i]))
			}
		}
		return bad(fmt.Sprintf("instruction census got %d want %d", len(fn.Instrs), len(want)))
	}
	if fn.ParamSlots != 2 ||
		fn.ReturnSlots != 1 || fn.LocalSlots != 4+w+len(p.Sites)*(w+1) || !fn.NativeIslandCapabilityV2 ||
		fn.MemoryDomainLocal != 0 ||
		fn.AllocatorAuthorityLocal != 1 || fn.SourceValueBaseLocal != 2 || len(fn.OwnedParams) != 0 ||
		!slices.Equal(fn.ParamScalarKinds, []ir.IRScalarKindV1{ir.IRScalarI64V1, ir.IRScalarI64V1}) {
		return bad("ABI or slot census")
	}
	return allocplan.FinalizeLoopCurrentOwnerPhysicalV1(row)
}
