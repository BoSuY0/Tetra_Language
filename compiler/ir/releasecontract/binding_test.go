package releasecontract

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestReleaseBindingDigestCanonicalizesTokensFlagsAndNilSlices(t *testing.T) {
	pool, root := bindingPoolForTest(t)
	left := bindingForTest(root.ID)
	right := bindingForTest(root.ID)
	right.Tokens[0], right.Tokens[1] = right.Tokens[1], right.Tokens[0]
	right.DropFlags[0], right.DropFlags[1] = right.DropFlags[1], right.DropFlags[0]

	left, err := FinalizeReleaseBindingV1(left, pool)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1(left): %v", err)
	}
	right, err = FinalizeReleaseBindingV1(right, pool)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1(right): %v", err)
	}

	if left.Digest != right.Digest {
		t.Fatalf("binding digest depends on input order: %q vs %q", left.Digest, right.Digest)
	}
	if !strings.HasPrefix(left.Digest, ReleaseBindingDigestPrefix) {
		t.Fatalf("binding digest = %q, want prefix %q", left.Digest, ReleaseBindingDigestPrefix)
	}
	gotOrdinals := []uint32{
		left.Tokens[0].TokenOrdinal,
		left.Tokens[1].TokenOrdinal,
	}
	if !reflect.DeepEqual(gotOrdinals, []uint32{0, 1}) {
		t.Fatalf("canonical token order = %v", gotOrdinals)
	}
	gotFlagPaths := []string{
		left.DropFlags[0].ValuePath,
		left.DropFlags[1].ValuePath,
	}
	if !reflect.DeepEqual(gotFlagPaths, []string{"left", "right"}) {
		t.Fatalf("canonical drop-flag order = %v", gotFlagPaths)
	}
	if err := ValidateReleaseBindingV1(left, pool); err != nil {
		t.Fatalf("ValidateReleaseBindingV1: %v", err)
	}
}

func TestReleaseBindingCanonicalizesAbsentStateToEmptySlices(t *testing.T) {
	island := ReleaseDescriptorV1{
		Schema:         ReleaseDescriptorSchemaV1,
		OwnershipClass: ReleaseSemanticOwned,
		Layout: ReleaseLayoutShapeV1{
			Kind:    ReleaseLayoutIsland,
			ShapeID: shapeIDForTest("d"),
		},
		Action:           ReleaseActionV1{Kind: ReleaseActionIsland},
		EarlyReleaseSafe: true,
	}
	island = mustFinalizeDescriptorForTest(t, island)
	pool, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{island})
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding := ReleaseBindingV1{
		ID:           "binding:island:0",
		FunctionID:   "app.main",
		ValueID:      "island",
		BirthID:      "param:island",
		TypeName:     "island",
		DescriptorID: island.ID,
	}
	binding, err = FinalizeReleaseBindingV1(binding, pool)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	if binding.Tokens == nil || binding.DropFlags == nil {
		t.Fatalf("canonical binding retained nil slices: %#v", binding)
	}
}

func TestReleaseBindingAcceptsDirectAllocationAtRootPath(t *testing.T) {
	descriptor := mustFinalizeDescriptorForTest(
		t,
		allocationDescriptorForTest("e", nil),
	)
	pool, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{descriptor})
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding := ReleaseBindingV1{
		ID:           "binding:root:0",
		FunctionID:   "app.main",
		ValueID:      "root",
		BirthID:      "let:root:0",
		TypeName:     "Box",
		DescriptorID: descriptor.ID,
		Tokens: []ReleaseTokenBindingV1{
			{
				LeafPath:     "",
				TokenOrdinal: 0,
				TokenValueID: "token.root",
				Allocation: ReleaseAllocationRefV1{
					Kind:              ReleaseAllocationIntent,
					AllocationValueID: "alloc.root",
				},
			},
		},
	}

	binding, err = FinalizeReleaseBindingV1(binding, pool)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	if got := binding.Tokens[0].LeafPath; got != "" {
		t.Fatalf("root leaf path = %q, want empty", got)
	}
	if err := ValidateReleaseBindingV1(binding, pool); err != nil {
		t.Fatalf("ValidateReleaseBindingV1: %v", err)
	}
}

func TestReleaseBindingRejectsUninstantiatedTypeParameterChild(t *testing.T) {
	index := 0
	root := mustFinalizeDescriptorForTest(t, compositeDescriptorForTest(
		[]ReleaseChildV1{{Path: "returned", TypeParamIndex: &index}},
	))
	pool, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{root})
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding := ReleaseBindingV1{
		ID:           "binding:send-result:0",
		FunctionID:   "core.send_typed",
		ValueID:      "result",
		BirthID:      "return:result",
		TypeName:     "SendResult<M>",
		DescriptorID: root.ID,
	}
	_, err = FinalizeReleaseBindingV1(binding, pool)
	if err == nil || !strings.Contains(err.Error(), "requires prior instantiation") {
		t.Fatalf("error = %v, want prior-instantiation rejection", err)
	}
}

