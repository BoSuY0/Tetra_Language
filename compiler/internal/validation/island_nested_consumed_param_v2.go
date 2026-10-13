package validation

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// The summary program can be a larger closure than the emitted subset. A
// guarded caller present in both must be identical; otherwise a summary-only
// physical check could miss a changed emitted call.
func guardedConsumeActualSummaryIdentityV2(
	plan *allocplan.Plan, actual, summary *ir.IRProgram,
) error {
	if err := guardedConsumeViewFinalV3(plan, actual, summary); err != nil {
		return err
	}
	if plan == nil || actual == nil || summary == nil || actual == summary ||
		len(plan.GuardedConsumeSourcesV2) == 0 {
		return nil
	}
	guarded := make(map[string]bool, len(plan.GuardedConsumeSourcesV2))
	for _, row := range plan.GuardedConsumeSourcesV2 {
		guarded[row.Caller] = true
	}
	byName := make(map[string]ir.IRFunc, len(summary.Funcs))
	for _, fn := range summary.Funcs {
		byName[fn.Name] = fn
	}
	for _, fn := range actual.Funcs {
		if !guarded[fn.Name] {
			continue
		}
		want, found := byName[fn.Name]
		if !found || !reflect.DeepEqual(fn, want) {
			return fmt.Errorf(
				"allocation lowering validation: guarded caller %q differs from summary program",
				fn.Name,
			)
		}
	}
	return nil
}

type guardedNestedParamGroupV2 struct {
	rootLocal      int
	rootName       string
	rootDescriptor string
	paramIndex     int
	optionalSlot   int
	enumSlot       int
	owners         []ir.IROwnedParam
	chain          *guardedConsumedChainV2
}

