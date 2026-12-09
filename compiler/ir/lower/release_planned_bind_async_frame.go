package lower

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
)

func (f *canonicalReleaseFunction) bindAsyncFrameV1(
	point *ir.IRAsyncSuspendPointV1,
	source string,
) error {
	if f == nil || point == nil {
		return nil
	}
	planned, ok := f.asyncFramesBySource[source]
	if !ok {
		return canonicalReleaseUnsupported(f.name, "missing async cleanup frame")
	}
	point.LogicalFrameLayoutDigest = planned.FrameLayoutDigest
	point.CleanupDigest = planned.CleanupDigest
	point.ResumeEdgeID = planned.ResumeEdgeID
	point.CancelEdgeID = planned.CancelEdgeID
	point.DestroyEdgeID = planned.DestroyEdgeID
	point.TerminalPolicy = planned.TerminalPolicy
	for _, binding := range planned.ReleaseBindings {
		frame := ir.IRAsyncFrameReleaseBindingV1{
			BindingID:        binding.BindingID,
			ValueID:          binding.ValueID,
			DescriptorID:     binding.DescriptorID,
			Role:             binding.Role,
			TokenIsLiveState: binding.TokenIsLiveState,
		}
		for _, tokenValueID := range binding.TokenValueIDs {
			local, found := f.tokenLocals[tokenValueID]
			if !found {
				return canonicalReleaseUnsupported(
					f.name,
					"async frame token local",
				)
			}
			frame.TokenLocals = append(frame.TokenLocals, local)
		}
		for _, stateValueID := range binding.LiveStateValueIDs {
			local, found := f.dropStateLocals[stateValueID]
			if !found {
				return canonicalReleaseUnsupported(
					f.name,
					"async frame live-state local",
				)
			}
			frame.LiveStateLocals = append(frame.LiveStateLocals, local)
		}
		point.ReleaseBindings = append(point.ReleaseBindings, frame)
	}
	digest, err := ir.AsyncPhysicalFrameLayoutDigestV1(*point)
	if err != nil {
		return fmt.Errorf("lower: async frame layout: %w", err)
	}
	point.PhysicalFrameLayoutDigest = digest
	return nil
}

func releaseCleanupSource(edge string, pos frontend.Position) string {
	source := strings.TrimSpace(edge)
	if formatted := releaseSource(pos); formatted != "" {
		source += "@" + formatted
	}
	return source
}

func (p *canonicalReleaseProgram) function(
	name string,
) *canonicalReleaseFunction {
	if p == nil {
		return nil
	}
	return p.functions[name]
}

func (p *canonicalReleaseProgram) usesLegacy(name string) bool {
	return p != nil && p.legacyFunctions[name]
}

func (f *canonicalReleaseFunction) takeProduce(
	pos frontend.Position,
) (ir.IRReleasePlanRefV1, error) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, nil
	}
	source := releaseSource(pos)
	releases := f.produceBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, canonicalReleaseUnsupported(
			f.name,
			"unplanned release birth",
		)
	}
	release := releases[0]
	f.produceBySource[source] = releases[1:]
	return releasePlanIRRef(release), nil
}

func (l *lowerer) canonicalAllocationBirthInstr(
	kind ir.IRInstrKind,
	name string,
	pos frontend.Position,
) (ir.IRInstr, error) {
	ref, err := l.canonicalRelease.takeProduce(pos)
	if err != nil {
		return ir.IRInstr{}, err
	}
	instr := ir.IRInstr{Kind: kind, Name: name, Pos: pos}
	if ref.PlanID == "" {
		return instr, nil
	}
	binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(ref)
	if !ok || binding.storage != canonicalReleaseStorageAllocation {
		return ir.IRInstr{}, canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"allocation birth token local",
		)
	}
	instr.LayoutID = "layout:owned-allocation:v2"
	instr.OwnershipDomain = ir.IROwnershipDomainHeap
	instr.ReleaseKind = ir.IRReleaseKindWorkerSpanHeapV2
	instr.ReleasePlan = ref
	instr.OwnerTokenLocal = tokenLocal
	instr.HasOwnerToken = true
	if l.memoryDomainLocal >= 0 || l.allocatorAuthorityLocal >= 0 {
		if l.memoryDomainLocal < 0 || l.allocatorAuthorityLocal < 0 {
			return ir.IRInstr{}, canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"partial memory v2 allocation binding",
			)
		}
		instr.RequiresMemDomain = true
		instr.MemoryDomainLocal = l.memoryDomainLocal
		instr.AllocatorAuthorityLocal = l.allocatorAuthorityLocal
	}
	l.islandSliceOwnerTokens[binding.localName] = tokenLocal
	return instr, nil
}

func (f *canonicalReleaseFunction) takeExplicitDrop(
	owner string,
	pos frontend.Position,
) (ir.IRReleasePlanRefV1, error) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, nil
	}
	if ref, handled, err := f.takeDeferredExplicitDropV2(owner, pos); handled {
		return ref, err
	}
	source := releaseSource(pos)
	releases := f.dropBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, canonicalReleaseUnsupported(
			f.name,
			"unplanned drop",
		)
	}
	match := -1
	for index, release := range releases {
		binding := f.bindings[release.BindingID]
		ownerAlias := f.aliases[owner] == binding.localName || f.closedRawLifecycle &&
			binding.storage == canonicalReleaseStorageRawFreeResult && owner != ""
		if owner == "" || owner != binding.localName && !ownerAlias {
			continue
		}
		if match >= 0 {
			return ir.IRReleasePlanRefV1{}, fmt.Errorf(
				"lower: canonical release lowering %s drop owner %q has ambiguous bindings",
				f.name,
				owner,
			)
		}
		match = index
	}
	if match < 0 {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"lower: canonical release lowering %s drop owner %q mismatches planned bindings",
			f.name,
			owner,
		)
	}
	release := releases[match]
	f.dropBySource[source] = append(releases[:match], releases[match+1:]...)
	return releasePlanIRRef(release), nil
}

func (f *canonicalReleaseFunction) takeCallPlans(
	pos frontend.Position,
) (
	ir.IRReleasePlanRefV1,
	ir.IRReleasePlanRefV1,
	int,
	bool,
	error,
) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, ir.IRReleasePlanRefV1{}, 0, false, nil
	}
	source := releaseSource(pos)
	consumes := f.consumeBySource[source]
	produces := f.produceBySource[source]
	consumeRef := ir.IRReleasePlanRefV1{}
	if len(consumes) > 0 {
		consumeRef = releasePlanIRRef(consumes[0])
		f.consumeBySource[source] = consumes[1:]
	}
	produceRef := ir.IRReleasePlanRefV1{}
	produceTokenLocal := 0
	hasProduceToken := false
	if len(produces) > 0 {
		produceRef = releasePlanIRRef(produces[0])
		binding, tokenLocal, ok := f.bindingForRef(produceRef)
		if !ok {
			return ir.IRReleasePlanRefV1{}, ir.IRReleasePlanRefV1{}, 0, false,
				canonicalReleaseUnsupported(f.name, "call result token local")
		}
		switch binding.storage {
		case canonicalReleaseStorageAllocation:
			produceTokenLocal = tokenLocal
			hasProduceToken = true
		case canonicalReleaseStorageIsland, canonicalReleaseStorageRawAllocator,
			canonicalReleaseStorageRawAllocation,
			canonicalReleaseStorageRawFreeResult:
			// Island capabilities and runtime-owned raw records carry their own
			// authority and have no semantic allocation-token sidecar.
		default:
			if !binding.composite {
				return ir.IRReleasePlanRefV1{}, ir.IRReleasePlanRefV1{}, 0, false,
					canonicalReleaseUnsupported(f.name, "call result storage")
			}
			// Composite result tokens are captured one leaf at a time from the
			// authenticated CallABI result lanes.
		}
		f.produceBySource[source] = produces[1:]
	}
	return consumeRef, produceRef, produceTokenLocal, hasProduceToken, nil
}

func (f *canonicalReleaseFunction) takeTransfer(
	owner string,
	pos frontend.Position,
) (ir.IRReleasePlanRefV1, error) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, nil
	}
	source := releaseSource(pos)
	releases := f.transferBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, nil
	}
	release := releases[0]
	binding := f.bindings[release.BindingID]
	if owner != "" && owner != binding.localName &&
		!strings.HasPrefix(binding.localName, owner+".") &&
		!f.aggregateAliasesBindingV1(owner, binding.localName) {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"lower: canonical release lowering %s transfer owner %q mismatches binding %q",
			f.name,
			owner,
			binding.localName,
		)
	}
	f.transferBySource[source] = releases[1:]
	return releasePlanIRRef(release), nil
}

