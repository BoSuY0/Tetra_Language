package releasederive

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestDeriveOwnedAllocationAndIslandLeaves(t *testing.T) {
	tests := []struct {
		name   string
		tree   OwnershipTree
		layout releasecontract.ReleaseLayoutKind
		action releasecontract.ReleaseActionKind
	}{
		{
			name:   "allocation",
			tree:   ownedAllocation("Buffer"),
			layout: releasecontract.ReleaseLayoutAllocation,
			action: releasecontract.ReleaseActionAllocation,
		},
		{
			name: "island",
			tree: OwnershipTree{
				Kind:             NodeOwnedIsland,
				ShapeKey:         "core.Island",
				EarlyReleaseSafe: true,
			},
			layout: releasecontract.ReleaseLayoutIsland,
			action: releasecontract.ReleaseActionIsland,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := DeriveReleaseDescriptorV1(test.tree)
			if err != nil {
				t.Fatalf("DeriveReleaseDescriptorV1: %v", err)
			}
			root := requireConcreteRoot(t, result)
			descriptor := descriptorByID(t, result, root.DescriptorID)
			if descriptor.Layout.Kind != test.layout {
				t.Fatalf("layout = %q, want %q", descriptor.Layout.Kind, test.layout)
			}
			if descriptor.Action.Kind != test.action {
				t.Fatalf("action = %q, want %q", descriptor.Action.Kind, test.action)
			}
			if descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned {
				t.Fatalf("ownership = %q, want semantic_owned", descriptor.OwnershipClass)
			}
			if err := releasecontract.ValidateReleaseDescriptorPoolV1(result.Pool); err != nil {
				t.Fatalf("ValidateReleaseDescriptorPoolV1: %v", err)
			}
		})
	}
}

func TestDeriveNonOwningLeavesHaveNoDescriptor(t *testing.T) {
	for _, kind := range []NodeKind{
		NodeNoCleanup,
		NodeBorrowed,
		NodeExternal,
	} {
		t.Run(string(kind), func(t *testing.T) {
			result, err := DeriveReleaseDescriptorV1(OwnershipTree{Kind: kind})
			if err != nil {
				t.Fatalf("DeriveReleaseDescriptorV1: %v", err)
			}
			if result.Root != nil {
				t.Fatalf("root = %#v, want nil", result.Root)
			}
			if len(result.Pool.Descriptors) != 0 {
				t.Fatalf("descriptors = %#v, want empty", result.Pool.Descriptors)
			}
		})
	}
}

