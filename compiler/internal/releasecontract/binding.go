package releasecontract

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func CanonicalReleaseBindingV1(in ReleaseBindingV1) ReleaseBindingV1 {
	out := in
	out.Schema = strings.TrimSpace(in.Schema)
	out.ID = strings.TrimSpace(in.ID)
	out.Digest = strings.TrimSpace(in.Digest)
	out.FunctionID = strings.TrimSpace(in.FunctionID)
	out.ValueID = strings.TrimSpace(in.ValueID)
	out.BirthID = strings.TrimSpace(in.BirthID)
	out.TypeName = strings.TrimSpace(in.TypeName)
	out.DescriptorID = strings.TrimSpace(in.DescriptorID)
	out.Tokens = make([]ReleaseTokenBindingV1, len(in.Tokens))
	for i, token := range in.Tokens {
		out.Tokens[i] = token
		out.Tokens[i].LeafPath = strings.TrimSpace(token.LeafPath)
		out.Tokens[i].TokenValueID = strings.TrimSpace(token.TokenValueID)
		out.Tokens[i].Allocation.AllocationValueID = strings.TrimSpace(
			token.Allocation.AllocationValueID,
		)
	}
	sort.SliceStable(out.Tokens, func(i, j int) bool {
		if out.Tokens[i].TokenOrdinal != out.Tokens[j].TokenOrdinal {
			return out.Tokens[i].TokenOrdinal < out.Tokens[j].TokenOrdinal
		}
		return out.Tokens[i].LeafPath < out.Tokens[j].LeafPath
	})
	out.DropFlags = make([]ReleaseDropFlagBindingV1, len(in.DropFlags))
	for i, flag := range in.DropFlags {
		out.DropFlags[i] = flag
		out.DropFlags[i].ValuePath = strings.TrimSpace(flag.ValuePath)
		out.DropFlags[i].FlagID = strings.TrimSpace(flag.FlagID)
		out.DropFlags[i].StateValueID = strings.TrimSpace(flag.StateValueID)
	}
	sort.SliceStable(out.DropFlags, func(i, j int) bool {
		if out.DropFlags[i].ValuePath != out.DropFlags[j].ValuePath {
			return out.DropFlags[i].ValuePath < out.DropFlags[j].ValuePath
		}
		if out.DropFlags[i].FlagID != out.DropFlags[j].FlagID {
			return out.DropFlags[i].FlagID < out.DropFlags[j].FlagID
		}
		return out.DropFlags[i].Mode < out.DropFlags[j].Mode
	})
	return out
}

func FinalizeReleaseBindingV1(
	in ReleaseBindingV1,
	pool ReleaseDescriptorPoolV1,
) (ReleaseBindingV1, error) {
	if strings.TrimSpace(in.Schema) == "" {
		in.Schema = ReleaseBindingSchemaV1
	}
	out := CanonicalReleaseBindingV1(in)
	out.Digest = ""
	if err := validateReleaseBindingWithoutDigest(out, pool); err != nil {
		return ReleaseBindingV1{}, err
	}
	digest, err := releaseBindingDigestCanonical(out)
	if err != nil {
		return ReleaseBindingV1{}, err
	}
	out.Digest = digest
	return out, nil
}

func ReleaseBindingDigestV1(in ReleaseBindingV1) (string, error) {
	out := CanonicalReleaseBindingV1(in)
	out.Digest = ""
	if err := validateReleaseBindingScalarFields(out, false); err != nil {
		return "", err
	}
	if err := validateReleaseTokenFields(out.Tokens); err != nil {
		return "", err
	}
	if err := validateReleaseDropFlagFields(out.DropFlags); err != nil {
		return "", err
	}
	return releaseBindingDigestCanonical(out)
}

func ValidateReleaseBindingV1(
	in ReleaseBindingV1,
	pool ReleaseDescriptorPoolV1,
) error {
	out := CanonicalReleaseBindingV1(in)
	if err := validateDigest(out.Digest, ReleaseBindingDigestPrefix); err != nil {
		return fmt.Errorf("release binding: %w", err)
	}
	if err := validateReleaseBindingWithoutDigest(out, pool); err != nil {
		return err
	}
	want, err := releaseBindingDigestCanonical(out)
	if err != nil {
		return err
	}
	if out.Digest != want {
		return fmt.Errorf(
			"release binding %q digest mismatch: declared %q, computed %q",
			out.ID,
			out.Digest,
			want,
		)
	}
	return nil
}

