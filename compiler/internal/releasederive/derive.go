package releasederive

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

const releaseShapeSchemaV1 = "tetra.release-shape.v1"

type deriverV1 struct {
	byID map[string]releasecontract.ReleaseDescriptorV1
}

// DeriveReleaseDescriptorV1 converts explicit semantic ownership into a
// canonical descriptor pool and root reference.
func DeriveReleaseDescriptorV1(tree OwnershipTree) (ResultV1, error) {
	deriver := deriverV1{
		byID: map[string]releasecontract.ReleaseDescriptorV1{},
	}
	root, err := deriver.deriveNode(tree, "root")
	if err != nil {
		return ResultV1{}, err
	}
	descriptors := make([]releasecontract.ReleaseDescriptorV1, 0, len(deriver.byID))
	for _, descriptor := range deriver.byID {
		descriptors = append(descriptors, descriptor)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(descriptors)
	if err != nil {
		return ResultV1{}, fmt.Errorf("releasederive: descriptor pool: %w", err)
	}
	return ResultV1{Root: cloneDescriptorRef(root), Pool: pool}, nil
}

func (d *deriverV1) deriveNode(
	tree OwnershipTree,
	path string,
) (*releasecontract.ReleaseDescriptorRefV1, error) {
	switch tree.Kind {
	case NodeNoCleanup, NodeBorrowed, NodeExternal:
		if err := validateEmptyLeaf(tree, path); err != nil {
			return nil, err
		}
		return nil, nil
	case NodeUnknown:
		return nil, fmt.Errorf(
			"releasederive: %s: unknown ownership classification",
			path,
		)
	case NodeTypeParam:
		return deriveTypeParamRef(tree, path)
	case NodeOwnedAllocation:
		return d.deriveOwnedLeaf(
			tree,
			path,
			releasecontract.ReleaseLayoutAllocation,
			releasecontract.ReleaseSemanticOwned,
			releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionAllocation,
			},
		)
	case NodeOwnedIsland:
		return d.deriveOwnedLeaf(
			tree,
			path,
			releasecontract.ReleaseLayoutIsland,
			releasecontract.ReleaseSemanticOwned,
			releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionIsland,
			},
		)
	case NodeOwnedRuntime:
		return d.deriveRuntimeLeaf(tree, path)
	case NodeStruct:
		return d.deriveComposite(
			tree,
			path,
			releasecontract.ReleaseLayoutStruct,
		)
	case NodeEnum:
		return d.deriveComposite(
			tree,
			path,
			releasecontract.ReleaseLayoutEnum,
		)
	case NodeOptional:
		if len(tree.Children) != 1 {
			return nil, inputError(
				path,
				"optional requires exactly one declared child",
			)
		}
		return d.deriveComposite(
			tree,
			path,
			releasecontract.ReleaseLayoutOptional,
		)
	case NodeArray:
		return d.deriveArray(tree, path)
	default:
		return nil, inputError(
			path,
			fmt.Sprintf("invalid ownership classification %q", tree.Kind),
		)
	}
}

func (d *deriverV1) deriveOwnedLeaf(
	tree OwnershipTree,
	path string,
	layout releasecontract.ReleaseLayoutKind,
	ownership releasecontract.ReleaseOwnershipClass,
	action releasecontract.ReleaseActionV1,
) (*releasecontract.ReleaseDescriptorRefV1, error) {
	if err := validateConcreteLeaf(tree, path, false); err != nil {
		return nil, err
	}
	descriptor, err := d.finalizeDescriptor(
		path,
		tree,
		layout,
		ownership,
		action,
		nil,
		0,
	)
	if err != nil {
		return nil, err
	}
	return concreteRef(descriptor.ID), nil
}

func (d *deriverV1) deriveRuntimeLeaf(
	tree OwnershipTree,
	path string,
) (*releasecontract.ReleaseDescriptorRefV1, error) {
	if err := validateConcreteLeaf(tree, path, true); err != nil {
		return nil, err
	}
	actionID := strings.TrimSpace(tree.RuntimeActionID)
	if actionID == "" {
		return nil, inputError(path, "owned runtime leaf requires runtime action ID")
	}
	descriptor, err := d.finalizeDescriptor(
		path,
		tree,
		releasecontract.ReleaseLayoutRuntime,
		releasecontract.ReleaseRuntimeOwned,
		releasecontract.ReleaseActionV1{
			Kind:            releasecontract.ReleaseActionRuntimeBuiltin,
			RuntimeActionID: actionID,
		},
		nil,
		0,
	)
	if err != nil {
		return nil, err
	}
	return concreteRef(descriptor.ID), nil
}

