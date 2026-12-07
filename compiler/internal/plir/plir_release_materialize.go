package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) initializeParamReleaseBindings() error {
	if b == nil {
		return fmt.Errorf("plir: nil builder for release bindings")
	}
	for _, binding := range b.fn.ReleaseBindings {
		if err := releasecontract.ValidateReleaseBindingV1(
			binding,
			b.releasePool,
		); err != nil {
			return fmt.Errorf("plir: checked release binding: %w", err)
		}
		if err := b.registerReleaseBinding(binding, binding.ValueID); err != nil {
			return err
		}
	}
	sig, ok := b.funcs[b.fn.Name]
	if !ok || len(sig.ParamReleaseDescriptors) == 0 {
		return nil
	}
	if len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
		return fmt.Errorf(
			"plir: function %s release parameter count %d, want %d",
			b.fn.Name,
			len(sig.ParamReleaseDescriptors),
			len(sig.ParamTypes),
		)
	}
	for index, ref := range sig.ParamReleaseDescriptors {
		if ref == nil {
			continue
		}
		ownership := semanticStringAtV1(sig.ParamOwnership, index)
		ownedInout := b.fn.CanonicalAggregateReleaseV1 &&
			semantics.InoutOwnedReleaseWritebackV1(sig, index)
		if ownership == "" || ownership == "owned" || ownership == "inout" && !ownedInout {
			// By-value constructor arguments keep the caller's claim. Their
			// token is transported, but only consume parameters own cleanup.
			continue
		}
		if ref.Kind != releasecontract.DescriptorRefConcrete {
			return fmt.Errorf(
				"plir: function %s parameter %d has unresolved release root %q",
				b.fn.Name,
				index,
				ref.Kind,
			)
		}
		if index >= len(b.fn.Decl.Params) {
			return fmt.Errorf(
				"plir: function %s release parameter %d has no declaration",
				b.fn.Name,
				index,
			)
		}
		param := b.fn.Decl.Params[index]
		claims := b.aggregateParamReleaseClaimsV1(param.Name, sig.ParamTypes[index], ref.DescriptorID)
		for _, claim := range claims {
			ownerPath, bindingType := claim.path, claim.typeName
			descriptorID := claim.descriptorID
			value := valueID(ValueParam, ownerPath)
			if ownerPath != param.Name {
				b.addConsumedAggregateFieldParamValue(ownerPath, bindingType)
			}
			binding := releasecontract.ReleaseBindingV1{
				ID:           fmt.Sprintf("binding:%s:param:%d", b.fn.Name, index) + claim.suffix,
				FunctionID:   b.fn.Name,
				ValueID:      value,
				BirthID:      "entry:param:" + ownerPath,
				TypeName:     bindingType,
				DescriptorID: descriptorID,
				Tokens: releaseInheritedTokenBindings(
					b.releasePool,
					descriptorID,
					fmt.Sprintf("owner-token:param:%d", index)+claim.suffix,
				),
				DropFlags: releaseIncomingDropFlags(
					b.releasePool,
					descriptorID,
					fmt.Sprintf("drop-state:param:%d", index)+claim.suffix,
				),
			}
			finalized, err := releasecontract.FinalizeReleaseBindingV1(
				binding,
				b.releasePool,
			)
			if err != nil {
				return fmt.Errorf(
					"plir: function %s parameter %d release binding: %w",
					b.fn.Name,
					index,
					err,
				)
			}
			for _, token := range finalized.Tokens {
				if _, exists := b.values[token.TokenValueID]; exists {
					return fmt.Errorf(
						"plir: duplicate hidden owner token value %q",
						token.TokenValueID,
					)
				}
				b.addValue(Value{
					ID:     token.TokenValueID,
					Kind:   ValueOwnerToken,
					Type:   "u64",
					Region: "fn:" + b.fn.Name,
					Provenance: Provenance{
						Kind: ProvenanceParam,
						Root: "owner-token:" + ownerPath,
					},
					Lifetime: Lifetime{
						Birth: finalized.BirthID,
						Death: "return",
						Owner: finalized.ValueID,
					},
					Borrow: BorrowMove,
				})
			}
			if err := b.addParamReleaseDropStateValues(finalized, ownerPath); err != nil {
				return err
			}
			if err := b.registerReleaseBinding(finalized, ownerPath); err != nil {
				return err
			}
			b.appendReleaseBirth(ownerPath, finalized.ID)
		}
	}
	return nil
}

// addConsumedAggregateFieldParamValue declares the value a consumed
// aggregate parameter's owned field stands for.
//
// The parameter itself already has a value; the field inside it does not,
// because nothing in the callee names it. The release binding does, so it has
// to exist, and it is a parameter value like the aggregate it lives in: it
// arrived with the frame and no operation here produced it.
func (b *builder) addConsumedAggregateFieldParamValue(
	ownerPath string,
	fieldType string,
) {
	id := valueID(ValueParam, ownerPath)
	if _, exists := b.values[id]; exists {
		return
	}
	b.addValue(Value{
		ID:         id,
		Kind:       ValueParam,
		Type:       fieldType,
		Region:     "fn:" + b.fn.Name,
		Provenance: Provenance{Kind: ProvenanceParam, Root: ownerPath},
		Lifetime:   Lifetime{Birth: "entry:param:" + ownerPath, Death: "return"},
		Borrow:     BorrowMove,
	})
}

func (b *builder) addParamReleaseDropStateValues(
	binding releasecontract.ReleaseBindingV1,
	paramName string,
) error {
	seen := map[string]struct{}{}
	for _, flag := range binding.DropFlags {
		if flag.Mode != releasecontract.ReleaseDropFlagBitset {
			continue
		}
		if _, exists := seen[flag.StateValueID]; exists {
			continue
		}
		seen[flag.StateValueID] = struct{}{}
		if _, exists := b.values[flag.StateValueID]; exists {
			return fmt.Errorf(
				"plir: duplicate hidden drop-state value %q",
				flag.StateValueID,
			)
		}
		b.addValue(Value{
			ID:     flag.StateValueID,
			Kind:   ValueDropState,
			Type:   "u64",
			Region: "fn:" + b.fn.Name,
			Provenance: Provenance{
				Kind: ProvenanceParam,
				Root: "drop-state:" + paramName,
			},
			Lifetime: Lifetime{
				Birth: binding.BirthID,
				Death: "return",
				Owner: binding.ValueID,
			},
			Borrow: BorrowMove,
		})
	}
	return nil
}