func validateReleaseBindingWithoutDigest(
	binding ReleaseBindingV1,
	pool ReleaseDescriptorPoolV1,
) error {
	if err := validateReleaseBindingScalarFields(binding, true); err != nil {
		return err
	}
	if err := ValidateReleaseDescriptorPoolV1(pool); err != nil {
		return fmt.Errorf("release binding descriptor pool: %w", err)
	}
	byID := releaseDescriptorIndex(pool.Descriptors)
	if _, exists := byID[binding.DescriptorID]; !exists {
		return fmt.Errorf(
			"release binding %q references unknown descriptor %q",
			binding.ID,
			binding.DescriptorID,
		)
	}
	if path, index, ok := unresolvedTypeParamChild(
		binding.DescriptorID,
		byID,
	); ok {
		return fmt.Errorf(
			"release binding %q requires prior instantiation of type parameter %d at %q",
			binding.ID,
			index,
			path,
		)
	}
	if err := validateReleaseTokenFields(binding.Tokens); err != nil {
		return err
	}
	if err := validateReleaseDropFlagFields(binding.DropFlags); err != nil {
		return err
	}
	expectedTokens := releaseAllocationLeafPaths(binding.DescriptorID, byID)
	if duplicate, found := firstDuplicateReleasePath(expectedTokens); found {
		return fmt.Errorf(
			"release binding %q descriptor has duplicate canonical leaf path %q",
			binding.ID,
			duplicate,
		)
	}
	if len(binding.Tokens) != len(expectedTokens) {
		return fmt.Errorf(
			"release binding %q token count %d, want %d",
			binding.ID,
			len(binding.Tokens),
			len(expectedTokens),
		)
	}
	for i, expectedPath := range expectedTokens {
		token := binding.Tokens[i]
		if token.TokenOrdinal != uint32(i) {
			return fmt.Errorf(
				"release binding %q token ordinal %d, want %d",
				binding.ID,
				token.TokenOrdinal,
				i,
			)
		}
		if token.LeafPath != expectedPath {
			return fmt.Errorf(
				"release binding %q token %d leaf_path %q, want %q",
				binding.ID,
				i,
				token.LeafPath,
				expectedPath,
			)
		}
	}
	expectedFlags := releaseDropFlagRefs(binding.DescriptorID, byID)
	if len(binding.DropFlags) != len(expectedFlags) {
		return fmt.Errorf(
			"release binding %q drop-flag count %d, want %d",
			binding.ID,
			len(binding.DropFlags),
			len(expectedFlags),
		)
	}
	for i, expected := range expectedFlags {
		flag := binding.DropFlags[i]
		if flag.ValuePath != expected.valuePath || flag.FlagID != expected.flagID {
			return fmt.Errorf(
				"release binding %q drop flag %d is %q/%q, want %q/%q",
				binding.ID,
				i,
				flag.ValuePath,
				flag.FlagID,
				expected.valuePath,
				expected.flagID,
			)
		}
	}
	return nil
}

func validateReleaseBindingScalarFields(binding ReleaseBindingV1, checkPoolRef bool) error {
	if binding.Schema != ReleaseBindingSchemaV1 {
		return fmt.Errorf(
			"release binding schema %q, want %q",
			binding.Schema,
			ReleaseBindingSchemaV1,
		)
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{name: "id", value: binding.ID},
		{name: "function_id", value: binding.FunctionID},
		{name: "value_id", value: binding.ValueID},
		{name: "birth_id", value: binding.BirthID},
		{name: "type_name", value: binding.TypeName},
		{name: "descriptor_id", value: binding.DescriptorID},
	} {
		if field.value == "" {
			return fmt.Errorf("release binding requires %s", field.name)
		}
	}
	if checkPoolRef {
		if err := validateDigest(binding.DescriptorID, ReleaseDescriptorDigestPrefix); err != nil {
			return fmt.Errorf("release binding descriptor_id: %w", err)
		}
	}
	return nil
}

