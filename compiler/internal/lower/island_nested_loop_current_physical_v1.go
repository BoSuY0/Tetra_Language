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

// loopCurrentOwnerSourceForLoweringV1 replays the one checked loop source and
// its predecessor-indexed PLIR row before a lower-specific exception is used.
// A row alone does not authorize physical lowering.
func loopCurrentOwnerSourceForLoweringV1(
	checked semantics.CheckedFunc,
	fn plir.Function,
	program *plir.Program,
	plan *allocplan.Plan,
	types map[string]*semantics.TypeInfo,
) (*allocplan.LoopCurrentOwnerPhiPlanV1, error) {
	if len(fn.LoopCurrentOwnerPhisV1) == 0 {
		return nil, nil
	}
	if plan == nil || program == nil || len(fn.LoopCurrentOwnerPhisV1) != 1 ||
		len(plan.LoopCurrentOwnerPhisV1) != 1 ||
		checked.Name != fn.Name || checked.Module != fn.Module {
		return nil, fmt.Errorf("lower: loop current owner has no unique checked source")
	}
	candidate, ok := semantics.CheckedLoopCurrentOwnerCandidateV1(checked, types)
	if !ok || candidate.While == nil || candidate.Replacement == nil ||
		candidate.Initial == nil || candidate.Exit == nil {
		return nil, fmt.Errorf("lower: loop current owner source is not checked")
	}
	if candidate.LiteralV2 != nil {
		return literalIslandLoopSourceForLoweringV2(checked, fn, program, plan, candidate)
	}
	initialCall, ok := candidate.Initial.Value.(*frontend.CallExpr)
	if !ok {
		return nil, fmt.Errorf("lower: loop current owner initial constructor is not direct")
	}
	rows, err := plir.CheckedLoopCurrentOwnerPhisV1(program)
	if err != nil || len(rows) != 1 {
		return nil, fmt.Errorf("lower: loop current owner PLIR is not verified: %v", err)
	}
	source := rows[0]
	planned := plan.LoopCurrentOwnerPhisV1[0]
	if err := allocplan.VerifyPlanned(plan); err != nil ||
		planned.Schema != allocplan.LoopCurrentOwnerPhiPlanSchemaV1 ||
		!reflect.DeepEqual(planned.Source, source) ||
		source.Module != checked.Module || source.FunctionID != checked.Name ||
		source.WhileSource != releaseSource(candidate.While.At) ||
		source.InitialSource != releaseSource(initialCall.At) ||
		source.Transition.AssignSource != releaseSource(candidate.Replacement.At) ||
		source.ExitCleanupSource != "return@"+releaseSource(candidate.Exit.At) ||
		source.RootName != candidate.RootName ||
		source.RootType != candidate.RootType ||
		source.EnumType != candidate.EnumType ||
		source.HeldOrdinal != candidate.HeldOrdinal ||
		source.IndexLocal != candidate.IndexName ||
		source.LimitParam != candidate.LimitName {
		return nil, fmt.Errorf("lower: loop current owner Plan differs from checked source")
	}
	copy := allocplan.CloneLoopCurrentOwnerPhiPlanV1(planned)
	return &copy, nil
}