func (b *builder) registerReleaseBinding(
	binding releasecontract.ReleaseBindingV1,
	aliases ...string,
) error {
	if b.releaseBindingByValue == nil {
		b.releaseBindingByValue = map[string]string{}
	}
	if b.releaseBindingByID == nil {
		b.releaseBindingByID = map[string]ReleaseBindingV1{}
	}
	if _, duplicate := b.releaseBindingByID[binding.ID]; duplicate {
		return fmt.Errorf("plir: duplicate release binding %q", binding.ID)
	}
	for _, existing := range b.releaseBindings {
		if existing.ID == binding.ID {
			return fmt.Errorf("plir: duplicate release binding %q", binding.ID)
		}
	}
	b.releaseBindings = append(b.releaseBindings, binding)
	b.releaseBindingByID[binding.ID] = binding
	keys := append([]string{binding.ValueID}, aliases...)
	for _, key := range keys {
		if key == "" {
			continue
		}
		if existing := b.releaseBindingByValue[key]; existing != "" &&
			existing != binding.ID {
			return fmt.Errorf(
				"plir: release value %q maps to %q and %q",
				key,
				existing,
				binding.ID,
			)
		}
		b.releaseBindingByValue[key] = binding.ID
	}
	return nil
}

func (b *builder) releaseBindingForValue(
	value string,
) (releasecontract.ReleaseBindingV1, bool) {
	if b == nil || value == "" {
		return releasecontract.ReleaseBindingV1{}, false
	}
	bindingID := b.releaseBindingByValue[value]
	if bindingID == "" {
		for _, candidate := range valueIDsForPath(value) {
			if bindingID = b.releaseBindingByValue[candidate]; bindingID != "" {
				break
			}
		}
	}
	if bindingID == "" {
		return releasecontract.ReleaseBindingV1{}, false
	}
	binding, ok := b.releaseBindingByID[bindingID]
	if ok {
		return binding, true
	}
	for _, candidate := range b.releaseBindings {
		if candidate.ID == bindingID {
			return candidate, true
		}
	}
	return releasecontract.ReleaseBindingV1{}, false
}

func (b *builder) releaseUseForValue(
	value string,
	role ReleaseUseRole,
) (ReleaseUseV1, bool) {
	if b == nil || value == "" {
		return ReleaseUseV1{}, false
	}
	binding, ok := b.releaseBindingForValue(value)
	if !ok {
		return ReleaseUseV1{}, false
	}
	return ReleaseUseV1{
		Role:         role,
		BindingID:    binding.ID,
		DescriptorID: binding.DescriptorID,
		GuardIDs: releaseDescriptorGuardIDs(
			b.releasePool,
			binding.DescriptorID,
		),
	}, true
}

func (b *builder) appendReleaseBirth(ownerPath string, bindingID string) {
	if b == nil || ownerPath == "" || bindingID == "" {
		return
	}
	if b.releaseBirthByOwner == nil {
		b.releaseBirthByOwner = map[string][]string{}
	}
	b.releaseBirthByOwner[ownerPath] = append(
		b.releaseBirthByOwner[ownerPath],
		bindingID,
	)
	binding, ok := b.releaseBindingByID[bindingID]
	if !ok || binding.DescriptorID == "" {
		return
	}
	if b.releaseExpectedByValue == nil {
		b.releaseExpectedByValue = map[string]string{}
	}
	for _, value := range append(
		[]string{ownerPath, binding.ValueID},
		valueIDsForPath(ownerPath)...,
	) {
		if value != "" {
			b.releaseExpectedByValue[value] = binding.DescriptorID
		}
	}
}

func (b *builder) requiredReleaseDescriptorForValue(value string) string {
	if b == nil || value == "" {
		return ""
	}
	for _, candidate := range append([]string{value}, valueIDsForPath(value)...) {
		if descriptorID := b.releaseExpectedByValue[candidate]; descriptorID != "" {
			return descriptorID
		}
	}
	return ""
}

func (b *builder) terminalReleaseUseForValue(
	value string,
	role ReleaseUseRole,
	expectedDescriptorID string,
) (ReleaseUseV1, bool) {
	binding, ok := b.releaseBindingForValue(value)
	if !ok {
		if expectedDescriptorID != "" {
			b.setReleaseError(
				"plir: function %s owned release value %q has descriptor %q without a live binding",
				b.fn.Name,
				value,
				expectedDescriptorID,
			)
		}
		return ReleaseUseV1{}, false
	}
	leafDescriptorMatches := false
	if leafPath := b.releaseLeafByValue[value]; leafPath != "" {
		leafDescriptorMatches = b.releaseDescriptorLeafIDV1(
			binding.DescriptorID,
			leafPath,
		) == expectedDescriptorID
	}
	if expectedDescriptorID != "" && binding.DescriptorID != expectedDescriptorID &&
		!leafDescriptorMatches &&
		!b.optionalPayloadReturnDescriptorMatchV12(value, role, expectedDescriptorID) {
		b.setReleaseError(
			"plir: function %s release value %q descriptor %q, want %q",
			b.fn.Name,
			value,
			binding.DescriptorID,
			expectedDescriptorID,
		)
		return ReleaseUseV1{}, false
	}
	use, ok := b.releaseUseForValue(value, role)
	if !ok {
		return ReleaseUseV1{}, false
	}
	b.retireLiveReleaseBinding(binding.ID)
	return use, true
}