func TestReleaseBindingPathsUseEscapedSegmentsWithoutFlatCollisions(
	t *testing.T,
) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	nested := mustFinalizeDescriptorForTest(t, compositeDescriptorForTest(
		[]ReleaseChildV1{{Path: "b", DescriptorID: leaf.ID}},
	))
	root := mustFinalizeDescriptorForTest(t, compositeDescriptorForTest(
		[]ReleaseChildV1{
			{Path: "a", DescriptorID: nested.ID},
			{Path: "a/b", DescriptorID: leaf.ID},
			{Path: "til~de", DescriptorID: leaf.ID},
		},
	))
	pool, err := FinalizeReleaseDescriptorPoolV1(
		[]ReleaseDescriptorV1{root, nested, leaf},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding := ReleaseBindingV1{
		ID:           "binding:paths:0",
		FunctionID:   "app.paths",
		ValueID:      "value",
		BirthID:      "let:value:0",
		TypeName:     "Paths",
		DescriptorID: root.ID,
		Tokens: []ReleaseTokenBindingV1{
			tokenForPathForTest(0, "a/b"),
			tokenForPathForTest(1, "a~1b"),
			tokenForPathForTest(2, "til~0de"),
		},
	}
	if _, err := FinalizeReleaseBindingV1(binding, pool); err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
}

func TestReleaseBindingRepeatIndexUsesSeparatePathSegment(t *testing.T) {
	leaf := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("a", nil))
	array := compositeDescriptorForTest([]ReleaseChildV1{{
		Path:         "element",
		DescriptorID: leaf.ID,
		Repeat:       &ReleaseRepeatV1{Count: 2, Reverse: true},
	}})
	array.Layout.Kind = ReleaseLayoutArray
	array.Layout.Length = 2
	root := mustFinalizeDescriptorForTest(t, array)
	pool, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{root, leaf})
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding := ReleaseBindingV1{
		ID:           "binding:array:0",
		FunctionID:   "app.array",
		ValueID:      "value",
		BirthID:      "let:value:0",
		TypeName:     "[2]Box",
		DescriptorID: root.ID,
		Tokens: []ReleaseTokenBindingV1{
			tokenForPathForTest(0, "element/1"),
			tokenForPathForTest(1, "element/0"),
		},
	}
	if _, err := FinalizeReleaseBindingV1(binding, pool); err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
}