func (c islandCallLifetimesV2) guardedNestedParamGroupV2(
	fn ir.IRFunc,
) (*guardedNestedParamGroupV2, error) {
	if err := c.guardedConsumeSourceUseV2(); err != nil {
		return nil, err
	}
	if c.hasExplicitConsumedChainV2(fn.Name) {
		return c.guardedConsumedChainGroupV2(fn)
	}
	bindings := make(map[string]releasecontract.ReleaseBindingV1)
	for _, binding := range c.plans[fn.Name].ReleaseBindings {
		bindings[binding.ID] = binding
	}
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1)
	for _, descriptor := range c.descriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	var group *guardedNestedParamGroupV2
	seen := map[string]bool{}
	for _, param := range fn.OwnedParams {
		if len(param.Guards) == 0 {
			if param.GuardedRootDescriptor != "" {
				return nil, fmt.Errorf(
					"allocation lowering validation: %s guarded entry has no guards",
					fn.Name,
				)
			}
			continue
		}
		binding, found := bindings[param.ReleaseBinding.BindingID]
		if !found || seen[binding.ID] || !strings.HasPrefix(binding.BirthID, "entry:param:") ||
			param.ReleaseBinding != (ir.IRReleaseBindingRefV1{
				BindingID: binding.ID, BindingDigest: binding.Digest,
				DescriptorID: binding.DescriptorID,
			}) {
			return nil, fmt.Errorf(
				"allocation lowering validation: %s guarded entry binding mismatch",
				fn.Name,
			)
		}
		seen[binding.ID] = true
		rootName, childPath, validPath := strings.Cut(
			strings.TrimPrefix(binding.ValueID, "param:"),
			".value.",
		)
		if !strings.HasPrefix(binding.ValueID, "param:") || !validPath ||
			rootName == "" || childPath == "" || strings.Contains(rootName, ".") ||
			binding.BirthID != "entry:"+binding.ValueID ||
			param.GuardedParamIndex < 0 ||
			param.GuardedRootLocal < fn.SourceValueBaseLocal ||
			param.GuardedRootLocal >= fn.ParamSlots ||
			param.Local <= param.GuardedRootLocal || param.Local >= fn.ParamSlots ||
			len(param.Guards) != 2 ||
			param.Guards[0].Kind != ir.IRIslandResultOptionalPresentV2 ||
			param.Guards[1].Kind != ir.IRIslandResultEnumTagEqV2 ||
			param.Guards[1].Slot != 0 ||
			param.Guards[0].Slot <= param.Local-param.GuardedRootLocal ||
			param.GuardedRootLocal+param.Guards[0].Slot >= fn.ParamSlots {
			return nil, fmt.Errorf(
				"allocation lowering validation: %s guarded entry physical path mismatch",
				fn.Name,
			)
		}
		root, found := descriptors[param.GuardedRootDescriptor]
		if !found || root.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
			root.Action.Kind != releasecontract.ReleaseActionChildren || len(root.Children) != 1 ||
			root.Children[0].Path != "value" || len(root.Children[0].Guards) != 1 ||
			root.Children[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
			root.Children[0].Guards[0].ValuePath != "value" {
			return nil, fmt.Errorf(
				"allocation lowering validation: %s guarded entry root descriptor mismatch",
				fn.Name,
			)
		}
		enum, found := descriptors[root.Children[0].DescriptorID]
		if !found || enum.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			enum.Action.Kind != releasecontract.ReleaseActionChildren {
			return nil, fmt.Errorf(
				"allocation lowering validation: %s guarded entry enum descriptor mismatch",
				fn.Name,
			)
		}
		matched := false
		for _, child := range enum.Children {
			if child.Path != childPath || child.DescriptorID != binding.DescriptorID ||
				len(child.Guards) != 1 ||
				child.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
				child.Guards[0].ValuePath != "tag" ||
				child.Guards[0].ExpectedOrdinal == nil ||
				*child.Guards[0].ExpectedOrdinal != param.Guards[1].ExpectedOrdinal {
				continue
			}
			matched = true
		}
		if !matched || param.Guards[0].ExpectedOrdinal != 0 ||
			(param.Guards[1].ExpectedOrdinal != 0 && param.Guards[1].ExpectedOrdinal != 1) {
			return nil, fmt.Errorf("allocation lowering validation: %s guarded entry arm mismatch", fn.Name)
		}
		leaf := descriptors[binding.DescriptorID]
		switch param.OwnershipDomain {
		case ir.IROwnershipDomainIsland:
			if binding.TypeName != "island" || leaf.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
				leaf.Action.Kind != releasecontract.ReleaseActionIsland ||
				!c.islandBinding(fn.Name, param.ReleaseBinding) ||
				param.LayoutID != "layout:island:v1" ||
				param.ReleaseKind != ir.IRReleaseKindIslandMappingV1 || param.HasOwnerToken {
				return nil, fmt.Errorf(
					"allocation lowering validation: %s guarded Island entry mismatch",
					fn.Name,
				)
			}
		case ir.IROwnershipDomainHeap:
			if !strings.HasPrefix(binding.TypeName, "[]") ||
				leaf.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
				leaf.Action.Kind != releasecontract.ReleaseActionAllocation ||
				param.LayoutID != "layout:owned-allocation:v2" ||
				param.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
				!param.HasOwnerToken || param.OwnerTokenLocal < 0 ||
				param.OwnerTokenLocal >= fn.ParamSlots ||
				param.OwnerTokenLocal >= param.GuardedRootLocal &&
					param.OwnerTokenLocal <= param.GuardedRootLocal+param.Guards[0].Slot ||
				param.Local+1 >= param.GuardedRootLocal+param.Guards[0].Slot {
				return nil, fmt.Errorf(
					"allocation lowering validation: %s guarded heap entry mismatch",
					fn.Name,
				)
			}
		default:
			return nil, fmt.Errorf(
				"allocation lowering validation: %s guarded entry domain mismatch",
				fn.Name,
			)
		}
		if group == nil {
			group = &guardedNestedParamGroupV2{
				rootLocal: param.GuardedRootLocal, rootName: rootName,
				rootDescriptor: param.GuardedRootDescriptor,
				paramIndex:     param.GuardedParamIndex,
				optionalSlot:   param.GuardedRootLocal + param.Guards[0].Slot,
				enumSlot:       param.GuardedRootLocal,
			}
		} else if group.rootLocal != param.GuardedRootLocal || group.rootName != rootName ||
			group.rootDescriptor != param.GuardedRootDescriptor ||
			group.paramIndex != param.GuardedParamIndex ||
			group.optionalSlot != param.GuardedRootLocal+param.Guards[0].Slot {
			return nil, fmt.Errorf(
				"allocation lowering validation: %s multiple guarded roots need a separate proof",
				fn.Name,
			)
		}
		group.owners = append(group.owners, param)
	}
	for _, binding := range c.plans[fn.Name].ReleaseBindings {
		if !strings.HasPrefix(binding.BirthID, "entry:param:") ||
			!strings.Contains(binding.ValueID, ".value.") ||
			binding.TypeName != "island" && !strings.HasPrefix(binding.TypeName, "[]") {
			continue
		}
		if !seen[binding.ID] {
			if fn.ExplicitMemoryRuntimeV2 && c.ordinaryIslandProjectionEntryV2(fn, binding) {
				continue
			}
			return nil, fmt.Errorf(
				"allocation lowering validation: %s unguarded nested owned entry",
				fn.Name,
			)
		}
	}
	if group != nil {
		for i, a := range group.owners {
			endA := a.Local + 1
			if a.OwnershipDomain == ir.IROwnershipDomainHeap {
				endA++
			}
			for _, b := range group.owners[i+1:] {
				endB := b.Local + 1
				if b.OwnershipDomain == ir.IROwnershipDomainHeap {
					endB++
				}
				if a.Local < endB && b.Local < endA &&
					a.Guards[1].ExpectedOrdinal == b.Guards[1].ExpectedOrdinal {
					return nil, fmt.Errorf(
						"allocation lowering validation: %s overlapping active entry leaves",
						fn.Name,
					)
				}
			}
		}
	}
	if group != nil {
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRStoreLocal && instr.Kind != ir.IRLocalAddr {
				continue
			}
			if instr.Local >= group.rootLocal && instr.Local <= group.optionalSlot {
				return nil, fmt.Errorf(
					"allocation lowering validation: %s guarded entry storage is mutable or addressable",
					fn.Name,
				)
			}
		}
	}
	return group, nil
}