func (b *builder) releaseDescriptorLeafIDV1(rootID string, leafPath string) string {
	if b == nil || rootID == "" || leafPath == "" {
		return ""
	}
	descriptors := releaseDescriptorsInPool(b.releasePool)
	seen := map[string]bool{}
	var walk func(string, string) string
	walk = func(descriptorID string, base string) string {
		if descriptorID == "" || seen[descriptorID+"\x00"+base] {
			return ""
		}
		seen[descriptorID+"\x00"+base] = true
		descriptor, ok := descriptors[descriptorID]
		if !ok {
			return ""
		}
		for _, child := range descriptor.Children {
			path := releasecontract.AppendReleasePathSegmentV1(base, child.Path)
			if path == leafPath {
				return child.DescriptorID
			}
			if found := walk(child.DescriptorID, path); found != "" {
				return found
			}
		}
		return ""
	}
	return walk(rootID, "")
}

func (b *builder) retireLiveReleaseBinding(bindingID string) {
	if b == nil || bindingID == "" {
		return
	}
	for value, candidate := range b.releaseBindingByValue {
		if candidate == bindingID {
			delete(b.releaseBindingByValue, value)
			delete(b.releaseLeafByValue, value)
		}
	}
}

func (b *builder) setReleaseError(format string, args ...any) {
	if b != nil && b.releaseErr == nil {
		b.releaseErr = fmt.Errorf(format, args...)
	}
}

// Place a try's propagation cleanup on its exceptional CFG edge. A source
// action without exactly one error block cannot be used as dataflow proof.
func (b *builder) materializeTryErrorCleanupV1(actions []CleanupAction) error {
	for index := range actions {
		action := &actions[index]
		if !strings.HasPrefix(action.Source, "try_error@") {
			continue
		}
		source := strings.TrimPrefix(action.Source, "try_error@")
		blockID := ""
		for _, block := range b.blocks {
			if block.Kind != "try_error" || block.Source != source {
				continue
			}
			if blockID != "" {
				return fmt.Errorf("plir: %s ambiguous try error cleanup at %s", b.fn.Name, source)
			}
			blockID = block.ID
		}
		if blockID == "" {
			// Raw and legacy try calls retain their existing cleanup lane. A
			// canonical aggregate try is required to draw an error block; its
			// throwing call is rejected by release dataflow if it does not.
			continue
		}
		action.Block = blockID
		action.AfterOp = ""
	}
	return nil
}

func (b *builder) funcSigForReleaseCall(
	call *frontend.CallExpr,
	resolvedName string,
) (semantics.FuncSig, bool) {
	if b == nil || call == nil {
		return semantics.FuncSig{}, false
	}
	for _, name := range []string{resolvedName, call.Name} {
		if sig, ok := b.funcs[name]; ok {
			return sig, true
		}
	}
	name := call.Name
	alias, member, ok := strings.Cut(name, ".")
	if !ok || alias == "" || member == "" || b.fn.Imports == nil {
		return semantics.FuncSig{}, false
	}
	moduleName, ok := b.fn.Imports[alias]
	if !ok || moduleName == "" {
		return semantics.FuncSig{}, false
	}
	sig, ok := b.funcs[moduleName+"."+member]
	return sig, ok
}

