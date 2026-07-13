package releasecontract

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestReleaseDescriptorDigestCanonicalizesGuardsAndNilSlices(t *testing.T) {
	left := allocationDescriptorForTest("a", []ReleaseGuardV1{
		dropFlagGuardForTest("guard.z", "flag.z"),
		dropFlagGuardForTest("guard.a", "flag.a"),
	})
	right := allocationDescriptorForTest("a", []ReleaseGuardV1{
		dropFlagGuardForTest("guard.a", "flag.a"),
		dropFlagGuardForTest("guard.z", "flag.z"),
	})

	left, err := FinalizeReleaseDescriptorV1(left)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1(left): %v", err)
	}
	right.Children = []ReleaseChildV1{}
	right, err = FinalizeReleaseDescriptorV1(right)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1(right): %v", err)
	}

	if left.ID != right.ID {
		t.Fatalf("canonical descriptor IDs differ: %q vs %q", left.ID, right.ID)
	}
	if !strings.HasPrefix(left.ID, ReleaseDescriptorDigestPrefix) {
		t.Fatalf("descriptor ID = %q, want %q prefix", left.ID, ReleaseDescriptorDigestPrefix)
	}
	if left.Children == nil || left.Guards == nil {
		t.Fatalf("canonical descriptor retained nil slices: %#v", left)
	}
	if got := []string{left.Guards[0].ID, left.Guards[1].ID}; !sort.StringsAreSorted(got) {
		t.Fatalf("guards are not canonical: %#v", got)
	}
	if err := ValidateReleaseDescriptorV1(left); err != nil {
		t.Fatalf("ValidateReleaseDescriptorV1: %v", err)
	}
}

func TestReleaseDescriptorPreservesReverseChildOrderInDigest(t *testing.T) {
	leftLeaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("1", nil))
	rightLeaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("2", nil))

	reverseDrop := compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "right", DescriptorID: rightLeaf.ID},
		{Path: "left", DescriptorID: leftLeaf.ID},
	})
	forwardDrop := compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "left", DescriptorID: leftLeaf.ID},
		{Path: "right", DescriptorID: rightLeaf.ID},
	})

	reverseDrop = mustFinalizeDescriptorForTest(t, reverseDrop)
	forwardDrop = mustFinalizeDescriptorForTest(t, forwardDrop)

	want := []string{"right", "left"}
	got := []string{reverseDrop.Children[0].Path, reverseDrop.Children[1].Path}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("canonicalization changed reverse drop order: got %v, want %v", got, want)
	}
	if reverseDrop.ID == forwardDrop.ID {
		t.Fatalf("child-order change did not change descriptor ID: %s", reverseDrop.ID)
	}
}

func TestReleaseDescriptorSupportsCanonicalTypeParameterChild(t *testing.T) {
	index := 1
	root := compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "returned", TypeParamIndex: &index},
	})
	first := mustFinalizeDescriptorForTest(t, root)
	second := mustFinalizeDescriptorForTest(t, root)

	if first.ID != second.ID {
		t.Fatalf("type-param child digest is not deterministic: %q vs %q", first.ID, second.ID)
	}
	index = 7
	if first.Children[0].DescriptorID != "" ||
		first.Children[0].TypeParamIndex == nil ||
		*first.Children[0].TypeParamIndex != 1 {
		t.Fatalf("canonical type-param child = %#v", first.Children[0])
	}
	pool, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{first})
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	if err := ValidateReleaseDescriptorPoolV1(pool); err != nil {
		t.Fatalf("ValidateReleaseDescriptorPoolV1: %v", err)
	}

	changedIndex := 2
	root.Children[0].TypeParamIndex = &changedIndex
	changed := mustFinalizeDescriptorForTest(t, root)
	if first.ID == changed.ID {
		t.Fatalf("type-param index did not affect descriptor digest: %q", first.ID)
	}
}

