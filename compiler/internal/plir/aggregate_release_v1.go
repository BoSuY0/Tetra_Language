package plir

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// Each row preserves the exact source token for one destination cleanup leaf.
type ReleaseAggregateTransferV1 struct {
	TargetLeafPath     string `json:"target_leaf_path"`
	SourceBindingID    string `json:"source_binding_id"`
	SourceTokenValueID string `json:"source_token_value_id"`
	SourceOrigin       string `json:"source_origin,omitempty"`
	SourceLeafPath     string `json:"source_leaf_path,omitempty"`
}

type aggregateReleaseCandidateV1 struct {
	typeName string
	origin   string
	leaves   map[string]ReleaseBindingV1
	origins  map[string]ReleaseAggregateTransferV1
	views    []AggregateViewFieldV1
}

func inlineAllocationTargetV1(target, field string, call *frontend.CallExpr) string {
	return fmt.Sprintf("%s.%s$inline%d_%d", target, field, call.At.Line, call.At.Col)
}

func (b *builder) recordStructReleaseOriginV1(target string, opIndex int) {
	candidate, exists := b.aggregateReleaseCandidates[target]
	if !exists || opIndex < 0 || opIndex >= len(b.ops) {
		return
	}
	candidate.origin = b.ops[opIndex].ID
	b.aggregateReleaseCandidates[target] = candidate
	b.ops[opIndex].AggregateViews = append([]AggregateViewFieldV1(nil), candidate.views...)
	paths := make([]string, 0, len(candidate.leaves))
	for path := range candidate.leaves {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		source := candidate.leaves[path]
		b.ops[opIndex].AggregateConstructor = append(b.ops[opIndex].AggregateConstructor,
			ReleaseAggregateTransferV1{TargetLeafPath: path, SourceBindingID: source.ID,
				SourceTokenValueID: source.Tokens[0].TokenValueID,
				SourceOrigin:       candidate.origins[path].SourceOrigin,
				SourceLeafPath:     candidate.origins[path].SourceLeafPath})
	}
}

// Construction copies value headers. The ownership transfer happens only when
// a consuming boundary claims the aggregate. Capture binding identities now so
// a later rebind of a source name cannot supply a different allocation.
func (b *builder) rememberStructReleaseCandidateV1(target string, expr *frontend.StructLitExpr) {
	if target == "" || expr == nil {
		return
	}
	info := b.types[b.typeNameForValuePath(target)]
	if info == nil || info.Kind != semantics.TypeStruct {
		return
	}
	candidate := aggregateReleaseCandidateV1{
		typeName: info.Name, leaves: map[string]ReleaseBindingV1{},
		origins: map[string]ReleaseAggregateTransferV1{},
	}
	for inputIndex, field := range expr.Fields {
		path := exprPath(field.Value)
		if _, literal := field.Value.(*frontend.StructLitExpr); literal {
			// Its exact constructor origin is recorded after walking the child.
			continue
		}
		fieldPath := releasecontract.EscapeReleasePathSegmentV1(field.Name)
		if source, ok := b.releaseBindingForValue(path); ok && len(source.Tokens) == 1 &&
			source.Tokens[0].LeafPath == "" {
			candidate.leaves[fieldPath] = source
		} else if value, ok := b.values[b.valueIDForName(path)]; ok &&
			(inactiveBorrowedSliceAtV1(value.ID, b.values, b.ops, len(b.ops), b.current,
				b.releaseBindings, map[string]bool{}) ||
				inactiveRegionSliceAtV1(value.ID, b.values, b.ops, len(b.ops), len(b.ops), b.current,
					b.releaseBindings, b.releasePool)) {
			candidate.views = append(candidate.views, AggregateViewFieldV1{
				LeafPath: fieldPath, ValueID: value.ID, InputIndex: inputIndex,
			})
		} else if nested, ok := b.aggregateReleaseCandidates[path]; ok {
			for leaf, source := range nested.leaves {
				candidate.leaves[fieldPath+"/"+leaf] = source
				candidate.origins[fieldPath+"/"+leaf] = ReleaseAggregateTransferV1{
					SourceOrigin: nested.origin, SourceLeafPath: leaf,
				}
			}
		}
	}
	if b.aggregateReleaseCandidates == nil {
		b.aggregateReleaseCandidates = map[string]aggregateReleaseCandidateV1{}
	}
	b.aggregateReleaseCandidates[target] = candidate
}

func (b *builder) finishInlineStructReleaseCandidateV1(
	target string, expr *frontend.StructLitExpr,
) {
	candidate, exists := b.aggregateReleaseCandidates[target]
	if !exists {
		return
	}
	for _, field := range expr.Fields {
		if call, ok := field.Value.(*frontend.CallExpr); ok && ownedAllocationReleaseBuiltin(call.Name) {
			// Inline producers acquire their binding only after the field is
			// walked. Preserve that exact generation, just as for named inputs.
			fieldTarget := inlineAllocationTargetV1(target, field.Name, call)
			if source, ok := b.releaseBindingForValue(fieldTarget); ok &&
				len(source.Tokens) == 1 && source.Tokens[0].LeafPath == "" {
				candidate.leaves[releasecontract.EscapeReleasePathSegmentV1(field.Name)] = source
			}
			continue
		}
		if _, literal := field.Value.(*frontend.StructLitExpr); !literal {
			continue
		}
		nested, exists := b.aggregateReleaseCandidates[target+"."+field.Name]
		if !exists {
			continue
		}
		prefix := releasecontract.EscapeReleasePathSegmentV1(field.Name) + "/"
		for leaf, source := range nested.leaves {
			candidate.leaves[prefix+leaf] = source
			candidate.origins[prefix+leaf] = ReleaseAggregateTransferV1{
				SourceOrigin: nested.origin, SourceLeafPath: leaf,
			}
		}
	}
	b.aggregateReleaseCandidates[target] = candidate
}