func TestDeriveStructFiltersChildrenAndUsesReverseDeclarationOrder(t *testing.T) {
	result, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:             NodeStruct,
		ShapeKey:         "Record",
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{
			{Path: "left", Tree: ownedAllocation("Left")},
			{Path: "plain", Tree: OwnershipTree{Kind: NodeNoCleanup}},
			{
				Path: "right",
				Tree: OwnershipTree{
					Kind:             NodeOwnedIsland,
					ShapeKey:         "RightIsland",
					EarlyReleaseSafe: true,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("DeriveReleaseDescriptorV1: %v", err)
	}
	descriptor := rootDescriptor(t, result)
	got := []string{descriptor.Children[0].Path, descriptor.Children[1].Path}
	want := []string{"right", "left"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("drop order = %v, want %v", got, want)
	}
	if descriptor.Layout.Arity != 3 {
		t.Fatalf("arity = %d, want declaration arity 3", descriptor.Layout.Arity)
	}
}

func TestDeriveEnumAndOptionalPreserveSuppliedGuards(t *testing.T) {
	ordinal := int32(1)
	enumGuard := releasecontract.ReleaseGuardV1{
		ID:              "variant.some",
		Kind:            releasecontract.ReleaseGuardEnumTagEq,
		ValuePath:       "tag",
		ExpectedOrdinal: &ordinal,
	}
	dropGuard := releasecontract.ReleaseGuardV1{
		ID:        "payload.initialized",
		Kind:      releasecontract.ReleaseGuardDropFlagSet,
		ValuePath: "payload",
		FlagID:    "payload.flag",
	}
	enumResult, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:             NodeEnum,
		ShapeKey:         "Outcome",
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{
			{Path: "none", Tree: OwnershipTree{Kind: NodeNoCleanup}},
			{
				Path:   "some.payload",
				Tree:   ownedAllocation("Payload"),
				Guards: []releasecontract.ReleaseGuardV1{dropGuard, enumGuard},
			},
		},
	})
	if err != nil {
		t.Fatalf("derive enum: %v", err)
	}
	enumDescriptor := rootDescriptor(t, enumResult)
	if got := guardIDs(enumDescriptor.Children[0].Guards); !reflect.DeepEqual(
		got,
		[]string{"payload.initialized", "variant.some"},
	) {
		t.Fatalf("enum guard IDs = %v", got)
	}

	presentGuard := releasecontract.ReleaseGuardV1{
		ID:        "optional.present",
		Kind:      releasecontract.ReleaseGuardOptionalPresent,
		ValuePath: "value",
	}
	optionalResult, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:             NodeOptional,
		ShapeKey:         "Buffer?",
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{
			{
				Path:   "value",
				Tree:   ownedAllocation("Buffer"),
				Guards: []releasecontract.ReleaseGuardV1{presentGuard},
			},
		},
	})
	if err != nil {
		t.Fatalf("derive optional: %v", err)
	}
	optionalDescriptor := rootDescriptor(t, optionalResult)
	if got := guardIDs(optionalDescriptor.Children[0].Guards); !reflect.DeepEqual(
		got,
		[]string{"optional.present"},
	) {
		t.Fatalf("optional guard IDs = %v", got)
	}
}

func TestDeriveArrayUsesReverseRepeat(t *testing.T) {
	result, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:             NodeArray,
		ShapeKey:         "[4]Buffer",
		ArrayLength:      4,
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{
			{Path: "element", Tree: ownedAllocation("Buffer")},
		},
	})
	if err != nil {
		t.Fatalf("DeriveReleaseDescriptorV1: %v", err)
	}
	descriptor := rootDescriptor(t, result)
	if descriptor.Layout.Length != 4 {
		t.Fatalf("length = %d, want 4", descriptor.Layout.Length)
	}
	if len(descriptor.Children) != 1 || descriptor.Children[0].Repeat == nil {
		t.Fatalf("array children = %#v", descriptor.Children)
	}
	repeat := descriptor.Children[0].Repeat
	if repeat.Count != 4 || !repeat.Reverse {
		t.Fatalf("repeat = %#v, want count 4 in reverse", repeat)
	}
}

func TestDeriveRuntimeOwnedLeafUsesExplicitAction(t *testing.T) {
	result, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:             NodeOwnedRuntime,
		ShapeKey:         "actor.Monitor",
		RuntimeActionID:  "actor.monitor.drop.v1",
		EarlyReleaseSafe: true,
	})
	if err != nil {
		t.Fatalf("DeriveReleaseDescriptorV1: %v", err)
	}
	descriptor := rootDescriptor(t, result)
	if descriptor.OwnershipClass != releasecontract.ReleaseRuntimeOwned {
		t.Fatalf("ownership = %q, want runtime_owned", descriptor.OwnershipClass)
	}
	if descriptor.Action.RuntimeActionID != "actor.monitor.drop.v1" {
		t.Fatalf("runtime action = %q", descriptor.Action.RuntimeActionID)
	}
}