func (b *builder) attachCallReleaseLifecycle(
	opIndex int,
	call *frontend.CallExpr,
	targetName string,
	resolvedName string,
) {
	if b == nil || b.releaseErr != nil || call == nil ||
		opIndex < 0 || opIndex >= len(b.ops) {
		return
	}
	sig, ok := b.funcSigForReleaseCall(call, resolvedName)
	if !ok {
		b.attachRuntimeCallbackTransferV12(opIndex, call)
		return
	}
	if len(sig.ParamReleaseDescriptors) != 0 &&
		len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
		b.setReleaseError(
			"plir: call %s release parameter count %d, want %d",
			resolvedName,
			len(sig.ParamReleaseDescriptors),
			len(sig.ParamTypes),
		)
		return
	}
	uses := make([]ReleaseUseV1, 0, len(call.Args)+1)
	for index, arg := range call.Args {
		if index >= len(sig.ParamOwnership) || sig.ParamOwnership[index] != "consume" ||
			index >= len(sig.ParamReleaseDescriptors) {
			continue
		}
		ref := sig.ParamReleaseDescriptors[index]
		if ref == nil {
			continue
		}
		if ref.Kind != releasecontract.DescriptorRefConcrete {
			b.setReleaseError(
				"plir: call %s parameter %d has unresolved release root %q",
				resolvedName,
				index,
				ref.Kind,
			)
			return
		}
		if b.consumeOwnedSumArgumentLeavesV3(opIndex, arg,
			semanticStringAtV1(sig.ParamTypes, index), ref.DescriptorID) {
			continue
		}
		claims := b.aggregateParamReleaseClaimsV1(
			exprPath(arg), semanticStringAtV1(sig.ParamTypes, index), ref.DescriptorID,
		)
		for _, claim := range claims {
			path := claim.path
			leafPath := b.releaseLeafByValue[path]
			if _, held := b.releaseBindingForValue(path); !held &&
				b.frameIsReleaseQuarantinedV1() {
				// A quarantined frame materializes no release lifecycle, so a
				// claim it cannot hand over is the quarantine speaking and not a
				// defect to report from here. Saying otherwise would replace
				// `unsupported: aggregate transfer` with an internal message
				// about a binding the frame was never going to have -- measured
				// on the shape where the aggregate is this frame's own owner
				// passed through a packer, which the checker refuses and PLIR
				// must not pre-empt.
				continue
			}
			if _, held := b.releaseBindingForValue(path); !held &&
				b.nestedConsumedParamInactiveFrameArgV2(call, arg,
					semanticStringAtV1(sig.ParamTypes, index), path, ref.DescriptorID, claim.descriptorID) {
				continue // An exact explicit-v2 mixed frame proves absence, never a live owner.
			}
			if _, held := b.releaseBindingForValue(path); !held &&
				b.nestedConsumedParamInactiveArgV2(call, arg,
					semanticStringAtV1(sig.ParamTypes, index), path) {
				continue
			}
			use, live := b.terminalReleaseUseForValue(
				path,
				ReleaseUseConsume,
				claim.descriptorID,
			)
			if !live {
				b.setReleaseError(
					"plir: call %s parameter %d consumes release value %q without a live binding",
					resolvedName,
					index,
					path,
				)
				return
			}
			b.carryConsumedAggregateFieldV1(
				opIndex, exprPath(arg), path, leafPath, use,
			)
			uses = append(uses, use)
		}
	}
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, uses...)
	if _, _, take := semantics.ManagedBackingTakeResult(sig, b.types); take {
		// Keep the logical result first. The backing is a separate writeback.
		defer b.attachInoutAggregateReleaseV1(opIndex, call, sig)
	} else {
		b.attachInoutAggregateReleaseV1(opIndex, call, sig)
	}
	if b.bindIslandAliasCallResultV10(call, targetName, sig) {
		return
	}
	ref := sig.ReturnReleaseDescriptor
	if sig.ReturnOwnership != "borrow" {
		info := b.types[sig.ReturnType]
		if b.fn.ExplicitMemoryRuntimeV2 {
			if _, managed := semantics.ManagedBackingField(sig.ReturnType, b.types); managed {
				local, found := b.fn.Locals[targetName]
				if _, proved := semantics.ManagedBackingConstructorField(sig, b.types); !proved ||
					!found || local.ActorField || local.TypeName != sig.ReturnType ||
					b.ops[opIndex].CallDispatch != CallDispatchDirect {
					b.setReleaseError("plir: call %s does not adopt an exact backing result",
						resolvedName)
					return
				}
			}
		}
		if b.fn.CanonicalAggregateReleaseV1 {
			if field, result := collectionFieldResultFieldV1(sig.ReturnType, b.types); result {
				op := &b.ops[opIndex]
				target := b.funcs[op.CallTarget]
				if ref != nil && targetName != "" && op.CallDispatch == CallDispatchDirect &&
					collectionFieldLocalSignatureV1(target) &&
					target.ReturnType == sig.ReturnType &&
					!b.frameIsReleaseQuarantinedV1() {
					contract, err := semantics.DeriveCollectionFieldResultContractV1(
						sig.ReturnType, b.types,
					)
					if err == nil && collectionFieldConcreteRefV1(
						ref, contract.ResultRelease.Root.DescriptorID,
					) && collectionFieldConcreteRefV1(
						target.ReturnReleaseDescriptor, contract.ResultRelease.Root.DescriptorID,
					) {
						b.adoptAggregateReleaseLeafV1(opIndex, targetName+"."+field.Name,
							aggregateReleaseLeafV1{
								path: field.Name, typeName: field.TypeName,
								descriptorID: contract.BackingDescriptorID,
							})
						return
					}
				}
				b.setReleaseError(
					"plir: call %s owned collection field result %s.%s lacks an element release contract",
					resolvedName, sig.ReturnType, field.Name,
				)
				return
			}
		}
		if targetName != "" && info != nil &&
			(info.Kind == semantics.TypeSlice || info.Kind == semantics.TypeArray) &&
			info.CollectionElement != nil && len(info.CollectionElement.OwnedLeaves) != 0 {
			if ref == nil {
				b.setReleaseError(
					"plir: call %s owned collection result lacks authenticated release descriptor",
					resolvedName,
				)
				return
			}
			if info.Kind == semantics.TypeSlice {
				expected, err := semantics.OwnedAllocationDescriptorIDV1(sig.ReturnType)
				if err != nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
					ref.TypeParamIndex != nil || ref.DescriptorID != expected {
					b.setReleaseError(
						"plir: call %s owned collection result has a noncanonical release descriptor",
						resolvedName,
					)
					return
				}
			}
		}
	}
	if ref == nil || targetName == "" {
		return
	}
	if ref.Kind != releasecontract.DescriptorRefConcrete {
		b.setReleaseError(
			"plir: call %s has unresolved return release root %q",
			resolvedName,
			ref.Kind,
		)
		return
	}
	if b.adoptClosureAggregateResultV10(opIndex, targetName, sig) {
		return
	}
	if b.adoptInstantiatedOwnedConstructorResultV12(
		opIndex, call, targetName, resolvedName, sig,
	) {
		return
	}
	if b.adoptAggregateReleaseLeavesV1(
		opIndex, call, targetName, sig.ReturnType, ref.DescriptorID,
	) {
		return
	}
	if b.adoptIndependentHeapSumResultV3(opIndex, call, targetName, sig) {
		return
	}
	if len(b.ops[opIndex].Outputs) != 1 || b.ops[opIndex].Outputs[0] == "" {
		b.setReleaseError("plir: call %s owned result has no exact output", resolvedName)
		return
	}
	output := b.ops[opIndex].Outputs[0]
	ownerPath := targetName
	bindingType := sig.ReturnType
	ordinal := 0
	if fieldName, fieldType, escapes := semantics.AggregateEscapeOwnedFieldV1(
		sig.ReturnType,
		b.types,
	); escapes {
		// The adopted field has to be the allocation itself. The owned field
		// of an aggregate may be a second aggregate that carries one deeper
		// still, and the plan has no name for what is inside it: the binding
		// would be anchored on a struct, the owner token would be minted for
		// a struct, and the release would have nothing to free. Measured on a
		// frame that forwards a producer call one struct deeper: with the
		// claim unmodelled the program builds, runs and then dies at exit
		// with "tetra: fatal memory MEMRT2011
		// lifecycle_freeze_transaction_violation", the teardown freeze
		// refusing a root whose live counters are not zero. Nothing in the
		// language reaches this today -- the aggregate transfer quarantine
		// holds the shape shut -- so this is the fail-closed answer waiting
		// for the proof that opens it.
		if !plirOwnedAllocationSliceType(fieldType) {
			b.setReleaseError(
				("plir: call %s hands back owned field %q of type %q, which " +
					"the release plan cannot anchor an allocation on"),
				resolvedName,
				fieldName,
				fieldType,
			)
			return
		}
		if !b.callAdoptsAggregateEscapeV1(call) {
			return
		}
		ownerPath = targetName + "." + fieldName
		bindingType = fieldType
		output = b.addAdoptedAggregateFieldValue(
			ownerPath,
			fieldType,
			b.ops[opIndex],
		)
		ordinal = len(b.ops[opIndex].Outputs)
		b.ops[opIndex].Outputs = append(b.ops[opIndex].Outputs, output)
	}
	birthID := fmt.Sprintf("%s:output:%d", b.ops[opIndex].ID, ordinal)
	tokens := releaseInheritedTokenBindings(
		b.releasePool,
		ref.DescriptorID,
		"owner-token:"+birthID,
	)
	if b.ops[opIndex].Kind == OpAllocIntent &&
		ownedAllocationReleaseBuiltin(resolvedName) {
		tokens = releaseAllocationIntentTokenBindings(
			b.releasePool,
			ref.DescriptorID,
			"owner-token:"+birthID,
			output,
		)
	}
	binding := releasecontract.ReleaseBindingV1{
		ID:           fmt.Sprintf("binding:%s:%s", b.fn.Name, birthID),
		FunctionID:   b.fn.Name,
		ValueID:      output,
		BirthID:      birthID,
		TypeName:     bindingType,
		DescriptorID: ref.DescriptorID,
		Tokens:       tokens,
		DropFlags:    releaseAlwaysSetDropFlags(b.releasePool, ref.DescriptorID),
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err != nil {
		b.setReleaseError("plir: call %s result release binding: %v", resolvedName, err)
		return
	}
	if err := b.addCallResultReleaseValues(finalized, ownerPath, b.ops[opIndex]); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	if err := b.registerReleaseBinding(finalized, ownerPath); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	b.appendReleaseBirth(ownerPath, finalized.ID)
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
		Role:         ReleaseUseProduce,
		BindingID:    finalized.ID,
		DescriptorID: finalized.DescriptorID,
		GuardIDs: releaseDescriptorGuardIDs(
			b.releasePool,
			finalized.DescriptorID,
		),
	})
}