// A PLIR operation ID has no IR equivalent. The checked source position,
// global caller name, direct target and parameter index must therefore have
// exactly one final call. This rejects cloned, removed, unflagged and
// retargeted calls before a source row can authorize a payload transfer.
func (c islandCallLifetimesV2) guardedConsumeSourceUseV2() error {
	matchedRows := map[int]int{}
	for _, fn := range c.functions {
		for _, call := range fn.Instrs {
			if call.Kind != ir.IRCall {
				continue
			}
			for index, row := range c.guardedConsumeSourcesV2 {
				if row.Caller != fn.Name || row.CallSource != frontend.FormatPos(call.Pos) ||
					row.CallTarget != call.Name {
					continue
				}
				matchedRows[index]++
				if !call.HasGuardedConsumeTransportV2 ||
					call.GuardedConsumeTransportV2.ParamIndex != row.ParamIndex {
					return fmt.Errorf(
						"allocation lowering validation: %s guarded source call flag or parameter changed",
						fn.Name,
					)
				}
			}
			if !call.HasGuardedConsumeTransportV2 {
				continue
			}
			matches := 0
			for _, row := range c.guardedConsumeSourcesV2 {
				if row.Caller == fn.Name && row.CallSource == frontend.FormatPos(call.Pos) &&
					row.CallTarget == call.Name &&
					row.ParamIndex == call.GuardedConsumeTransportV2.ParamIndex {
					matches++
				}
			}
			if matches != 1 {
				return fmt.Errorf(
					"allocation lowering validation: %s guarded source call has no unique checked row",
					fn.Name,
				)
			}
		}
	}
	for index, row := range c.guardedConsumeSourcesV2 {
		if matchedRows[index] != 1 {
			return fmt.Errorf(
				"allocation lowering validation: %s guarded source %q has %d final calls, want 1",
				row.Caller,
				row.OperationID,
				matchedRows[index],
			)
		}
	}
	return nil
}

func (group *guardedNestedParamGroupV2) initialStatesV2(base []string) []islandLifetimeState {
	if group == nil {
		return []islandLifetimeState{{locals: base, freed: map[string]bool{}}}
	}
	if group.chain != nil {
		return group.chain.initialStatesV2(base)
	}
	states := make([]islandLifetimeState, 0, 3)
	for _, ordinal := range []int32{-1, 0, 1} {
		locals := append([]string(nil), base...)
		for _, owner := range group.owners {
			if owner.OwnershipDomain == ir.IROwnershipDomainIsland {
				locals[owner.Local] = ""
			}
		}
		present := int32(1)
		if ordinal < 0 {
			present = 0
		}
		locals[group.optionalSlot] = islandI32ConstTag(present)
		if ordinal >= 0 {
			locals[group.enumSlot] = islandI32ConstTag(ordinal)
		}
		for _, owner := range group.owners {
			if ordinal == owner.Guards[1].ExpectedOrdinal &&
				owner.OwnershipDomain == ir.IROwnershipDomainIsland {
				locals[owner.Local] = guardedIslandParamTagV2(
					owner.Local, owner.ReleaseBinding.BindingID,
				)
			}
		}
		states = append(states, islandLifetimeState{locals: locals, freed: map[string]bool{}})
	}
	return states
}

