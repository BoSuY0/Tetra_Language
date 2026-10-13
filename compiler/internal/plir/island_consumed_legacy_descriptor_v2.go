package plir

import (
	"strconv"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

// Keep the auto-route descriptor grammar and refusal boundary from the base
// compiler. General ordered sum ancestry needs the explicit v2 selector.
func nestedConsumedParamLegacyDescriptorLeavesV2(
	rootID string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (map[string]nestedConsumedParamLeafV2, bool) {
	root, found := descriptors[rootID]
	if !found || root.ID != rootID ||
		root.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
		root.Layout.Arity != 1 || root.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(root.Guards) != 0 || len(root.Children) != 1 {
		return nil, false
	}
	value := root.Children[0]
	if value.Path != "value" || value.DescriptorID == "" ||
		value.TypeParamIndex != nil || value.Repeat != nil ||
		len(value.Guards) != 1 ||
		value.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
		value.Guards[0].ValuePath != "value" ||
		value.Guards[0].ExpectedOrdinal != nil {
		return nil, false
	}
	enum, found := descriptors[value.DescriptorID]
	if !found || enum.ID != value.DescriptorID ||
		enum.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		enum.Layout.Arity < 1 || enum.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(enum.Guards) != 0 || len(enum.Children) == 0 {
		return nil, false
	}
	leaves := make(map[string]nestedConsumedParamLeafV2, len(enum.Children))
	for _, child := range enum.Children {
		name, payload, split := strings.Cut(child.Path, ".")
		payloadIndex, err := strconv.Atoi(payload)
		if !split || name == "" || payloadIndex < 0 || err != nil ||
			strings.Contains(payload, ".") || child.DescriptorID == "" ||
			child.TypeParamIndex != nil || child.Repeat != nil ||
			len(child.Guards) != 1 ||
			child.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			child.Guards[0].ValuePath != "tag" ||
			child.Guards[0].ExpectedOrdinal == nil ||
			(*child.Guards[0].ExpectedOrdinal != 0 && *child.Guards[0].ExpectedOrdinal != 1) {
			return nil, false
		}
		leaf, found := descriptors[child.DescriptorID]
		if !found || leaf.ID != child.DescriptorID ||
			len(leaf.Children) != 0 || len(leaf.Guards) != 0 {
			return nil, false
		}
		leafType := ""
		switch {
		case leaf.Layout.Kind == releasecontract.ReleaseLayoutIsland &&
			leaf.Action.Kind == releasecontract.ReleaseActionIsland:
			leafType = "island"
		case leaf.Layout.Kind == releasecontract.ReleaseLayoutAllocation &&
			leaf.Action.Kind == releasecontract.ReleaseActionAllocation:
			leafType = "allocation"
		default:
			return nil, false
		}
		path := "value." + child.Path
		if _, duplicate := leaves[path]; duplicate {
			return nil, false
		}
		leaves[path] = nestedConsumedParamLeafV2{descriptorID: child.DescriptorID, typeName: leafType}
	}
	return leaves, true
}
