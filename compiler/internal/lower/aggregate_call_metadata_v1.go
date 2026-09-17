package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

// Keep the expected native loads separate from the emitted IR. The final
// release verifier must check their order and their exact source locals.
type canonicalCallMetadataV1 struct {
	name                 string
	argSlots             int
	retSlots             int
	sret                 bool
	inputs               []ir.IRInstr
	valueInputs          []ir.IRInstr
	claimBindingIDs      []string
	priorClaimIDs        []string
	priorLifecycleGroups []string
	consumeRefs          []ir.IRReleasePlanRefV1
}

func (l *lowerer) emitCanonicalCompositeCallMetadataV1(
	call *frontend.CallExpr, abi *linuxX64OwnerTokenLoweringABI,
) (bool, error) {
	f := l.canonicalRelease
	if f == nil {
		return false, nil
	}
	plans := f.consumeBySource[releaseSource(call.At)]
	composite := false
	for _, plan := range plans {
		composite = composite || f.bindings[plan.BindingID].composite
	}
	if !composite {
		return false, nil
	}
	fail := func(reason string) (bool, error) {
		return true, fmt.Errorf("lower: composite call %q metadata: %s", call.Name, reason)
	}
	sig, known := l.funcs[call.Name]
	if !known {
		return fail("missing checked callee signature")
	}
	expected := map[callabi.OwnerTokenLaneV1]canonicalMetadataInputV1{}
	metadata := canonicalCallMetadataV1{
		name: call.Name, argSlots: physicalParamSlots(0, abi),
		retSlots: physicalResultSlots(0, abi),
		sret:     abi.implicitSRetSlotsV2() != 0,
	}
	claims := map[string][]ir.IRInstr{}
	params := map[int]bool{}
	for _, plan := range plans {
		binding := f.bindings[plan.BindingID]
		if !binding.composite {
			if !f.mixedInoutConsumesBindingV1(call, plan.BindingID) {
				return fail("scalar consume lacks mixed inout proof")
			}
			metadata.consumeRefs = append(metadata.consumeRefs, releasePlanIRRef(plan))
			continue
		}
		param := -1
		for index, arg := range call.Args {
			name, named := arg.(*frontend.IdentExpr)
			if !named || name.Name != binding.localName {
				continue
			}
			if param != -1 {
				return fail("duplicate aggregate argument")
			}
			param = index
		}
		if param < 0 || params[param] || param >= len(sig.ParamOwnership) ||
			(sig.ParamOwnership[param] != "consume" && sig.ParamOwnership[param] != "inout") ||
			param >= len(sig.ParamTypes) || sig.ParamTypes[param] != binding.binding.TypeName ||
			param >= len(sig.ParamReleaseDescriptors) || sig.ParamReleaseDescriptors[param] == nil ||
			sig.ParamReleaseDescriptors[param].DescriptorID != binding.binding.DescriptorID {
			return fail("argument does not match its ownership binding and descriptor")
		}
		params[param] = true
		site := callabi.OwnerTokenLaneSiteParamV1
		if sig.ParamOwnership[param] == "inout" {
			site = callabi.OwnerTokenLaneSiteInoutV1
		}
		for _, token := range binding.binding.Tokens {
			local, ok := f.tokenLocals[token.TokenValueID]
			lane := callabi.OwnerTokenLaneV1{
				Site: site, ParamIndex: param,
				Kind: callabi.OwnerTokenLaneAuthorityV1, LeafPath: token.LeafPath,
			}
			if _, duplicate := expected[lane]; !ok || local < 0 || duplicate {
				return fail("missing or duplicate leaf authority local")
			}
			expected[lane] = canonicalMetadataInputV1{local: local}
		}
		states, err := canonicalDropStateWordsV1(binding.binding.DropFlags)
		if err != nil {
			return fail(err.Error())
		}
		for word, state := range states {
			input := canonicalMetadataInputV1{constant: true, value: state.constant}
			if state.source != "" {
				local, ok := f.dropStateLocals[state.source]
				if !ok || local < 0 {
					return fail("missing drop-state local")
				}
				input = canonicalMetadataInputV1{local: local}
			}
			expected[callabi.OwnerTokenLaneV1{
				Site: site, ParamIndex: param,
				Kind: callabi.OwnerTokenLaneDropStateV1, StateWord: uint32(word),
			}] = input
		}
		if _, duplicate := f.callMetadataV1[plan.ID]; duplicate {
			return fail("consume metadata already emitted")
		}
		metadata.consumeRefs = append(metadata.consumeRefs, releasePlanIRRef(plan))
		if !binding.entry {
			claim := f.aggregateClaimsV1[binding.binding.ID]
			if group := f.compositeLifecycleBirthV1(binding.binding.ID); group != "" {
				metadata.priorLifecycleGroups = append(metadata.priorLifecycleGroups, group)
			} else if claim != nil && claim.restore != nil && len(claim.inputs) != 0 {
				metadata.priorClaimIDs = append(metadata.priorClaimIDs, binding.binding.ID)
			} else {
				claimInputs, err := f.aggregateClaimInputsV1(binding.binding.ID, call.At)
				if err != nil {
					return fail(err.Error())
				}
				metadata.claimBindingIDs = append(metadata.claimBindingIDs, binding.binding.ID)
				claims[binding.binding.ID] = claimInputs
			}
		}
	}
	if err := f.addInactiveInoutMetadataV1(call, abi, params, expected); err != nil {
		return fail(err.Error())
	}
	if len(expected) == 0 || len(expected) != len(abi.paramTokenSlots()) {
		return fail("physical lane coverage differs")
	}
	if abi.hasInheritedMemoryBinding() {
		values, err := l.sealInheritedAggregateCallValuesV3(call, abi)
		if err != nil {
			return fail(err.Error())
		}
		metadata.valueInputs = values
	}
	inputs := make([]canonicalMetadataInputV1, 0, len(expected))
	for _, slot := range abi.paramTokenSlots() {
		input, ok := expected[slot.Lane]
		if !ok {
			return fail("missing, duplicate or unexpected physical lane")
		}
		inputs = append(inputs, input)
		delete(expected, slot.Lane)
	}
	if f.callMetadataV1 == nil {
		f.callMetadataV1 = map[string]canonicalCallMetadataV1{}
	}
	for _, input := range inputs {
		metadata.inputs = append(metadata.inputs, l.canonicalMetadataInputIRV1(input, call.At)...)
	}
	for _, plan := range plans {
		f.callMetadataV1[plan.ID] = metadata
	}
	for _, bindingID := range metadata.claimBindingIDs {
		f.aggregateClaimsV1[bindingID].inputs = claims[bindingID]
		for _, instr := range claims[bindingID] {
			l.emit(instr)
		}
	}
	for _, instr := range metadata.inputs {
		l.emit(instr)
	}
	return true, nil
}