func (group *guardedNestedParamGroupV2) terminalV2(
	fn ir.IRFunc, cur islandLifetimeState,
) error {
	if group == nil {
		return nil
	}
	if group.chain != nil {
		return group.chain.terminalV2(fn, cur)
	}
	present, known := islandI32ConstValue(cur.locals[group.optionalSlot])
	if !known || present != 0 && present != 1 {
		return fmt.Errorf("allocation lowering validation: %s guarded entry presence lost", fn.Name)
	}
	if present == 0 {
		return nil
	}
	ordinal, known := islandI32ConstValue(cur.locals[group.enumSlot])
	if !known || ordinal != 0 && ordinal != 1 {
		return fmt.Errorf("allocation lowering validation: %s guarded entry arm lost", fn.Name)
	}
	for _, owner := range group.owners {
		if owner.OwnershipDomain != ir.IROwnershipDomainIsland ||
			owner.Guards[1].ExpectedOrdinal != ordinal {
			continue
		}
		tag := guardedIslandParamTagV2(owner.Local, owner.ReleaseBinding.BindingID)
		if !cur.freed[tag] {
			return fmt.Errorf(
				"allocation lowering validation: %s active guarded entry was not released",
				fn.Name,
			)
		}
	}
	return nil
}

func (c islandCallLifetimesV2) guardedNestedParamCallTransportV2(
	caller, callee ir.IRFunc, call ir.IRInstr,
	group *guardedNestedParamGroupV2, activeOrdinal int32,
) string {
	if group == nil {
		return ""
	}
	witness := call.GuardedConsumeTransportV2
	rowMatches := 0
	var source allocplan.GuardedConsumeSourceV2
	for _, row := range c.guardedConsumeSourcesV2 {
		if row.Caller != caller.Name || row.CallSource != frontend.FormatPos(call.Pos) ||
			row.CallTarget != callee.Name || row.ParamIndex != group.paramIndex {
			continue
		}
		rowMatches++
		source = row
	}
	if !call.HasGuardedConsumeTransportV2 ||
		rowMatches != 1 || source.SourceRootName != witness.SourceRootName ||
		source.SourceRootType != witness.SourceRootType ||
		source.RootDescriptor != witness.RootDescriptor ||
		source.CalleeContractDigest != callee.ContractDigest ||
		witness.CallIndex < 0 || witness.CallIndex >= len(caller.Instrs) ||
		witness.ParamIndex != group.paramIndex ||
		witness.ArgRootSlot != group.rootLocal ||
		witness.RootSlots != group.optionalSlot-group.rootLocal+1 ||
		witness.RootDescriptor != group.rootDescriptor ||
		caller.Instrs[witness.CallIndex].Kind != ir.IRCall ||
		caller.Instrs[witness.CallIndex].Name != callee.Name ||
		caller.Instrs[witness.CallIndex].Pos != call.Pos ||
		caller.Instrs[witness.CallIndex].CallABIDigest != call.CallABIDigest ||
		!ir.VerifyGuardedConsumeTransportV2(caller, witness.CallIndex, witness) {
		return "guarded consume physical root transport mismatch"
	}
	heapCount := 0
	used := map[int]bool{}
	for _, owner := range group.owners {
		if owner.OwnershipDomain != ir.IROwnershipDomainHeap {
			continue
		}
		heapCount++
		matches := 0
		for _, token := range witness.Tokens {
			if token.Slot != owner.OwnerTokenLocal {
				continue
			}
			matches++
			if used[token.Slot] ||
				token.Zero != (activeOrdinal != owner.Guards[1].ExpectedOrdinal) {
				return "guarded consume heap token does not match active arm"
			}
			used[token.Slot] = true
			if token.Zero {
				continue
			}
			planned := false
			for _, release := range c.plans[caller.Name].Releases {
				if release.BindingID == token.BindingID &&
					release.Role == "consume" &&
					release.ActionSource == frontend.FormatPos(call.Pos) &&
					release.DescriptorAction.Kind == releasecontract.ReleaseActionAllocation {
					planned = true
				}
			}
			if !planned {
				return "guarded consume heap token lacks exact caller claim"
			}
		}
		if matches != 1 {
			return "guarded consume heap token lane missing"
		}
	}
	if len(witness.Tokens) != heapCount {
		return "guarded consume heap token lane count changed"
	}
	return ""
}

