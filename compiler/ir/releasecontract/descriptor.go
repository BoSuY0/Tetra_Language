package releasecontract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func CanonicalReleaseDescriptorV1(in ReleaseDescriptorV1) ReleaseDescriptorV1 {
	out := in
	out.Schema = strings.TrimSpace(in.Schema)
	out.ID = strings.TrimSpace(in.ID)
	out.Layout.ShapeID = strings.TrimSpace(in.Layout.ShapeID)
	out.Action.RuntimeActionID = strings.TrimSpace(in.Action.RuntimeActionID)
	out.Guards = canonicalReleaseGuards(in.Guards)
	out.Children = make([]ReleaseChildV1, len(in.Children))
	for i, child := range in.Children {
		out.Children[i] = child
		out.Children[i].Path = strings.TrimSpace(child.Path)
		out.Children[i].DescriptorID = strings.TrimSpace(child.DescriptorID)
		if child.TypeParamIndex != nil {
			index := *child.TypeParamIndex
			out.Children[i].TypeParamIndex = &index
		}
		out.Children[i].Guards = canonicalReleaseGuards(child.Guards)
		if child.Repeat != nil {
			repeat := *child.Repeat
			out.Children[i].Repeat = &repeat
		}
	}
	return out
}

func FinalizeReleaseDescriptorV1(
	in ReleaseDescriptorV1,
) (ReleaseDescriptorV1, error) {
	if strings.TrimSpace(in.Schema) == "" {
		in.Schema = ReleaseDescriptorSchemaV1
	}
	out := CanonicalReleaseDescriptorV1(in)
	out.ID = ""
	if err := validateReleaseDescriptorFields(out, false); err != nil {
		return ReleaseDescriptorV1{}, err
	}
	digest, err := releaseDescriptorDigestCanonical(out)
	if err != nil {
		return ReleaseDescriptorV1{}, err
	}
	out.ID = digest
	return out, nil
}

func ReleaseDescriptorDigestV1(in ReleaseDescriptorV1) (string, error) {
	out := CanonicalReleaseDescriptorV1(in)
	out.ID = ""
	if err := validateReleaseDescriptorFields(out, false); err != nil {
		return "", err
	}
	return releaseDescriptorDigestCanonical(out)
}

func ValidateReleaseDescriptorV1(in ReleaseDescriptorV1) error {
	out := CanonicalReleaseDescriptorV1(in)
	if err := validateReleaseDescriptorFields(out, true); err != nil {
		return err
	}
	want, err := ReleaseDescriptorDigestV1(out)
	if err != nil {
		return err
	}
	if out.ID != want {
		return fmt.Errorf(
			"release descriptor %q digest mismatch: computed %q",
			out.ID,
			want,
		)
	}
	return nil
}

func CanonicalReleaseDescriptorPoolV1(
	in ReleaseDescriptorPoolV1,
) ReleaseDescriptorPoolV1 {
	out := ReleaseDescriptorPoolV1{
		Schema: strings.TrimSpace(in.Schema),
		Digest: strings.TrimSpace(in.Digest),
		Descriptors: make(
			[]ReleaseDescriptorV1,
			len(in.Descriptors),
		),
	}
	for i, descriptor := range in.Descriptors {
		out.Descriptors[i] = CanonicalReleaseDescriptorV1(descriptor)
	}
	sort.SliceStable(out.Descriptors, func(i, j int) bool {
		return out.Descriptors[i].ID < out.Descriptors[j].ID
	})
	return out
}

func FinalizeReleaseDescriptorPoolV1(
	descriptors []ReleaseDescriptorV1,
) (ReleaseDescriptorPoolV1, error) {
	pool := CanonicalReleaseDescriptorPoolV1(ReleaseDescriptorPoolV1{
		Schema:      ReleaseDescriptorPoolSchemaV1,
		Descriptors: descriptors,
	})
	digest, err := ReleaseDescriptorPoolDigestV1(pool)
	if err != nil {
		return ReleaseDescriptorPoolV1{}, err
	}
	pool.Digest = digest
	return pool, nil
}

