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
		value := valueID(ValueParam, param.Name)
		binding := releasecontract.ReleaseBindingV1{
			ID:           fmt.Sprintf("binding:%s:param:%d", b.fn.Name, index),
			FunctionID:   b.fn.Name,
			ValueID:      value,
			BirthID:      "entry:param:" + param.Name,
			TypeName:     sig.ParamTypes[index],
			DescriptorID: ref.DescriptorID,
			Tokens: releaseInheritedTokenBindings(
				b.releasePool,
				ref.DescriptorID,
				fmt.Sprintf("owner-token:param:%d", index),
			),
			DropFlags: releaseIncomingDropFlags(
				b.releasePool,
				ref.DescriptorID,
				fmt.Sprintf("drop-state:param:%d", index),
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
					Root: "owner-token:" + param.Name,
				},
				Lifetime: Lifetime{
					Birth: finalized.BirthID,
					Death: "return",
					Owner: finalized.ValueID,
				},
				Borrow: BorrowMove,
			})
		}
		if err := b.addParamReleaseDropStateValues(finalized, param.Name); err != nil {
			return err
		}
		if err := b.registerReleaseBinding(finalized, param.Name); err != nil {
			return err
		}
		b.appendReleaseBirth(param.Name, finalized.ID)
	}
	return nil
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
	if expectedDescriptorID != "" && binding.DescriptorID != expectedDescriptorID {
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

func (b *builder) retireLiveReleaseBinding(bindingID string) {
	if b == nil || bindingID == "" {
		return
	}
	for value, candidate := range b.releaseBindingByValue {
		if candidate == bindingID {
			delete(b.releaseBindingByValue, value)
		}
	}
}

func (b *builder) setReleaseError(format string, args ...any) {
	if b != nil && b.releaseErr == nil {
		b.releaseErr = fmt.Errorf(format, args...)
	}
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
		return
	}
	defer b.attachInoutCallReleaseLifecycleV1(opIndex, call, sig)
	defer b.attachRawOwnerCallV3(opIndex, call)
	defer b.attachRawBorrowCallV1(opIndex, call)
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
		path := exprPath(arg)
		use, live := b.terminalReleaseUseForValue(
			path,
			ReleaseUseConsume,
			ref.DescriptorID,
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
		uses = append(uses, use)
	}
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, uses...)
	ref := sig.ReturnReleaseDescriptor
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
	if len(b.ops[opIndex].Outputs) != 1 || b.ops[opIndex].Outputs[0] == "" {
		b.setReleaseError("plir: call %s owned result has no exact output", resolvedName)
		return
	}
	output := b.ops[opIndex].Outputs[0]
	tokens := releaseInheritedTokenBindings(
		b.releasePool,
		ref.DescriptorID,
		"owner-token:"+b.ops[opIndex].ID+":output:0",
	)
	if b.ops[opIndex].Kind == OpAllocIntent &&
		ownedAllocationReleaseBuiltin(resolvedName) {
		tokens = releaseAllocationIntentTokenBindings(
			b.releasePool,
			ref.DescriptorID,
			"owner-token:"+b.ops[opIndex].ID+":output:0",
			output,
		)
	}
	binding := releasecontract.ReleaseBindingV1{
		ID:           fmt.Sprintf("binding:%s:%s:output:0", b.fn.Name, b.ops[opIndex].ID),
		FunctionID:   b.fn.Name,
		ValueID:      output,
		BirthID:      b.ops[opIndex].ID + ":output:0",
		TypeName:     sig.ReturnType,
		DescriptorID: ref.DescriptorID,
		Tokens:       tokens,
		DropFlags:    releaseAlwaysSetDropFlags(b.releasePool, ref.DescriptorID),
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err != nil {
		b.setReleaseError("plir: call %s result release binding: %v", resolvedName, err)
		return
	}
	if err := b.addCallResultReleaseValues(finalized, targetName, b.ops[opIndex]); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	if err := b.registerReleaseBinding(finalized, targetName); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	b.appendReleaseBirth(targetName, finalized.ID)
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

func (b *builder) attachLocalMoveReleaseLifecycle(
	opIndex int,
	sourcePath string,
	targetName string,
) {
	if b == nil || b.releaseErr != nil || sourcePath == "" || targetName == "" ||
		opIndex < 0 || opIndex >= len(b.ops) {
		return
	}
	source, ok := b.releaseBindingForValue(sourcePath)
	if !ok {
		return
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
	if len(op.Outputs) != 1 || op.Outputs[0] == "" {
		b.setReleaseError(
			"plir: local ownership move %s -> %s has no exact output",
			sourcePath,
			targetName,
		)
		return
	}
	binding := releasecontract.ReleaseBindingV1{
		ID:           fmt.Sprintf("binding:%s:%s:output:0", b.fn.Name, op.ID),
		FunctionID:   b.fn.Name,
		ValueID:      b.valueIDForName(targetName),
		BirthID:      op.ID + ":output:0",
		TypeName:     source.TypeName,
		DescriptorID: source.DescriptorID,
		Tokens:       releaseMovedTokenBindings(source.Tokens, "owner-token:"+op.ID+":output:0"),
		DropFlags:    releaseMovedDropFlagsV1(source.DropFlags, "drop-state:"+op.ID+":output:0"),
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err != nil {
		b.setReleaseError("plir: local ownership move result: %v", err)
		return
	}
	if err := b.addCallResultReleaseValues(finalized, targetName, op); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	if err := b.addLocalAggregateStateValuesV1(finalized, op); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	if err := b.registerReleaseBinding(finalized, targetName); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	b.appendReleaseBirth(targetName, finalized.ID)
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