func (f *canonicalReleaseFunction) validCompositeCallMetadataV1(
	fn ir.IRFunc, index int, planID string,
) bool {
	metadata, ok := f.callMetadataV1[planID]
	if !ok || index < len(metadata.inputs) || len(metadata.inputs) == 0 {
		return false
	}
	call := fn.Instrs[index]
	if call.Name != metadata.name || call.ArgSlots != metadata.argSlots ||
		call.RetSlots != metadata.retSlots || call.UsesCanonicalSRetV2 != metadata.sret {
		return false
	}
	refs := call.ReleaseConsumePlans
	if call.ReleaseConsumePlan != (ir.IRReleasePlanRefV1{}) {
		if len(refs) != 0 {
			return false
		}
		refs = []ir.IRReleasePlanRefV1{call.ReleaseConsumePlan}
	}
	if !reflect.DeepEqual(refs, metadata.consumeRefs) {
		return false
	}
	end := index - len(metadata.inputs) - 1
	for i := len(metadata.claimBindingIDs) - 1; i >= 0; i-- {
		bindingID := metadata.claimBindingIDs[i]
		if !f.aggregateClaimMatchesAtV1(fn, end, bindingID) {
			return false
		}
		end -= len(f.aggregateClaimsV1[bindingID].inputs)
	}
	if len(metadata.valueInputs) != 0 {
		start := end + 1 - len(metadata.valueInputs)
		if !fn.UsesInheritedMemoryBindingV3 || start < 0 ||
			!reflect.DeepEqual(fn.Instrs[start:end+1], metadata.valueInputs) {
			return false
		}
	}
	for _, priorClaimID := range metadata.priorClaimIDs {
		matches := 0
		for end := 0; end < index-len(metadata.inputs); end++ {
			if f.aggregateClaimMatchesAtV1(fn, end, priorClaimID) {
				matches++
			}
		}
		if matches != 1 {
			return false
		}
	}
	for _, name := range metadata.priorLifecycleGroups {
		group := f.aggregateOverwriteGroupsV1[name]
		matches := 0
		for start := 0; len(group) != 0 && start+len(group) <= index-len(metadata.inputs); start++ {
			if reflect.DeepEqual(fn.Instrs[start:start+len(group)], group) {
				matches++
			}
		}
		if matches != 1 {
			return false
		}
	}
	for offset, expected := range metadata.inputs {
		instr := fn.Instrs[index-len(metadata.inputs)+offset]
		if !reflect.DeepEqual(instr, expected) {
			return false
		}
	}
	return true
}
