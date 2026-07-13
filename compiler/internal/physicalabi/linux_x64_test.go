package physicalabi

import (
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics"
)

func TestDeriveLinuxX64FunctionExactOwnedSliceRelay(t *testing.T) {
	for _, typeName := range []string{"[]u8", "[]u16", "[]i32", "[]bool"} {
		t.Run(typeName, func(t *testing.T) {
			ref := &releasecontract.ReleaseDescriptorRefV1{
				Kind:         releasecontract.DescriptorRefConcrete,
				DescriptorID: "release:sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			}
			sig := semantics.FuncSig{
				ParamTypes:              []string{typeName},
				ParamOwnership:          []string{"consume"},
				ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{ref},
				ParamSlots:              2,
				ReturnType:              typeName,
				ReturnOwnership:         "owned",
				ReturnReleaseDescriptor: ref,
				ReturnSlots:             2,
			}
			types := map[string]*semantics.TypeInfo{
				typeName: {SlotCount: 2},
			}

			first, err := DeriveLinuxX64Function("relay", sig, types)
			if err != nil {
				t.Fatalf("DeriveLinuxX64Function: %v", err)
			}
			second, err := DeriveLinuxX64Function("relay", sig, types)
			if err != nil {
				t.Fatalf("DeriveLinuxX64Function second: %v", err)
			}
			if first == nil || second == nil || first.Digest != second.Digest {
				t.Fatalf("nondeterministic physical ABI: first=%#v second=%#v", first, second)
			}
			if first.PhysicalParamSlots != 3 || first.ResultSlotCount != 3 {
				t.Fatalf("physical slots = %d -> %d", first.PhysicalParamSlots, first.ResultSlotCount)
			}
			if len(first.ParamTokenSlots) != 1 ||
				first.ParamTokenSlots[0].Lane.Site != callabi.OwnerTokenLaneSiteParamV1 {
				t.Fatalf("parameter token slots = %#v", first.ParamTokenSlots)
			}
			if len(first.ResultSlots) != 3 ||
				first.ResultSlots[2].Kind != callabi.LinuxX64SlotResultTokenV2 {
				t.Fatalf("result slots = %#v", first.ResultSlots)
			}
		})
	}
}

func TestDeriveLinuxX64FunctionBorrowedSliceNeedsNoPhysicalTokenABI(t *testing.T) {
	abi, err := DeriveLinuxX64Function(
		"borrow",
		semantics.FuncSig{
			ParamTypes:      []string{"[]u8"},
			ParamOwnership:  []string{"borrow"},
			ParamSlots:      2,
			ReturnType:      "[]u8",
			ReturnOwnership: "borrow",
			ReturnSlots:     2,
		},
		map[string]*semantics.TypeInfo{"[]u8": {SlotCount: 2}},
	)
	if err != nil || abi != nil {
		t.Fatalf("borrowed slice physical ABI = %#v, err=%v", abi, err)
	}
}

func TestDeriveLinuxX64FunctionCompositeLeafTokensAndDropState(t *testing.T) {
	dropGuard := func(path string) releasecontract.ReleaseGuardV1 {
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
					Guards: []releasecontract.ReleaseGuardV1{dropGuard("first")},
				},
				{
					Path: "second",
					Tree: releasederive.OwnershipTree{
						Kind:             releasederive.NodeOwnedAllocation,
						ShapeKey:         "[]u8.v1",
						EarlyReleaseSafe: true,
					},
					Guards: []releasecontract.ReleaseGuardV1{dropGuard("second")},
				},
			},
		},
	)
	if err != nil {
		t.Fatalf("derive composite descriptor: %v", err)
	}
	if result.Root == nil {
		t.Fatal("missing composite descriptor root")
	}
	ref := result.Root
	sig := semantics.FuncSig{
		ParamTypes:              []string{"Pair"},
		ParamOwnership:          []string{"consume"},
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{ref},
		ParamSlots:              4,
		ReturnType:              "Pair",
		ReturnOwnership:         "owned",
		ReturnReleaseDescriptor: ref,
		ReturnSlots:             4,
	}
	types := map[string]*semantics.TypeInfo{"Pair": {SlotCount: 4}}
	abi, err := DeriveLinuxX64FunctionWithReleaseDescriptors(
		"relay_pair",
		sig,
		types,
		result.Pool.Descriptors,
	)
	if err != nil {
		t.Fatalf("DeriveLinuxX64FunctionWithReleaseDescriptors: %v", err)
	}
	if abi == nil || abi.PhysicalParamSlots != 7 || abi.ResultSlotCount != 7 {
		t.Fatalf("composite physical ABI = %#v", abi)
	}
	wantPaths := []string{"", "first", "second"}
	wantKinds := []callabi.OwnerTokenLaneKindV1{
		callabi.OwnerTokenLaneDropStateV1,
		callabi.OwnerTokenLaneAuthorityV1,
		callabi.OwnerTokenLaneAuthorityV1,
	}
	if len(abi.ParamTokenSlots) != len(wantPaths) {
		t.Fatalf("composite param metadata = %#v", abi.ParamTokenSlots)
	}
	for index, slot := range abi.ParamTokenSlots {
		if slot.Lane.LeafPath != wantPaths[index] ||
			slot.Lane.Kind != wantKinds[index] {
			t.Fatalf("composite param metadata[%d] = %#v", index, slot)
		}
	}
	for index, slot := range abi.ResultSlots[4:] {
		if slot.Token == nil || slot.Token.LeafPath != wantPaths[index] ||
			slot.Token.Kind != wantKinds[index] {
			t.Fatalf("composite result metadata[%d] = %#v", index, slot)
		}
	}
}