// A guarded entry payload is opaque to its callee until the exact terminal
// cleanup. Both branch tests precede that first payload load. The source
// checker currently refuses forwarding and inspection of this parameter.
func (c islandCallLifetimesV2) guardedNestedParamPhysicalReadsV2(
	fn ir.IRFunc, group *guardedNestedParamGroupV2,
) error {
	if group == nil {
		return nil
	}
	if group.chain != nil && !group.legacyViewGuardsV2() {
		_, hasSource := c.guardedViewSourcesV3[fn.Name]
		_, hasPhysical := c.guardedViewPhysicalV3[fn.Name]
		if hasSource || hasPhysical {
			return fmt.Errorf(
				"allocation lowering validation: %s general guarded view needs a separate proof", fn.Name,
			)
		}
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRIslandMakeSliceU8 || instr.Kind == ir.IRIslandMakeSliceU16 ||
				instr.Kind == ir.IRIslandMakeSliceI32 {
				return fmt.Errorf(
					"allocation lowering validation: %s general guarded view needs a separate proof", fn.Name,
				)
			}
		}
	}
	if len(fn.Instrs) == 0 {
		return fmt.Errorf("allocation lowering validation: %s guarded entry has no terminal IR", fn.Name)
	}
	var viewReads map[int]bool
	var err error
	if _, hasSource := c.guardedViewSourcesV3[fn.Name]; hasSource {
		viewReads, err = c.guardedViewPhysicalReadsV3(fn, group)
	} else if _, hasPhysical := c.guardedViewPhysicalV3[fn.Name]; hasPhysical {
		return fmt.Errorf("allocation lowering validation: %s has an unbound V3 physical row", fn.Name)
	} else {
		viewReads, err = c.guardedViewPhysicalReadsV2(fn, group)
	}
	if err != nil {
		return err
	}
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRLoadLocal {
			continue
		}
		if viewReads[index] {
			continue
		}
		var owners []ir.IROwnedParam
		for _, owner := range group.owners {
			end := owner.Local + 1
			if owner.OwnershipDomain == ir.IROwnershipDomainHeap {
				end++
			}
			if instr.Local >= owner.Local && instr.Local < end {
				owners = append(owners, owner)
			}
		}
		if len(owners) == 0 {
			continue
		}
		valid := false
		for _, owner := range owners {
			if instr.Local == owner.Local &&
				c.guardedNestedParamTerminalLoadV2(fn, index, group, owner) {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf(
				"allocation lowering validation: %s guarded entry payload read at %d precedes its checked "+
					"cleanup",
				fn.Name,
				index,
			)
		}
	}
	return nil
}

func (c islandCallLifetimesV2) guardedNestedParamTerminalLoadV2(
	fn ir.IRFunc, index int, group *guardedNestedParamGroupV2,
	owner ir.IROwnedParam,
) bool {
	if group != nil && group.chain != nil {
		return c.guardedConsumedChainTerminalLoadV2(fn, index, group.chain, owner)
	}
	if index < 6 || index+3 >= len(fn.Instrs) {
		return false
	}
	part := fn.Instrs[index-6 : index+4]
	if part[0].Kind != ir.IRLoadLocal || part[0].Local != group.optionalSlot ||
		part[1].Kind != ir.IRJmpIfZero ||
		part[2].Kind != ir.IRLoadLocal || part[2].Local != group.enumSlot ||
		part[3].Kind != ir.IRConstI32 ||
		part[3].Imm != owner.Guards[1].ExpectedOrdinal ||
		part[4].Kind != ir.IRCmpEqI32 || part[5].Kind != ir.IRJmpIfZero ||
		part[6].Kind != ir.IRLoadLocal || part[6].Local != owner.Local ||
		part[7].Kind != ir.IRDropOwned ||
		part[7].ReleasePlan.BindingID != owner.ReleaseBinding.BindingID ||
		part[8].ReleasePlan != part[7].ReleasePlan ||
		part[9].Kind != ir.IRLabel ||
		part[1].Label != part[9].Label || part[5].Label != part[9].Label {
		return false
	}
	for at, other := range fn.Instrs {
		if other.Kind == ir.IRLabel && other.Label == part[9].Label && at != index+3 {
			return false
		}
	}
	if part[7].ReleasePlan.Role != "drop" ||
		!c.exactReleaseRef(fn.Name, part[7].ReleasePlan) {
		return false
	}
	if owner.OwnershipDomain == ir.IROwnershipDomainIsland {
		return part[8].Kind == ir.IRIslandFree &&
			part[7].ReleasePlan.DescriptorAction == string(releasecontract.ReleaseActionIsland) &&
			!part[7].HasOwnerToken && !part[8].HasOwnerToken
	}
	return part[8].Kind == ir.IRReleaseAllocation &&
		part[7].ReleasePlan.DescriptorAction == string(releasecontract.ReleaseActionAllocation) &&
		part[7].HasOwnerToken && part[8].HasOwnerToken &&
		part[7].OwnerTokenLocal == owner.OwnerTokenLocal &&
		part[8].OwnerTokenLocal == owner.OwnerTokenLocal
}
