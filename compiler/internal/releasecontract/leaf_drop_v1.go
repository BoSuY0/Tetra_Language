package releasecontract

import "fmt"

// ValidateLeafDropV1 proves a named struct allocation leaf and its dedicated
// initialized flag. The caller must also prove the source action and lifecycle.
func ValidateLeafDropV1(
	binding ReleaseBindingV1, path string, descriptors map[string]ReleaseDescriptorV1,
) error {
	if path == "" {
		return fmt.Errorf("partial drop requires a nonempty leaf path")
	}
	active := map[string]bool{}
	found := false
	var walk func(string, string, []ReleaseGuardV1) error
	walk = func(id, prefix string, guards []ReleaseGuardV1) error {
		descriptor, ok := descriptors[id]
		if !ok || active[id] {
			return fmt.Errorf("partial drop has missing or cyclic descriptor %q", id)
		}
		active[id] = true
		defer delete(active, id)
		if prefix == path {
			if descriptor.Action.Kind != ReleaseActionAllocation ||
				descriptor.Layout.Kind != ReleaseLayoutAllocation || !descriptor.EarlyReleaseSafe {
				return fmt.Errorf("partial drop path %q is not an allocation leaf", path)
			}
			allGuards := append(append([]ReleaseGuardV1(nil), guards...), descriptor.Guards...)
			for _, guard := range allGuards {
				if guard.Kind != ReleaseGuardDropFlagSet {
					continue
				}
				for _, flag := range binding.DropFlags {
					if flag.ValuePath == path && flag.FlagID == guard.FlagID &&
						(flag.Mode == ReleaseDropFlagBitset || flag.Mode == ReleaseDropFlagAlwaysSet) {
						found = true
					}
				}
			}
			return nil
		}
		if descriptor.Layout.Kind != ReleaseLayoutStruct ||
			descriptor.Action.Kind != ReleaseActionChildren {
			return nil
		}
		for _, child := range descriptor.Children {
			if child.Repeat != nil || child.TypeParamIndex != nil {
				continue
			}
			if err := walk(child.DescriptorID,
				AppendReleasePathSegmentV1(prefix, child.Path), child.Guards); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(binding.DescriptorID, "", nil); err != nil {
		return err
	}
	if found {
		for _, token := range binding.Tokens {
			if token.LeafPath == path {
				return nil
			}
		}
	}
	return fmt.Errorf("partial drop path %q lacks exact leaf authority and initialized flag", path)
}