func (f *canonicalReleaseFunction) takeAssignmentRelease(
	targetOwner string,
	sourceOwner string,
	pos frontend.Position,
) (canonicalAssignmentRelease, error) {
	if f == nil {
		return canonicalAssignmentRelease{}, nil
	}
	source := releaseSource(pos)
	drops := f.dropBySource[source]
	transfers := f.transferBySource[source]
	produces := f.produceBySource[source]
	if strings.Contains(targetOwner, ".") {
		return f.takeThrowingHeapFieldAssignmentV4(targetOwner, pos)
	}
	if len(produces) > 0 && strings.HasPrefix(
		f.bindings[produces[0].BindingID].localName, targetOwner+".",
	) {
		return canonicalAssignmentRelease{}, nil
	}
	for _, produce := range produces {
		binding := f.bindings[produce.BindingID]
		if binding.composite {
			return canonicalAssignmentRelease{}, nil
		}
	}
	for _, transfer := range transfers {
		if f.bindings[transfer.BindingID].composite {
			return canonicalAssignmentRelease{}, nil
		}
	}
	if len(drops) == 0 && len(transfers) == 0 && len(produces) == 0 {
		return canonicalAssignmentRelease{}, nil
	}
	if f.onlyOwnerLeafDropsV1(targetOwner, drops) && len(transfers) == 0 && len(produces) == 0 {
		// A sum overwrite whose new case holds no leaves only retires the
		// old leaves; emitOwnerLeafDropsV1 lowers them after the RHS.
		return canonicalAssignmentRelease{}, nil
	}
	if len(transfers) == 0 && len(produces) == 0 &&
		f.closureAggregateOverwriteDropsV10(targetOwner, pos, drops) {
		return canonicalAssignmentRelease{closureOverwriteDropsV10: true}, nil
	}
	if len(transfers) == 0 && len(produces) == 0 &&
		f.collectionOverwriteDropsV9(targetOwner, pos, drops) {
		return canonicalAssignmentRelease{collectionOverwriteDropsV9: true}, nil
	}
	if release, ok := f.takeReinitAfterMoveReleaseV16(
		targetOwner, sourceOwner, source, drops, transfers, produces,
	); ok {
		return release, nil
	}
	if targetOwner == "" || len(drops) != 1 || len(transfers) != 1 ||
		len(produces) != 1 {
		return canonicalAssignmentRelease{}, canonicalReleaseUnsupported(
			f.name,
			"non-leaf assignment release",
		)
	}
	dropBinding := f.bindings[drops[0].BindingID]
	transferBinding := f.bindings[transfers[0].BindingID]
	produceBinding := f.bindings[produces[0].BindingID]
	expectedTransferOwner := targetOwner
	if sourceOwner != "" {
		expectedTransferOwner = sourceOwner
	}
	if dropBinding.storage != canonicalReleaseStorageAllocation ||
		transferBinding.storage != canonicalReleaseStorageAllocation ||
		produceBinding.storage != canonicalReleaseStorageAllocation ||
		dropBinding.localName != targetOwner ||
		transferBinding.localName != expectedTransferOwner ||
		produceBinding.localName != targetOwner ||
		dropBinding.local != produceBinding.local {
		return canonicalAssignmentRelease{}, canonicalReleaseUnsupported(
			f.name,
			"assignment release binding",
		)
	}
	dropTokenLocal, dropOK := f.tokenLocals[dropBinding.tokenValueID]
	transferTokenLocal, transferOK := f.tokenLocals[transferBinding.tokenValueID]
	produceTokenLocal, produceOK := f.tokenLocals[produceBinding.tokenValueID]
	if !dropOK || !transferOK || !produceOK {
		return canonicalAssignmentRelease{}, canonicalReleaseUnsupported(
			f.name,
			"assignment release token local",
		)
	}
	f.dropBySource[source] = drops[1:]
	f.transferBySource[source] = transfers[1:]
	f.produceBySource[source] = produces[1:]
	return canonicalAssignmentRelease{
		dropRef:            releasePlanIRRef(drops[0]),
		transferRef:        releasePlanIRRef(transfers[0]),
		produceRef:         releasePlanIRRef(produces[0]),
		dropTokenLocal:     dropTokenLocal,
		transferTokenLocal: transferTokenLocal,
		produceTokenLocal:  produceTokenLocal,
		bindingLocal:       produceBinding.local,
	}, nil
}

func (f *canonicalReleaseFunction) installTokenLocals(l *lowerer) error {
	if f == nil {
		return nil
	}
	if l == nil {
		return fmt.Errorf("lower: canonical release lowering missing lowerer")
	}
	values := make([]string, 0, len(f.bindings))
	seen := make(map[string]struct{}, len(f.bindings))
	for _, binding := range f.bindings {
		if binding.composite {
			for _, token := range binding.binding.Tokens {
				if binding.entry {
					if _, ok := f.tokenLocals[token.TokenValueID]; !ok {
						return canonicalReleaseUnsupported(
							f.name,
							"composite parameter physical token local",
						)
					}
					continue
				}
				if _, duplicate := seen[token.TokenValueID]; duplicate {
					continue
				}
				seen[token.TokenValueID] = struct{}{}
				values = append(values, token.TokenValueID)
			}
			continue
		}
		if binding.tokenValueID == "" {
			continue
		}
		if binding.entry {
			tokenLocal, ok := f.tokenLocals[binding.tokenValueID]
			if !ok {
				return canonicalReleaseUnsupported(
					f.name,
					"owned parameter physical token local",
				)
			}
			f.tokenLocals[binding.tokenValueID] = tokenLocal
			continue
		}
		if _, duplicate := seen[binding.tokenValueID]; duplicate {
			continue
		}
		seen[binding.tokenValueID] = struct{}{}
		values = append(values, binding.tokenValueID)
	}
	sort.Strings(values)
	for _, valueID := range values {
		f.tokenLocals[valueID] = l.allocScratchSlots(1)
	}
	// Rebinding an owner changes its token in the same physical slot. In a
	// loop, either birth can reach a release site. RHS temporaries have their
	// own value names and keep separate tokens until the assignment completes.
	storageTokens := map[string]int{}
	bindings := make([]canonicalReleaseBinding, 0, len(f.bindings))
	for _, binding := range f.bindings {
		bindings = append(bindings, binding)
	}
	sort.Slice(bindings, func(i, j int) bool {
		if bindings[i].entry != bindings[j].entry {
			return bindings[i].entry
		}
		return bindings[i].binding.ID < bindings[j].binding.ID
	})
	for _, binding := range bindings {
		_, owner, _ := strings.Cut(binding.binding.ValueID, ":")
		if binding.composite {
			for _, tokenBinding := range binding.binding.Tokens {
				key := owner + "\x00" + tokenBinding.LeafPath
				if token, found := storageTokens[key]; found {
					f.tokenLocals[tokenBinding.TokenValueID] = token
				} else {
					storageTokens[key] = f.tokenLocals[tokenBinding.TokenValueID]
				}
			}
			continue
		}
		if binding.tokenValueID == "" {
			continue
		}
		if token, found := storageTokens[owner]; found {
			f.tokenLocals[binding.tokenValueID] = token
		} else {
			storageTokens[owner] = f.tokenLocals[binding.tokenValueID]
		}
	}
	f.registerGuardedStructMovedEnumTokensV13(l)
	f.shareInoutGuardedEnumWritebackTokensV13()
	for id, binding := range f.bindings {
		if !binding.composite || binding.entry {
			continue
		}
		if leaves, handled, err := f.heapEnumReturnChainLeavesV12(binding); handled {
			if err != nil {
				return err
			}
			binding.leaves = leaves
			f.bindings[id] = binding
			continue
		}
		leaves, err := resolveCanonicalStructReleaseLeaves(
			binding.binding,
			binding.local,
			f.types,
			f.descriptors,
			f.tokenLocals,
			f.dropStateLocals,
		)
		if err != nil {
			return fmt.Errorf(
				"lower: canonical release lowering %s resolve composite: %w",
				f.name,
				err,
			)
		}
		binding.leaves = leaves
		f.bindings[id] = binding
	}
	return f.bindNestedConsumedParamEntriesV2(l)
}

