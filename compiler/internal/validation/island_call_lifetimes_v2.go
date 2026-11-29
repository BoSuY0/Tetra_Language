package validation

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// Capability results start a new affine lifetime, including pass-through
// results. Only the exact canonical release plan and physical callee may
// establish that lifetime. Borrowed slice summaries retain their old owner.
type islandCallLifetimesV2 struct {
	functions               map[string]ir.IRFunc
	plans                   map[string]allocplan.FunctionPlan
	guardedConsumeSourcesV2 []allocplan.GuardedConsumeSourceV2
	guardedViewSourcesV3    map[string]allocplan.GuardedConsumeViewCFGV3
	guardedViewPhysicalV3   map[string]allocplan.GuardedConsumeViewPhysicalV3
	descriptorPool          releasecontract.ReleaseDescriptorPoolV1
	guarded                 *islandConditionalLifetimesV2
	guardedParams           map[string]*guardedNestedParamGroupV2
	activeChainsV3          map[string]nestedIslandActiveChainV3
	activeSequencesV4       map[string]nestedIslandActiveSequenceV4
}

func hasNativeIslandAuthorityV2(program *ir.IRProgram) bool {
	for _, fn := range program.Funcs {
		if !fn.NativeIslandCapabilityV2 {
			continue
		}
		for _, param := range fn.OwnedParams {
			if param.OwnershipDomain == ir.IROwnershipDomainIsland {
				return true
			}
		}
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRIslandNew || instr.Kind == ir.IRIslandReset ||
				instr.Kind == ir.IRIslandFree || len(instr.IslandResultPlansV2) != 0 ||
				instr.ReleaseProducePlan.DescriptorAction == string(releasecontract.ReleaseActionIsland) ||
				instr.ReleaseTransferPlan.DescriptorAction == string(releasecontract.ReleaseActionIsland) {
				return true
			}
		}
	}
	return false
}

func newIslandCallLifetimesV2(
	plan *allocplan.Plan, program *ir.IRProgram,
) islandCallLifetimesV2 {
	out := islandCallLifetimesV2{
		functions: make(map[string]ir.IRFunc),
		plans:     make(map[string]allocplan.FunctionPlan),
		guardedConsumeSourcesV2: append(
			[]allocplan.GuardedConsumeSourceV2(nil), plan.GuardedConsumeSourcesV2...,
		),
		guardedViewSourcesV3: make(map[string]allocplan.GuardedConsumeViewCFGV3,
			len(plan.GuardedConsumeViewCFGV3)),
		guardedViewPhysicalV3: make(map[string]allocplan.GuardedConsumeViewPhysicalV3,
			len(plan.GuardedConsumeViewPhysicalV3)),
		descriptorPool:    plan.ReleaseDescriptorPool,
		guarded:           newIslandConditionalLifetimesV2(),
		guardedParams:     make(map[string]*guardedNestedParamGroupV2),
		activeChainsV3:    make(map[string]nestedIslandActiveChainV3),
		activeSequencesV4: make(map[string]nestedIslandActiveSequenceV4),
	}
	for _, fn := range program.Funcs {
		out.functions[fn.Name] = fn
	}
	for _, fn := range plan.Functions {
		out.plans[fn.Name] = fn
	}
	for _, row := range plan.GuardedConsumeViewCFGV3 {
		out.guardedViewSourcesV3[row.Source.Function] = allocplan.CloneGuardedConsumeViewCFGV3(row)
	}
	for _, row := range plan.GuardedConsumeViewPhysicalV3 {
		out.guardedViewPhysicalV3[row.Function] = allocplan.CloneGuardedConsumeViewPhysicalV3(row)
	}
	return out
}

func (c islandCallLifetimesV2) hasIslandBindings(fn ir.IRFunc) bool {
	if !fn.NativeIslandCapabilityV2 {
		return false
	}
	for _, binding := range c.plans[fn.Name].ReleaseBindings {
		if binding.TypeName == "island" {
			return true
		}
	}
	// An annotation requests verification even if its claimed binding is
	// missing. Otherwise forged secondary result authority could skip it.
	for _, instr := range fn.Instrs {
		if len(instr.IslandResultPlansV2) != 0 {
			return true
		}
		if instr.ReleaseProducePlan.DescriptorAction == string(releasecontract.ReleaseActionIsland) ||
			instr.ReleaseTransferPlan.DescriptorAction == string(releasecontract.ReleaseActionIsland) {
			return true
		}
		if instr.Kind == ir.IRCall {
			if instr.ReleaseConsumePlan.DescriptorAction ==
				string(releasecontract.ReleaseActionIsland) {
				return true
			}
			callee, found := c.functions[instr.Name]
			if !found {
				continue
			}
			for _, param := range callee.OwnedParams {
				if param.OwnershipDomain == ir.IROwnershipDomainIsland {
					return true
				}
			}
		}
	}
	return false
}