// frameIsReleaseQuarantinedV1 reports whether the checker has already refused
// to give this frame a release lifecycle.
func (b *builder) frameIsReleaseQuarantinedV1() bool {
	if b == nil {
		return false
	}
	sig, ok := b.funcs[b.fn.Name]
	return ok && sig.ReleaseLifecycleUnsupported != ""
}

// carryConsumedAggregateFieldV1 makes the field the callee takes an input of
// the call that takes it.
//
// A bare owned allocation slice argument is already an input: it is the
// argument. An aggregate's owned field is not -- the argument is the struct,
// and the field is a name only the release plan knows. The verifier holds a
// `consume` use to naming a value the operation actually reads, so the field
// has to travel beside the aggregate here, in the same way the adopting call
// carries it beside the aggregate on the way out.
//
// Nothing downstream widens the call. A call is emitted from the argument
// list in the AST. The release plan and verifier read the extra inputs. A
// sum-payload consume also carries a unique view whose provenance identifies
// the exact descriptor leaf selected by this match arm.
func (b *builder) carryConsumedAggregateFieldV1(
	opIndex int,
	argPath string,
	claimPath string,
	leafPath string,
	use ReleaseUseV1,
) {
	if claimPath == "" {
		return
	}
	// The binding is read by its own ID rather than by the path, because
	// taking the terminal use above has already retired the path: the claim
	// is spent, and the only name left for it is the one the use carries.
	binding, ok := b.releaseBindingByID[use.BindingID]
	if !ok || binding.ValueID == "" {
		return
	}
	b.carryIndependentHeapSumClaimV3(opIndex, claimPath, use)
	if leafPath != "" {
		proofName := fmt.Sprintf("release_leaf@%s@%s", b.ops[opIndex].ID, leafPath)
		b.addValue(Value{
			ID:       valueID(ValueView, proofName),
			Kind:     ValueView,
			Type:     "release_leaf",
			Region:   "fn:" + b.fn.Name,
			Lifetime: Lifetime{Owner: binding.ValueID},
			Borrow:   BorrowImm,
			Escape:   EscapeNoEscape,
			Provenance: Provenance{
				Kind: ProvenanceStack,
				Root: binding.ValueID + "." + leafPath,
			},
		})
		b.ops[opIndex].Inputs = append(b.ops[opIndex].Inputs, proofName)
	}
	if claimPath == argPath && releaseOperationValueMatches(binding.ValueID, argPath) {
		return
	}
	for _, input := range b.ops[opIndex].Inputs {
		if releaseOperationValueMatches(binding.ValueID, input) {
			return
		}
	}
	b.ops[opIndex].Inputs = append(b.ops[opIndex].Inputs, binding.ValueID)
}

// consumedReleasePathV1 names the value a `consume` argument hands over.
//
// For an owned allocation slice the argument itself is the claim, and the path
// is the argument's own. For an aggregate the claim sits on one field inside
// it -- the frame that built it bound `box.bytes`, not `box` -- so the path
// the callee takes is that field's. The aggregate is by construction the
// one-owned-field shape, because that is the only shape the checker's consume
// sink proof admits and the only one a parameter release descriptor is seeded
// for.
//
// An argument with no path of its own -- a literal, a call result -- keeps the
// empty string and fails the live-binding check below, which is the honest
// answer: nothing in this frame holds the claim it would hand over.
func (b *builder) consumedReleasePathV1(path string, typeName string) string {
	claimPath, _ := b.consumedReleaseClaimV1(path, typeName)
	return claimPath
}

// consumedReleaseClaimV1 is the same question with the claim's type attached,
// for the callee half, which has to bind the field as well as name it.
func (b *builder) consumedReleaseClaimV1(
	path string,
	typeName string,
) (string, string) {
	if path == "" || typeName == "" || plirOwnedAllocationSliceType(typeName) {
		return path, typeName
	}
	fieldName, fieldType, single := semantics.AggregateEscapeOwnedFieldV1(
		typeName,
		b.types,
	)
	if !single {
		return path, typeName
	}
	return path + "." + fieldName, fieldType
}