// ownsTokenLocal reports whether a function local is the owner token of one of
// this plan's release bindings.
//
// Such a local is the plan's own state. The plan installs it at the
// allocation's birth and retires it at the matching drop or cleanup, and the
// runtime rejects a release whose token is zero or malformed. Anything that
// writes to it behind the plan's back therefore turns a planned release into a
// fatal MEMRT2003 at run time, so the trackers that keep their own scratch
// tokens have to be able to tell the plan's locals apart from their own.
// ownerTokenLocalForAggregateFieldV1 names the token local the plan holds for
// the one owned field inside an aggregate.
//
// The plan takes that local out of islandSliceOwnerTokens as soon as the
// aggregate is bound: the sweep over the new local's subtree hands the claim
// to the plan, which is what keeps the two trackers from writing one slot. So
// a call that consumes the aggregate cannot find the token where island owner
// queries look, and has to ask the plan instead -- which answers by the field
// path it bound the claim under.
//
// Exactly one such binding is the shape both halves of the sink admit. None
// means this local carries no claim, and more than one means a shape no proof
// has spoken for; both are refused rather than guessed at.
func (f *canonicalReleaseFunction) ownerTokenLocalForAggregateFieldV1(
	path string,
) (int, bool) {
	if f == nil || path == "" {
		return 0, false
	}
	prefix := path + "."
	found := 0
	local := 0
	for _, binding := range f.bindings {
		if !strings.HasPrefix(binding.localName, prefix) {
			continue
		}
		tokenLocal, ok := f.tokenLocals[binding.tokenValueID]
		if !ok {
			return 0, false
		}
		found++
		local = tokenLocal
	}
	if found != 1 {
		return 0, false
	}
	return local, true
}

func (f *canonicalReleaseFunction) ownsTokenLocal(tokenLocal int) bool {
	if f == nil || tokenLocal < 0 {
		return false
	}
	for _, candidate := range f.tokenLocals {
		if candidate == tokenLocal {
			return true
		}
	}
	for _, binding := range f.bindings {
		for _, leaf := range binding.leaves {
			if leaf.tokenLocal == tokenLocal {
				return true
			}
		}
	}
	return false
}

func (f *canonicalReleaseFunction) bindingForRef(
	ref ir.IRReleasePlanRefV1,
) (canonicalReleaseBinding, int, bool) {
	if f == nil || ref.BindingID == "" {
		return canonicalReleaseBinding{}, 0, false
	}
	binding, ok := f.bindings[ref.BindingID]
	if !ok {
		return canonicalReleaseBinding{}, 0, false
	}
	if binding.storage != canonicalReleaseStorageAllocation {
		return binding, 0, true
	}
	tokenLocal, ok := f.tokenLocals[binding.tokenValueID]
	return binding, tokenLocal, ok
}

func (f *canonicalReleaseFunction) compositeConsumeLeafForRef(
	ref ir.IRReleasePlanRefV1,
) (canonicalReleaseLeaf, bool) {
	if f == nil || ref.PlanID == "" {
		return canonicalReleaseLeaf{}, false
	}
	path := f.consumeLeafByPlan[ref.PlanID]
	binding, ok := f.bindings[ref.BindingID]
	if !ok || !binding.composite || path == "" {
		return canonicalReleaseLeaf{}, false
	}
	return heapSumReleaseLeafV12(binding, path)
}

func (f *canonicalReleaseFunction) cleanup(
	edge string,
	pos frontend.Position,
) []allocplan.ReleasePlanV1 {
	if f == nil {
		return nil
	}
	source := releaseCleanupSource(edge, pos)
	releases := f.cleanupBySource[source]
	delete(f.cleanupBySource, source)
	return releases
}

func (f *canonicalReleaseFunction) appendOwnedParams(
	out []ir.IROwnedParam,
) []ir.IROwnedParam {
	if f == nil {
		return out
	}
	bindings := make([]canonicalReleaseBinding, 0, len(f.bindings))
	for _, binding := range f.bindings {
		if binding.entry {
			bindings = append(bindings, binding)
		}
	}
	sort.Slice(bindings, func(i, j int) bool {
		if bindings[i].local != bindings[j].local {
			return bindings[i].local < bindings[j].local
		}
		return bindings[i].binding.ID < bindings[j].binding.ID
	})
	for _, binding := range bindings {
		if binding.composite {
			for _, leaf := range binding.leaves {
				out = append(out, ir.IROwnedParam{
					Local:           leaf.local,
					LayoutID:        "layout:owned-allocation:v2",
					OwnershipDomain: ir.IROwnershipDomainHeap,
					ReleaseKind:     ir.IRReleaseKindWorkerSpanHeapV2,
					ReleaseBinding: ir.IRReleaseBindingRefV1{
						BindingID:     binding.binding.ID,
						BindingDigest: binding.binding.Digest,
						DescriptorID:  binding.binding.DescriptorID,
						LeafPath:      leaf.path,
					},
					OwnerTokenLocal: leaf.tokenLocal,
					HasOwnerToken:   true,
				})
			}
			continue
		}
		param := ir.IROwnedParam{
			Local: binding.local,
			ReleaseBinding: ir.IRReleaseBindingRefV1{
				BindingID:     binding.binding.ID,
				BindingDigest: binding.binding.Digest,
				DescriptorID:  binding.binding.DescriptorID,
			},
		}
		if binding.guardedParam != nil {
			param.GuardedRootLocal = binding.guardedRootLocal
			param.GuardedRootDescriptor = binding.guardedParam.rootDescriptorID
			param.GuardedParamIndex = binding.guardedParam.paramIndex
			param.Guards = slices.Clone(binding.guardedIRGuards)
		}
		switch binding.storage {
		case canonicalReleaseStorageIsland:
			param.LayoutID = "layout:island:v1"
			param.OwnershipDomain = ir.IROwnershipDomainIsland
			param.ReleaseKind = ir.IRReleaseKindIslandMappingV1
		case canonicalReleaseStorageAllocation:
			param.LayoutID = "layout:owned-allocation:v2"
			param.OwnershipDomain = ir.IROwnershipDomainHeap
			param.ReleaseKind = ir.IRReleaseKindWorkerSpanHeapV2
			param.OwnerTokenLocal = f.tokenLocals[binding.tokenValueID]
			param.HasOwnerToken = true
		case canonicalReleaseStorageRawAllocator:
			param.LayoutID = "layout:raw-allocator:v1"
			param.OwnershipDomain = ir.IROwnershipDomainHeap
			param.ReleaseKind = ir.IRReleaseKindMemoryRuntimeV2
		case canonicalReleaseStorageRawAllocation:
			param.LayoutID = "layout:memory-raw-allocation:v1"
			param.OwnershipDomain = ir.IROwnershipDomainHeap
			param.ReleaseKind = ir.IRReleaseKindMemoryRuntimeV2
		}
		out = append(out, param)
	}
	return out
}