func TestReleaseDescriptorRejectsInvalidChildDiscriminator(t *testing.T) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	index := 0
	tests := []struct {
		name  string
		child ReleaseChildV1
		want  string
	}{
		{
			name: "missing",
			child: ReleaseChildV1{
				Path: "payload",
			},
			want: "requires exactly one",
		},
		{
			name: "dual",
			child: ReleaseChildV1{
				Path:           "payload",
				DescriptorID:   leaf.ID,
				TypeParamIndex: &index,
			},
			want: "requires exactly one",
		},
		{
			name: "negative type-param index",
			child: func() ReleaseChildV1 {
				negative := -1
				return ReleaseChildV1{
					Path:           "payload",
					TypeParamIndex: &negative,
				}
			}(),
			want: "non-negative type_param_index",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := FinalizeReleaseDescriptorV1(
				compositeDescriptorForTest([]ReleaseChildV1{test.child}),
			)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestReleaseDescriptorRequiresVariantDiscriminatorGuards(t *testing.T) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	tests := []struct {
		name   string
		layout ReleaseLayoutKind
		want   string
	}{
		{
			name:   "enum",
			layout: ReleaseLayoutEnum,
			want:   "enum_tag_eq",
		},
		{
			name:   "optional",
			layout: ReleaseLayoutOptional,
			want:   "optional_present",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			descriptor := compositeDescriptorForTest([]ReleaseChildV1{
				{Path: "payload", DescriptorID: leaf.ID},
			})
			descriptor.Layout.Kind = test.layout
			_, err := FinalizeReleaseDescriptorV1(descriptor)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestReleaseDescriptorRejectsMalformedVariantDiscriminatorGuards(
	t *testing.T,
) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	ordinal := int32(0)
	enumGuard := ReleaseGuardV1{
		ID:              "variant.payload",
		Kind:            ReleaseGuardEnumTagEq,
		ValuePath:       "tag",
		ExpectedOrdinal: &ordinal,
	}
	optionalGuard := ReleaseGuardV1{
		ID:        "optional.payload",
		Kind:      ReleaseGuardOptionalPresent,
		ValuePath: "payload",
	}
	tests := []struct {
		name   string
		layout ReleaseLayoutKind
		guards []ReleaseGuardV1
		want   string
	}{
		{
			name:   "enum with optional guard",
			layout: ReleaseLayoutEnum,
			guards: []ReleaseGuardV1{optionalGuard},
			want:   "incompatible optional_present",
		},
		{
			name:   "struct with enum guard",
			layout: ReleaseLayoutStruct,
			guards: []ReleaseGuardV1{enumGuard},
			want:   "incompatible enum_tag_eq",
		},
		{
			name:   "enum guard missing value path",
			layout: ReleaseLayoutEnum,
			guards: []ReleaseGuardV1{{
				ID:              "variant.payload",
				Kind:            ReleaseGuardEnumTagEq,
				ExpectedOrdinal: &ordinal,
			}},
			want: "requires value_path",
		},
		{
			name:   "optional duplicate discriminator",
			layout: ReleaseLayoutOptional,
			guards: []ReleaseGuardV1{
				optionalGuard,
				{
					ID:        "optional.payload.duplicate",
					Kind:      ReleaseGuardOptionalPresent,
					ValuePath: "payload",
				},
			},
			want: "multiple optional_present",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			descriptor := compositeDescriptorForTest([]ReleaseChildV1{{
				Path:         "payload",
				DescriptorID: leaf.ID,
				Guards:       test.guards,
			}})
			descriptor.Layout.Kind = test.layout
			_, err := FinalizeReleaseDescriptorV1(descriptor)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestReleaseDescriptorRejectsEnumOrdinalOutsideLayoutArity(t *testing.T) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	ordinal := int32(1)
	descriptor := compositeDescriptorForTest([]ReleaseChildV1{{
		Path:         "payload",
		DescriptorID: leaf.ID,
		Guards: []ReleaseGuardV1{{
			ID:              "variant.payload",
			Kind:            ReleaseGuardEnumTagEq,
			ValuePath:       "tag",
			ExpectedOrdinal: &ordinal,
		}},
	}})
	descriptor.Layout.Kind = ReleaseLayoutEnum
	descriptor.Layout.Arity = 1
	_, err := FinalizeReleaseDescriptorV1(descriptor)
	if err == nil || !strings.Contains(err.Error(), "outside layout arity") {
		t.Fatalf("error = %v, want enum ordinal bound rejection", err)
	}
}

func TestReleaseDescriptorRejectsConflictingGuardIDAcrossChildScopes(
	t *testing.T,
) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	descriptor := compositeDescriptorForTest([]ReleaseChildV1{{
		Path:         "payload",
		DescriptorID: leaf.ID,
		Guards: []ReleaseGuardV1{{
			ID:        "initialized",
			Kind:      ReleaseGuardDropFlagSet,
			ValuePath: "payload",
			FlagID:    "payload.initialized",
		}},
	}})
	descriptor.Guards = []ReleaseGuardV1{{
		ID:        "initialized",
		Kind:      ReleaseGuardDropFlagSet,
		ValuePath: "root",
		FlagID:    "root.initialized",
	}}
	_, err := FinalizeReleaseDescriptorV1(descriptor)
	if err == nil || !strings.Contains(err.Error(), "conflicting guard ID") {
		t.Fatalf("error = %v, want conflicting guard-ID rejection", err)
	}
}

func TestReleaseDescriptorDigestIncludesGuardsAndEarlyReleaseSafety(t *testing.T) {
	base := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	guarded := allocationDescriptorForTest(
		"a",
		[]ReleaseGuardV1{dropFlagGuardForTest("guard", "initialized")},
	)
	guarded = mustFinalizeDescriptorForTest(t, guarded)
	unsafe := allocationDescriptorForTest("a", nil)
	unsafe.EarlyReleaseSafe = false
	unsafe = mustFinalizeDescriptorForTest(t, unsafe)

	if base.ID == guarded.ID {
		t.Fatalf("guard change did not change descriptor ID: %s", base.ID)
	}
	if base.ID == unsafe.ID {
		t.Fatalf("EarlyReleaseSafe change did not change descriptor ID: %s", base.ID)
	}
}

func TestReleaseDescriptorPoolCanonicalOrderAndDigest(t *testing.T) {
	left := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("1", nil))
	right := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("2", nil))
	root := mustFinalizeDescriptorForTest(t, compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "right", DescriptorID: right.ID},
		{Path: "left", DescriptorID: left.ID},
	}))

	first, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{root, right, left})
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1(first): %v", err)
	}
	second, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{left, root, right})
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1(second): %v", err)
	}

	if first.Digest != second.Digest {
		t.Fatalf("pool digest depends on input order: %q vs %q", first.Digest, second.Digest)
	}
	if !strings.HasPrefix(first.Digest, ReleaseDescriptorPoolDigestPrefix) {
		t.Fatalf("pool digest = %q, want prefix %q", first.Digest, ReleaseDescriptorPoolDigestPrefix)
	}
	if first.Descriptors == nil {
		t.Fatalf("canonical pool retained nil descriptors")
	}
	for i := 1; i < len(first.Descriptors); i++ {
		if first.Descriptors[i-1].ID > first.Descriptors[i].ID {
			t.Fatalf("pool is not sorted by descriptor ID: %#v", first.Descriptors)
		}
	}
	if err := ValidateReleaseDescriptorPoolV1(first); err != nil {
		t.Fatalf("ValidateReleaseDescriptorPoolV1: %v", err)
	}
}

