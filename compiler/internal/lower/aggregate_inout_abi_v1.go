package lower

import (
	"fmt"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func (f *canonicalReleaseFunction) compositeMetadataLocalsV1(
	bindings map[int]canonicalReleaseBinding,
) (map[callabi.OwnerTokenLaneV1]int, error) {
	result := map[callabi.OwnerTokenLaneV1]int{}
	for param, binding := range bindings {
		for _, token := range binding.binding.Tokens {
			local, ok := f.tokenLocals[token.TokenValueID]
			lane := callabi.OwnerTokenLaneV1{Site: callabi.OwnerTokenLaneSiteInoutV1,
				ParamIndex: param, Kind: callabi.OwnerTokenLaneAuthorityV1, LeafPath: token.LeafPath}
			if _, duplicate := result[lane]; !ok || local < 0 || duplicate {
				return nil, fmt.Errorf("lower: missing or duplicate outgoing inout authority")
			}
			result[lane] = local
		}
		words, err := canonicalDropStateWordsV1(binding.binding.DropFlags)
		if err != nil {
			return nil, err
		}
		for index, word := range words {
			local, ok := f.dropStateLocals[word.source]
			if word.source == "" || !ok || local < 0 {
				return nil, fmt.Errorf("lower: outgoing inout live-state local is missing")
			}
			lane := callabi.OwnerTokenLaneV1{Site: callabi.OwnerTokenLaneSiteInoutV1,
				ParamIndex: param, Kind: callabi.OwnerTokenLaneDropStateV1, StateWord: uint32(index)}
			result[lane] = local
		}
	}
	return result, nil
}

// Check all lanes before emitting any return or writeback instructions.
func canonicalInoutMetadataOrderV1(
	abi *linuxX64OwnerTokenLoweringABI, expected map[callabi.OwnerTokenLaneV1]int,
	dataSlots int,
) ([]callabi.LinuxX64ReturnSlotV2, error) {
	if abi == nil || abi.inoutValueSlots() != dataSlots {
		return nil, fmt.Errorf("lower: outgoing inout physical ABI is missing or has wrong data width")
	}
	if err := abi.validate(); err != nil {
		return nil, err
	}
	var slots []callabi.LinuxX64ReturnSlotV2
	seen := map[callabi.OwnerTokenLaneV1]bool{}
	for _, slot := range abi.resultSlots() {
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2, callabi.LinuxX64SlotInoutValueV2:
			continue
		case callabi.LinuxX64SlotInoutTokenV2:
			if slot.Token == nil {
				return nil, fmt.Errorf("lower: missing inout result metadata lane")
			}
			if _, ok := expected[*slot.Token]; !ok || seen[*slot.Token] {
				return nil, fmt.Errorf("lower: inout result metadata coverage differs")
			}
			seen[*slot.Token] = true
			slots = append(slots, slot)
		default:
			return nil, fmt.Errorf("lower: mixed owned result/inout metadata is not supported")
		}
	}
	if len(seen) == 0 || len(seen) != len(expected) {
		return nil, fmt.Errorf("lower: incomplete inout result metadata")
	}
	return slots, nil
}

func (l *lowerer) emitCanonicalInoutReturnV1(pos frontend.Position) (int, bool, error) {
	f := l.canonicalRelease
	if f == nil || len(f.transferBySource[releaseSource(pos)]) == 0 {
		return 0, false, nil
	}
	plans := f.transferBySource[releaseSource(pos)]
	bindings := map[int]canonicalReleaseBinding{}
	refs := map[int]ir.IRReleasePlanRefV1{}
	for _, plan := range plans {
		binding := f.bindings[plan.BindingID]
		found := false
		for _, local := range l.inoutReturnLocals {
			if local.Name != binding.localName {
				continue
			}
			if _, duplicate := bindings[local.ParamIndex]; duplicate || !binding.composite ||
				local.Base != binding.local || local.SlotCount != binding.slots {
				return 0, true, fmt.Errorf("lower: inout return binding does not match parameter storage")
			}
			bindings[local.ParamIndex], refs[local.ParamIndex] = binding, releasePlanIRRef(plan)
			found = true
		}
		if !found {
			return 0, true, fmt.Errorf("lower: return transfer is not a declared inout parameter")
		}
	}
	if len(bindings) != len(l.inoutReturnLocals) {
		return 0, true, fmt.Errorf("lower: inout return has incomplete parameter coverage")
	}
	metadata, err := f.compositeMetadataLocalsV1(bindings)
	if err != nil {
		return 0, true, err
	}
	slots, err := canonicalInoutMetadataOrderV1(l.physicalOwnerTokenABI, metadata,
		inoutReturnSlotCount(l.inoutReturnLocals))
	if err != nil {
		return 0, true, err
	}
	start := len(l.instrs)
	l.emitInoutReturnSlots(pos)
	emitted := map[int]bool{}
	for _, slot := range slots {
		lane := *slot.Token
		instr := ir.IRInstr{Kind: ir.IRLoadLocal, Local: metadata[lane], Pos: pos}
		if !emitted[lane.ParamIndex] {
			instr.ReleaseTransferPlan = refs[lane.ParamIndex]
			emitted[lane.ParamIndex] = true
		}
		l.emit(instr)
	}
	delete(f.transferBySource, releaseSource(pos))
	return start, true, nil
}

