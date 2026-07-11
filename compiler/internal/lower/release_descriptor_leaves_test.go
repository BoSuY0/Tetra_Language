package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics"
)

func TestEmitCanonicalReleaseLeafGuardsUsesExactStateBits(t *testing.T) {
	l := &lowerer{localSlots: 8}
	leaf := canonicalReleaseLeaf{
		path: "payload",
		guards: []canonicalReleaseLeafGuard{
			{stateLocal: 4, bitIndex: 7},
			{stateLocal: 5, bitIndex: 63},
		},
	}
	if err := l.emitCanonicalReleaseLeafGuards(
		leaf,
		9,
		frontend.Position{},
	); err != nil {
		t.Fatalf("emitCanonicalReleaseLeafGuards: %v", err)
	}
	want := []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: 4},
		{Kind: ir.IRTestBitI64, Imm: 7},
		{Kind: ir.IRJmpIfZero, Label: 9},
		{Kind: ir.IRLoadLocal, Local: 5},
		{Kind: ir.IRTestBitI64, Imm: 63},
		{Kind: ir.IRJmpIfZero, Label: 9},
	}
	if !reflect.DeepEqual(l.instrs, want) {
		t.Fatalf("guard instructions = %#v, want %#v", l.instrs, want)
	}
}

func TestResolveCanonicalStructReleaseLeavesUsesDropOrderAndOffsets(t *testing.T) {
	result := pairReleaseDescriptors(t)
	binding := pairReleaseBinding(result.Root.DescriptorID)
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range result.Pool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	leaves, err := resolveCanonicalStructReleaseLeaves(
		binding,
		20,
		pairReleaseTypes(),
		descriptors,
		map[string]int{"token.first": 30, "token.second": 31},
		map[string]int{"drop-state:param:0:0": 32},
	)
	if err != nil {
		t.Fatalf("resolveCanonicalStructReleaseLeaves: %v", err)
	}
	if len(leaves) != 2 {
		t.Fatalf("release leaves = %#v", leaves)
	}
	if leaves[0].path != "second" || leaves[0].local != 22 ||
		leaves[0].tokenLocal != 31 || len(leaves[0].guards) != 1 ||
		leaves[0].guards[0].stateLocal != 32 ||
		leaves[0].guards[0].bitIndex != 1 {
		t.Fatalf("second release leaf = %#v", leaves[0])
	}
	if leaves[1].path != "first" || leaves[1].local != 20 ||
		leaves[1].tokenLocal != 30 || len(leaves[1].guards) != 1 ||
		leaves[1].guards[0].stateLocal != 32 ||
		leaves[1].guards[0].bitIndex != 0 {
		t.Fatalf("first release leaf = %#v", leaves[1])
	}
}

func TestResolveCanonicalStructReleaseLeavesRejectsMissingAuthority(t *testing.T) {
	result := pairReleaseDescriptors(t)
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range result.Pool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	_, err := resolveCanonicalStructReleaseLeaves(
		pairReleaseBinding(result.Root.DescriptorID),
		20,
		pairReleaseTypes(),
		descriptors,
		map[string]int{"token.first": 30},
		map[string]int{"drop-state:param:0:0": 32},
	)
	if err == nil || !strings.Contains(err.Error(), "token.second") {
		t.Fatalf("missing leaf authority error = %v", err)
	}
}