func validateReleaseTokenFields(tokens []ReleaseTokenBindingV1) error {
	seenOrdinals := map[uint32]struct{}{}
	seenValues := map[string]struct{}{}
	seenAllocations := map[string]struct{}{}
	for _, token := range tokens {
		if _, exists := seenOrdinals[token.TokenOrdinal]; exists {
			return fmt.Errorf("release binding has duplicate token ordinal %d", token.TokenOrdinal)
		}
		seenOrdinals[token.TokenOrdinal] = struct{}{}
		if token.TokenValueID == "" {
			return fmt.Errorf("release binding token requires token_value_id")
		}
		if _, exists := seenValues[token.TokenValueID]; exists {
			return fmt.Errorf(
				"release binding has duplicate token_value_id %q",
				token.TokenValueID,
			)
		}
		seenValues[token.TokenValueID] = struct{}{}
		switch token.Allocation.Kind {
		case ReleaseAllocationIntent:
			if token.Allocation.AllocationValueID == "" {
				return fmt.Errorf("alloc_intent token requires allocation_value_id")
			}
			if _, exists := seenAllocations[token.Allocation.AllocationValueID]; exists {
				return fmt.Errorf(
					"release binding has duplicate allocation_value_id %q",
					token.Allocation.AllocationValueID,
				)
			}
			seenAllocations[token.Allocation.AllocationValueID] = struct{}{}
		case ReleaseAllocationInherited:
			if token.Allocation.AllocationValueID != "" {
				return fmt.Errorf(
					"inherited token must not name allocation_value_id",
				)
			}
		default:
			return fmt.Errorf(
				"release binding token has unknown allocation kind %q",
				token.Allocation.Kind,
			)
		}
	}
	return nil
}

func validateReleaseDropFlagFields(flags []ReleaseDropFlagBindingV1) error {
	type flagKey struct {
		path string
		id   string
	}
	type bitKey struct {
		state string
		word  uint32
		bit   uint8
	}
	seenFlags := map[flagKey]struct{}{}
	seenBits := map[bitKey]struct{}{}
	for _, flag := range flags {
		if flag.FlagID == "" {
			return fmt.Errorf("release binding drop flag requires flag_id")
		}
		key := flagKey{path: flag.ValuePath, id: flag.FlagID}
		if _, exists := seenFlags[key]; exists {
			return fmt.Errorf(
				"release binding has duplicate drop flag %q/%q",
				flag.ValuePath,
				flag.FlagID,
			)
		}
		seenFlags[key] = struct{}{}
		switch flag.Mode {
		case ReleaseDropFlagBitset:
			if flag.StateValueID == "" {
				return fmt.Errorf("bitset drop flag requires state_value_id")
			}
			if flag.BitIndex >= 64 {
				return fmt.Errorf("bitset drop flag bit_index %d exceeds 63", flag.BitIndex)
			}
			bit := bitKey{
				state: flag.StateValueID,
				word:  flag.WordIndex,
				bit:   flag.BitIndex,
			}
			if _, exists := seenBits[bit]; exists {
				return fmt.Errorf("release binding has duplicate drop-state bit %#v", bit)
			}
			seenBits[bit] = struct{}{}
		case ReleaseDropFlagAlwaysSet, ReleaseDropFlagAlwaysClear:
			if flag.StateValueID != "" || flag.WordIndex != 0 || flag.BitIndex != 0 {
				return fmt.Errorf(
					"always drop-flag mode must not carry bitset state",
				)
			}
		default:
			return fmt.Errorf("release binding drop flag has unknown mode %q", flag.Mode)
		}
	}
	return nil
}

func releaseDescriptorIndex(
	descriptors []ReleaseDescriptorV1,
) map[string]ReleaseDescriptorV1 {
	out := make(map[string]ReleaseDescriptorV1, len(descriptors))
	for _, descriptor := range descriptors {
		out[descriptor.ID] = descriptor
	}
	return out
}