func ReleaseDescriptorPoolDigestV1(pool ReleaseDescriptorPoolV1) (string, error) {
	canonical := CanonicalReleaseDescriptorPoolV1(pool)
	if err := validateReleaseDescriptorPoolWithoutDigest(canonical); err != nil {
		return "", err
	}
	payload := struct {
		Schema      string                `json:"schema"`
		Descriptors []ReleaseDescriptorV1 `json:"descriptors"`
	}{
		Schema:      canonical.Schema,
		Descriptors: canonical.Descriptors,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("release descriptor pool digest: %w", err)
	}
	return digestWithPrefix(ReleaseDescriptorPoolDigestPrefix, raw), nil
}

func ValidateReleaseDescriptorPoolV1(pool ReleaseDescriptorPoolV1) error {
	return acceptedReleaseDescriptorPoolsV1.validate(pool)
}

func validateReleaseDescriptorPoolInFullV1(pool ReleaseDescriptorPoolV1) error {
	canonical := CanonicalReleaseDescriptorPoolV1(pool)
	if err := validateDigest(canonical.Digest, ReleaseDescriptorPoolDigestPrefix); err != nil {
		return fmt.Errorf("release descriptor pool: %w", err)
	}
	want, err := ReleaseDescriptorPoolDigestV1(canonical)
	if err != nil {
		return err
	}
	if canonical.Digest != want {
		return fmt.Errorf(
			"release descriptor pool digest mismatch: declared %q, computed %q",
			canonical.Digest,
			want,
		)
	}
	return nil
}

func canonicalReleaseGuards(in []ReleaseGuardV1) []ReleaseGuardV1 {
	out := make([]ReleaseGuardV1, len(in))
	for i, guard := range in {
		out[i] = guard
		out[i].ID = strings.TrimSpace(guard.ID)
		out[i].ValuePath = strings.TrimSpace(guard.ValuePath)
		out[i].FlagID = strings.TrimSpace(guard.FlagID)
		if guard.ExpectedOrdinal != nil {
			expected := *guard.ExpectedOrdinal
			out[i].ExpectedOrdinal = &expected
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].ValuePath != out[j].ValuePath {
			return out[i].ValuePath < out[j].ValuePath
		}
		return out[i].FlagID < out[j].FlagID
	})
	return out
}

func validateReleaseDescriptorFields(
	descriptor ReleaseDescriptorV1,
	checkID bool,
) error {
	if descriptor.Schema != ReleaseDescriptorSchemaV1 {
		return fmt.Errorf(
			"release descriptor schema %q, want %q",
			descriptor.Schema,
			ReleaseDescriptorSchemaV1,
		)
	}
	if checkID {
		if err := validateDigest(descriptor.ID, ReleaseDescriptorDigestPrefix); err != nil {
			return fmt.Errorf("release descriptor: %w", err)
		}
	}
	if err := validateOwnershipClass(descriptor.OwnershipClass); err != nil {
		return err
	}
	if err := validateReleaseLayout(descriptor.Layout); err != nil {
		return err
	}
	if err := validateReleaseGuards("descriptor", descriptor.Guards); err != nil {
		return err
	}
	seenPaths := map[string]struct{}{}
	for i, child := range descriptor.Children {
		if child.Path == "" {
			return fmt.Errorf("release descriptor child %d has empty path", i)
		}
		if _, exists := seenPaths[child.Path]; exists {
			return fmt.Errorf("release descriptor has duplicate child path %q", child.Path)
		}
		seenPaths[child.Path] = struct{}{}
		if err := validateReleaseChildDiscriminator(child); err != nil {
			return fmt.Errorf("release descriptor child %q: %w", child.Path, err)
		}
		if err := validateReleaseGuards("child "+child.Path, child.Guards); err != nil {
			return err
		}
		if child.Repeat != nil {
			if child.Repeat.Count == 0 {
				return fmt.Errorf("release descriptor child %q repeat count is zero", child.Path)
			}
			if !child.Repeat.Reverse {
				return fmt.Errorf(
					"release descriptor child %q repeat must use reverse drop order",
					child.Path,
				)
			}
		}
		if err := validateVariantChildGuard(descriptor.Layout, child); err != nil {
			return err
		}
	}
	if err := validateDirectGuardIDConsistency(descriptor); err != nil {
		return err
	}
	return validateReleaseAction(descriptor)
}