// semanticStringAtV1 reads one entry out of a signature list that may be
// shorter than the argument list it is read beside.
func semanticStringAtV1(values []string, index int) string {
	if index < 0 || index >= len(values) {
		return ""
	}
	return values[index]
}

// callAdoptsAggregateEscapeV1 reports whether the frame may take the release
// claim an aggregate-returning call hands back.
//
// A call fed an allocation this frame still holds a binding for is a
// pass-through: the caller keeps the claim on the value it handed over, and
// the aggregate it gets back is an alias of it. Adopting a second claim there
// would plan two releases for one allocation. A call fed nothing of this
// frame's allocated whatever it returns, so the claim is new and this frame is
// the only one that can close it. It mirrors the authority rule in
// bindOwnedAllocationSliceProducerFieldsV1 exactly, so the checker and the
// plan agree on which frame owns the allocation.
func (b *builder) callAdoptsAggregateEscapeV1(call *frontend.CallExpr) bool {
	if b == nil || call == nil {
		return false
	}
	for _, arg := range call.Args {
		if b.exprHoldsLiveReleaseBindingV1(arg) {
			return false
		}
	}
	return true
}

func (b *builder) exprHoldsLiveReleaseBindingV1(expr frontend.Expr) bool {
	if expr == nil {
		return false
	}
	if path := exprPath(expr); path != "" {
		if _, live := b.releaseBindingForValue(path); live {
			return true
		}
	}
	switch value := expr.(type) {
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			if b.exprHoldsLiveReleaseBindingV1(arg) {
				return true
			}
		}
	case *frontend.BinaryExpr:
		return b.exprHoldsLiveReleaseBindingV1(value.Left) ||
			b.exprHoldsLiveReleaseBindingV1(value.Right)
	case *frontend.UnaryExpr:
		return b.exprHoldsLiveReleaseBindingV1(value.X)
	case *frontend.IndexExpr:
		return b.exprHoldsLiveReleaseBindingV1(value.Base) ||
			b.exprHoldsLiveReleaseBindingV1(value.Index)
	case *frontend.FieldAccessExpr:
		return b.exprHoldsLiveReleaseBindingV1(value.Base)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if b.exprHoldsLiveReleaseBindingV1(field.Value) {
				return true
			}
		}
	}
	return false
}

// addAdoptedAggregateFieldValue declares the value the adopted claim is
// anchored on: the owned field of the aggregate the call returned. The frame
// has no local of its own for it -- the allocation was born in the callee --
// so the field path is the only name the release plan can carry, and a value
// under that name has to exist before the binding can reference it.
func (b *builder) addAdoptedAggregateFieldValue(
	ownerPath string,
	fieldType string,
	op Operation,
) string {
	id := valueID(ValueLocal, ownerPath)
	if _, exists := b.values[id]; !exists {
		b.addValue(Value{
			ID:         id,
			Kind:       ValueLocal,
			Type:       fieldType,
			Source:     op.Source,
			Region:     "fn:" + b.fn.Name,
			Provenance: Provenance{Kind: ProvenanceStack, Root: id},
		})
	}
	return id
}