func TestDeriveRejectsUnknownOwnershipWithStablePath(t *testing.T) {
	_, err := DeriveReleaseDescriptorV1(OwnershipTree{Kind: NodeUnknown})
	want := "releasederive: root: unknown ownership classification"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestDeriveIsDeterministicAndDeduplicatesDescriptors(t *testing.T) {
	tree := OwnershipTree{
		Kind:             NodeStruct,
		ShapeKey:         "Pair<Buffer, Buffer>",
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{
			{Path: "first", Tree: ownedAllocation("Buffer")},
			{Path: "second", Tree: ownedAllocation("Buffer")},
		},
	}
	first, err := DeriveReleaseDescriptorV1(tree)
	if err != nil {
		t.Fatalf("derive first: %v", err)
	}
	second, err := DeriveReleaseDescriptorV1(tree)
	if err != nil {
		t.Fatalf("derive second: %v", err)
	}
	if first.Pool.Digest != second.Pool.Digest {
		t.Fatalf("pool digests differ: %q vs %q", first.Pool.Digest, second.Pool.Digest)
	}
	if first.Root.DescriptorID != second.Root.DescriptorID {
		t.Fatalf("root descriptor IDs differ: %#v vs %#v", first.Root, second.Root)
	}
	if len(first.Pool.Descriptors) != 2 {
		t.Fatalf("descriptor count = %d, want shared leaf plus root", len(first.Pool.Descriptors))
	}
}

func TestDeriveSupportsDirectTypeParameterRoot(t *testing.T) {
	index := 2
	result, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:           NodeTypeParam,
		TypeParamIndex: &index,
	})
	if err != nil {
		t.Fatalf("DeriveReleaseDescriptorV1: %v", err)
	}
	if result.Root == nil || result.Root.Kind != releasecontract.DescriptorRefTypeParam {
		t.Fatalf("root = %#v, want type-param ref", result.Root)
	}
	if result.Root.TypeParamIndex == nil || *result.Root.TypeParamIndex != 2 {
		t.Fatalf("type-param root = %#v, want index 2", result.Root)
	}
	if len(result.Pool.Descriptors) != 0 {
		t.Fatalf("descriptors = %#v, want empty", result.Pool.Descriptors)
	}
}

func TestDeriveSupportsTypeParameterBelowNestedConcreteComposite(t *testing.T) {
	index := 0
	tree := OwnershipTree{
		Kind:             NodeStruct,
		ShapeKey:         "SendResult<M>",
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{
			{
				Path: "returned",
				Tree: OwnershipTree{
					Kind:             NodeOptional,
					ShapeKey:         "M?",
					EarlyReleaseSafe: true,
					Children: []OwnershipChild{{
						Path: "value",
						Tree: OwnershipTree{
							Kind:           NodeTypeParam,
							TypeParamIndex: &index,
						},
						Guards: []releasecontract.ReleaseGuardV1{{
							ID:        "returned.present",
							Kind:      releasecontract.ReleaseGuardOptionalPresent,
							ValuePath: "returned",
						}},
					}},
				},
			},
		},
	}
	first, err := DeriveReleaseDescriptorV1(tree)
	if err != nil {
		t.Fatalf("derive first: %v", err)
	}
	second, err := DeriveReleaseDescriptorV1(tree)
	if err != nil {
		t.Fatalf("derive second: %v", err)
	}
	if first.Pool.Digest != second.Pool.Digest ||
		first.Root.DescriptorID != second.Root.DescriptorID {
		t.Fatalf("generic composite derivation is not deterministic")
	}
	root := rootDescriptor(t, first)
	optional := descriptorByID(t, first, root.Children[0].DescriptorID)
	if len(optional.Children) != 1 ||
		optional.Children[0].DescriptorID != "" ||
		optional.Children[0].TypeParamIndex == nil ||
		*optional.Children[0].TypeParamIndex != 0 {
		t.Fatalf("optional generic child = %#v", optional.Children)
	}
}