func (f *canonicalReleaseFunction) validateIR(fn ir.IRFunc) error {
	if f == nil {
		return nil
	}
	if err := f.validateIslandCollectionIRV12(fn); err != nil {
		return err
	}
	if err := f.validateReinitAfterMoveIRV16(fn); err != nil {
		return err
	}
	if err := f.validateHeapEnumReplacementsV10c(fn); err != nil {
		return err
	}
	if err := f.validateCollectionOptionalIRV4(fn); err != nil {
		return err
	}
	if err := f.validateCollectionNestedIRV7(fn); err != nil {
		return err
	}
	if err := f.validateCollectionEnumIRV7(fn); err != nil {
		return err
	}
	if f.loopCurrentOwnerV1 != nil {
		return f.validateLoopCurrentOwnerIRV1(fn)
	}
	for index, instr := range fn.Instrs {
		want, expected := f.guardedCallTransports[index]
		got := instr.GuardedConsumeTransportV2
		if instr.HasGuardedConsumeTransportV2 != expected ||
			expected && (instr.Kind != ir.IRCall ||
				got.CallIndex != want.CallIndex ||
				got.ParamIndex != want.ParamIndex ||
				got.SourceRootName != want.SourceRootName ||
				got.SourceRootType != want.SourceRootType ||
				got.SourceRootLocal != want.SourceRootLocal ||
				got.SourceLoadIndex != want.SourceLoadIndex ||
				got.RootSlots != want.RootSlots ||
				got.ArgRootSlot != want.ArgRootSlot ||
				got.RootDescriptor != want.RootDescriptor ||
				!slices.Equal(got.Tokens, want.Tokens) ||
				!ir.VerifyGuardedConsumeTransportV2(fn, index, got)) {
			return canonicalReleaseUnsupported(f.name,
				"guarded consumed call source witness changed")
		}
	}
	for index := range f.guardedCallTransports {
		if index < 0 || index >= len(fn.Instrs) {
			return canonicalReleaseUnsupported(f.name,
				"guarded consumed call source witness missing")
		}
	}
	entryBindings := make(map[string]canonicalReleaseBinding)
	type compositeEntryLeaf struct {
		binding canonicalReleaseBinding
		leaf    canonicalReleaseLeaf
	}
	compositeEntries := make(map[int]compositeEntryLeaf)
	for _, binding := range f.bindings {
		if binding.entry {
			if binding.composite {
				for _, leaf := range binding.leaves {
					compositeEntries[leaf.local] = compositeEntryLeaf{
						binding: binding,
						leaf:    leaf,
					}
				}
			} else {
				entryBindings[binding.binding.ID] = binding
			}
		}
	}
	if len(fn.OwnedParams) != len(entryBindings)+len(compositeEntries) {
		return fmt.Errorf(
			"lower: canonical release lowering %s owned param count mismatch",
			fn.Name,
		)
	}
	seenEntries := make(map[string]bool, len(entryBindings))
	for _, param := range fn.OwnedParams {
		if composite, ok := compositeEntries[param.Local]; ok {
			valid := param.ReleaseBinding == (ir.IRReleaseBindingRefV1{
				BindingID:     composite.binding.binding.ID,
				BindingDigest: composite.binding.binding.Digest,
				DescriptorID:  composite.binding.binding.DescriptorID,
				LeafPath:      composite.leaf.path,
			}) && param.LayoutID == "layout:owned-allocation:v2" &&
				param.OwnershipDomain == ir.IROwnershipDomainHeap &&
				param.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
				param.HasOwnerToken &&
				param.OwnerTokenLocal == composite.leaf.tokenLocal
			if !valid {
				return fmt.Errorf(
					"lower: canonical release lowering %s composite owned param mismatch",
					fn.Name,
				)
			}
			continue
		}
		binding, ok := entryBindings[param.ReleaseBinding.BindingID]
		valid := ok && !seenEntries[param.ReleaseBinding.BindingID] &&
			param.Local == binding.local &&
			param.ReleaseBinding == (ir.IRReleaseBindingRefV1{
				BindingID:     binding.binding.ID,
				BindingDigest: binding.binding.Digest,
				DescriptorID:  binding.binding.DescriptorID,
			})
		if ok {
			seenEntries[param.ReleaseBinding.BindingID] = true
		}
		if binding.guardedParam != nil {
			valid = valid && param.GuardedRootLocal == binding.guardedRootLocal &&
				param.GuardedRootDescriptor == binding.guardedParam.rootDescriptorID &&
				param.GuardedParamIndex == binding.guardedParam.paramIndex &&
				slices.Equal(param.Guards, binding.guardedIRGuards)
		} else {
			valid = valid && param.GuardedRootDescriptor == "" && len(param.Guards) == 0
		}
		if valid && binding.storage == canonicalReleaseStorageIsland {
			valid = param.LayoutID == "layout:island:v1" &&
				param.OwnershipDomain == ir.IROwnershipDomainIsland &&
				param.ReleaseKind == ir.IRReleaseKindIslandMappingV1 &&
				!param.HasOwnerToken
		}
		if valid && binding.storage == canonicalReleaseStorageAllocation {
			tokenLocal, tokenOK := f.tokenLocals[binding.tokenValueID]
			valid = tokenOK && param.LayoutID == "layout:owned-allocation:v2" &&
				param.OwnershipDomain == ir.IROwnershipDomainHeap &&
				param.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
				param.HasOwnerToken && param.OwnerTokenLocal == tokenLocal
		}
		if valid && binding.storage == canonicalReleaseStorageRawAllocator {
			valid = param.LayoutID == "layout:raw-allocator:v1" &&
				param.OwnershipDomain == ir.IROwnershipDomainHeap &&
				param.ReleaseKind == ir.IRReleaseKindMemoryRuntimeV2 &&
				!param.HasOwnerToken
		}
		if valid && binding.storage == canonicalReleaseStorageRawAllocation {
			valid = param.LayoutID == "layout:memory-raw-allocation:v1" &&
				param.OwnershipDomain == ir.IROwnershipDomainHeap &&
				param.ReleaseKind == ir.IRReleaseKindMemoryRuntimeV2 &&
				!param.HasOwnerToken
		}
		if !valid {
			return fmt.Errorf(
				"lower: canonical release lowering %s owned param binding mismatch",
				fn.Name,
			)
		}
	}
	type counts struct {
		produce  int
		consume  int
		drop     int
		release  int
		transfer int
	}
	actual := make(map[string]counts, len(f.expected))
	for index, instr := range fn.Instrs {
		original := instr
		if !f.islandResultPlansMatchV2(index, instr) {
			return canonicalReleaseUnsupported(f.name, "Island result slot authority changed")
		}
		type extraPlan struct {
			ref   ir.IRReleasePlanRefV1
			role  plir.ReleaseUseRole
			token *int
			leaf  bool
		}
		extras := []extraPlan{
			{ref: instr.ReleaseConsumePlan, role: plir.ReleaseUseConsume},
			{ref: instr.ReleaseProducePlan, role: plir.ReleaseUseProduce},
			{ref: instr.ReleaseTransferPlan, role: plir.ReleaseUseTransfer},
		}
		site := f.leafPlanSites[index]
		if len(site.leaves) != 0 && (site.kind != instr.Kind || site.name != instr.Name ||
			site.source != releaseSource(instr.Pos) || site.callABI != instr.CallABIDigest) {
			return canonicalReleaseUnsupported(f.name, "leaf plan instruction mismatch")
		}
		for _, leaf := range site.leaves {
			token := leaf.TokenLocal
			extra := extraPlan{ref: leaf.Plan, role: plir.ReleaseUseRole(leaf.Plan.Role), leaf: true}
			if f.bindings[leaf.Plan.BindingID].storage != canonicalReleaseStorageIsland {
				extra.token = &token
			}
			extras = append(extras, extra)
		}
		for _, extra := range extras {
			instr = original
			if extra.leaf {
				// Primary token fields describe the primary owner only. An
				// additional Island carries its capability without a sidecar.
				instr.HasOwnerToken = false
				instr.HasConsumeOwnerToken = false
			}
			if extra.token != nil {
				instr.HasOwnerToken = true
				instr.OwnerTokenLocal = *extra.token
				instr.HasConsumeOwnerToken = true
				instr.ConsumeOwnerTokenLocal = *extra.token
				f.decorateErasedClosureExtraConsumeV10(&instr, extra.ref)
			}
			if extra.ref == (ir.IRReleasePlanRefV1{}) {
				continue
			}
			release, ok := f.expected[extra.ref.PlanID]
			kindOK := extra.role == plir.ReleaseUseConsume &&
				(instr.Kind == ir.IRCall || instr.Kind == ir.IRMemoryRawFreeV1 ||
					instr.Kind == ir.IRIslandReset) ||
				extra.role == plir.ReleaseUseProduce &&
					(instr.Kind == ir.IRCall || instr.Kind == ir.IRStoreLocal ||
						instr.Kind == ir.IRCollectionTakeV1 ||
						instr.Kind == ir.IRMemoryRawAllocatorV1 ||
						instr.Kind == ir.IRMemoryRawAllocateV1 ||
						instr.Kind == ir.IRMemoryRawFreeV1 || instr.Kind == ir.IRIslandReset) ||
				extra.role == plir.ReleaseUseTransfer &&
					(instr.Kind == ir.IRReturn || instr.Kind == ir.IRLoadLocal ||
						instr.Kind == ir.IRCollectionPutV1)
			if !ok || extra.ref != releasePlanIRRef(release) ||
				release.Role != extra.role || !kindOK {
				return fmt.Errorf(
					"lower: canonical release lowering %s instr %d transfer ref mismatch",
					fn.Name,
					index,
				)
			}
			count := actual[extra.ref.PlanID]
			switch extra.role {
			case plir.ReleaseUseProduce:
				binding, tokenLocal, tokenOK := f.bindingForRef(extra.ref)
				validProduce := tokenOK &&
					binding.storage == canonicalReleaseStorageAllocation &&
					instr.HasOwnerToken && instr.OwnerTokenLocal == tokenLocal &&
					(instr.Kind != ir.IRStoreLocal || instr.Local == tokenLocal)
				if binding.storage == canonicalReleaseStorageIsland {
					validProduce = !instr.HasOwnerToken &&
						(f.islandCallMatchesV2(fn, index, instr, release) &&
							f.islandProduceMatchesV2(fn, index, binding, extra.ref) ||
							instr.Kind == ir.IRStoreLocal && index > 0 &&
								f.nestedIslandActiveMoveAtV2(fn, index-1))
				}
				if len(binding.heapResultGuards) != 0 {
					validProduce = validProduce && f.conditionalHeapResultProducedV2(fn, index, binding)
				}
				if canonicalReleaseStorageIsRawV1(binding.storage) {
					validKind := binding.storage == canonicalReleaseStorageRawAllocator &&
						instr.Kind == ir.IRMemoryRawAllocatorV1 ||
						binding.storage == canonicalReleaseStorageRawAllocation &&
							instr.Kind == ir.IRMemoryRawAllocateV1 ||
						binding.storage == canonicalReleaseStorageRawFreeResult &&
							instr.Kind == ir.IRMemoryRawFreeV1
					validProduce = validKind && !instr.HasOwnerToken &&
						canonicalReleaseBindingRangeStoredAfter(fn, index, binding)
				}
				if binding.composite && instr.Kind == ir.IRCall {
					validProduce = !instr.HasOwnerToken &&
						canonicalCompositeResultTokensStoredAfter(fn, index, binding)
					validProduce = validProduce || !instr.HasOwnerToken &&
						f.throwingHeapSumFrameStoredV12(fn, index, binding)
					validProduce = validProduce || !instr.HasOwnerToken &&
						f.throwingSingleHeapSumStoredV3(fn, index, binding)
					validProduce = validProduce || !instr.HasOwnerToken &&
						f.throwingOptionalCatchStoredV14(fn, index, binding)
					validProduce = validProduce || f.matchesSendTypedIRProofV2(
						fn, index, extra.ref, plir.ReleaseUseProduce)
				}
				if binding.composite && instr.Kind == ir.IRStoreLocal && index > 0 {
					transferRef := fn.Instrs[index-1].ReleaseTransferPlan
					transfer, found := f.expected[transferRef.PlanID]
					from := f.bindings[transfer.BindingID]
					validProduce = found && transfer.Role == plir.ReleaseUseTransfer &&
						canonicalCompositeTokenMoveAt(fn, index-1, from, binding)
				}
				validProduce = validProduce || f.optionalRootProduceAtV2(fn, index, binding, extra.ref)
				validProduce = validProduce ||
					f.globalOwnedImageStringProduceAtV12(fn, index, binding, extra.ref)
				validProduce = validProduce || f.collectionEnumBirthAtV7(fn, index, binding, extra.ref)
				validProduce = validProduce || f.collectionEnumTakeAtV8(fn, index, binding, extra.ref)
				validProduce = validProduce || f.islandCollectionPlanAtV12(
					fn, index, binding, extra.ref, plir.ReleaseUseProduce,
				)
				validProduce = validProduce || f.collectionOptionalPlanAtV4(
					fn, index, binding, extra.ref, plir.ReleaseUseProduce,
				)
				if handled, proved := f.throwingHeapStructCatchStoredV4(fn, index, binding); handled {
					validProduce = validProduce && proved
				}
				if handled, proved := f.managedBackingTakeCallStored(fn, index, binding, extra.ref); handled {
					validProduce = proved
				}
				if !validProduce {
					return fmt.Errorf(
						"lower: canonical release lowering %s call produce token mismatch for %s",
						fn.Name, binding.localName,
					)
				}
				if instr.Kind == ir.IRStoreLocal &&
					!f.globalOwnedImageStringProduceAtV12(fn, index, binding, extra.ref) &&
					!f.optionalRootProduceAtV2(fn, index, binding, extra.ref) &&
					!f.collectionEnumBirthAtV7(fn, index, binding, extra.ref) {
					if index == 0 {
						return fmt.Errorf(
							"lower: canonical release lowering %s assignment produce lacks transfer",
							fn.Name,
						)
					}
					transferRef := fn.Instrs[index-1].ReleaseTransferPlan
					if transferRef.PlanID == "" ||
						transferRef.ActionID != extra.ref.ActionID ||
						transferRef.ActionSource != extra.ref.ActionSource {
						return fmt.Errorf(
							"lower: canonical release lowering %s assignment produce/transfer mismatch",
							fn.Name,
						)
					}
				}
				count.produce++
			case plir.ReleaseUseConsume:
				binding, tokenLocal, tokenOK := f.bindingForRef(extra.ref)
				validToken := binding.storage == canonicalReleaseStorageIsland &&
					!instr.HasConsumeOwnerToken && f.islandCallMatchesV2(fn, index, instr, release)
				if binding.storage == canonicalReleaseStorageAllocation {
					validToken = tokenOK && instr.HasConsumeOwnerToken &&
						instr.ConsumeOwnerTokenLocal == tokenLocal
				}
				if binding.storage == canonicalReleaseStorageRawAllocation {
					validToken = instr.Kind == ir.IRMemoryRawFreeV1 &&
						!instr.HasConsumeOwnerToken
				}
				if handled, valid := f.heapEnumConstructorCallTokensV12(
					fn, index, extra.ref,
				); handled {
					validToken = validToken && valid
				}
				if binding.composite {
					leaf, leafOK := f.compositeConsumeLeafForRef(extra.ref)
					validToken = leafOK && instr.Kind == ir.IRCall &&
						instr.HasConsumeOwnerToken &&
						instr.ConsumeOwnerTokenLocal == leaf.tokenLocal &&
						instr.ReleaseLeafPath == leaf.path &&
						instr.ReleaseLeafDescriptor == leaf.descriptorID
					validToken = validToken || f.matchesSendTypedIRProofV2(
						fn, index, extra.ref, plir.ReleaseUseConsume)
					if whole, valid := f.erasedClosureWholeCallTokensV10(fn, index, extra.ref); whole {
						validToken = validToken && valid
					}
					if whole, valid := f.heapSumWholeCallTokensV10c(fn, index, extra.ref); whole {
						validToken = validToken && valid
					}
				}
				if f.operations[extra.ref.ActionID].SendTypedOwnedV2 != nil {
					validToken = validToken && f.matchesSendTypedIRProofV2(
						fn, index, extra.ref, plir.ReleaseUseConsume)
				}
				if !validToken {
					return fmt.Errorf(
						"lower: canonical release lowering %s call consume token mismatch",
						fn.Name,
					)
				}
				count.consume++
			case plir.ReleaseUseTransfer:
				binding, tokenLocal, tokenOK := f.bindingForRef(extra.ref)
				if instr.Kind == ir.IRCollectionPutV1 &&
					!f.collectionOptionalPlanAtV4(
						fn, index, binding, extra.ref, plir.ReleaseUseTransfer,
					) &&
					!f.collectionEnumPlanAtV7(fn, index, binding, extra.ref) &&
					!f.islandCollectionPlanAtV12(
						fn, index, binding, extra.ref, plir.ReleaseUseTransfer,
					) &&
					(!tokenOK || binding.storage != canonicalReleaseStorageAllocation ||
						!instr.HasOwnerToken || instr.OwnerTokenLocal != tokenLocal) {
					return fmt.Errorf(
						"lower: canonical release lowering %s collection transfer token mismatch",
						fn.Name,
					)
				}
				if instr.Kind == ir.IRLoadLocal &&
					binding.composite {
					if index+1 >= len(fn.Instrs) {
						return fmt.Errorf(
							"lower: canonical release lowering %s composite transfer lacks produce",
							fn.Name,
						)
					}
					produceRef := fn.Instrs[index+1].ReleaseProducePlan
					produce, found := f.expected[produceRef.PlanID]
					to := f.bindings[produce.BindingID]
					if !found || produce.Role != plir.ReleaseUseProduce ||
						!canonicalCompositeTokenMoveAt(fn, index, binding, to) &&
							!f.optionalRootCompositeTransferAtV16(fn, index, binding) {
						return fmt.Errorf(
							"lower: canonical release lowering %s composite transfer token mismatch",
							fn.Name,
						)
					}
				} else if instr.Kind == ir.IRLoadLocal &&
					binding.storage == canonicalReleaseStorageIsland &&
					!f.nestedIslandActiveMoveAtV2(fn, index) {
					return fmt.Errorf(
						"lower: canonical release lowering %s active Island transfer mismatch",
						fn.Name,
					)
				} else if instr.Kind == ir.IRLoadLocal &&
					binding.storage != canonicalReleaseStorageIsland &&
					(!tokenOK || binding.storage != canonicalReleaseStorageAllocation ||
						!instr.HasOwnerToken || instr.OwnerTokenLocal != tokenLocal ||
						instr.Local != tokenLocal) {
					return fmt.Errorf(
						"lower: canonical release lowering %s assignment transfer token mismatch",
						fn.Name,
					)
				}
				if instr.Kind == ir.IRReturn {
					validToken := binding.storage == canonicalReleaseStorageIsland &&
						!instr.HasOwnerToken && f.islandReturnMatchesV2(fn, index, binding, extra.ref)
					if binding.storage == canonicalReleaseStorageAllocation {
						validToken = tokenOK && instr.HasOwnerToken &&
							instr.OwnerTokenLocal == tokenLocal
					}
					if handled, valid := f.heapEnumConstructorReturnMatchesV12(
						fn, index, binding, extra.ref,
					); handled {
						validToken = validToken && valid
					}
					if canonicalReleaseStorageIsRawV1(binding.storage) {
						validToken = !instr.HasOwnerToken
					}
					if !validToken {
						validToken = f.singleSumPayloadReturnMatchesV3(fn, index, binding, extra.ref)
					}
					if !validToken {
						validToken = f.optionalConsumeReturnMatchesV4(fn, index, binding, extra.ref)
					}
					if !validToken {
						validToken = f.instantiatedOwnedConstructorReturnMatchesV12(
							fn, index, binding, extra.ref,
						)
					}
					if !validToken {
						validToken = f.heapSumForwardReturnV10c(fn, index, binding, extra.ref)
					}
					if !validToken {
						validToken = f.heapEnumReturnChainReturnMatchesV12(
							fn, index, binding, extra.ref,
						)
					}
					if handled, proved := f.managedBackingTakeReturnMatches(
						fn, index, binding, extra.ref,
					); handled {
						validToken = proved
					}
					if !validToken {
						return fmt.Errorf(
							"lower: canonical release lowering %s return transfer token mismatch for %s",
							fn.Name, binding.localName,
						)
					}
				}
				if instr.Kind == ir.IRLoadLocal &&
					!f.collectionEnumBirthTransferAtV8(fn, index, extra.ref) {
					if index+1 >= len(fn.Instrs) {
						return fmt.Errorf(
							"lower: canonical release lowering %s assignment transfer lacks produce",
							fn.Name,
						)
					}
					produceRef := fn.Instrs[index+1].ReleaseProducePlan
					if produceRef.PlanID == "" ||
						produceRef.ActionID != extra.ref.ActionID ||
						produceRef.ActionSource != extra.ref.ActionSource {
						return fmt.Errorf(
							"lower: canonical release lowering %s assignment transfer/produce mismatch",
							fn.Name,
						)
					}
				}
				count.transfer++
			}
			actual[extra.ref.PlanID] = count
		}
		instr = original
		if instr.Kind == ir.IRIslandReset && !f.islandResetMatchesV2(fn, index) {
			return canonicalReleaseUnsupported(f.name, "island reset owner-return mismatch")
		}
		ref := instr.ReleasePlan
		if ref == (ir.IRReleasePlanRefV1{}) {
			switch instr.Kind {
			case ir.IRIslandNew, ir.IRMakeSliceU8, ir.IRMakeSliceU16,
				ir.IRMakeSliceI32, ir.IRCollectionMakeV1, ir.IRDropOwned, ir.IRIslandFree,
				ir.IRReleaseAllocation, ir.IRMemoryRawAllocatorDropV1,
				ir.IRMemoryRawDropV1:
				feature := "unannotated owned IR"
				if instr.Kind == ir.IRIslandNew || instr.Kind == ir.IRIslandFree ||
					(instr.Kind == ir.IRDropOwned &&
						instr.OwnershipDomain == ir.IROwnershipDomainIsland) {
					feature = "unannotated island IR"
				}
				return fmt.Errorf(
					"lower: canonical release lowering %s %s at %d",
					fn.Name,
					feature,
					index,
				)
			}
			switch instr.Kind {
			case ir.IRMemoryRawAllocatorV1, ir.IRMemoryRawAllocateV1:
				if instr.ReleaseProducePlan.PlanID == "" {
					return fmt.Errorf(
						"lower: canonical release lowering %s unannotated raw produce IR at %d",
						fn.Name,
						index,
					)
				}
			case ir.IRMemoryRawFreeV1:
				if instr.ReleaseConsumePlan.PlanID == "" ||
					instr.ReleaseProducePlan.PlanID == "" {
					return fmt.Errorf(
						"lower: canonical release lowering %s unannotated raw owner-return IR at %d",
						fn.Name,
						index,
					)
				}
			}
			continue
		}
		release, ok := f.expected[ref.PlanID]
		if !ok || ref != releasePlanIRRef(release) {
			return fmt.Errorf(
				"lower: canonical release lowering %s instr %d release ref mismatch",
				fn.Name,
				index,
			)
		}
		count := actual[ref.PlanID]
		switch release.Role {
		case plir.ReleaseUseProduce:
			binding := f.bindings[release.BindingID]
			validProduce := false
			switch binding.storage {
			case canonicalReleaseStorageIsland:
				validProduce = instr.Kind == ir.IRIslandNew &&
					f.islandCallMatchesV2(fn, index, instr, release) &&
					(canonicalIslandValueStoredAfterV2(fn, index, binding) ||
						f.islandOptionalReplacementStoredV2(fn, index, binding))
			case canonicalReleaseStorageAllocation:
				_, tokenLocal, tokenOK := f.bindingForRef(ref)
				storesBinding := binding.local == -1 &&
					(binding.localName == "$return" || binding.localName == "$throw" ||
						strings.HasPrefix(binding.localName, "$return.") ||
						strings.HasPrefix(binding.localName, "$throw."))
				if !storesBinding {
					storesBinding = index+2 < len(fn.Instrs) &&
						fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
						fn.Instrs[index+1].Local == binding.local+1 &&
						fn.Instrs[index+2].Kind == ir.IRStoreLocal &&
						fn.Instrs[index+2].Local == binding.local
				}
				if !storesBinding {
					storesBinding = canonicalReleaseBindingStoredAfter(
						fn,
						index,
						binding,
					)
				}
				if !storesBinding {
					storesBinding = f.optionalRootBuiltinBirthAtV18(fn, index, binding)
				}
				validProduce = tokenOK && instr.HasOwnerToken &&
					instr.OwnerTokenLocal == tokenLocal &&
					instr.OwnershipDomain == ir.IROwnershipDomainHeap &&
					instr.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
					(instr.Kind == ir.IRMakeSliceU8 ||
						instr.Kind == ir.IRMakeSliceU16 ||
						instr.Kind == ir.IRMakeSliceI32 ||
						instr.Kind == ir.IRCollectionMakeV1) &&
					storesBinding
			}
			if !validProduce {
				return fmt.Errorf(
					"lower: canonical release lowering %s produce local mismatch",
					fn.Name,
				)
			}
			count.produce++
		case plir.ReleaseUseDrop:
			binding := f.bindings[release.BindingID]
			if len(binding.leaves) != 0 {
				leaf, leafOK := canonicalReleaseLeafForPath(
					binding.leaves,
					instr.ReleaseLeafPath,
				)
				if leafOK && (instr.Kind == ir.IRDropOwned || instr.Kind == ir.IRMemoryRawDropV1) &&
					!canonicalReleaseLeafGuardedAtV1(fn, index, leaf) {
					return canonicalReleaseUnsupported(f.name, "composite leaf guard mismatch")
				}
				metadataOK := leafOK &&
					instr.ReleaseLeafDescriptor == leaf.descriptorID &&
					instr.HasOwnerToken &&
					instr.OwnerTokenLocal == leaf.tokenLocal
				if binding.storage == canonicalReleaseStorageRawFreeResult {
					metadataOK = leafOK &&
						leaf.storage == canonicalReleaseStorageRawAllocation &&
						instr.Kind == ir.IRMemoryRawDropV1 &&
						instr.ReleaseLeafDescriptor == leaf.descriptorID &&
						!instr.HasOwnerToken &&
						canonicalReleaseRangeLoadedBefore(
							fn,
							index,
							leaf.local,
							leaf.slots,
						)
					if !metadataOK {
						return fmt.Errorf(
							"lower: canonical release lowering %s raw composite leaf mismatch",
							fn.Name,
						)
					}
					count.drop++
					count.release++
					actual[ref.PlanID] = count
					continue
				}
				switch instr.Kind {
				case ir.IRDropOwned:
					metadataOK = metadataOK && index > 0 &&
						fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
						fn.Instrs[index-1].Local == leaf.local &&
						index+1 < len(fn.Instrs) &&
						fn.Instrs[index+1].Kind == ir.IRReleaseAllocation &&
						fn.Instrs[index+1].ReleasePlan == ref &&
						fn.Instrs[index+1].ReleaseLeafPath == leaf.path &&
						fn.Instrs[index+1].ReleaseLeafDescriptor == leaf.descriptorID
					if metadataOK {
						count.drop++
					}
				case ir.IRReleaseAllocation:
					metadataOK = metadataOK && index > 0 &&
						fn.Instrs[index-1].Kind == ir.IRDropOwned &&
						fn.Instrs[index-1].ReleasePlan == ref &&
						fn.Instrs[index-1].ReleaseLeafPath == leaf.path &&
						fn.Instrs[index-1].ReleaseLeafDescriptor == leaf.descriptorID
					if metadataOK {
						count.release++
					}
				default:
					metadataOK = false
				}
				if !metadataOK {
					return fmt.Errorf(
						"lower: canonical release lowering %s composite leaf mismatch",
						fn.Name,
					)
				}
				actual[ref.PlanID] = count
				continue
			}
			switch instr.Kind {
			case ir.IRMemoryRawAllocatorDropV1:
				if binding.storage != canonicalReleaseStorageRawAllocator ||
					!canonicalReleaseRangeLoadedBefore(fn, index, binding.local, 2) {
					return fmt.Errorf(
						"lower: canonical release lowering %s raw allocator drop mismatch",
						fn.Name,
					)
				}
				count.drop++
				count.release++
			case ir.IRMemoryRawDropV1:
				if binding.storage != canonicalReleaseStorageRawAllocation ||
					!canonicalReleaseRangeLoadedBefore(fn, index, binding.local, 5) {
					return fmt.Errorf(
						"lower: canonical release lowering %s raw allocation drop mismatch",
						fn.Name,
					)
				}
				count.drop++
				count.release++
			case ir.IRDropOwned:
				guardedCleanup := true
				if binding.guardedParam != nil {
					guardedCleanup = strings.HasPrefix(release.ActionID, "cleanup:")
					if guardedCleanup && f.guardedViewV3 != nil {
						guardedCleanup = f.guardedConsumedViewPhysicalV3(fn, index, binding)
					} else if guardedCleanup {
						guardedCleanup = f.guardedConsumedParamCleanupPhysicalV2(fn, index, binding)
					}
				}
				if binding.guardedParam != nil &&
					!guardedCleanup {
					return canonicalReleaseUnsupported(f.name, "guarded consumed parameter cleanup origin")
				}
				viewCleanup := binding.guardedParam != nil && f.guardedView != nil &&
					instr.ReleasePlan.PlanID == f.guardedView.viewDropPlanID
				viewCleanup = viewCleanup || binding.guardedParam != nil &&
					f.guardedViewV3 != nil && binding.binding.ID == f.guardedViewV3.islandBinding &&
					guardedCleanup
				if len(binding.islandGuards) != 0 && !viewCleanup && !canonicalReleaseLeafGuardedAtV1(
					fn, index, canonicalReleaseLeaf{guards: binding.islandGuards}) {
					return canonicalReleaseUnsupported(f.name, "conditional Island guard mismatch")
				}
				if binding.storage == canonicalReleaseStorageIsland &&
					strings.HasPrefix(release.ActionID, "cleanup:") {
					_, early, err := f.nestedIslandActiveFutureDropV2(binding)
					if err != nil || early && !f.nestedIslandActiveEarlyCleanupStoredV2(fn, index, binding) {
						return canonicalReleaseUnsupported(f.name, "nested Island active early cleanup origin")
					}
				}
				if op, found := f.operations[release.ActionID]; found &&
					op.Note == "owned overwrite drops previous value after RHS evaluation" &&
					binding.storage == canonicalReleaseStorageIsland {
					if f.islandOptionalReplacementDroppedV2(fn, index, binding) {
						// Both old-presence paths store the complete direct optional RHS.
					} else if f.islandFieldReplacementStoredV2(fn, index, binding) {
						// The new direct birth stays on the stack until this field is freed.
					} else if f.islandTryReplacementDroppedV2(fn, index, binding) {
						// The success-only result is stored after this predecessor is freed.
					} else if f.hasNestedIslandActiveRootMarkerV2(op, binding) {
						if !f.nestedIslandActiveOverwriteStoredV2(fn, index, binding) {
							return canonicalReleaseUnsupported(
								f.name,
								"nested Island active staging, transfer, or guard store",
							)
						}
					} else {
						none := f.nestedIslandNoneOverwriteStoredV2(fn, index, binding)
						inactive := f.nestedIslandInactiveOverwriteStoredV2(fn, index, binding)
						if none == inactive ||
							!f.nestedIslandZeroRebindMatchesIRV2(op, binding, none) {
							return canonicalReleaseUnsupported(
								f.name,
								"nested Island old producer, zero-owner rebind, or guard store",
							)
						}
					}
				}
				if len(binding.heapResultGuards) != 0 && !canonicalReleaseLeafGuardedAtV1(
					fn, index, canonicalReleaseLeaf{guards: binding.heapResultGuards}) {
					return canonicalReleaseUnsupported(f.name, "conditional heap guard mismatch")
				}
				if err := f.verifyStructOptionalFieldDropV3(fn, index, binding); err != nil {
					return err
				}
				validLoad := index > 0 &&
					fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
					fn.Instrs[index-1].Local == binding.local
				if binding.storage == canonicalReleaseStorageIsland && !validLoad {
					// A field can name the same capability as its lexical owner.
					// Prove the physical copy on every predecessor; annotations
					// alone cannot authorize a different owner's drop.
					validLoad = canonicalIslandInputLocalV2(fn, index, binding.local)
					if !validLoad {
						validLoad = f.islandAliasInputLocalV10(fn, index, binding.local)
					}
				}
				if binding.storage == canonicalReleaseStorageAllocation {
					_, tokenLocal, tokenOK := f.bindingForRef(ref)
					validLoad = tokenOK && instr.HasOwnerToken &&
						instr.OwnerTokenLocal == tokenLocal
					if strings.HasPrefix(release.ActionID, "cleanup:") || len(binding.heapResultGuards) != 0 {
						validLoad = validLoad && index > 0 &&
							fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
							fn.Instrs[index-1].Local == binding.local
					} else {
						validLoad = validLoad && index >= 3 &&
							fn.Instrs[index-3].Kind == ir.IRLoadLocal &&
							fn.Instrs[index-3].Local == binding.local &&
							fn.Instrs[index-2].Kind == ir.IRLoadLocal &&
							fn.Instrs[index-2].Local == binding.local+1 &&
							fn.Instrs[index-1].Kind == ir.IRStoreLocal
					}
					if f.globalOwnedImageRootsV12[binding.localName] &&
						!f.globalOwnedImageStringDropAtV12(fn, index, binding, ref) {
						return canonicalReleaseUnsupported(
							f.name, "global image String inactive release guard",
						)
					}
				}
				if !validLoad {
					return fmt.Errorf(
						"lower: canonical release lowering %s drop local mismatch",
						fn.Name,
					)
				}
				pairKind := ir.IRIslandFree
				if binding.storage == canonicalReleaseStorageAllocation {
					pairKind = ir.IRReleaseAllocation
				}
				if index+1 >= len(fn.Instrs) ||
					fn.Instrs[index+1].Kind != pairKind ||
					fn.Instrs[index+1].ReleasePlan != ref {
					return fmt.Errorf(
						"lower: canonical release lowering %s drop pair mismatch",
						fn.Name,
					)
				}
				count.drop++
			case ir.IRIslandFree, ir.IRReleaseAllocation:
				tokenPairOK := true
				if binding.storage == canonicalReleaseStorageAllocation {
					_, tokenLocal, tokenOK := f.bindingForRef(ref)
					tokenPairOK = tokenOK && instr.HasOwnerToken &&
						instr.OwnerTokenLocal == tokenLocal
				}
				if index == 0 || fn.Instrs[index-1].Kind != ir.IRDropOwned ||
					fn.Instrs[index-1].ReleasePlan != ref ||
					!tokenPairOK ||
					(binding.storage == canonicalReleaseStorageIsland &&
						instr.Kind != ir.IRIslandFree) ||
					(binding.storage == canonicalReleaseStorageAllocation &&
						instr.Kind != ir.IRReleaseAllocation) {
					return fmt.Errorf(
						"lower: canonical release lowering %s release pair mismatch",
						fn.Name,
					)
				}
				count.release++
			default:
				return fmt.Errorf(
					"lower: canonical release lowering %s drop ref on wrong IR kind",
					fn.Name,
				)
			}
		}
		actual[ref.PlanID] = count
	}
	expectedIDs := make([]string, 0, len(f.expected))
	for id := range f.expected {
		expectedIDs = append(expectedIDs, id)
	}
	sort.Strings(expectedIDs)
	for _, id := range expectedIDs {
		release := f.expected[id]
		count := actual[id]
		if release.Role == plir.ReleaseUseProduce && count.produce != 1 {
			return fmt.Errorf(
				"lower: canonical release lowering %s produce %q missing from IR",
				fn.Name,
				id,
			)
		}
		if release.Role == plir.ReleaseUseConsume && count.consume != 1 {
			return fmt.Errorf(
				"lower: canonical release lowering %s consume %q missing from IR",
				fn.Name,
				id,
			)
		}
		wantDrops := 1
		if binding := f.bindings[release.BindingID]; len(binding.leaves) != 0 {
			wantDrops = len(binding.leaves)
		}
		if release.Role == plir.ReleaseUseDrop &&
			(count.drop != wantDrops || count.release != wantDrops) {
			return fmt.Errorf(
				"lower: canonical release lowering %s drop %q incomplete in IR",
				fn.Name,
				id,
			)
		}
		if release.Role == plir.ReleaseUseTransfer && count.transfer != 1 {
			return fmt.Errorf(
				"lower: canonical release lowering %s transfer %q missing from IR",
				fn.Name,
				id,
			)
		}
	}
	return f.verifyThrowingHeapFieldCommitsV4(fn)
}