func (d *deriverV1) deriveComposite(
	tree OwnershipTree,
	path string,
	layout releasecontract.ReleaseLayoutKind,
) (*releasecontract.ReleaseDescriptorRefV1, error) {
	if err := validateCompositeInput(tree, path); err != nil {
		return nil, err
	}
	children, err := d.deriveChildren(tree.Children, path)
	if err != nil {
		return nil, err
	}
	if len(children) == 0 {
		return nil, nil
	}
	descriptor, err := d.finalizeDescriptor(
		path,
		tree,
		layout,
		releasecontract.ReleaseSemanticOwned,
		releasecontract.ReleaseActionV1{
			Kind: releasecontract.ReleaseActionChildren,
		},
		children,
		0,
	)
	if err != nil {
		return nil, err
	}
	return concreteRef(descriptor.ID), nil
}

func (d *deriverV1) deriveArray(
	tree OwnershipTree,
	path string,
) (*releasecontract.ReleaseDescriptorRefV1, error) {
	if err := validateCompositeInput(tree, path); err != nil {
		return nil, err
	}
	if tree.ArrayLength == 0 {
		return nil, inputError(path, "array requires non-zero length")
	}
	if len(tree.Children) != 1 {
		return nil, inputError(path, "array requires exactly one element child")
	}
	children, err := d.deriveChildren(tree.Children, path)
	if err != nil {
		return nil, err
	}
	if len(children) == 0 {
		return nil, nil
	}
	children[0].Repeat = &releasecontract.ReleaseRepeatV1{
		Count:   tree.ArrayLength,
		Reverse: true,
	}
	descriptor, err := d.finalizeDescriptor(
		path,
		tree,
		releasecontract.ReleaseLayoutArray,
		releasecontract.ReleaseSemanticOwned,
		releasecontract.ReleaseActionV1{
			Kind: releasecontract.ReleaseActionChildren,
		},
		children,
		tree.ArrayLength,
	)
	if err != nil {
		return nil, err
	}
	return concreteRef(descriptor.ID), nil
}

func (d *deriverV1) deriveChildren(
	declared []OwnershipChild,
	parentPath string,
) ([]releasecontract.ReleaseChildV1, error) {
	if err := validateDeclaredChildPaths(declared, parentPath); err != nil {
		return nil, err
	}
	children := make([]releasecontract.ReleaseChildV1, 0, len(declared))
	for i := len(declared) - 1; i >= 0; i-- {
		child := declared[i]
		childPath := joinPath(parentPath, child.Path)
		ref, err := d.deriveNode(child.Tree, childPath)
		if err != nil {
			return nil, err
		}
		if ref == nil {
			continue
		}
		releaseChild := releasecontract.ReleaseChildV1{
			Path:   strings.TrimSpace(child.Path),
			Guards: cloneGuards(child.Guards),
		}
		switch ref.Kind {
		case releasecontract.DescriptorRefConcrete:
			releaseChild.DescriptorID = ref.DescriptorID
		case releasecontract.DescriptorRefTypeParam:
			if ref.TypeParamIndex == nil {
				return nil, inputError(
					childPath,
					"type parameter child is missing index",
				)
			}
			index := *ref.TypeParamIndex
			releaseChild.TypeParamIndex = &index
		default:
			return nil, inputError(
				childPath,
				fmt.Sprintf("invalid release descriptor ref %q", ref.Kind),
			)
		}
		children = append(children, releaseChild)
	}
	return children, nil
}

func (d *deriverV1) finalizeDescriptor(
	path string,
	tree OwnershipTree,
	layout releasecontract.ReleaseLayoutKind,
	ownership releasecontract.ReleaseOwnershipClass,
	action releasecontract.ReleaseActionV1,
	children []releasecontract.ReleaseChildV1,
	length uint32,
) (releasecontract.ReleaseDescriptorV1, error) {
	shapeID, err := releaseShapeDigestV1(
		layout,
		tree.ShapeKey,
		uint32(len(tree.Children)),
		length,
	)
	if err != nil {
		return releasecontract.ReleaseDescriptorV1{}, inputError(path, err.Error())
	}
	descriptor, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: ownership,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    layout,
				ShapeID: shapeID,
				Arity:   uint32(len(tree.Children)),
				Length:  length,
			},
			Action:           action,
			Guards:           cloneGuards(tree.Guards),
			Children:         children,
			EarlyReleaseSafe: tree.EarlyReleaseSafe,
		},
	)
	if err != nil {
		return releasecontract.ReleaseDescriptorV1{}, fmt.Errorf(
			"releasederive: %s: %w",
			path,
			err,
		)
	}
	d.byID[descriptor.ID] = descriptor
	return descriptor, nil
}

func deriveTypeParamRef(
	tree OwnershipTree,
	path string,
) (*releasecontract.ReleaseDescriptorRefV1, error) {
	if tree.TypeParamIndex == nil || *tree.TypeParamIndex < 0 {
		return nil, inputError(path, "type parameter requires non-negative index")
	}
	if err := validateTypeParamFields(tree, path); err != nil {
		return nil, err
	}
	index := *tree.TypeParamIndex
	return &releasecontract.ReleaseDescriptorRefV1{
		Kind:           releasecontract.DescriptorRefTypeParam,
		TypeParamIndex: &index,
	}, nil
}