func (b *builder) attachLocalMoveReleaseLifecycle(
	opIndex int,
	sourcePath string,
	targetName string,
) {
	if b == nil || b.releaseErr != nil || sourcePath == "" || targetName == "" ||
		opIndex < 0 || opIndex >= len(b.ops) {
		return
	}
	if b.frameIsReleaseQuarantinedV1() {
		return
	}
	source, ok := b.releaseBindingForValue(sourcePath)
	if !ok {
		if b.typeNameForValuePath(sourcePath) != b.typeNameForValuePath(targetName) {
			info := b.types[b.typeNameForValuePath(targetName)]
			if info != nil && info.Kind == semantics.TypeOptional &&
				info.ElemType == b.typeNameForValuePath(sourcePath) {
				b.bindAggregatePathAliasesV1(targetName+".value", sourcePath)
			}
			return
		}
		leaves, supported := semantics.OwnedAllocationLeavesV1(
			b.typeNameForValuePath(sourcePath), b.types,
		)
		if b.fn.CanonicalAggregateReleaseV1 {
			leaves, supported = semantics.OwnedReleaseLeavesV2(b.typeNameForValuePath(sourcePath), b.types)
		}
		// A canonical enum or optional moves only the leaves of the case
		// its source still holds.
		sum := false
		if !supported && b.fn.CanonicalAggregateReleaseV1 {
			sumLeaves, sumSupported := semantics.OwnedReleaseSumLeavesV2(
				b.typeNameForValuePath(sourcePath), b.types,
			)
			for _, leaf := range sumLeaves {
				leaves = append(leaves, leaf.OwnedAllocationLeafV1)
			}
			supported, sum = sumSupported, sumSupported
		}
		if supported {
			for _, leaf := range leaves {
				if leaf.Path == "" {
					continue
				}
				target := targetName + "." + leaf.Path
				input := sourcePath + "." + leaf.Path
				binding, found := b.releaseBindingForValue(input)
				if sum && !found {
					continue
				}
				if found && !releaseOperationValueMatches(binding.ValueID, input) {
					b.bindAggregateReleaseAliasV1(target, input)
					continue
				}
				index := b.recordLocalAssignmentPath(target, input, frontend.Position{})
				if index >= 0 {
					b.ops[index].Source = b.ops[opIndex].Source
					b.attachLocalMoveReleaseLifecycle(index, input, target)
				}
			}
		}
		return
	}
	if b.fn.CanonicalAggregateReleaseV1 && source.TypeName == "island" &&
		b.typeNameForValuePath(targetName) == "island" {
		// Local aliases share the original release claim. Dropping or
		// consuming any alias invalidates all of them; copying the handle
		// does not create another owner or a new capability lifetime.
		b.bindAggregateReleaseAliasV1(targetName, sourcePath)
		return
	}
	if !releaseOperationValuesContain(source.ValueID, b.ops[opIndex].Inputs) {
		b.ops[opIndex].Inputs = append(b.ops[opIndex].Inputs, source.ValueID)
	}
	targetPath := targetName
	outputOrdinal := 0
	targetInfo := b.types[b.typeNameForValuePath(targetName)]
	if targetInfo != nil && targetInfo.Kind == semantics.TypeOptional &&
		targetInfo.ElemType == source.TypeName {
		targetPath += ".value"
		outputOrdinal = len(b.ops[opIndex].Outputs)
		output := b.addAdoptedAggregateFieldValue(
			targetPath,
			source.TypeName,
			b.ops[opIndex],
		)
		b.ops[opIndex].Outputs = append(b.ops[opIndex].Outputs, output)
	}
	transfer, ok := b.terminalReleaseUseForValue(
		sourcePath,
		ReleaseUseTransfer,
		source.DescriptorID,
	)
	if !ok {
		return
	}
	op := b.ops[opIndex]
	validOutput := len(op.Outputs) == 1 && op.Outputs[0] != ""
	if outputOrdinal != 0 {
		validOutput = len(op.Outputs) > outputOrdinal && op.Outputs[outputOrdinal] != ""
	}
	if !validOutput {
		b.setReleaseError(
			"plir: local ownership move %s -> %s has no exact output",
			sourcePath,
			targetName,
		)
		return
	}
	birthID := fmt.Sprintf("%s:output:%d", op.ID, outputOrdinal)
	binding := releasecontract.ReleaseBindingV1{
		ID:           fmt.Sprintf("binding:%s:%s", b.fn.Name, birthID),
		FunctionID:   b.fn.Name,
		ValueID:      valueID(ValueLocal, targetPath),
		BirthID:      birthID,
		TypeName:     source.TypeName,
		DescriptorID: source.DescriptorID,
		Tokens:       releaseMovedTokenBindings(source.Tokens, "owner-token:"+birthID),
		DropFlags:    append([]releasecontract.ReleaseDropFlagBindingV1(nil), source.DropFlags...),
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err != nil {
		b.setReleaseError("plir: local ownership move result: %v", err)
		return
	}
	if err := b.addCallResultReleaseValues(finalized, targetPath, op); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	if err := b.registerReleaseBinding(finalized, targetPath); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	b.appendReleaseBirth(targetPath, finalized.ID)
	b.ops[opIndex].ReleaseUses = append(
		b.ops[opIndex].ReleaseUses,
		transfer,
		ReleaseUseV1{
			Role:         ReleaseUseProduce,
			BindingID:    finalized.ID,
			DescriptorID: finalized.DescriptorID,
			GuardIDs: releaseDescriptorGuardIDs(
				b.releasePool,
				finalized.DescriptorID,
			),
		},
	)
}

func releaseMovedTokenBindings(
	tokens []releasecontract.ReleaseTokenBindingV1,
	tokenPrefix string,
) []releasecontract.ReleaseTokenBindingV1 {
	out := make([]releasecontract.ReleaseTokenBindingV1, len(tokens))
	for index, token := range tokens {
		out[index] = token
		out[index].TokenValueID = fmt.Sprintf("%s:%d", tokenPrefix, index)
	}
	return out
}

func (b *builder) releaseCallOperationIndex(start int, targetName string) int {
	if b == nil || start < 0 {
		return -1
	}
	targetIDs := map[string]struct{}{}
	if targetName != "" {
		targetIDs[targetName] = struct{}{}
		for _, value := range valueIDsForPath(targetName) {
			targetIDs[value] = struct{}{}
		}
	}
	for index := len(b.ops) - 1; index >= start; index-- {
		op := b.ops[index]
		if op.Kind != OpCall && op.Kind != OpActorSend && op.Kind != OpAllocIntent {
			continue
		}
		if len(targetIDs) == 0 {
			return index
		}
		for _, output := range op.Outputs {
			if _, ok := targetIDs[output]; ok {
				return index
			}
		}
	}
	return -1
}

func ownedAllocationReleaseBuiltin(name string) bool {
	if resolved, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool",
		"core.slice_copy_u8", "core.slice_copy_u16", "core.slice_copy_i32",
		"core.slice_copy_bool":
		return true
	case "core.string_copy":
		// A String copy owns its bytes only when the checker gave the call a
		// release descriptor, which it does on the canonical lane alone.
		return true
	default:
		return false
	}
}

func (b *builder) addCallResultReleaseValues(
	binding releasecontract.ReleaseBindingV1,
	targetName string,
	op Operation,
) error {
	value, ok := b.values[binding.ValueID]
	if !ok {
		return fmt.Errorf(
			"plir: call result release binding %q references missing value %q",
			binding.ID,
			binding.ValueID,
		)
	}
	value.Source = op.Source
	value.Lifetime = Lifetime{
		Birth: binding.BirthID,
		Death: "release",
		Owner: targetName,
	}
	if op.Kind == OpAllocIntent {
		value.Borrow = BorrowNone
	} else {
		value.Borrow = BorrowMove
	}
	b.values[binding.ValueID] = value
	for _, token := range binding.Tokens {
		if _, exists := b.values[token.TokenValueID]; exists {
			return fmt.Errorf(
				"plir: duplicate hidden owner token value %q",
				token.TokenValueID,
			)
		}
		b.addValue(Value{
			ID:     token.TokenValueID,
			Kind:   ValueOwnerToken,
			Type:   "u64",
			Source: op.Source,
			Region: "fn:" + b.fn.Name,
			Provenance: Provenance{
				Kind: ProvenanceUnknown,
				Root: "owner-token:" + targetName,
			},
			Lifetime: Lifetime{
				Birth: binding.BirthID,
				Death: "release",
				Owner: binding.ValueID,
			},
			Borrow: BorrowMove,
		})
	}
	return nil
}