// lowerLoopCurrentOwnerCandidateV1 is a production-private construction path.
// It runs the canonical checked-source and release-plan steps, and it returns
// only after the lower-specific physical proof succeeds. Public lower entries
// keep their loop-current refusal until a separate final admission decision.
func lowerLoopCurrentOwnerCandidateV1(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	opt Options,
) (*ProgramResult, error) {
	if checked == nil || plan == nil ||
		opt.Target != "linux-x64" || !opt.CanonicalReleaseLowering ||
		!opt.PhysicalOwnerTokenABI || opt.AllowIsolatedLegacyIslandLowering ||
		opt.OwnedAllocDropLowering && plan.ReleaseABI != "" ||
		len(plan.LoopCurrentOwnerPhisV1) != 1 ||
		len(plan.LoopCurrentOwnerPhysicalV1) != 0 {
		return nil, fmt.Errorf(
			"lower: loop current owner candidate requires one canonical Linux x64 source",
		)
	}
	if err := allocplan.VerifyPlanned(plan); err != nil {
		return nil, err
	}
	programIR, err := plir.FromCheckedProgram(checked)
	if err != nil {
		return nil, err
	}
	if err := plir.VerifyProgram(programIR); err != nil {
		return nil, plir.ReleaseLifecycleUserDiagnosticV1(err)
	}
	if err := allocplan.VerifyReleasePlanForProgram(plan, programIR); err != nil {
		return nil, err
	}
	var candidate *allocplan.LoopCurrentOwnerPhiPlanV1
	for _, fn := range checked.Funcs {
		for _, lowered := range programIR.Funcs {
			if fn.Name != lowered.Name || fn.Module != lowered.Module ||
				len(lowered.LoopCurrentOwnerPhisV1) == 0 {
				continue
			}
			if candidate != nil {
				return nil, fmt.Errorf("lower: loop current owner candidate is ambiguous")
			}
			candidate, err = loopCurrentOwnerSourceForLoweringV1(
				fn, lowered, programIR, plan, checked.Types,
			)
			if err != nil {
				return nil, err
			}
		}
	}
	if candidate == nil {
		return nil, fmt.Errorf("lower: loop current owner candidate is missing")
	}
	canonicalRelease, err := buildCanonicalReleaseProgramWithOptions(
		checked, programIR, plan, false,
	)
	if err != nil {
		return nil, err
	}
	return lowerWithVerifiedPlanIncrementalCore(
		checked, plan, opt, canonicalRelease, nil, nil, nil, candidate,
	)
}