func releaseAllocationLeafPaths(
	descriptorID string,
	byID map[string]ReleaseDescriptorV1,
) []string {
	var out []string
	var walk func(string, string)
	walk = func(id, base string) {
		descriptor := byID[id]
		if descriptor.Action.Kind == ReleaseActionAllocation {
			out = append(out, canonicalReleaseValuePath(base))
			return
		}
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil {
				continue
			}
			childBase := AppendReleasePathSegmentV1(base, child.Path)
			if child.Repeat == nil {
				walk(child.DescriptorID, childBase)
				continue
			}
			for index := int(child.Repeat.Count) - 1; index >= 0; index-- {
				path := AppendReleasePathIndexV1(childBase, uint32(index))
				walk(child.DescriptorID, path)
			}
		}
	}
	walk(descriptorID, "")
	return out
}

type releaseDropFlagRef struct {
	valuePath string
	flagID    string
}

func releaseDropFlagRefs(
	descriptorID string,
	byID map[string]ReleaseDescriptorV1,
) []releaseDropFlagRef {
	var out []releaseDropFlagRef
	appendGuards := func(base string, guards []ReleaseGuardV1) {
		for _, guard := range guards {
			if guard.Kind != ReleaseGuardDropFlagSet {
				continue
			}
			out = append(out, releaseDropFlagRef{
				valuePath: canonicalReleaseValuePath(base),
				flagID:    guard.FlagID,
			})
		}
	}
	var walk func(string, string)
	walk = func(id, base string) {
		descriptor := byID[id]
		appendGuards(base, descriptor.Guards)
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil {
				continue
			}
			childBase := AppendReleasePathSegmentV1(base, child.Path)
			if child.Repeat == nil {
				appendGuards(childBase, child.Guards)
				walk(child.DescriptorID, childBase)
				continue
			}
			for index := int(child.Repeat.Count) - 1; index >= 0; index-- {
				childPath := AppendReleasePathIndexV1(
					childBase,
					uint32(index),
				)
				appendGuards(childPath, child.Guards)
				walk(child.DescriptorID, childPath)
			}
		}
	}
	walk(descriptorID, "")
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].valuePath != out[j].valuePath {
			return out[i].valuePath < out[j].valuePath
		}
		return out[i].flagID < out[j].flagID
	})
	return out
}

func canonicalReleaseValuePath(path string) string {
	return path
}

func firstDuplicateReleasePath(paths []string) (string, bool) {
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		if _, exists := seen[path]; exists {
			return path, true
		}
		seen[path] = struct{}{}
	}
	return "", false
}

func unresolvedTypeParamChild(
	descriptorID string,
	byID map[string]ReleaseDescriptorV1,
) (string, int, bool) {
	var walk func(string, string) (string, int, bool)
	walk = func(id, base string) (string, int, bool) {
		for _, child := range byID[id].Children {
			path := AppendReleasePathSegmentV1(base, child.Path)
			if child.TypeParamIndex != nil {
				return path, *child.TypeParamIndex, true
			}
			if foundPath, index, found := walk(
				child.DescriptorID,
				path,
			); found {
				return foundPath, index, true
			}
		}
		return "", 0, false
	}
	return walk(descriptorID, "")
}

func releaseBindingDigestCanonical(binding ReleaseBindingV1) (string, error) {
	payload := struct {
		Schema       string                     `json:"schema"`
		ID           string                     `json:"id"`
		FunctionID   string                     `json:"function_id"`
		ValueID      string                     `json:"value_id"`
		BirthID      string                     `json:"birth_id"`
		TypeName     string                     `json:"type_name"`
		DescriptorID string                     `json:"descriptor_id"`
		Tokens       []ReleaseTokenBindingV1    `json:"tokens"`
		DropFlags    []ReleaseDropFlagBindingV1 `json:"drop_flags"`
	}{
		Schema:       binding.Schema,
		ID:           binding.ID,
		FunctionID:   binding.FunctionID,
		ValueID:      binding.ValueID,
		BirthID:      binding.BirthID,
		TypeName:     binding.TypeName,
		DescriptorID: binding.DescriptorID,
		Tokens:       binding.Tokens,
		DropFlags:    binding.DropFlags,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("release binding digest: %w", err)
	}
	return digestWithPrefix(ReleaseBindingDigestPrefix, raw), nil
}