func releaseInheritedTokenBindings(
	pool releasecontract.ReleaseDescriptorPoolV1,
	descriptorID string,
	tokenPrefix string,
) []releasecontract.ReleaseTokenBindingV1 {
	paths := releaseAllocationLeafPaths(pool, descriptorID)
	out := make([]releasecontract.ReleaseTokenBindingV1, len(paths))
	for index, path := range paths {
		out[index] = releasecontract.ReleaseTokenBindingV1{
			LeafPath:     path,
			TokenOrdinal: uint32(index),
			TokenValueID: fmt.Sprintf("%s:%d", tokenPrefix, index),
			Allocation: releasecontract.ReleaseAllocationRefV1{
				Kind: releasecontract.ReleaseAllocationInherited,
			},
		}
	}
	return out
}

func releaseAllocationIntentTokenBindings(
	pool releasecontract.ReleaseDescriptorPoolV1,
	descriptorID string,
	tokenPrefix string,
	allocationValueID string,
) []releasecontract.ReleaseTokenBindingV1 {
	paths := releaseAllocationLeafPaths(pool, descriptorID)
	out := make([]releasecontract.ReleaseTokenBindingV1, len(paths))
	for index, path := range paths {
		out[index] = releasecontract.ReleaseTokenBindingV1{
			LeafPath:     path,
			TokenOrdinal: uint32(index),
			TokenValueID: fmt.Sprintf("%s:%d", tokenPrefix, index),
			Allocation: releasecontract.ReleaseAllocationRefV1{
				Kind:              releasecontract.ReleaseAllocationIntent,
				AllocationValueID: allocationValueID,
			},
		}
	}
	return out
}

func releaseAllocationLeafPaths(
	pool releasecontract.ReleaseDescriptorPoolV1,
	descriptorID string,
) []string {
	byID := releaseDescriptorsInPool(pool)
	var out []string
	var walk func(string, string)
	walk = func(id string, base string) {
		descriptor := byID[id]
		if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation {
			out = append(out, base)
			return
		}
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil {
				continue
			}
			childBase := releasecontract.AppendReleasePathSegmentV1(
				base,
				child.Path,
			)
			if child.Repeat == nil {
				walk(child.DescriptorID, childBase)
				continue
			}
			for index := int(child.Repeat.Count) - 1; index >= 0; index-- {
				path := releasecontract.AppendReleasePathIndexV1(
					childBase,
					uint32(index),
				)
				walk(child.DescriptorID, path)
			}
		}
	}
	walk(descriptorID, "")
	return out
}

func releaseAlwaysSetDropFlags(
	pool releasecontract.ReleaseDescriptorPoolV1,
	descriptorID string,
) []releasecontract.ReleaseDropFlagBindingV1 {
	byID := releaseDescriptorsInPool(pool)
	var out []releasecontract.ReleaseDropFlagBindingV1
	var appendGuards func(string, []releasecontract.ReleaseGuardV1)
	appendGuards = func(path string, guards []releasecontract.ReleaseGuardV1) {
		for _, guard := range guards {
			if guard.Kind != releasecontract.ReleaseGuardDropFlagSet {
				continue
			}
			out = append(out, releasecontract.ReleaseDropFlagBindingV1{
				ValuePath: path,
				FlagID:    guard.FlagID,
				Mode:      releasecontract.ReleaseDropFlagAlwaysSet,
			})
		}
	}
	var walk func(string, string)
	walk = func(id string, base string) {
		descriptor := byID[id]
		appendGuards(base, descriptor.Guards)
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil {
				continue
			}
			childBase := releasecontract.AppendReleasePathSegmentV1(
				base,
				child.Path,
			)
			if child.Repeat == nil {
				appendGuards(childBase, child.Guards)
				walk(child.DescriptorID, childBase)
				continue
			}
			for index := int(child.Repeat.Count) - 1; index >= 0; index-- {
				path := releasecontract.AppendReleasePathIndexV1(
					childBase,
					uint32(index),
				)
				appendGuards(path, child.Guards)
				walk(child.DescriptorID, path)
			}
		}
	}
	walk(descriptorID, "")
	sort.Slice(out, func(i, j int) bool {
		if out[i].ValuePath != out[j].ValuePath {
			return out[i].ValuePath < out[j].ValuePath
		}
		return out[i].FlagID < out[j].FlagID
	})
	return out
}

func releaseIncomingDropFlags(
	pool releasecontract.ReleaseDescriptorPoolV1,
	descriptorID string,
	statePrefix string,
) []releasecontract.ReleaseDropFlagBindingV1 {
	flags := releaseAlwaysSetDropFlags(pool, descriptorID)
	for index := range flags {
		flags[index].Mode = releasecontract.ReleaseDropFlagBitset
		flags[index].StateValueID = fmt.Sprintf(
			"%s:%d",
			statePrefix,
			index/64,
		)
		flags[index].WordIndex = uint32(index / 64)
		flags[index].BitIndex = uint8(index % 64)
	}
	return flags
}

func releaseDescriptorGuardIDs(
	pool releasecontract.ReleaseDescriptorPoolV1,
	descriptorID string,
) []string {
	byID := releaseDescriptorsInPool(pool)
	seen := map[string]struct{}{}
	var walk func(string)
	walk = func(id string) {
		descriptor := byID[id]
		for _, guard := range descriptor.Guards {
			seen[guard.ID] = struct{}{}
		}
		for _, child := range descriptor.Children {
			for _, guard := range child.Guards {
				seen[guard.ID] = struct{}{}
			}
			if child.TypeParamIndex == nil {
				walk(child.DescriptorID)
			}
		}
	}
	walk(descriptorID)
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func releaseDescriptorsInPool(
	pool releasecontract.ReleaseDescriptorPoolV1,
) map[string]releasecontract.ReleaseDescriptorV1 {
	out := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(pool.Descriptors),
	)
	for _, descriptor := range pool.Descriptors {
		out[descriptor.ID] = descriptor
	}
	return out
}
