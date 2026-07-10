package plir

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/releasecontract"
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
			DropFlags: releaseAlwaysSetDropFlags(
				b.releasePool,
				ref.DescriptorID,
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
		if err := b.registerReleaseBinding(finalized, param.Name); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) registerReleaseBinding(
	binding releasecontract.ReleaseBindingV1,
	aliases ...string,
) error {
	for _, existing := range b.releaseBindings {
		if existing.ID == binding.ID {
			return fmt.Errorf("plir: duplicate release binding %q", binding.ID)
		}
	}
	b.releaseBindings = append(b.releaseBindings, binding)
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

func (b *builder) releaseUseForValue(
	value string,
	role ReleaseUseRole,
) (ReleaseUseV1, bool) {
	if b == nil || value == "" {
		return ReleaseUseV1{}, false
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
		return ReleaseUseV1{}, false
	}
	for _, binding := range b.releaseBindings {
		if binding.ID != bindingID {
			continue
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
	return ReleaseUseV1{}, false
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