func validateReleaseChildDiscriminator(child ReleaseChildV1) error {
	hasConcrete := child.DescriptorID != ""
	hasTypeParam := child.TypeParamIndex != nil
	if hasConcrete == hasTypeParam {
		return fmt.Errorf(
			"requires exactly one of descriptor_id or type_param_index",
		)
	}
	if hasConcrete {
		if err := validateDigest(child.DescriptorID, ReleaseDescriptorDigestPrefix); err != nil {
			return err
		}
		return nil
	}
	if *child.TypeParamIndex < 0 {
		return fmt.Errorf("requires non-negative type_param_index")
	}
	return nil
}

func validateVariantChildGuard(
	layout ReleaseLayoutShapeV1,
	child ReleaseChildV1,
) error {
	want := ReleaseGuardKind("")
	switch layout.Kind {
	case ReleaseLayoutEnum:
		want = ReleaseGuardEnumTagEq
	case ReleaseLayoutOptional:
		want = ReleaseGuardOptionalPresent
	default:
		for _, guard := range child.Guards {
			if guard.Kind == ReleaseGuardEnumTagEq ||
				guard.Kind == ReleaseGuardOptionalPresent {
				return fmt.Errorf(
					"release descriptor %s child %q has incompatible %s guard",
					layout.Kind,
					child.Path,
					guard.Kind,
				)
			}
		}
		return nil
	}
	count := 0
	for _, guard := range child.Guards {
		if guard.Kind == want {
			if want == ReleaseGuardEnumTagEq &&
				uint64(*guard.ExpectedOrdinal) >= uint64(layout.Arity) {
				return fmt.Errorf(
					"release descriptor enum child %q ordinal %d is outside layout arity %d",
					child.Path,
					*guard.ExpectedOrdinal,
					layout.Arity,
				)
			}
			count++
			continue
		}
		if guard.Kind == ReleaseGuardEnumTagEq ||
			guard.Kind == ReleaseGuardOptionalPresent {
			return fmt.Errorf(
				"release descriptor %s child %q has incompatible %s guard",
				layout.Kind,
				child.Path,
				guard.Kind,
			)
		}
	}
	if count == 1 {
		return nil
	}
	if count > 1 {
		return fmt.Errorf(
			"release descriptor %s child %q has multiple %s guards",
			layout.Kind,
			child.Path,
			want,
		)
	}
	return fmt.Errorf(
		"release descriptor %s child %q requires %s guard",
		layout.Kind,
		child.Path,
		want,
	)
}

func validateDirectGuardIDConsistency(descriptor ReleaseDescriptorV1) error {
	type guardOrigin struct {
		guard ReleaseGuardV1
		scope string
	}
	seen := map[string]guardOrigin{}
	add := func(scope string, guards []ReleaseGuardV1) error {
		for _, guard := range guards {
			previous, exists := seen[guard.ID]
			if !exists {
				seen[guard.ID] = guardOrigin{guard: guard, scope: scope}
				continue
			}
			if equalReleaseGuardV1(previous.guard, guard) {
				continue
			}
			return fmt.Errorf(
				"release descriptor has conflicting guard ID %q in %s and %s",
				guard.ID,
				previous.scope,
				scope,
			)
		}
		return nil
	}
	if err := add("descriptor", descriptor.Guards); err != nil {
		return err
	}
	for _, child := range descriptor.Children {
		if err := add("child "+child.Path, child.Guards); err != nil {
			return err
		}
	}
	return nil
}