func (l *lowerer) captureCanonicalInoutResultV1(
	call *frontend.CallExpr, sig semantics.FuncSig, abi *linuxX64OwnerTokenLoweringABI,
) (bool, error) {
	f := l.canonicalRelease
	if f == nil {
		return false, nil
	}
	var plans []allocplan.ReleasePlanV1
	for _, plan := range f.produceBySource[releaseSource(call.At)] {
		if f.bindings[plan.BindingID].composite {
			plans = append(plans, plan)
		}
	}
	if len(plans) == 0 {
		return false, nil
	}
	bindings := map[int]canonicalReleaseBinding{}
	refs := map[int]ir.IRReleasePlanRefV1{}
	for _, plan := range plans {
		binding := f.bindings[plan.BindingID]
		found := false
		for index, arg := range call.Args {
			ident, named := arg.(*frontend.IdentExpr)
			if !named || ident.Name != binding.localName {
				continue
			}
			if _, duplicate := bindings[index]; duplicate || index >= len(sig.ParamOwnership) ||
				sig.ParamOwnership[index] != "inout" || index >= len(sig.ParamReleaseDescriptors) ||
				sig.ParamReleaseDescriptors[index] == nil ||
				sig.ParamReleaseDescriptors[index].DescriptorID != binding.binding.DescriptorID {
				return true, fmt.Errorf("lower: call inout produce does not match the checked parameter")
			}
			bindings[index], refs[index] = binding, releasePlanIRRef(plan)
			found = true
		}
		if !found {
			return true, fmt.Errorf("lower: call inout produce has no matching argument")
		}
	}
	var data []int
	var produceAt []ir.IRReleasePlanRefV1
	for index, owner := range sig.ParamOwnership {
		if owner != "inout" {
			continue
		}
		binding, exists := bindings[index]
		if !exists {
			return true, fmt.Errorf("lower: incomplete call inout produce coverage")
		}
		for offset := 0; offset < binding.slots; offset++ {
			data = append(data, binding.local+offset)
			ref := ir.IRReleasePlanRefV1{}
			if offset == 0 {
				ref = refs[index]
			}
			produceAt = append(produceAt, ref)
		}
	}
	metadata, err := f.compositeMetadataLocalsV1(bindings)
	if err != nil {
		return true, err
	}
	slots, err := canonicalInoutMetadataOrderV1(abi, metadata, len(data))
	if err != nil {
		return true, err
	}
	start := len(l.instrs) - 1
	if start < 0 || l.instrs[start].Kind != ir.IRCall || l.instrs[start].Name != call.Name {
		return true, fmt.Errorf("lower: inout capture does not immediately follow its call")
	}
	for index := len(slots) - 1; index >= 0; index-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: metadata[*slots[index].Token], Pos: call.At})
	}
	for index := len(data) - 1; index >= 0; index-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: data[index], Pos: call.At,
			ReleaseProducePlan: produceAt[index]})
	}
	for _, binding := range bindings {
		for _, token := range binding.binding.Tokens {
			path := binding.localName + "." + token.LeafPath
			l.islandSliceOwnerTokens[path] = f.tokenLocals[token.TokenValueID]
		}
		l.clearMovedOwnedLocalRange(binding.local, binding.slots)
	}
	delete(f.produceBySource, releaseSource(call.At))
	return true, l.recordCompositeLifecycleGroupV1("inout-call:"+releaseSource(call.At), start)
}