func TestReleaseDescriptorPoolRejectsMissingChild(t *testing.T) {
	missingID := fakeDescriptorIDForTest("a")
	root := mustFinalizeDescriptorForTest(t, compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "missing", DescriptorID: missingID},
	}))

	_, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{root})
	if err == nil || !strings.Contains(err.Error(), "missing child") {
		t.Fatalf("missing-child error = %v", err)
	}
}

func TestReleaseDescriptorPoolRejectsConflictingDescendantGuardIDs(t *testing.T) {
	left := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest(
		"1",
		[]ReleaseGuardV1{dropFlagGuardForTest("shared.guard", "left.initialized")},
	))
	right := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest(
		"2",
		[]ReleaseGuardV1{dropFlagGuardForTest("shared.guard", "right.initialized")},
	))
	root := mustFinalizeDescriptorForTest(t, compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "right", DescriptorID: right.ID},
		{Path: "left", DescriptorID: left.ID},
	}))
	_, err := FinalizeReleaseDescriptorPoolV1(
		[]ReleaseDescriptorV1{root, right, left},
	)
	if err == nil || !strings.Contains(err.Error(), "conflicting guard ID") {
		t.Fatalf("conflicting descendant guard error = %v", err)
	}
}

func TestReleaseDescriptorPoolRejectsCycle(t *testing.T) {
	firstID := fakeDescriptorIDForTest("1")
	secondID := fakeDescriptorIDForTest("2")
	first := compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "second", DescriptorID: secondID},
	})
	first.ID = firstID
	second := compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "first", DescriptorID: firstID},
	})
	second.ID = secondID

	pool := ReleaseDescriptorPoolV1{
		Schema:      ReleaseDescriptorPoolSchemaV1,
		Descriptors: []ReleaseDescriptorV1{first, second},
	}
	_, err := ReleaseDescriptorPoolDigestV1(pool)
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle error = %v", err)
	}
}