func equalReleaseGuardV1(left, right ReleaseGuardV1) bool {
	if left.ID != right.ID ||
		left.Kind != right.Kind ||
		left.ValuePath != right.ValuePath ||
		left.FlagID != right.FlagID {
		return false
	}
	if left.ExpectedOrdinal == nil || right.ExpectedOrdinal == nil {
		return left.ExpectedOrdinal == nil && right.ExpectedOrdinal == nil
	}
	return *left.ExpectedOrdinal == *right.ExpectedOrdinal
}

func validateOwnershipClass(class ReleaseOwnershipClass) error {
	switch class {
	case ReleaseSemanticOwned, ReleaseRuntimeOwned:
		return nil
	default:
		return fmt.Errorf("release descriptor has unknown ownership class %q", class)
	}
}

func validateReleaseLayout(layout ReleaseLayoutShapeV1) error {
	switch layout.Kind {
	case ReleaseLayoutAllocation,
		ReleaseLayoutSlice,
		ReleaseLayoutStruct,
		ReleaseLayoutEnum,
		ReleaseLayoutOptional,
		ReleaseLayoutArray,
		ReleaseLayoutIsland,
		ReleaseLayoutRuntime:
	default:
		return fmt.Errorf("release descriptor has unknown layout kind %q", layout.Kind)
	}
	if err := validateDigest(layout.ShapeID, ReleaseShapeDigestPrefix); err != nil {
		return fmt.Errorf("release descriptor layout: %w", err)
	}
	if layout.Kind == ReleaseLayoutArray && layout.Length == 0 {
		return fmt.Errorf("release descriptor array layout requires non-zero length")
	}
	if layout.Kind != ReleaseLayoutArray && layout.Length != 0 {
		return fmt.Errorf("release descriptor non-array layout must not declare length")
	}
	return nil
}

func validateReleaseGuards(scope string, guards []ReleaseGuardV1) error {
	seenIDs := map[string]struct{}{}
	seenFlags := map[string]struct{}{}
	for _, guard := range guards {
		if guard.ID == "" {
			return fmt.Errorf("release descriptor %s has guard with empty ID", scope)
		}
		if _, exists := seenIDs[guard.ID]; exists {
			return fmt.Errorf(
				"release descriptor %s has duplicate guard ID %q",
				scope,
				guard.ID,
			)
		}
		seenIDs[guard.ID] = struct{}{}
		switch guard.Kind {
		case ReleaseGuardEnumTagEq:
			if guard.ExpectedOrdinal == nil || *guard.ExpectedOrdinal < 0 {
				return fmt.Errorf(
					"release descriptor guard %q requires expected_ordinal",
					guard.ID,
				)
			}
			if guard.FlagID != "" {
				return fmt.Errorf(
					"release descriptor enum guard %q must not name flag_id",
					guard.ID,
				)
			}
			if guard.ValuePath == "" {
				return fmt.Errorf(
					"release descriptor enum guard %q requires value_path",
					guard.ID,
				)
			}
		case ReleaseGuardOptionalPresent:
			if guard.ExpectedOrdinal != nil || guard.FlagID != "" {
				return fmt.Errorf(
					"release descriptor optional guard %q has invalid fields",
					guard.ID,
				)
			}
			if guard.ValuePath == "" {
				return fmt.Errorf(
					"release descriptor optional guard %q requires value_path",
					guard.ID,
				)
			}
		case ReleaseGuardDropFlagSet:
			if guard.FlagID == "" {
				return fmt.Errorf(
					"release descriptor drop guard %q requires flag_id",
					guard.ID,
				)
			}
			if guard.ExpectedOrdinal != nil {
				return fmt.Errorf(
					"release descriptor drop guard %q must not name expected_ordinal",
					guard.ID,
				)
			}
			if _, exists := seenFlags[guard.FlagID]; exists {
				return fmt.Errorf(
					"release descriptor %s has duplicate drop flag %q",
					scope,
					guard.FlagID,
				)
			}
			seenFlags[guard.FlagID] = struct{}{}
		default:
			return fmt.Errorf(
				"release descriptor guard %q has unknown kind %q",
				guard.ID,
				guard.Kind,
			)
		}
	}
	return nil
}