func TestDeriveRejectsMissingVariantDiscriminatorGuard(t *testing.T) {
	tests := []struct {
		name string
		tree OwnershipTree
		want string
	}{
		{
			name: "enum",
			tree: OwnershipTree{
				Kind:             NodeEnum,
				ShapeKey:         "Result",
				EarlyReleaseSafe: true,
				Children: []OwnershipChild{{
					Path: "ok",
					Tree: ownedAllocation("Buffer"),
				}},
			},
			want: "enum_tag_eq",
		},
		{
			name: "optional",
			tree: OwnershipTree{
				Kind:             NodeOptional,
				ShapeKey:         "Buffer?",
				EarlyReleaseSafe: true,
				Children: []OwnershipChild{{
					Path: "value",
					Tree: ownedAllocation("Buffer"),
				}},
			},
			want: "optional_present",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := DeriveReleaseDescriptorV1(test.tree)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestDeriveRawChildSegmentsDoNotCollideWithNestedPaths(t *testing.T) {
	direct, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:             NodeStruct,
		ShapeKey:         "Direct",
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{{
			Path: "a/b",
			Tree: ownedAllocation("Buffer"),
		}},
	})
	if err != nil {
		t.Fatalf("derive direct: %v", err)
	}
	nested, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:             NodeStruct,
		ShapeKey:         "Nested",
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{{
			Path: "a",
			Tree: OwnershipTree{
				Kind:             NodeStruct,
				ShapeKey:         "Inner",
				EarlyReleaseSafe: true,
				Children: []OwnershipChild{{
					Path: "b",
					Tree: ownedAllocation("Buffer"),
				}},
			},
		}},
	})
	if err != nil {
		t.Fatalf("derive nested: %v", err)
	}
	if rootDescriptor(t, direct).Children[0].Path != "a/b" {
		t.Fatalf("direct raw segment was rewritten")
	}
	directPath := releasecontract.AppendReleasePathSegmentV1("", "a/b")
	nestedPath := releasecontract.AppendReleasePathSegmentV1(
		releasecontract.AppendReleasePathSegmentV1("", "a"),
		"b",
	)
	if directPath == nestedPath {
		t.Fatalf("canonical flattened paths collided at %q", directPath)
	}
	if direct.Root.DescriptorID == nested.Root.DescriptorID {
		t.Fatalf("direct and nested child paths collided")
	}
}

func TestDeriveEnforcesEarlyReleaseSafetyClosure(t *testing.T) {
	unsafeChild := ownedAllocation("Buffer")
	unsafeChild.EarlyReleaseSafe = false
	_, err := DeriveReleaseDescriptorV1(OwnershipTree{
		Kind:             NodeStruct,
		ShapeKey:         "Box<Buffer>",
		EarlyReleaseSafe: true,
		Children: []OwnershipChild{
			{Path: "value", Tree: unsafeChild},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "EarlyReleaseSafe but child") {
		t.Fatalf("error = %v, want EarlyReleaseSafe closure rejection", err)
	}
}

func ownedAllocation(shape string) OwnershipTree {
	return OwnershipTree{
		Kind:             NodeOwnedAllocation,
		ShapeKey:         shape,
		EarlyReleaseSafe: true,
	}
}

func requireConcreteRoot(
	t *testing.T,
	result ResultV1,
) releasecontract.ReleaseDescriptorRefV1 {
	t.Helper()
	if result.Root == nil || result.Root.Kind != releasecontract.DescriptorRefConcrete {
		t.Fatalf("root = %#v, want concrete descriptor ref", result.Root)
	}
	return *result.Root
}

func rootDescriptor(t *testing.T, result ResultV1) releasecontract.ReleaseDescriptorV1 {
	t.Helper()
	root := requireConcreteRoot(t, result)
	return descriptorByID(t, result, root.DescriptorID)
}

func descriptorByID(
	t *testing.T,
	result ResultV1,
	id string,
) releasecontract.ReleaseDescriptorV1 {
	t.Helper()
	for _, descriptor := range result.Pool.Descriptors {
		if descriptor.ID == id {
			return descriptor
		}
	}
	t.Fatalf("descriptor %q not found in pool", id)
	return releasecontract.ReleaseDescriptorV1{}
}

func guardIDs(guards []releasecontract.ReleaseGuardV1) []string {
	ids := make([]string, len(guards))
	for i, guard := range guards {
		ids[i] = guard.ID
	}
	return ids
}