func validateEmptyLeaf(tree OwnershipTree, path string) error {
	if strings.TrimSpace(tree.ShapeKey) != "" ||
		tree.RuntimeActionID != "" ||
		tree.TypeParamIndex != nil ||
		len(tree.Guards) != 0 ||
		len(tree.Children) != 0 ||
		tree.ArrayLength != 0 {
		return inputError(path, "non-owning leaf contains release metadata")
	}
	return nil
}

func validateConcreteLeaf(
	tree OwnershipTree,
	path string,
	allowRuntimeAction bool,
) error {
	if strings.TrimSpace(tree.ShapeKey) == "" {
		return inputError(path, "owned leaf requires stable shape key")
	}
	if len(tree.Children) != 0 {
		return inputError(path, "owned leaf must not have children")
	}
	if tree.TypeParamIndex != nil || tree.ArrayLength != 0 {
		return inputError(path, "owned leaf contains incompatible metadata")
	}
	if !allowRuntimeAction && strings.TrimSpace(tree.RuntimeActionID) != "" {
		return inputError(path, "non-runtime leaf must not name runtime action ID")
	}
	return nil
}

func validateCompositeInput(tree OwnershipTree, path string) error {
	if strings.TrimSpace(tree.ShapeKey) == "" {
		return inputError(path, "composite requires stable shape key")
	}
	if tree.RuntimeActionID != "" || tree.TypeParamIndex != nil {
		return inputError(path, "composite contains incompatible leaf metadata")
	}
	if tree.Kind != NodeArray && tree.ArrayLength != 0 {
		return inputError(path, "non-array composite must not declare array length")
	}
	return nil
}

func validateTypeParamFields(tree OwnershipTree, path string) error {
	if strings.TrimSpace(tree.ShapeKey) != "" ||
		tree.RuntimeActionID != "" ||
		len(tree.Guards) != 0 ||
		len(tree.Children) != 0 ||
		tree.ArrayLength != 0 {
		return inputError(path, "type parameter contains concrete release metadata")
	}
	return nil
}

func validateDeclaredChildPaths(children []OwnershipChild, parentPath string) error {
	seen := make(map[string]struct{}, len(children))
	for _, child := range children {
		path := strings.TrimSpace(child.Path)
		if path == "" {
			return inputError(parentPath, "composite child has empty path")
		}
		canonical := releasecontract.EscapeReleasePathSegmentV1(path)
		if _, exists := seen[canonical]; exists {
			return inputError(parentPath, "duplicate declared child path "+path)
		}
		seen[canonical] = struct{}{}
	}
	return nil
}

func releaseShapeDigestV1(
	layout releasecontract.ReleaseLayoutKind,
	shapeKey string,
	arity uint32,
	length uint32,
) (string, error) {
	key := strings.TrimSpace(shapeKey)
	if key == "" {
		return "", fmt.Errorf("concrete release node requires stable shape key")
	}
	payload := struct {
		Schema string                            `json:"schema"`
		Layout releasecontract.ReleaseLayoutKind `json:"layout"`
		Key    string                            `json:"key"`
		Arity  uint32                            `json:"arity"`
		Length uint32                            `json:"length"`
	}{
		Schema: releaseShapeSchemaV1,
		Layout: layout,
		Key:    key,
		Arity:  arity,
		Length: length,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("shape digest: %w", err)
	}
	sum := sha256.Sum256(raw)
	return releasecontract.ReleaseShapeDigestPrefix + hex.EncodeToString(sum[:]), nil
}

func concreteRef(id string) *releasecontract.ReleaseDescriptorRefV1 {
	return &releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: id,
	}
}

func cloneDescriptorRef(
	ref *releasecontract.ReleaseDescriptorRefV1,
) *releasecontract.ReleaseDescriptorRefV1 {
	if ref == nil {
		return nil
	}
	out := *ref
	if ref.TypeParamIndex != nil {
		index := *ref.TypeParamIndex
		out.TypeParamIndex = &index
	}
	return &out
}

func cloneGuards(
	guards []releasecontract.ReleaseGuardV1,
) []releasecontract.ReleaseGuardV1 {
	out := make([]releasecontract.ReleaseGuardV1, len(guards))
	for i, guard := range guards {
		out[i] = guard
		if guard.ExpectedOrdinal != nil {
			ordinal := *guard.ExpectedOrdinal
			out[i].ExpectedOrdinal = &ordinal
		}
	}
	return out
}

func inputError(path, message string) error {
	return fmt.Errorf("releasederive: %s: %s", path, message)
}

func joinPath(parent, child string) string {
	return releasecontract.AppendReleasePathSegmentV1(parent, child)
}