func (c islandCallLifetimesV2) islandRef(
	function string, ref ir.IRReleasePlanRefV1, role string, pos frontend.Position,
) bool {
	return ref.DescriptorAction == string(releasecontract.ReleaseActionIsland) &&
		c.releaseRef(function, ref, role, pos) && c.islandBinding(function,
		ir.IRReleaseBindingRefV1{BindingID: ref.BindingID, BindingDigest: ref.BindingDigest,
			DescriptorID: ref.DescriptorID})
}

func (c islandCallLifetimesV2) releaseRef(
	function string, ref ir.IRReleasePlanRefV1, role string, pos frontend.Position,
) bool {
	if ref.PlanID == "" || ref.Role != role || ref.ActionSource != frontend.FormatPos(pos) {
		return false
	}
	return c.exactReleaseRef(function, ref)
}

func (c islandCallLifetimesV2) exactReleaseRef(function string, ref ir.IRReleasePlanRefV1) bool {
	for _, release := range c.plans[function].Releases {
		if release.ID != ref.PlanID || release.FunctionID != function {
			continue
		}
		want := ir.IRReleasePlanRefV1{
			PlanID: release.ID, PlanDigest: release.Digest,
			ActionID: release.ActionID, ActionSource: release.ActionSource,
			Role: string(release.Role), BindingID: release.BindingID,
			BindingDigest: release.BindingDigest, DescriptorID: release.DescriptorID,
			DescriptorAction: string(release.DescriptorAction.Kind),
			EarlyReleaseSafe: release.EarlyReleaseSafe,
		}
		return ref == want
	}
	return false
}

// The destruction operand must hold the capability named by the exact drop
// action. In particular, two valid entry bindings cannot exchange their slots.
func (c islandCallLifetimesV2) validateDrop(fn ir.IRFunc, instr ir.IRInstr, tag string) error {
	if !fn.NativeIslandCapabilityV2 {
		return nil
	}
	ref := instr.ReleasePlan
	// Scoped Island syntax still uses its lexical cleanup proof. It has no
	// canonical entry/birth bindings, so the ordinary lifetime checks apply.
	if ref == (ir.IRReleasePlanRefV1{}) && !c.hasIslandBindings(fn) {
		return nil
	}
	source := frontend.FormatPos(instr.Pos)
	if strings.HasPrefix(ref.ActionID, "cleanup:") {
		_, source, _ = strings.Cut(ref.ActionSource, "@")
		if source != frontend.FormatPos(instr.Pos) {
			return fmt.Errorf("allocation lowering validation: %s invalid Island cleanup source", fn.Name)
		}
		source = ref.ActionSource
	}
	if ref.Role != "drop" || ref.ActionSource != source || !c.exactReleaseRef(fn.Name, ref) ||
		ref.DescriptorAction != string(releasecontract.ReleaseActionIsland) ||
		c.ownerBinding(fn, tag) != ref.BindingID {
		return fmt.Errorf("allocation lowering validation: %s invalid Island drop authority", fn.Name)
	}
	return nil
}

func (c islandCallLifetimesV2) islandBinding(
	function string, ref ir.IRReleaseBindingRefV1,
) bool {
	for _, binding := range c.plans[function].ReleaseBindings {
		if binding.TypeName == "island" && ref == (ir.IRReleaseBindingRefV1{
			BindingID: binding.ID, BindingDigest: binding.Digest, DescriptorID: binding.DescriptorID,
		}) {
			return true
		}
	}
	return false
}

type nestedIslandActiveTransferSiteV2 struct {
	sourceLocal int
	sourceID    string
	oldID       string
	targetID    string
}