func (b *builder) materializeAggregateCallInputsV1(call *frontend.CallExpr, name string) {
	sig, ok := b.funcSigForReleaseCall(call, name)
	if !ok || b.releaseErr != nil {
		return
	}
	for index, arg := range call.Args {
		if index >= len(sig.ParamOwnership) ||
			(sig.ParamOwnership[index] != "consume" && sig.ParamOwnership[index] != "inout") ||
			index >= len(sig.ParamReleaseDescriptors) || sig.ParamReleaseDescriptors[index] == nil {
			continue
		}
		path := exprPath(arg)
		if _, live := b.releaseBindingForValue(path); live {
			continue
		}
		candidate, exists := b.aggregateReleaseCandidates[path]
		if !exists || candidate.typeName != sig.ParamTypes[index] {
			continue
		}
		if sig.ParamOwnership[index] == "inout" && b.inactiveInoutCandidateV1(candidate,
			sig.ParamReleaseDescriptors[index].DescriptorID) {
			continue
		}
		if err := b.materializeStructReleaseCandidateV1(
			path, candidate, sig.ParamReleaseDescriptors[index].DescriptorID, arg.Pos(),
		); err != nil {
			b.setReleaseError("%v", err)
			return
		}
	}
}

func (b *builder) materializeStructReleaseCandidateV1(
	target string, candidate aggregateReleaseCandidateV1, descriptorID string, pos frontend.Position,
) error {
	leaves := releaseAllocationLeafPaths(b.releasePool, descriptorID)
	if len(leaves) == 0 || len(leaves) != len(candidate.leaves) {
		return fmt.Errorf("plir: aggregate %q lacks exact allocation leaf bindings", target)
	}
	inputs := make([]string, 0, len(leaves))
	mappings := make([]ReleaseAggregateTransferV1, 0, len(leaves))
	seen := map[string]bool{}
	for _, leaf := range leaves {
		source, exists := candidate.leaves[leaf]
		live, available := b.releaseBindingForValue(source.ValueID)
		if !exists || !available || live.ID != source.ID || seen[source.ID] {
			return fmt.Errorf("plir: aggregate %q leaf %q has stale or duplicate ownership", target, leaf)
		}
		seen[source.ID] = true
		for _, flag := range source.DropFlags {
			if flag.Mode != releasecontract.ReleaseDropFlagAlwaysSet {
				return fmt.Errorf("plir: aggregate %q needs conditional source cleanup", target)
			}
		}
		inputs = append(inputs, source.ValueID)
		mappings = append(mappings, ReleaseAggregateTransferV1{
			TargetLeafPath: leaf, SourceBindingID: source.ID,
			SourceTokenValueID: source.Tokens[0].TokenValueID,
			SourceOrigin:       candidate.origins[leaf].SourceOrigin,
			SourceLeafPath:     candidate.origins[leaf].SourceLeafPath,
		})
	}
	op := b.addOperation(Operation{
		Kind: OpAggregate, Source: sourceString(pos), Inputs: inputs,
		Outputs: []string{valueID(ValueLocal, target)}, AggregateTransfers: mappings,
		AggregateOrigin: candidate.origin,
		Note:            "claim aggregate allocation ownership before its first terminal action",
	})
	index := len(b.ops) - 1
	binding := ReleaseBindingV1{
		ID: fmt.Sprintf("binding:%s:%s:output:0", b.fn.Name, op.ID), FunctionID: b.fn.Name,
		ValueID: op.Outputs[0], BirthID: op.ID + ":output:0", TypeName: candidate.typeName,
		DescriptorID: descriptorID, DropFlags: releaseAlwaysSetDropFlags(b.releasePool, descriptorID),
	}
	if b.fn.LocalReleaseDescriptors[target] != nil {
		binding.DropFlags = releaseIncomingDropFlags(b.releasePool, descriptorID,
			"aggregate-state:"+op.ID)
	}
	for ordinal, leaf := range leaves {
		source := candidate.leaves[leaf]
		token := source.Tokens[0]
		token.LeafPath, token.TokenOrdinal = leaf, uint32(ordinal)
		token.TokenValueID = fmt.Sprintf("owner-token:%s:%d", op.ID, ordinal)
		binding.Tokens = append(binding.Tokens, token)
		use, ok := b.terminalReleaseUseForValue(source.ValueID, ReleaseUseTransfer, source.DescriptorID)
		if !ok {
			return fmt.Errorf("plir: aggregate %q source binding disappeared", target)
		}
		b.ops[index].ReleaseUses = append(b.ops[index].ReleaseUses, use)
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err != nil {
		return err
	}
	if err := b.addCallResultReleaseValues(finalized, target, op); err != nil {
		return err
	}
	if err := b.addLocalAggregateStateValuesV1(finalized, op); err != nil {
		return err
	}
	if err := b.registerReleaseBinding(finalized, target); err != nil {
		return err
	}
	b.appendReleaseBirth(target, finalized.ID)
	b.ops[index].ReleaseUses = append(b.ops[index].ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: finalized.ID, DescriptorID: descriptorID,
		GuardIDs: releaseDescriptorGuardIDs(b.releasePool, descriptorID),
	})
	delete(b.aggregateReleaseCandidates, target)
	return nil
}