func TestReleaseBindingRejectsInvalidTokenAndAllocationReferences(t *testing.T) {
	pool, root := bindingPoolForTest(t)
	tests := []struct {
		name   string
		mutate func(*ReleaseBindingV1)
		want   string
	}{
		{
			name: "missing descriptor",
			mutate: func(binding *ReleaseBindingV1) {
				binding.DescriptorID = fakeDescriptorIDForTest("9")
			},
			want: "unknown descriptor",
		},
		{
			name: "missing token",
			mutate: func(binding *ReleaseBindingV1) {
				binding.Tokens = binding.Tokens[:1]
			},
			want: "token count",
		},
		{
			name: "wrong leaf path",
			mutate: func(binding *ReleaseBindingV1) {
				binding.Tokens[0].LeafPath = "left"
			},
			want: "leaf_path",
		},
		{
			name: "duplicate ordinal",
			mutate: func(binding *ReleaseBindingV1) {
				binding.Tokens[1].TokenOrdinal = 0
			},
			want: "duplicate token ordinal",
		},
		{
			name: "allocation intent missing value",
			mutate: func(binding *ReleaseBindingV1) {
				binding.Tokens[0].Allocation.AllocationValueID = ""
			},
			want: "allocation_value_id",
		},
		{
			name: "inherited token invents allocation",
			mutate: func(binding *ReleaseBindingV1) {
				binding.Tokens[1].Allocation.AllocationValueID = "invented"
			},
			want: "must not name allocation_value_id",
		},
		{
			name: "duplicate allocation intent",
			mutate: func(binding *ReleaseBindingV1) {
				binding.Tokens[1].Allocation = ReleaseAllocationRefV1{
					Kind: ReleaseAllocationIntent,
					AllocationValueID: binding.Tokens[0].Allocation.
						AllocationValueID,
				}
			},
			want: "duplicate allocation_value_id",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			binding := bindingForTest(root.ID)
			test.mutate(&binding)
			_, err := FinalizeReleaseBindingV1(binding, pool)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestReleaseBindingRejectsInvalidDropFlagState(t *testing.T) {
	pool, root := bindingPoolForTest(t)
	tests := []struct {
		name   string
		mutate func(*ReleaseBindingV1)
		want   string
	}{
		{
			name: "missing flag",
			mutate: func(binding *ReleaseBindingV1) {
				binding.DropFlags = binding.DropFlags[:1]
			},
			want: "drop-flag count",
		},
		{
			name: "wrong flag path",
			mutate: func(binding *ReleaseBindingV1) {
				binding.DropFlags[0].ValuePath = "left"
			},
			want: "drop flag",
		},
		{
			name: "bitset missing state",
			mutate: func(binding *ReleaseBindingV1) {
				binding.DropFlags[0].StateValueID = ""
			},
			want: "state_value_id",
		},
		{
			name: "bitset bit out of range",
			mutate: func(binding *ReleaseBindingV1) {
				binding.DropFlags[0].BitIndex = 64
			},
			want: "bit_index",
		},
		{
			name: "always mode carries bitset state",
			mutate: func(binding *ReleaseBindingV1) {
				binding.DropFlags[0].Mode = ReleaseDropFlagAlwaysSet
			},
			want: "must not carry bitset state",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			binding := bindingForTest(root.ID)
			test.mutate(&binding)
			_, err := FinalizeReleaseBindingV1(binding, pool)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestValidateReleaseBindingRejectsDigestTampering(t *testing.T) {
	pool, root := bindingPoolForTest(t)
	binding, err := FinalizeReleaseBindingV1(bindingForTest(root.ID), pool)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	binding.ValueID = "tampered"
	if err := ValidateReleaseBindingV1(binding, pool); err == nil ||
		!strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("digest tamper error = %v", err)
	}
}

func bindingPoolForTest(
	t *testing.T,
) (ReleaseDescriptorPoolV1, ReleaseDescriptorV1) {
	t.Helper()
	left := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("1", nil))
	right := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest("2", nil))
	root := compositeDescriptorForTest([]ReleaseChildV1{
		{
			Path:         "right",
			DescriptorID: right.ID,
			Guards: []ReleaseGuardV1{
				dropFlagGuardForTest("right.guard", "right.initialized"),
			},
		},
		{
			Path:         "left",
			DescriptorID: left.ID,
			Guards: []ReleaseGuardV1{
				dropFlagGuardForTest("left.guard", "left.initialized"),
			},
		},
	})
	root = mustFinalizeDescriptorForTest(t, root)
	pool, err := FinalizeReleaseDescriptorPoolV1(
		[]ReleaseDescriptorV1{root, right, left},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	return pool, root
}

func bindingForTest(rootID string) ReleaseBindingV1 {
	return ReleaseBindingV1{
		ID:           "binding:pair:0",
		FunctionID:   "app.main",
		ValueID:      "pair",
		BirthID:      "let:pair:0",
		TypeName:     "Pair",
		DescriptorID: rootID,
		Tokens: []ReleaseTokenBindingV1{
			{
				LeafPath:     "right",
				TokenOrdinal: 0,
				TokenValueID: "token.right",
				Allocation: ReleaseAllocationRefV1{
					Kind:              ReleaseAllocationIntent,
					AllocationValueID: "alloc.right",
				},
			},
			{
				LeafPath:     "left",
				TokenOrdinal: 1,
				TokenValueID: "token.left",
				Allocation: ReleaseAllocationRefV1{
					Kind: ReleaseAllocationInherited,
				},
			},
		},
		DropFlags: []ReleaseDropFlagBindingV1{
			{
				ValuePath:    "right",
				FlagID:       "right.initialized",
				Mode:         ReleaseDropFlagBitset,
				StateValueID: "drop.state",
				BitIndex:     1,
			},
			{
				ValuePath:    "left",
				FlagID:       "left.initialized",
				Mode:         ReleaseDropFlagBitset,
				StateValueID: "drop.state",
				BitIndex:     0,
			},
		},
	}
}

func tokenForPathForTest(ordinal uint32, path string) ReleaseTokenBindingV1 {
	return ReleaseTokenBindingV1{
		LeafPath:     path,
		TokenOrdinal: ordinal,
		TokenValueID: fmt.Sprintf("token.%d", ordinal),
		Allocation: ReleaseAllocationRefV1{
			Kind:              ReleaseAllocationIntent,
			AllocationValueID: fmt.Sprintf("alloc.%d", ordinal),
		},
	}
}