// An old-slot read before the active move is permitted only for a checked
// cleanup that ends its own CFG path. The ordinary lifetime walk still proves
// that this exact old tag was live at Drop and freed before that path exits.
func (c islandCallLifetimesV2) nestedIslandActiveOldCleanupLoadV2(
	fn ir.IRFunc, loadIndex, transferStore, oldLocal int, oldID string,
) bool {
	if loadIndex < 6 || loadIndex+4 >= len(fn.Instrs) ||
		loadIndex >= transferStore-5 || oldLocal < 1 || oldLocal+1 >= fn.LocalSlots {
		return false
	}
	descriptorID := ""
	for _, binding := range c.plans[fn.Name].ReleaseBindings {
		if binding.ID != oldID {
			continue
		}
		if descriptorID != "" {
			return false
		}
		descriptorID = binding.DescriptorID
	}
	heldOrdinal, held := c.nestedIslandActiveHeldOrdinalV2(descriptorID)
	if !held {
		return false
	}
	load := fn.Instrs[loadIndex]
	drop := fn.Instrs[loadIndex+1]
	free := fn.Instrs[loadIndex+2]
	skip := fn.Instrs[loadIndex+3]
	optional := fn.Instrs[loadIndex-6 : loadIndex-4]
	enum := fn.Instrs[loadIndex-4 : loadIndex]
	if load.Kind != ir.IRLoadLocal || load.Local != oldLocal ||
		drop.Kind != ir.IRDropOwned || free.Kind != ir.IRIslandFree ||
		drop.ReleasePlan != free.ReleasePlan || drop.ReleasePlan.BindingID != oldID ||
		!strings.HasPrefix(drop.ReleasePlan.ActionID, "cleanup:") ||
		!c.exactReleaseRef(fn.Name, drop.ReleasePlan) ||
		drop.Pos != free.Pos || drop.Pos != load.Pos ||
		skip.Kind != ir.IRLabel ||
		optional[0].Kind != ir.IRLoadLocal || optional[0].Local != oldLocal+1 ||
		optional[1].Kind != ir.IRJmpIfZero || optional[1].Label != skip.Label ||
		enum[0].Kind != ir.IRLoadLocal || enum[0].Local != oldLocal-1 ||
		enum[1].Kind != ir.IRConstI32 || enum[1].Imm != heldOrdinal ||
		enum[2].Kind != ir.IRCmpEqI32 || enum[3].Kind != ir.IRJmpIfZero ||
		enum[3].Label != skip.Label {
		return false
	}
	_, source, found := strings.Cut(drop.ReleasePlan.ActionSource, "@")
	if !found || source != frontend.FormatPos(drop.Pos) {
		return false
	}
	labels, err := ownedLabelMap(fn)
	if err != nil || labels[skip.Label] != loadIndex+3 {
		return false
	}
	// A path that loops after freeing the old tag is not an admitted early
	// return. Every successor of the cleanup must reach a return without
	// entering the new-owner transfer or leaving the function body.
	state := make([]uint8, len(fn.Instrs))
	var terminates func(int) bool
	terminates = func(index int) bool {
		if index == transferStore || index < 0 || index >= len(fn.Instrs) ||
			state[index] == 1 {
			return false
		}
		if state[index] == 2 {
			return true
		}
		state[index] = 1
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRReturn {
			state[index] = 2
			return true
		}
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			next, found := labels[instr.Label]
			if !found || !terminates(next) {
				return false
			}
		}
		if instr.Kind != ir.IRJmp && !terminates(index+1) {
			return false
		}
		state[index] = 2
		return true
	}
	return terminates(loadIndex + 3)
}

const nestedIslandActiveActionV2 = string(releasecontract.ReleaseActionIsland)

