package plir

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) attachInoutCallReleaseLifecycleV1(
	opIndex int, call *frontend.CallExpr, sig semantics.FuncSig,
) {
	if b.releaseErr != nil {
		return
	}
	for index, arg := range call.Args {
		if index >= len(sig.ParamOwnership) || sig.ParamOwnership[index] != "inout" ||
			index >= len(sig.ParamReleaseDescriptors) || sig.ParamReleaseDescriptors[index] == nil {
			continue
		}
		ref := sig.ParamReleaseDescriptors[index]
		path := exprPath(arg)
		_, live := b.releaseBindingForValue(path)
		var incoming ReleaseUseV1
		if live {
			incoming, live = b.terminalReleaseUseForValue(path, ReleaseUseConsume, ref.DescriptorID)
			if !live {
				return
			}
		}
		if !live {
			candidate, exists := b.aggregateReleaseCandidates[path]
			if !exists || !b.inactiveInoutCandidateV1(candidate, ref.DescriptorID) {
				b.setReleaseError("plir: inout argument %q lacks incoming allocation cleanup state", path)
				return
			}
			b.ops[opIndex].InactiveInout = append(b.ops[opIndex].InactiveInout,
				InactiveInoutArgumentV1{ParamIndex: index, ValueID: b.valueIDForName(path),
					DescriptorID: ref.DescriptorID, ConstructorID: candidate.origin})
			leaves := make([]string, 0, len(candidate.leaves))
			for leaf := range candidate.leaves {
				leaves = append(leaves, leaf)
			}
			sort.Strings(leaves)
			for _, leaf := range leaves {
				source := candidate.leaves[leaf]
				current, available := b.releaseBindingForValue(source.ValueID)
				if !available || current.ID != source.ID {
					b.setReleaseError("plir: mixed inout leaf %q has stale ownership", leaf)
					return
				}
				use, ok := b.terminalReleaseUseForValue(source.ValueID,
					ReleaseUseConsume, source.DescriptorID)
				if !ok {
					return
				}
				b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, use)
				b.ops[opIndex].Inputs = append(b.ops[opIndex].Inputs, source.ValueID)
			}
			delete(b.aggregateReleaseCandidates, path)
		}
		op := &b.ops[opIndex]
		ordinal := len(op.Outputs)
		output := b.valueIDForName(path)
		op.Outputs = append(op.Outputs, output)
		birth := fmt.Sprintf("%s:output:%d", op.ID, ordinal)
		tokens := releaseInheritedTokenBindings(b.releasePool, ref.DescriptorID, "owner-token:"+birth)
		binding := ReleaseBindingV1{
			ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
			ValueID: output, BirthID: birth, TypeName: sig.ParamTypes[index],
			DescriptorID: ref.DescriptorID,
			Tokens:       tokens,
			DropFlags:    releaseIncomingDropFlags(b.releasePool, ref.DescriptorID, "drop-state:"+birth),
		}
		finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
		if err != nil {
			b.setReleaseError("plir: inout writeback binding: %v", err)
			return
		}
		if err := b.addCallResultReleaseValues(finalized, path, *op); err != nil {
			b.setReleaseError("%v", err)
			return
		}
		if err := b.addLocalAggregateStateValuesV1(finalized, *op); err != nil {
			b.setReleaseError("%v", err)
			return
		}
		if err := b.registerReleaseBinding(finalized, path); err != nil {
			b.setReleaseError("%v", err)
			return
		}
		b.appendReleaseBirth(path, finalized.ID)
		if live {
			op.ReleaseUses = append(op.ReleaseUses, incoming)
		}
		op.ReleaseUses = append(op.ReleaseUses, ReleaseUseV1{
			Role: ReleaseUseProduce, BindingID: finalized.ID, DescriptorID: ref.DescriptorID,
			GuardIDs: releaseDescriptorGuardIDs(b.releasePool, ref.DescriptorID),
		})
	}
}

func (p *cleanupPlanBuilder) replaceInoutCallOwnersV1(
	call *frontend.CallExpr, sig semantics.FuncSig, state *cleanupPlanState,
) {
	for index, arg := range call.Args {
		if index >= len(sig.ParamOwnership) || sig.ParamOwnership[index] != "inout" ||
			index >= len(sig.ParamReleaseDescriptors) || sig.ParamReleaseDescriptors[index] == nil {
			continue
		}
		path, source := exprPath(arg), sourceString(call.At)
		_, target := p.builder.callDispatch(call.Name, cleanupResolvedCallName(call))
		for _, op := range p.builder.ops {
			if op.Kind != OpCall || op.Source != source || op.CallTarget != target {
				continue
			}
			for _, use := range op.ReleaseUses {
				binding := p.builder.releaseBindingByID[use.BindingID]
				if use.Role != ReleaseUseProduce || !releaseOperationValueMatches(binding.ValueID, path) {
					continue
				}
				p.markTransferred(path, state)
				p.clearTransferred(path, state)
				state.owners = append(state.owners, cleanupPlanItem{
					kind: cleanupKindOwnedValue, ownerPath: path, source: source,
					releaseBindingID: binding.ID, releaseDescriptorID: binding.DescriptorID,
					guardIDs: releaseDescriptorGuardIDs(p.builder.releasePool, binding.DescriptorID),
				})
				for ordinal, birth := range p.builder.releaseBirthByOwner[path] {
					if birth == binding.ID {
						p.releaseBirthIndex[path] = ordinal + 1
					}
				}
			}
		}
	}
}