func TestReleaseDescriptorRejectsDuplicates(t *testing.T) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	tests := []struct {
		name string
		run  func() error
		want string
	}{
		{
			name: "descriptor ID",
			run: func() error {
				_, err := FinalizeReleaseDescriptorPoolV1(
					[]ReleaseDescriptorV1{leaf, leaf},
				)
				return err
			},
			want: "duplicate descriptor",
		},
		{
			name: "child path",
			run: func() error {
				_, err := FinalizeReleaseDescriptorV1(
					compositeDescriptorForTest([]ReleaseChildV1{
						{Path: "value", DescriptorID: leaf.ID},
						{Path: "value", DescriptorID: leaf.ID},
					}),
				)
				return err
			},
			want: "duplicate child path",
		},
		{
			name: "guard ID",
			run: func() error {
				desc := allocationDescriptorForTest("a", []ReleaseGuardV1{
					dropFlagGuardForTest("same", "one"),
					dropFlagGuardForTest("same", "two"),
				})
				_, err := FinalizeReleaseDescriptorV1(desc)
				return err
			},
			want: "duplicate guard",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.run()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestReleaseDescriptorRejectsInvalidActions(t *testing.T) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	tests := []struct {
		name string
		desc ReleaseDescriptorV1
		want string
	}{
		{
			name: "children action without children",
			desc: compositeDescriptorForTest(nil),
			want: "requires children",
		},
		{
			name: "allocation action with children",
			desc: func() ReleaseDescriptorV1 {
				desc := allocationDescriptorForTest("a", nil)
				desc.Children = []ReleaseChildV1{{Path: "child", DescriptorID: leaf.ID}}
				return desc
			}(),
			want: "must not have children",
		},
		{
			name: "runtime action without runtime ID",
			desc: ReleaseDescriptorV1{
				Schema:         ReleaseDescriptorSchemaV1,
				OwnershipClass: ReleaseRuntimeOwned,
				Layout: ReleaseLayoutShapeV1{
					Kind:    ReleaseLayoutRuntime,
					ShapeID: shapeIDForTest("b"),
				},
				Action: ReleaseActionV1{Kind: ReleaseActionRuntimeBuiltin},
			},
			want: "runtime_action_id",
		},
		{
			name: "runtime action with semantic ownership",
			desc: ReleaseDescriptorV1{
				Schema:         ReleaseDescriptorSchemaV1,
				OwnershipClass: ReleaseSemanticOwned,
				Layout: ReleaseLayoutShapeV1{
					Kind:    ReleaseLayoutRuntime,
					ShapeID: shapeIDForTest("c"),
				},
				Action: ReleaseActionV1{
					Kind:            ReleaseActionRuntimeBuiltin,
					RuntimeActionID: "actor.monitor.drop",
				},
			},
			want: "runtime_owned",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := FinalizeReleaseDescriptorV1(test.desc)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestReleaseDescriptorPoolEnforcesEarlyReleaseSafeClosure(t *testing.T) {
	child := allocationDescriptorForTest("a", nil)
	child.EarlyReleaseSafe = false
	child = mustFinalizeDescriptorForTest(t, child)
	root := compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "child", DescriptorID: child.ID},
	})
	root.EarlyReleaseSafe = true
	root = mustFinalizeDescriptorForTest(t, root)

	_, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{root, child})
	if err == nil || !strings.Contains(err.Error(), "EarlyReleaseSafe") {
		t.Fatalf("EarlyReleaseSafe closure error = %v", err)
	}
}

func allocationDescriptorForTest(
	shape string,
	guards []ReleaseGuardV1,
) ReleaseDescriptorV1 {
	return ReleaseDescriptorV1{
		Schema:         ReleaseDescriptorSchemaV1,
		OwnershipClass: ReleaseSemanticOwned,
		Layout: ReleaseLayoutShapeV1{
			Kind:    ReleaseLayoutAllocation,
			ShapeID: shapeIDForTest(shape),
		},
		Action:           ReleaseActionV1{Kind: ReleaseActionAllocation},
		Guards:           guards,
		EarlyReleaseSafe: true,
	}
}

func compositeDescriptorForTest(children []ReleaseChildV1) ReleaseDescriptorV1 {
	return ReleaseDescriptorV1{
		Schema:         ReleaseDescriptorSchemaV1,
		OwnershipClass: ReleaseSemanticOwned,
		Layout: ReleaseLayoutShapeV1{
			Kind:    ReleaseLayoutStruct,
			ShapeID: shapeIDForTest("f"),
			Arity:   uint32(len(children)),
		},
		Action:           ReleaseActionV1{Kind: ReleaseActionChildren},
		Children:         children,
		EarlyReleaseSafe: true,
	}
}

func dropFlagGuardForTest(id, flag string) ReleaseGuardV1 {
	return ReleaseGuardV1{
		ID:     id,
		Kind:   ReleaseGuardDropFlagSet,
		FlagID: flag,
	}
}

func mustFinalizeDescriptorForTest(
	t *testing.T,
	desc ReleaseDescriptorV1,
) ReleaseDescriptorV1 {
	t.Helper()
	out, err := FinalizeReleaseDescriptorV1(desc)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1: %v", err)
	}
	return out
}

func fakeDescriptorIDForTest(seed string) string {
	return ReleaseDescriptorDigestPrefix + strings.Repeat(seed, 64)
}

func shapeIDForTest(seed string) string {
	return ReleaseShapeDigestPrefix + strings.Repeat(seed, 64)
}