func canonicalReleaseLeafForPath(
	leaves []canonicalReleaseLeaf,
	path string,
) (canonicalReleaseLeaf, bool) {
	for _, leaf := range leaves {
		if leaf.path == path {
			return leaf, true
		}
	}
	return canonicalReleaseLeaf{}, false
}

func canonicalReleaseBindingStoredAfter(
	fn ir.IRFunc,
	birthIndex int,
	binding canonicalReleaseBinding,
) bool {
	for index := birthIndex + 1; index+1 < len(fn.Instrs); index++ {
		if fn.Instrs[index].Kind == ir.IRStoreLocal &&
			fn.Instrs[index].Local == binding.local+1 &&
			fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
			fn.Instrs[index+1].Local == binding.local {
			return true
		}
		if fn.Instrs[index].Kind == ir.IRReturn ||
			(fn.Instrs[index].ReleasePlan.Role == string(plir.ReleaseUseProduce) &&
				fn.Instrs[index].ReleasePlan.BindingID == binding.binding.ID) {
			return false
		}
	}
	return false
}

func canonicalReleaseBindingRangeStoredAfter(
	fn ir.IRFunc,
	birthIndex int,
	binding canonicalReleaseBinding,
) bool {
	if birthIndex < 0 || binding.slots <= 0 {
		return false
	}
	if binding.local < 0 {
		if binding.localName != "$return" {
			return false
		}
		for index := birthIndex + 1; index < len(fn.Instrs); index++ {
			instr := fn.Instrs[index]
			if instr.Kind == ir.IRReturn &&
				instr.ReleaseTransferPlan.BindingID == binding.binding.ID {
				return true
			}
		}
		return false
	}
	for start := birthIndex + 1; start+binding.slots <= len(fn.Instrs); start++ {
		matches := true
		for offset := 0; offset < binding.slots; offset++ {
			instr := fn.Instrs[start+offset]
			if instr.Kind != ir.IRStoreLocal ||
				instr.Local != binding.local+binding.slots-1-offset {
				matches = false
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

func canonicalCompositeResultTokensStoredAfter(
	fn ir.IRFunc,
	callIndex int,
	binding canonicalReleaseBinding,
) bool {
	if callIndex < 0 || len(binding.leaves) == 0 ||
		callIndex+len(binding.leaves) >= len(fn.Instrs) {
		return false
	}
	want := make(map[int]bool, len(binding.leaves))
	for _, leaf := range binding.leaves {
		if leaf.tokenLocal < 0 || want[leaf.tokenLocal] {
			return false
		}
		want[leaf.tokenLocal] = true
	}
	for index := callIndex + 1; index <= callIndex+len(binding.leaves); index++ {
		instr := fn.Instrs[index]
		if instr.Kind != ir.IRStoreLocal || !want[instr.Local] {
			return false
		}
		delete(want, instr.Local)
	}
	return len(want) == 0
}

func canonicalCompositeTokenMoveAt(
	fn ir.IRFunc,
	loadIndex int,
	from canonicalReleaseBinding,
	to canonicalReleaseBinding,
) bool {
	if loadIndex < 0 || !from.composite || !to.composite ||
		from.binding.DescriptorID != to.binding.DescriptorID ||
		len(from.leaves) == 0 || len(from.leaves) != len(to.leaves) ||
		loadIndex+2*len(from.leaves) > len(fn.Instrs) {
		return false
	}
	toByPath := make(map[string]canonicalReleaseLeaf, len(to.leaves))
	for _, leaf := range to.leaves {
		toByPath[leaf.path] = leaf
	}
	for leafIndex, source := range from.leaves {
		target, found := toByPath[source.path]
		if !found || source.descriptorID != target.descriptorID {
			return false
		}
		load := fn.Instrs[loadIndex+2*leafIndex]
		store := fn.Instrs[loadIndex+2*leafIndex+1]
		if load.Kind != ir.IRLoadLocal || load.Local != source.tokenLocal ||
			store.Kind != ir.IRStoreLocal || store.Local != target.tokenLocal {
			return false
		}
		if leafIndex == 0 {
			if load.ReleaseLeafPath != source.path ||
				load.ReleaseLeafDescriptor != source.descriptorID ||
				!load.HasOwnerToken || load.OwnerTokenLocal != source.tokenLocal ||
				store.ReleaseLeafPath != target.path ||
				store.ReleaseLeafDescriptor != target.descriptorID ||
				!store.HasOwnerToken || store.OwnerTokenLocal != target.tokenLocal {
				return false
			}
			continue
		}
		if load.ReleaseTransferPlan.PlanID != "" || store.ReleaseProducePlan.PlanID != "" {
			return false
		}
	}
	return true
}

func canonicalReleaseRangeLoadedBefore(
	fn ir.IRFunc,
	instrIndex int,
	base int,
	slots int,
) bool {
	if instrIndex < slots || base < 0 || slots <= 0 {
		return false
	}
	start := instrIndex - slots
	for offset := 0; offset < slots; offset++ {
		instr := fn.Instrs[start+offset]
		if instr.Kind != ir.IRLoadLocal || instr.Local != base+offset {
			return false
		}
	}
	return true
}

func canonicalIslandReleaseInstr(
	kind ir.IRInstrKind,
	ref ir.IRReleasePlanRefV1,
	pos frontend.Position,
) ir.IRInstr {
	return ir.IRInstr{
		Kind:            kind,
		LayoutID:        "layout:island:v1",
		OwnershipDomain: ir.IROwnershipDomainIsland,
		ReleaseKind:     ir.IRReleaseKindIslandMappingV1,
		ReleasePlan:     ref,
		Pos:             pos,
	}
}