// The leaf descriptor has no discriminator. Resolve its unique authenticated
// optional -> two-case enum -> Island chain before accepting an early guard.
func (c islandCallLifetimesV2) nestedIslandActiveHeldOrdinalV2(
	islandDescriptorID string,
) (int32, bool) {
	byID := make(map[string]releasecontract.ReleaseDescriptorV1,
		len(c.descriptorPool.Descriptors))
	for _, descriptor := range c.descriptorPool.Descriptors {
		if descriptor.ID == "" || byID[descriptor.ID].ID != "" {
			return 0, false
		}
		byID[descriptor.ID] = descriptor
	}
	island, found := byID[islandDescriptorID]
	if !found || island.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
		island.Action.Kind != releasecontract.ReleaseActionIsland {
		return 0, false
	}
	count := 0
	var ordinal int32
	for _, enum := range c.descriptorPool.Descriptors {
		if enum.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			enum.Layout.Arity != 2 || enum.Action.Kind != releasecontract.ReleaseActionChildren ||
			len(enum.Children) != 1 {
			continue
		}
		child := enum.Children[0]
		if child.Path != "held.0" || child.DescriptorID != islandDescriptorID ||
			child.TypeParamIndex != nil || child.Repeat != nil || len(child.Guards) != 1 ||
			child.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			child.Guards[0].ValuePath != "tag" ||
			child.Guards[0].ExpectedOrdinal == nil {
			continue
		}
		value := *child.Guards[0].ExpectedOrdinal
		if value != 0 && value != 1 {
			continue
		}
		for _, optional := range c.descriptorPool.Descriptors {
			if optional.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
				optional.Layout.Arity != 1 || optional.Action.Kind != releasecontract.ReleaseActionChildren ||
				len(optional.Children) != 1 {
				continue
			}
			root := optional.Children[0]
			if root.Path != "value" || root.DescriptorID != enum.ID ||
				root.TypeParamIndex != nil || root.Repeat != nil || len(root.Guards) != 1 ||
				root.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
				root.Guards[0].ValuePath != "value" {
				continue
			}
			count++
			ordinal = value
		}
	}
	return ordinal, count == 1
}