func TestResolveCanonicalStructReleaseLeavesKeepsGuardScope(t *testing.T) {
	result := pairReleaseDescriptors(t)
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	root := releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range result.Pool.Descriptors {
		if descriptor.ID == result.Root.DescriptorID {
			root = descriptor
			continue
		}
		descriptors[descriptor.ID] = descriptor
	}
	root.Guards = []releasecontract.ReleaseGuardV1{{
		ID:        "root.initialized",
		Kind:      releasecontract.ReleaseGuardDropFlagSet,
		ValuePath: "",
		FlagID:    "root.flag",
	}}
	for index := range root.Children {
		root.Children[index].Guards = nil
	}
	var err error
	root, err = releasecontract.FinalizeReleaseDescriptorV1(root)
	if err != nil {
		t.Fatalf("finalize root-scoped descriptor: %v", err)
	}
	descriptors[root.ID] = root
	binding := pairReleaseBinding(root.ID)
	binding.DropFlags = []releasecontract.ReleaseDropFlagBindingV1{{
		ValuePath:    "",
		FlagID:       "root.flag",
		Mode:         releasecontract.ReleaseDropFlagBitset,
		StateValueID: "drop-state:param:0:0",
	}}
	leaves, err := resolveCanonicalStructReleaseLeaves(
		binding,
		20,
		pairReleaseTypes(),
		descriptors,
		map[string]int{"token.first": 30, "token.second": 31},
		map[string]int{"drop-state:param:0:0": 32},
	)
	if err != nil {
		t.Fatalf("resolve root-scoped guard: %v", err)
	}
	if len(leaves) != 2 || len(leaves[0].guards) != 1 ||
		len(leaves[1].guards) != 1 ||
		leaves[0].guards[0].stateLocal != 32 ||
		leaves[1].guards[0].stateLocal != 32 {
		t.Fatalf("root-scoped release leaves = %#v", leaves)
	}
}

func pairReleaseDescriptors(t *testing.T) releasederive.ResultV1 {
	t.Helper()
	guard := func(path string) releasecontract.ReleaseGuardV1 {
		return releasecontract.ReleaseGuardV1{
			ID:        path + ".initialized",
			Kind:      releasecontract.ReleaseGuardDropFlagSet,
			ValuePath: path,
			FlagID:    path + ".flag",
		}
	}
	result, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:             releasederive.NodeStruct,
			ShapeKey:         "Pair.v1",
			EarlyReleaseSafe: true,
			Children: []releasederive.OwnershipChild{
				{
					Path: "first",
					Tree: releasederive.OwnershipTree{
						Kind:             releasederive.NodeOwnedAllocation,
						ShapeKey:         "[]u8.v1",
						EarlyReleaseSafe: true,
					},
					Guards: []releasecontract.ReleaseGuardV1{guard("first")},
				},
				{
					Path: "second",
					Tree: releasederive.OwnershipTree{
						Kind:             releasederive.NodeOwnedAllocation,
						ShapeKey:         "[]u8.v1",
						EarlyReleaseSafe: true,
					},
					Guards: []releasecontract.ReleaseGuardV1{guard("second")},
				},
			},
		},
	)
	if err != nil {
		t.Fatalf("derive Pair release descriptor: %v", err)
	}
	return result
}

func pairReleaseBinding(descriptorID string) releasecontract.ReleaseBindingV1 {
	return releasecontract.ReleaseBindingV1{
		ID:           "binding:dispose:param:0",
		TypeName:     "Pair",
		DescriptorID: descriptorID,
		Tokens: []releasecontract.ReleaseTokenBindingV1{
			{LeafPath: "second", TokenValueID: "token.second"},
			{LeafPath: "first", TokenValueID: "token.first"},
		},
		DropFlags: []releasecontract.ReleaseDropFlagBindingV1{
			{
				ValuePath:    "first",
				FlagID:       "first.flag",
				Mode:         releasecontract.ReleaseDropFlagBitset,
				StateValueID: "drop-state:param:0:0",
			},
			{
				ValuePath:    "second",
				FlagID:       "second.flag",
				Mode:         releasecontract.ReleaseDropFlagBitset,
				StateValueID: "drop-state:param:0:0",
				BitIndex:     1,
			},
		},
	}
}

func pairReleaseTypes() map[string]*semantics.TypeInfo {
	return map[string]*semantics.TypeInfo{
		"Pair": {
			Name:      "Pair",
			Kind:      semantics.TypeStruct,
			SlotCount: 4,
			Fields: []semantics.FieldInfo{
				{Name: "first", TypeName: "[]u8", Offset: 0, SlotCount: 2},
				{Name: "second", TypeName: "[]u8", Offset: 2, SlotCount: 2},
			},
		},
	}
}