func validateReleaseAction(descriptor ReleaseDescriptorV1) error {
	hasChildren := len(descriptor.Children) > 0
	switch descriptor.Action.Kind {
	case ReleaseActionChildren:
		if !hasChildren {
			return fmt.Errorf("release descriptor children action requires children")
		}
		if descriptor.Action.RuntimeActionID != "" {
			return fmt.Errorf("release descriptor children action has runtime_action_id")
		}
		switch descriptor.Layout.Kind {
		case ReleaseLayoutStruct,
			ReleaseLayoutEnum,
			ReleaseLayoutOptional,
			ReleaseLayoutArray:
			return nil
		default:
			return fmt.Errorf(
				"release descriptor children action has incompatible layout %q",
				descriptor.Layout.Kind,
			)
		}
	case ReleaseActionAllocation:
		if hasChildren {
			return fmt.Errorf("release allocation descriptor must not have children")
		}
		if descriptor.Action.RuntimeActionID != "" {
			return fmt.Errorf("release allocation descriptor has runtime_action_id")
		}
		if descriptor.OwnershipClass != ReleaseSemanticOwned {
			return fmt.Errorf("release allocation descriptor requires semantic_owned")
		}
		if descriptor.Layout.Kind != ReleaseLayoutAllocation &&
			descriptor.Layout.Kind != ReleaseLayoutSlice {
			return fmt.Errorf("release allocation descriptor has incompatible layout")
		}
		return nil
	case ReleaseActionIsland:
		if hasChildren {
			return fmt.Errorf("release island descriptor must not have children")
		}
		if descriptor.Action.RuntimeActionID != "" {
			return fmt.Errorf("release island descriptor has runtime_action_id")
		}
		if descriptor.OwnershipClass != ReleaseSemanticOwned {
			return fmt.Errorf("release island descriptor requires semantic_owned")
		}
		if descriptor.Layout.Kind != ReleaseLayoutIsland {
			return fmt.Errorf("release island descriptor has incompatible layout")
		}
		return nil
	case ReleaseActionRuntimeBuiltin:
		if hasChildren {
			return fmt.Errorf("runtime release descriptor must not have children")
		}
		if descriptor.Action.RuntimeActionID == "" {
			return fmt.Errorf("runtime release descriptor requires runtime_action_id")
		}
		if descriptor.OwnershipClass != ReleaseRuntimeOwned {
			return fmt.Errorf("runtime release descriptor requires runtime_owned")
		}
		if descriptor.Layout.Kind != ReleaseLayoutRuntime {
			return fmt.Errorf("runtime release descriptor has incompatible layout")
		}
		return nil
	default:
		return fmt.Errorf(
			"release descriptor has unknown action %q",
			descriptor.Action.Kind,
		)
	}
}

func validateReleaseDescriptorPoolWithoutDigest(pool ReleaseDescriptorPoolV1) error {
	if pool.Schema != ReleaseDescriptorPoolSchemaV1 {
		return fmt.Errorf(
			"release descriptor pool schema %q, want %q",
			pool.Schema,
			ReleaseDescriptorPoolSchemaV1,
		)
	}
	byID := make(map[string]ReleaseDescriptorV1, len(pool.Descriptors))
	for _, descriptor := range pool.Descriptors {
		if _, exists := byID[descriptor.ID]; exists {
			return fmt.Errorf("release descriptor pool has duplicate descriptor %q", descriptor.ID)
		}
		byID[descriptor.ID] = descriptor
	}
	for _, descriptor := range pool.Descriptors {
		for _, child := range descriptor.Children {
			if err := validateReleaseChildDiscriminator(child); err != nil {
				return fmt.Errorf(
					"release descriptor %q child %q: %w",
					descriptor.ID,
					child.Path,
					err,
				)
			}
			if child.TypeParamIndex != nil {
				continue
			}
			if _, exists := byID[child.DescriptorID]; !exists {
				return fmt.Errorf(
					"release descriptor %q references missing child %q",
					descriptor.ID,
					child.DescriptorID,
				)
			}
		}
	}
	if err := validateReleaseDescriptorDAG(byID); err != nil {
		return err
	}
	for _, descriptor := range pool.Descriptors {
		if err := ValidateReleaseDescriptorV1(descriptor); err != nil {
			return err
		}
		if !descriptor.EarlyReleaseSafe {
			continue
		}
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil {
				continue
			}
			if !byID[child.DescriptorID].EarlyReleaseSafe {
				return fmt.Errorf(
					"release descriptor %q is EarlyReleaseSafe but child %q is not",
					descriptor.ID,
					child.DescriptorID,
				)
			}
		}
	}
	return validateReleaseDescriptorPoolGuardIDs(byID)
}