// A local store normally copies a capability tag. This one closed physical
// move may instead establish the new target generation after the old one was
// freed. The plan, producer, drop, and adjacent move must all agree.
func (c islandCallLifetimesV2) nestedIslandActiveTransferSiteV2(
	fn ir.IRFunc, storeIndex int,
) (nestedIslandActiveTransferSiteV2, bool) {
	var site nestedIslandActiveTransferSiteV2
	if !fn.NativeIslandCapabilityV2 || storeIndex < 5 || storeIndex >= len(fn.Instrs) {
		return site, false
	}
	store := fn.Instrs[storeIndex]
	load := fn.Instrs[storeIndex-1]
	label := fn.Instrs[storeIndex-2]
	free := fn.Instrs[storeIndex-3]
	drop := fn.Instrs[storeIndex-4]
	oldLoad := fn.Instrs[storeIndex-5]
	if store.Kind != ir.IRStoreLocal || load.Kind != ir.IRLoadLocal ||
		label.Kind != ir.IRLabel || free.Kind != ir.IRIslandFree ||
		drop.Kind != ir.IRDropOwned || oldLoad.Kind != ir.IRLoadLocal ||
		store.Local < 0 || store.Local >= fn.LocalSlots ||
		load.Local < 0 || load.Local >= fn.LocalSlots ||
		load.Local == store.Local || oldLoad.Local != store.Local ||
		load.Pos != store.Pos || drop.Pos != store.Pos || free.Pos != store.Pos ||
		load.HasOwnerToken || store.HasOwnerToken ||
		drop.ReleasePlan != free.ReleasePlan ||
		!c.islandRef(fn.Name, load.ReleaseTransferPlan, "transfer", load.Pos) ||
		!c.islandRef(fn.Name, store.ReleaseProducePlan, "produce", store.Pos) ||
		!c.islandRef(fn.Name, free.ReleasePlan, "drop", free.Pos) {
		return site, false
	}
	from, to, old := load.ReleaseTransferPlan, store.ReleaseProducePlan, free.ReleasePlan
	if from.ActionID != to.ActionID || from.ActionSource != to.ActionSource ||
		from.ActionSource != old.ActionSource ||
		from.BindingID == to.BindingID || from.BindingID == old.BindingID ||
		to.BindingID == old.BindingID ||
		from.DescriptorID != to.DescriptorID || from.DescriptorID != old.DescriptorID ||
		from.PlanID == to.PlanID || from.PlanID == old.PlanID || to.PlanID == old.PlanID {
		return site, false
	}
	var sourceBinding, targetBinding, oldBinding *releasecontract.ReleaseBindingV1
	functionPlan := c.plans[fn.Name]
	for index := range functionPlan.ReleaseBindings {
		binding := &functionPlan.ReleaseBindings[index]
		switch binding.ID {
		case from.BindingID:
			sourceBinding = binding
		case to.BindingID:
			targetBinding = binding
		case old.BindingID:
			oldBinding = binding
		}
	}
	if sourceBinding == nil || targetBinding == nil || oldBinding == nil ||
		targetBinding.ValueID != oldBinding.ValueID ||
		!nestedIslandActiveSourceValueIDV2(sourceBinding.ValueID, targetBinding.ValueID) ||
		targetBinding.BirthID != to.ActionID+":output:0" ||
		sourceBinding.TypeName != "island" || targetBinding.TypeName != "island" ||
		oldBinding.TypeName != "island" {
		return site, false
	}
	oldBirth, sourceBirth, sourceStores, transfers, produces := -1, -1, 0, 0, 0
	for index, instr := range fn.Instrs {
		if instr.ReleaseTransferPlan.PlanID == from.PlanID {
			transfers++
		}
		if instr.ReleaseProducePlan.PlanID == to.PlanID {
			produces++
		}
		if index < storeIndex-5 && instr.Kind == ir.IRLoadLocal && instr.Local == store.Local &&
			!c.nestedIslandActiveOldCleanupLoadV2(
				fn, index, storeIndex, store.Local, old.BindingID,
			) {
			return site, false
		}
		if index > storeIndex && (instr.Kind == ir.IRLoadLocal ||
			instr.Kind == ir.IRLocalAddr) && instr.Local == load.Local {
			return site, false
		}
		if index > storeIndex && instr.Kind == ir.IRStoreLocal &&
			instr.Local == load.Local &&
			(index != storeIndex+6 || fn.Instrs[index-1].Kind != ir.IRConstI32 ||
				fn.Instrs[index-1].Imm != 0) {
			return site, false
		}
		if index >= storeIndex-4 {
			continue
		}
		if instr.Kind == ir.IRIslandNew &&
			c.islandRef(fn.Name, instr.ReleasePlan, "produce", instr.Pos) {
			switch instr.ReleasePlan.BindingID {
			case old.BindingID:
				if oldBirth >= 0 {
					return site, false
				}
				oldBirth = index
			case from.BindingID:
				if sourceBirth >= 0 {
					return site, false
				}
				sourceBirth = index
			}
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == load.Local && index > sourceBirth &&
			sourceBirth >= 0 {
			sourceStores++
		}
		if instr.Kind == ir.IRLocalAddr && (instr.Local == load.Local || instr.Local == store.Local) {
			return site, false
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == load.Local && sourceBirth >= 0 {
			return site, false
		}
	}
	if oldBirth < 0 || sourceBirth <= oldBirth || sourceBirth >= storeIndex-4 ||
		sourceStores != 1 || transfers != 1 || produces != 1 ||
		storeIndex+6 >= len(fn.Instrs) ||
		fn.Instrs[storeIndex+6].Kind != ir.IRStoreLocal ||
		fn.Instrs[storeIndex+6].Local != load.Local ||
		sourceBinding.BirthID != fn.Instrs[sourceBirth].ReleasePlan.ActionID+":output:0" {
		return site, false
	}
	return nestedIslandActiveTransferSiteV2{
		sourceLocal: load.Local, sourceID: from.BindingID,
		oldID: old.BindingID, targetID: to.BindingID,
	}, true
}

func nestedIslandActiveSourceValueIDV2(source, target string) bool {
	left, right, found := strings.Cut(source, "$overwrite")
	if !found || !strings.HasPrefix(left, "local:") || right == "" {
		return false
	}
	end := 0
	for end < len(right) && right[end] >= '0' && right[end] <= '9' {
		end++
	}
	return end > 0 && left+right[end:] == target
}

func (c islandCallLifetimesV2) applyNestedIslandActiveTransferV2(
	fn ir.IRFunc, storeIndex int, tag string, stack, locals []string, freed map[string]bool,
) (string, int, error) {
	site, ok := c.directIslandEnumActiveTransferSiteV13(fn, storeIndex)
	if !ok {
		site, ok = c.nestedIslandActiveTransferSiteV2(fn, storeIndex)
	}
	if chain, found := c.activeChainsV3[fn.Name]; found && storeIndex == chain.secondStore {
		site = nestedIslandActiveTransferSiteV2{
			sourceLocal: chain.secondScratch, sourceID: chain.secondSource,
			oldID: chain.secondOld, targetID: chain.secondTarget,
		}
		ok = true
	}
	if sequence, found := c.activeSequencesV4[fn.Name]; found {
		if transition, matched := sequence.siteAtV4(storeIndex); matched {
			site = nestedIslandActiveTransferSiteV2{
				sourceLocal: transition.scratchLocal,
				sourceID:    transition.sourceBinding,
				oldID:       transition.oldBinding,
				targetID:    transition.targetBinding,
			}
			ok = true
		}
	}
	if !ok || tag == "" || site.sourceLocal >= len(locals) ||
		fn.Instrs[storeIndex].Local >= len(locals) ||
		locals[site.sourceLocal] != tag || freed[tag] ||
		c.ownerBinding(fn, tag) != site.sourceID {
		return "", 0, fmt.Errorf(
			"allocation lowering validation: %s invalid nested Island transfer authority",
			fn.Name,
		)
	}
	oldTag := locals[fn.Instrs[storeIndex].Local]
	if oldTag == "" || !freed[oldTag] || c.ownerBinding(fn, oldTag) != site.oldID {
		return "", 0, fmt.Errorf(
			"allocation lowering validation: %s old nested Island owner is not released",
			fn.Name,
		)
	}
	for index, localTag := range locals {
		if index != site.sourceLocal && localTag == tag {
			return "", 0, fmt.Errorf(
				"allocation lowering validation: %s staged Island owner has an alias",
				fn.Name,
			)
		}
	}
	for _, stackTag := range stack {
		if stackTag == tag {
			return "", 0, fmt.Errorf(
				"allocation lowering validation: %s staged Island owner remains on stack",
				fn.Name,
			)
		}
	}
	return explicitIslandHandleTag(fn.Name, storeIndex), site.sourceLocal, nil
}

// Tags originate only at a physical entry parameter or a canonical producer.
// Resolve the actual operand back to its caller binding before consuming it.
func (c islandCallLifetimesV2) ownerBinding(fn ir.IRFunc, tag string) string {
	for _, param := range fn.OwnedParams {
		want := islandParamTag(param.Local)
		if len(param.Guards) != 0 {
			want = guardedIslandParamTagV2(param.Local, param.ReleaseBinding.BindingID)
		}
		if tag == want &&
			param.OwnershipDomain == ir.IROwnershipDomainIsland &&
			c.islandBinding(fn.Name, param.ReleaseBinding) {
			return param.ReleaseBinding.BindingID
		}
	}
	for index, instr := range fn.Instrs {
		for _, result := range instr.IslandResultPlansV2 {
			if instr.Kind == ir.IRCall && tag == islandBoundResultTagV2(fn.Name, index, result) &&
				c.islandRef(fn.Name, result.Plan, "produce", instr.Pos) {
				return result.Plan.BindingID
			}
		}
		if binding := c.islandCollectionTakeBindingV12(fn, index, instr, tag); binding != "" {
			return binding
		}
		if tag != explicitIslandHandleTag(fn.Name, index) {
			continue
		}
		if instr.Kind == ir.IRStoreLocal &&
			instr.ReleaseProducePlan.DescriptorAction == string(releasecontract.ReleaseActionIsland) {
			if sequence, found := c.activeSequencesV4[fn.Name]; found {
				if transition, matched := sequence.siteAtV4(index); matched &&
					instr.Local == sequence.rootLocal {
					return transition.targetBinding
				}
				return ""
			}
			if chain, found := c.activeChainsV3[fn.Name]; found && index == chain.secondStore &&
				instr.Local == chain.rootLocal {
				return chain.secondTarget
			}
			if site, valid := c.directIslandEnumActiveTransferSiteV13(fn, index); valid {
				return site.targetID
			}
			if site, valid := c.nestedIslandActiveTransferSiteV2(fn, index); valid {
				return site.targetID
			}
			return ""
		}
		ref := instr.ReleaseProducePlan
		switch instr.Kind {
		case ir.IRIslandNew:
			ref = instr.ReleasePlan
		case ir.IRIslandReset, ir.IRCall:
		default:
			return ""
		}
		if c.islandRef(fn.Name, ref, "produce", instr.Pos) {
			return ref.BindingID
		}
	}
	return ""
}

// The exact primary plan anchors the whole call action, including additional
// consumed owners. This also covers calls whose primary owner is a heap value.
func (c islandCallLifetimesV2) consumedBindings(
	fn ir.IRFunc, instr ir.IRInstr,
) (map[string]bool, bool) {
	ref := instr.ReleaseConsumePlan
	out := make(map[string]bool)
	if ref == (ir.IRReleasePlanRefV1{}) {
		return out, true
	}
	if !c.releaseRef(fn.Name, ref, "consume", instr.Pos) {
		return nil, false
	}
	for _, release := range c.plans[fn.Name].Releases {
		if release.ActionID == ref.ActionID && release.ActionSource == ref.ActionSource &&
			string(release.Role) == "consume" &&
			release.DescriptorAction.Kind == releasecontract.ReleaseActionIsland {
			out[release.BindingID] = true
		}
	}
	return out, true
}

func (c islandCallLifetimesV2) returnsIsland(fn ir.IRFunc) bool {
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRReturn &&
			c.islandRef(fn.Name, instr.ReleaseTransferPlan, "transfer", instr.Pos) {
			return true
		}
	}
	return false
}

func (c islandCallLifetimesV2) validateReturn(
	fn ir.IRFunc, instr ir.IRInstr, stack []string,
) error {
	if !fn.NativeIslandCapabilityV2 {
		return nil
	}
	if layout, guarded, err := conditionalIslandResultLayoutV2(fn); guarded || err != nil {
		if err != nil {
			return err
		}
		_, err = c.validateConditionalIslandReturnV2(fn, instr, stack, layout)
		return err
	}
	if handled, err := c.validateAggregateReturn(fn, instr, stack); handled || err != nil {
		return err
	}
	if !c.plannedIslandReturn(fn, instr) &&
		instr.ReleaseTransferPlan.DescriptorAction != string(releasecontract.ReleaseActionIsland) &&
		!c.returnsIsland(fn) {
		return nil
	}
	if !c.islandRef(fn.Name, instr.ReleaseTransferPlan, "transfer", instr.Pos) ||
		fn.ReturnSlots != 1 || len(stack) != 1 ||
		c.ownerBinding(fn, stack[0]) != instr.ReleaseTransferPlan.BindingID {
		return fmt.Errorf(
			"allocation lowering validation: %s invalid Island return authority", fn.Name)
	}
	return nil
}

func (c islandCallLifetimesV2) apply(
	fn ir.IRFunc, index int, popped, stack, locals []string, freed map[string]bool,
) ([]string, bool, error) {
	if !fn.NativeIslandCapabilityV2 {
		return nil, false, nil
	}
	instr := fn.Instrs[index]
	callee, found := c.functions[instr.Name]
	resultSlots, aggregate, aggregateErr := c.aggregateResultSlots(callee)
	produces := !aggregate && c.returnsIsland(callee)
	var params []ir.IROwnedParam
	for _, param := range callee.OwnedParams {
		if param.OwnershipDomain == ir.IROwnershipDomainIsland {
			params = append(params, param)
		}
	}
	annotatedProduce := instr.ReleaseProducePlan.DescriptorAction ==
		string(releasecontract.ReleaseActionIsland)
	plannedProduce := c.plannedIslandRoleV2(fn, instr, "produce")
	annotated := plannedProduce || annotatedProduce || len(instr.IslandResultPlansV2) != 0 ||
		instr.ReleaseConsumePlan.DescriptorAction == string(releasecontract.ReleaseActionIsland)
	if !annotated && !produces && !aggregate && len(params) == 0 {
		return nil, false, nil
	}
	fail := func(reason string) ([]string, bool, error) {
		return nil, true, fmt.Errorf(
			"allocation lowering validation: %s call %q invalid Island authority: %s",
			fn.Name, instr.Name, reason)
	}
	if !found || !validIslandCalleeV2(instr, callee) {
		return fail("callee or physical CallABI mismatch")
	}
	var resultBindings map[int]string
	failureOnly := !aggregate && !produces && len(instr.IslandResultPlansV2) != 0 &&
		islandResultFailureOnlyV2(callee, instr.IslandResultPlansV2)
	if aggregate || failureOnly {
		var valid bool
		resultBindings, valid = c.resultBindings(fn, instr, "produce", instr.RetSlots)
		if aggregateErr != nil || !valid || !failureOnly && len(resultBindings) != len(resultSlots) {
			return fail("aggregate result release plan mismatch")
		}
		for _, result := range instr.IslandResultPlansV2 {
			status, found := resultSlots[result.Slot]
			if !failureOnly && (!found || status != result.StatusSlot) {
				return fail("aggregate result capability slot mismatch")
			}
		}
	} else if len(instr.IslandResultPlansV2) != 0 ||
		plannedProduce && !produces ||
		produces != c.islandRef(fn.Name, instr.ReleaseProducePlan, "produce", instr.Pos) ||
		annotatedProduce && !produces || (produces && instr.RetSlots != 1) {
		return fail("result release plan mismatch")
	}
	if reason := c.consumeIslandCallArgumentsV2(
		fn,
		callee,
		instr,
		popped,
		stack,
		locals,
		freed,
	); reason != "" {
		return fail(reason)
	}
	tags := make([]string, instr.RetSlots)
	for slot := range resultBindings {
		if failureOnly {
			tags[slot] = islandI32ConstTag(0)
		} else {
			tags[slot] = islandResultHandleTagV2(fn.Name, index, slot)
			delete(freed, tags[slot])
		}
	}
	if failureOnly {
		tags[instr.RetSlots-1] = islandI32ConstTag(1)
	}
	if produces {
		tags[0] = explicitIslandHandleTag(fn.Name, index)
		delete(freed, tags[0])
	}
	return tags, true, nil
}

func validIslandCalleeV2(instr ir.IRInstr, callee ir.IRFunc) bool {
	return callee.NativeIslandCapabilityV2 && callee.RequiresContractDigest &&
		callee.ContractDigest != "" && instr.CallABIDigest == callee.CallABIDigest &&
		instr.LogicalCallABIDigest == callee.LogicalCallABIDigest &&
		instr.RequiresMemDomain == callee.RequiresMemDomain &&
		instr.ArgSlots == callee.ParamSlots && instr.RetSlots == callee.ReturnSlots
}

func (c islandCallLifetimesV2) consumeIslandCallArgumentsV2(
	fn, callee ir.IRFunc, instr ir.IRInstr,
	popped, stack, locals []string, freed map[string]bool,
) string {
	var params []ir.IROwnedParam
	for _, param := range callee.OwnedParams {
		if param.OwnershipDomain == ir.IROwnershipDomainIsland {
			params = append(params, param)
		}
	}
	consumes, valid := c.consumedBindings(fn, instr)
	if !valid {
		return "consume release plan mismatch"
	}
	group := c.guardedParams[callee.Name]
	if c.hasExplicitConsumedChainV2(callee.Name) {
		if group == nil || group.chain == nil {
			return "guarded consume has no complete explicit argument chain"
		}
		return c.consumeIslandGuardChainArgumentsV2(fn, callee, instr, group.chain,
			popped, stack, locals, freed, consumes)
	}
	activeOrdinal := int32(-1)
	if group != nil {
		present, known := islandI32ConstValue(
			islandCallArgTag(group.optionalSlot, instr.ArgSlots, popped),
		)
		if !known || present != 0 && present != 1 {
			return "guarded consume presence is not a proved physical scalar"
		}
		if present == 1 {
			var valid bool
			activeOrdinal, valid = islandI32ConstValue(
				islandCallArgTag(group.enumSlot, instr.ArgSlots, popped),
			)
			if !valid || activeOrdinal != 0 && activeOrdinal != 1 {
				return "guarded consume arm is not a proved physical scalar"
			}
		}
		if reason := c.guardedNestedParamCallTransportV2(fn, callee, instr,
			group, activeOrdinal); reason != "" {
			return reason
		}
	}
	activeCount := 0
	for _, param := range params {
		if len(param.Guards) != 0 {
			if group == nil {
				return "guarded consume has no checked entry group"
			}
			if activeOrdinal != param.Guards[1].ExpectedOrdinal {
				continue
			}
		}
		activeCount++
		bound := c.islandBinding(callee.Name, param.ReleaseBinding)
		tag := islandCallArgTag(param.Local, instr.ArgSlots, popped)
		binding := c.ownerBinding(fn, tag)
		if !bound || param.LayoutID != "layout:island:v1" || param.HasOwnerToken ||
			param.ReleaseKind != ir.IRReleaseKindIslandMappingV1 ||
			!consumes[binding] || freed[tag] ||
			strings.Contains(tag, "#") && strings.HasPrefix(tag, "island-param:") {
			return "consume operand is not a live capability"
		}
		if firstLiveIslandSliceForHandle(stack, locals, tag) != "" {
			return "consume operand has a live slice"
		}
		freed[tag] = true
		delete(consumes, binding)
	}
	if len(consumes) != 0 || activeCount != len(params) && group == nil {
		return "consume release plan mismatch"
	}
	return ""
}