// loopCurrentOwnerPlannedActionsV1 enumerates every logical release action
// for the one checked four-binding loop. The entry/backedge transfers are
// predecessor selections, not extra executable capability moves.
func loopCurrentOwnerPlannedActionsV1(
	fn plir.Function,
	planned allocplan.FunctionPlan,
	row plir.LoopCurrentOwnerPhiV1,
) error {
	if row.LiteralV2 != nil {
		return literalIslandLoopPlannedActionsV2(fn, planned, row)
	}
	if len(row.Incoming) != 2 || len(fn.CleanupPlan) != 1 ||
		len(planned.ReleaseBindings) != 4 || len(planned.Releases) != 8 {
		return fmt.Errorf("lower: loop current owner release schedule is incomplete")
	}
	type action struct {
		id      string
		source  string
		role    plir.ReleaseUseRole
		binding string
	}
	cleanupID := fmt.Sprintf("cleanup:%d", fn.CleanupPlan[0].Order)
	want := []action{
		{row.Incoming[0].ProduceOpID, row.InitialProduceSource,
			plir.ReleaseUseProduce, row.Incoming[0].BindingID},
		{row.Incoming[0].TransferOpID, row.Incoming[0].ActionSource,
			plir.ReleaseUseTransfer, row.Incoming[0].BindingID},
		{row.Transition.FreshProduceOpID, row.Transition.ProduceSource,
			plir.ReleaseUseProduce, row.Transition.FreshBindingID},
		{row.Transition.OldDropOpID, row.Transition.AssignSource,
			plir.ReleaseUseDrop, row.CurrentBindingID},
		{row.Transition.TransferProduceOpID, row.Transition.AssignSource,
			plir.ReleaseUseTransfer, row.Transition.FreshBindingID},
		{row.Transition.TransferProduceOpID, row.Transition.AssignSource,
			plir.ReleaseUseProduce, row.Transition.TargetBindingID},
		{row.Incoming[1].TransferOpID, row.Incoming[1].ActionSource,
			plir.ReleaseUseTransfer, row.Incoming[1].BindingID},
		{cleanupID, row.ExitCleanupSource,
			plir.ReleaseUseDrop, row.CurrentBindingID},
	}
	bindings := map[string]string{
		row.Incoming[0].BindingID:     row.Incoming[0].BindingDigest,
		row.CurrentBindingID:          row.CurrentBindingDigest,
		row.Transition.FreshBindingID: "",
		row.Incoming[1].BindingID:     row.Incoming[1].BindingDigest,
	}
	if len(bindings) != 4 {
		return fmt.Errorf("lower: loop current owner bindings are not distinct")
	}
	for _, binding := range planned.ReleaseBindings {
		wantDigest, ok := bindings[binding.ID]
		if !ok || binding.DescriptorID != row.DescriptorID ||
			wantDigest != "" && binding.Digest != wantDigest ||
			len(binding.DropFlags) != 0 || len(binding.Tokens) != 0 {
			return fmt.Errorf("lower: loop current owner binding differs from PLIR")
		}
		if binding.ID == row.CurrentBindingID &&
			(binding.BirthID != row.CurrentBirthID ||
				binding.ValueID != row.LeafValueID) {
			return fmt.Errorf("lower: loop current owner current binding differs")
		}
		delete(bindings, binding.ID)
	}
	if len(bindings) != 0 {
		return fmt.Errorf("lower: loop current owner binding is missing")
	}
	for _, release := range planned.Releases {
		if release.DescriptorID != row.DescriptorID ||
			!slices.Equal(release.GuardIDs, row.GuardIDs) ||
			len(release.Tokens) != 0 || len(release.DropFlags) != 0 ||
			!release.EarlyReleaseSafe ||
			release.DescriptorAction.Kind != releasecontract.ReleaseActionIsland {
			return fmt.Errorf("lower: loop current owner release metadata differs")
		}
		found := false
		for index, action := range want {
			if release.ActionID == action.id &&
				release.ActionSource == action.source &&
				release.Role == action.role &&
				release.BindingID == action.binding {
				want = append(want[:index], want[index+1:]...)
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("lower: loop current owner has an extra release action")
		}
	}
	if len(want) != 0 {
		return fmt.Errorf("lower: loop current owner release action is missing")
	}
	return nil
}

func loopCurrentOwnerBindingCountsV1(
	row plir.LoopCurrentOwnerPhiV1,
	id string,
) (produce int, terminal int, found bool) {
	if row.LiteralV2 != nil {
		return literalIslandLoopBindingCountsV2(row, id)
	}
	switch id {
	case row.Incoming[0].BindingID:
		return 1, 1, true
	case row.CurrentBindingID:
		return 0, 2, true
	case row.Transition.FreshBindingID, row.Incoming[1].BindingID:
		return 1, 1, true
	default:
		return 0, 0, false
	}
}

func (f *canonicalReleaseFunction) loopCurrentOwnerReleaseRefV1(
	actionID, bindingID string, role plir.ReleaseUseRole,
) (ir.IRReleasePlanRefV1, bool) {
	var selected ir.IRReleasePlanRefV1
	found := false
	for _, release := range f.expected {
		if release.ActionID != actionID || release.BindingID != bindingID ||
			release.Role != role {
			continue
		}
		if found || release.DescriptorID != f.loopCurrentOwnerV1.Source.DescriptorID ||
			!slices.Equal(release.GuardIDs, f.loopCurrentOwnerV1.Source.GuardIDs) {
			return ir.IRReleasePlanRefV1{}, false
		}
		selected = releasePlanIRRef(release)
		found = true
	}
	return selected, found
}

// loopCurrentOwnerPhysicalRowV1 proves the first loop form from the complete
// emitted function. The checked source permits one header, one body and one
// after edge. The exact instruction grammar leaves no extra alias, address,
// side-entry, break or failure edge. Each traversal executes a fresh Island
// constructor before dropping the old current owner. The scratch capability
// is erased before the only backedge. The zero-iteration edge goes straight
// from the header to the guarded current-owner exit cleanup.
func (f *canonicalReleaseFunction) loopCurrentOwnerPhysicalRowV1(
	fn ir.IRFunc,
) (allocplan.LoopCurrentOwnerPhysicalV1, error) {
	if f != nil && f.loopCurrentOwnerV1 != nil && f.loopCurrentOwnerV1.Source.LiteralV2 != nil {
		return f.literalIslandLoopPhysicalRowV2(fn)
	}
	bad := func(reason string) (allocplan.LoopCurrentOwnerPhysicalV1, error) {
		name := ""
		if f != nil {
			name = f.name
		}
		return allocplan.LoopCurrentOwnerPhysicalV1{},
			canonicalReleaseUnsupported(name, "loop current owner physical "+reason)
	}
	if f == nil || f.loopCurrentOwnerV1 == nil || fn.Name != f.name ||
		len(fn.Instrs) != 65 || !fn.NativeIslandCapabilityV2 ||
		!fn.RequiresMemDomain || !fn.RequiresCallABIDigest ||
		fn.CallABIDigest == "" || fn.LogicalCallABIDigest == "" ||
		fn.ParamSlots != 3 || fn.ReturnSlots != 1 ||
		fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 ||
		fn.SourceValueBaseLocal != 2 || len(fn.OwnedParams) != 0 ||
		fn.LocalSlots != len(fn.LocalScalarKinds) || fn.LocalSlots < 12 ||
		!slices.Equal(fn.ParamScalarKinds, []ir.IRScalarKindV1{
			ir.IRScalarI64V1, ir.IRScalarI64V1, ir.IRScalarI32V1,
		}) || !slices.Equal(fn.ReturnScalarKinds,
		[]ir.IRScalarKindV1{ir.IRScalarI32V1}) ||
		f.loopCurrentReleaseABIV1 == "" {
		return bad("ABI or function shape")
	}
	source := f.loopCurrentOwnerV1.Source
	checked := f.loopCurrentSourceV1
	if checked.Initial == nil || checked.IndexInitial == nil ||
		checked.While == nil || checked.Replacement == nil ||
		checked.Increment == nil || checked.Exit == nil {
		return bad("checked source")
	}
	initialCall, initialOK := checked.Initial.Value.(*frontend.CallExpr)
	if !initialOK || len(initialCall.Args) != 1 {
		return bad("initial constructor")
	}
	initialProducer, producerOK := initialCall.Args[0].(*frontend.CallExpr)
	if !producerOK || len(initialProducer.Args) != 1 {
		return bad("initial producer")
	}
	initialSize, sizeOK := initialProducer.Args[0].(*frontend.NumberExpr)
	indexZero, zeroOK := checked.IndexInitial.Value.(*frontend.NumberExpr)
	condition, conditionOK := checked.While.Cond.(*frontend.BinaryExpr)
	if !conditionOK {
		return bad("loop condition")
	}
	conditionIndex, conditionIndexOK := condition.Left.(*frontend.IdentExpr)
	conditionLimit, conditionLimitOK := condition.Right.(*frontend.IdentExpr)
	outerCall, outerOK := checked.Replacement.Value.(*frontend.CallExpr)
	if !outerOK || len(outerCall.Args) != 1 {
		return bad("body constructor")
	}
	bodyProducer, bodyProducerOK := outerCall.Args[0].(*frontend.CallExpr)
	if !bodyProducerOK || len(bodyProducer.Args) != 1 {
		return bad("body producer")
	}
	bodySize, bodySizeOK := bodyProducer.Args[0].(*frontend.NumberExpr)
	increment, incrementOK := checked.Increment.Value.(*frontend.BinaryExpr)
	if !incrementOK {
		return bad("induction")
	}
	incrementIndex, incrementIndexOK := increment.Left.(*frontend.IdentExpr)
	incrementOne, incrementOneOK := increment.Right.(*frontend.NumberExpr)
	exitIndex, exitOK := checked.Exit.Value.(*frontend.IdentExpr)
	if !initialOK || !producerOK || !sizeOK || !zeroOK ||
		!conditionOK || !conditionIndexOK || !conditionLimitOK ||
		!outerOK || !bodyProducerOK || !bodySizeOK ||
		!incrementOK || !incrementIndexOK || !incrementOneOK || !exitOK ||
		checked.RootName != source.RootName || checked.RootType != source.RootType ||
		checked.HeldOrdinal != source.HeldOrdinal ||
		releaseSource(initialProducer.At) != source.InitialProduceSource ||
		releaseSource(bodyProducer.At) != source.Transition.ProduceSource ||
		releaseSource(checked.While.At) != source.WhileSource {
		return bad("checked source positions")
	}
	entry, entryOK := f.loopCurrentOwnerReleaseRefV1(
		source.Incoming[0].ProduceOpID, source.Incoming[0].BindingID,
		plir.ReleaseUseProduce,
	)
	fresh, freshOK := f.loopCurrentOwnerReleaseRefV1(
		source.Transition.FreshProduceOpID,
		source.Transition.FreshBindingID, plir.ReleaseUseProduce,
	)
	oldDrop, oldOK := f.loopCurrentOwnerReleaseRefV1(
		source.Transition.OldDropOpID, source.CurrentBindingID,
		plir.ReleaseUseDrop,
	)
	transfer, transferOK := f.loopCurrentOwnerReleaseRefV1(
		source.Transition.TransferProduceOpID,
		source.Transition.FreshBindingID, plir.ReleaseUseTransfer,
	)
	target, targetOK := f.loopCurrentOwnerReleaseRefV1(
		source.Transition.TransferProduceOpID,
		source.Transition.TargetBindingID, plir.ReleaseUseProduce,
	)
	var exitRef ir.IRReleasePlanRefV1
	exitCount := 0
	for _, release := range f.expected {
		if release.Role == plir.ReleaseUseDrop &&
			release.BindingID == source.CurrentBindingID &&
			release.ActionSource == source.ExitCleanupSource {
			exitRef = releasePlanIRRef(release)
			exitCount++
		}
	}
	if !entryOK || !freshOK || !oldOK || !transferOK || !targetOK ||
		exitCount != 1 {
		return bad("release references")
	}
	initialBinding, initialOK := f.bindings[source.Incoming[0].BindingID]
	currentBinding, currentOK := f.bindings[source.CurrentBindingID]
	freshBinding, stagedOK := f.bindings[source.Transition.FreshBindingID]
	targetBinding, targetOK := f.bindings[source.Transition.TargetBindingID]
	rootCap := currentBinding.local
	scratchCap := freshBinding.local
	rootTag, rootPresent := rootCap-1, rootCap+1
	scratchTag, scratchPresent := scratchCap-1, scratchCap+1
	indexLocal := fn.Instrs[10].Local
	limitLocal := fn.SourceValueBaseLocal
	initialTemp, bodyTemp := fn.Instrs[2].Local, fn.Instrs[18].Local
	if !initialOK || !currentOK || !stagedOK || !targetOK ||
		rootCap < fn.ParamSlots || scratchTag <= rootPresent ||
		scratchPresent >= fn.LocalSlots ||
		initialBinding.local != rootCap || targetBinding.local != rootCap ||
		initialBinding.binding.DescriptorID != source.DescriptorID ||
		currentBinding.binding.DescriptorID != source.DescriptorID ||
		freshBinding.binding.DescriptorID != source.DescriptorID ||
		targetBinding.binding.DescriptorID != source.DescriptorID ||
		indexLocal <= rootPresent || indexLocal >= fn.LocalSlots ||
		initialTemp <= indexLocal || initialTemp >= fn.LocalSlots ||
		bodyTemp <= scratchPresent || bodyTemp >= fn.LocalSlots ||
		limitLocal != 2 ||
		!slices.Equal(fn.LocalScalarKinds[:3], fn.ParamScalarKinds) {
		return bad("owner slots")
	}
	root := allocplan.LoopCurrentOwnerSlotTripleV1{
		Present: rootPresent, Capability: rootCap, Tag: rootTag,
		Kinds: [3]ir.IRScalarKindV1{
			fn.LocalScalarKinds[rootPresent],
			fn.LocalScalarKinds[rootCap],
			fn.LocalScalarKinds[rootTag],
		},
	}
	scratch := allocplan.LoopCurrentOwnerSlotTripleV1{
		Present: scratchPresent, Capability: scratchCap, Tag: scratchTag,
		Kinds: [3]ir.IRScalarKindV1{
			fn.LocalScalarKinds[scratchPresent],
			fn.LocalScalarKinds[scratchCap],
			fn.LocalScalarKinds[scratchTag],
		},
	}
	rootKinds := irScalarKindsForTypeV1(source.RootType, f.types, map[string]bool{})
	if len(rootKinds) != 3 {
		return bad("checked root scalar layout")
	}
	wantKinds := [3]ir.IRScalarKindV1{
		rootKinds[2], rootKinds[1], rootKinds[0],
	}
	if root.Kinds != wantKinds || scratch.Kinds != wantKinds ||
		fn.LocalScalarKinds[indexLocal] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[limitLocal] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[fn.MemoryDomainLocal] != ir.IRScalarI64V1 ||
		fn.LocalScalarKinds[fn.AllocatorAuthorityLocal] != ir.IRScalarI64V1 {
		return bad("owner scalar kinds")
	}
	header := fn.Instrs[11].Label
	dropSkip := fn.Instrs[34].Label
	after := fn.Instrs[52].Label
	exitSkip := fn.Instrs[63].Label
	if header < 0 || dropSkip < 0 || after < 0 || exitSkip < 0 ||
		header == dropSkip || header == after || header == exitSkip ||
		dropSkip == after || dropSkip == exitSkip || after == exitSkip {
		return bad("CFG labels")
	}
	plain := func(kind ir.IRInstrKind, local int, imm int32, label int,
		pos frontend.Position) ir.IRInstr {
		return ir.IRInstr{Kind: kind, Local: local, Imm: imm, Label: label, Pos: pos}
	}
	release := func(kind ir.IRInstrKind, ref ir.IRReleasePlanRefV1,
		pos frontend.Position) ir.IRInstr {
		return ir.IRInstr{Kind: kind, LayoutID: "layout:island:v1",
			OwnershipDomain: ir.IROwnershipDomainIsland,
			ReleaseKind:     ir.IRReleaseKindIslandMappingV1,
			ReleasePlan:     ref, Pos: pos}
	}
	initialPos := checked.Initial.At
	indexPos := checked.IndexInitial.At
	whilePos := checked.While.At
	bodyPos := checked.Replacement.At
	incrementPos := checked.Increment.At
	exitPos := checked.Exit.At
	want := []ir.IRInstr{
		plain(ir.IRConstI32, 0, source.HeldOrdinal, 0, initialCall.At),
		plain(ir.IRConstI32, 0, source.InitialBytes, 0, initialSize.At),
		plain(ir.IRStoreLocal, initialTemp, 0, 0, initialSize.At),
		plain(ir.IRLoadLocal, initialTemp, 0, 0, initialProducer.At),
		{Kind: ir.IRIslandNew, ReleasePlan: entry, Pos: initialProducer.At,
			RequiresMemDomain: true, MemoryDomainLocal: fn.MemoryDomainLocal,
			AllocatorAuthorityLocal: fn.AllocatorAuthorityLocal},
		plain(ir.IRConstI32, 0, 1, 0, initialCall.At),
		plain(ir.IRStoreLocal, rootPresent, 0, 0, initialPos),
		plain(ir.IRStoreLocal, rootCap, 0, 0, initialPos),
		plain(ir.IRStoreLocal, rootTag, 0, 0, initialPos),
		plain(ir.IRConstI32, 0, 0, 0, indexZero.At),
		plain(ir.IRStoreLocal, indexLocal, 0, 0, indexPos),
		plain(ir.IRLabel, 0, 0, header, whilePos),
		plain(ir.IRLoadLocal, indexLocal, 0, 0, conditionIndex.At),
		plain(ir.IRLoadLocal, limitLocal, 0, 0, conditionLimit.At),
		plain(ir.IRCmpLtI32, 0, 0, 0, condition.At),
		plain(ir.IRJmpIfZero, 0, 0, after, whilePos),
		plain(ir.IRConstI32, 0, source.HeldOrdinal, 0, outerCall.At),
		plain(ir.IRConstI32, 0, source.Transition.FreshBytes, 0, bodySize.At),
		plain(ir.IRStoreLocal, bodyTemp, 0, 0, bodySize.At),
		plain(ir.IRLoadLocal, bodyTemp, 0, 0, bodyProducer.At),
		{Kind: ir.IRIslandNew, ReleasePlan: fresh, Pos: bodyProducer.At,
			RequiresMemDomain: true, MemoryDomainLocal: fn.MemoryDomainLocal,
			AllocatorAuthorityLocal: fn.AllocatorAuthorityLocal},
		plain(ir.IRConstI32, 0, 1, 0, outerCall.At),
		plain(ir.IRStoreLocal, scratchPresent, 0, 0, bodyPos),
		plain(ir.IRStoreLocal, scratchCap, 0, 0, bodyPos),
		plain(ir.IRStoreLocal, scratchTag, 0, 0, bodyPos),
		plain(ir.IRLoadLocal, rootPresent, 0, 0, bodyPos),
		plain(ir.IRJmpIfZero, 0, 0, dropSkip, bodyPos),
		plain(ir.IRLoadLocal, rootTag, 0, 0, bodyPos),
		plain(ir.IRConstI32, 0, source.HeldOrdinal, 0, bodyPos),
		plain(ir.IRCmpEqI32, 0, 0, 0, bodyPos),
		plain(ir.IRJmpIfZero, 0, 0, dropSkip, bodyPos),
		plain(ir.IRLoadLocal, rootCap, 0, 0, bodyPos),
		release(ir.IRDropOwned, oldDrop, bodyPos),
		release(ir.IRIslandFree, oldDrop, bodyPos),
		plain(ir.IRLabel, 0, 0, dropSkip, bodyPos),
		{Kind: ir.IRLoadLocal, Local: scratchCap,
			ReleaseTransferPlan: transfer, Pos: bodyPos},
		{Kind: ir.IRStoreLocal, Local: rootCap,
			ReleaseProducePlan: target, Pos: bodyPos},
		plain(ir.IRLoadLocal, scratchTag, 0, 0, bodyPos),
		plain(ir.IRStoreLocal, rootTag, 0, 0, bodyPos),
		plain(ir.IRLoadLocal, scratchPresent, 0, 0, bodyPos),
		plain(ir.IRStoreLocal, rootPresent, 0, 0, bodyPos),
		plain(ir.IRConstI32, 0, 0, 0, bodyPos),
		plain(ir.IRStoreLocal, scratchCap, 0, 0, bodyPos),
		plain(ir.IRConstI32, 0, 0, 0, bodyPos),
		plain(ir.IRStoreLocal, scratchTag, 0, 0, bodyPos),
		plain(ir.IRConstI32, 0, 0, 0, bodyPos),
		plain(ir.IRStoreLocal, scratchPresent, 0, 0, bodyPos),
		plain(ir.IRLoadLocal, indexLocal, 0, 0, incrementIndex.At),
		plain(ir.IRConstI32, 0, 1, 0, incrementOne.At),
		plain(ir.IRAddI32, 0, 0, 0, increment.At),
		plain(ir.IRStoreLocal, indexLocal, 0, 0, incrementPos),
		plain(ir.IRJmp, 0, 0, header, whilePos),
		plain(ir.IRLabel, 0, 0, after, whilePos),
		plain(ir.IRLoadLocal, indexLocal, 0, 0, exitIndex.At),
		plain(ir.IRLoadLocal, rootPresent, 0, 0, exitPos),
		plain(ir.IRJmpIfZero, 0, 0, exitSkip, exitPos),
		plain(ir.IRLoadLocal, rootTag, 0, 0, exitPos),
		plain(ir.IRConstI32, 0, source.HeldOrdinal, 0, exitPos),
		plain(ir.IRCmpEqI32, 0, 0, 0, exitPos),
		plain(ir.IRJmpIfZero, 0, 0, exitSkip, exitPos),
		plain(ir.IRLoadLocal, rootCap, 0, 0, exitPos),
		release(ir.IRDropOwned, exitRef, exitPos),
		release(ir.IRIslandFree, exitRef, exitPos),
		plain(ir.IRLabel, 0, 0, exitSkip, exitPos),
		plain(ir.IRReturn, 0, 0, 0, exitPos),
	}
	if len(want) != len(fn.Instrs) {
		return bad("instruction count")
	}
	for index, expected := range want {
		if !reflect.DeepEqual(fn.Instrs[index], expected) {
			return bad(fmt.Sprintf("instruction %d", index))
		}
	}
	functionWire, err := json.Marshal(fn)
	if err != nil {
		return bad("function wire")
	}
	functionDigest, err := allocplan.LoopCurrentOwnerIRFuncDigestV1(fn)
	if err != nil {
		return bad("function digest")
	}
	row := allocplan.LoopCurrentOwnerPhysicalV1{
		Schema:           allocplan.LoopCurrentOwnerPhysicalSchemaV1,
		SourcePlanDigest: f.loopCurrentOwnerV1.Digest,
		ReleaseABI:       f.loopCurrentReleaseABIV1,
		Module:           source.Module, Function: source.FunctionID,
		WhileSource:        source.WhileSource,
		PreOptIRFuncDigest: functionDigest,
		PreOptIRFuncWire:   functionWire,
		Root:               root, Scratch: scratch,
		IndexLocal: indexLocal, LimitLocal: limitLocal,
		Entry: allocplan.LoopCurrentOwnerEntryPhysicalV1{
			ProducerIndex: 4, RootStoreIndices: [3]int{6, 7, 8},
			ProduceRef: entry,
		},
		Loop: allocplan.LoopCurrentOwnerLoopPhysicalV1{
			HeaderLabelIndex: 11, HeaderLabel: header,
			ConditionStartIndex: 12, FalseJumpIndex: 15,
			BodyStartIndex: 16, BodyProducerIndex: 20,
			ScratchStoreIndices: [3]int{22, 23, 24},
			GuardIndex:          25, OldDropIndex: 32, OldFreeIndex: 33,
			TransferLoadIndex: 35, ProduceStoreIndex: 36,
			RootGuardStoreIndices: [2]int{38, 40},
			ScratchZeroIndices:    [3]int{42, 44, 46},
			LatchJumpIndex:        51, AfterLabelIndex: 52, AfterLabel: after,
			FreshProduceRef: fresh, OldDropRef: oldDrop,
			TransferRef: transfer, TargetProduceRef: target,
		},
		Exit: allocplan.LoopCurrentOwnerExitPhysicalV1{
			GuardIndex: 54, DropIndex: 61, FreeIndex: 62,
			ReturnIndex: 64, DropRef: exitRef,
		},
	}
	row, err = allocplan.FinalizeLoopCurrentOwnerPhysicalV1(row)
	if err != nil {
		return bad("row finalization")
	}
	return row, nil
}

func (f *canonicalReleaseFunction) validateLoopCurrentOwnerIRV1(fn ir.IRFunc) error {
	_, err := f.loopCurrentOwnerPhysicalRowV1(fn)
	return err
}

func verifyLoopCurrentOwnerCheckedABIV1(
	checked *semantics.CheckedProgram, fn ir.IRFunc,
) error {
	if checked == nil {
		return fmt.Errorf("lower: loop current owner missing checked ABI")
	}
	sig, found := checked.FuncSigs[fn.Name]
	if !found {
		return fmt.Errorf("lower: loop current owner missing checked function signature")
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		fn.Name, sig, checked.Types, checked.ReleaseDescriptors,
		"linux-x64", true,
	)
	if err != nil {
		return err
	}
	if abi == nil || !abi.contract.RequiresMemDomain ||
		!fn.NativeIslandCapabilityV2 || !fn.RequiresMemDomain ||
		fn.CallABIDigest != abi.contract.Digest ||
		fn.LogicalCallABIDigest != abi.contract.LogicalDigest ||
		!fn.RequiresCallABIDigest ||
		fn.ParamSlots != physicalParamSlots(sig.ParamSlots, abi) ||
		fn.SourceValueBaseLocal != physicalSourceValueBaseSlot(abi) ||
		fn.MemoryDomainLocal != physicalMetadataLocalSlot(
			abi, abi.contract.MemoryDomainSlot) ||
		fn.AllocatorAuthorityLocal != physicalMetadataLocalSlot(
			abi, abi.contract.AllocatorAuthoritySlot) {
		return fmt.Errorf("lower: loop current owner physical ABI differs from checked signature")
	}
	return nil
}