func validateReleaseDescriptorPoolGuardIDs(
	byID map[string]ReleaseDescriptorV1,
) error {
	type guardOrigin struct {
		guard ReleaseGuardV1
		scope string
	}
	seen := map[string]guardOrigin{}
	add := func(scope string, guards []ReleaseGuardV1) error {
		for _, guard := range guards {
			previous, exists := seen[guard.ID]
			if !exists {
				seen[guard.ID] = guardOrigin{guard: guard, scope: scope}
				continue
			}
			if equalReleaseGuardV1(previous.guard, guard) {
				continue
			}
			return fmt.Errorf(
				"release descriptor pool has conflicting guard ID %q in %s and %s",
				guard.ID,
				previous.scope,
				scope,
			)
		}
		return nil
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		descriptor := byID[id]
		if err := add("descriptor "+id, descriptor.Guards); err != nil {
			return err
		}
		for _, child := range descriptor.Children {
			if err := add(
				"descriptor "+id+" child "+child.Path,
				child.Guards,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateReleaseDescriptorDAG(byID map[string]ReleaseDescriptorV1) error {
	state := make(map[string]uint8, len(byID))
	var visit func(string) error
	visit = func(id string) error {
		switch state[id] {
		case 1:
			return fmt.Errorf("release descriptor pool contains cycle at %q", id)
		case 2:
			return nil
		}
		state[id] = 1
		for _, child := range byID[id].Children {
			if child.TypeParamIndex != nil {
				continue
			}
			if err := visit(child.DescriptorID); err != nil {
				return err
			}
		}
		state[id] = 2
		return nil
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

func releaseDescriptorDigestCanonical(descriptor ReleaseDescriptorV1) (string, error) {
	payload := struct {
		Schema           string                `json:"schema"`
		OwnershipClass   ReleaseOwnershipClass `json:"ownership_class"`
		Layout           ReleaseLayoutShapeV1  `json:"layout"`
		Action           ReleaseActionV1       `json:"action"`
		Guards           []ReleaseGuardV1      `json:"guards"`
		Children         []ReleaseChildV1      `json:"children"`
		EarlyReleaseSafe bool                  `json:"early_release_safe"`
	}{
		Schema:           descriptor.Schema,
		OwnershipClass:   descriptor.OwnershipClass,
		Layout:           descriptor.Layout,
		Action:           descriptor.Action,
		Guards:           descriptor.Guards,
		Children:         descriptor.Children,
		EarlyReleaseSafe: descriptor.EarlyReleaseSafe,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("release descriptor digest: %w", err)
	}
	return digestWithPrefix(ReleaseDescriptorDigestPrefix, raw), nil
}

func digestWithPrefix(prefix string, raw []byte) string {
	sum := sha256.Sum256(raw)
	return prefix + hex.EncodeToString(sum[:])
}

func validateDigest(value, prefix string) error {
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+64 {
		return fmt.Errorf("invalid digest %q for prefix %q", value, prefix)
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(value, prefix)); err != nil {
		return fmt.Errorf("invalid digest %q: %w", value, err)
	}
	return nil
}
