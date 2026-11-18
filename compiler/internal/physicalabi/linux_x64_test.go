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

func TestDeriveLinuxX64FunctionV3OrdinaryCallableNeedsNoTypeTable(t *testing.T) {
	sig := semantics.FuncSig{
		ParamTypes:  []string{"OpaqueInterfaceType"},
		ParamSlots:  1,
		ReturnType:  "OpaqueInterfaceType",
		ReturnSlots: 1,
	}
	v2, err := DeriveLinuxX64Function("ordinary", sig, nil)
	if err != nil || v2 != nil {
		t.Fatalf("ordinary v2 callable physical ABI = %#v, err=%v", v2, err)
	}
	v3, err := DeriveLinuxX64FunctionV3("ordinary", sig, nil)
	if err != nil || v3 != nil {
		t.Fatalf("ordinary v3 callable physical ABI = %#v, err=%v", v3, err)
	}
}

func TestDeriveLinuxX64FunctionV3PrivacyOnlyCarriesEightSlotContext(t *testing.T) {
	abi, err := DeriveLinuxX64FunctionV3(
		"privacy_only",
		semantics.FuncSig{
			ReturnType:          "i32",
			ReturnSlots:         1,
			ReturnRegionParam:   -1,
			ReturnResourceParam: -1,
			Effects:             []string{"privacy"},
		},
		map[string]*semantics.TypeInfo{"i32": {SlotCount: 1}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if abi == nil || abi.RequiresMemDomain || !abi.RequiresPrivacyContext ||
		abi.PrivacyContextBaseSlot != 0 ||
		abi.PrivacyContextSlotCount != callabi.LinuxX64PrivacyContextSlotCountV3 ||
		abi.SourceValueBaseSlot != callabi.LinuxX64PrivacyContextSlotCountV3 {
		t.Fatalf("privacy-only physical ABI = %#v", abi)
	}
}

func TestDeriveLinuxX64FunctionV3MemoryThrowUsesStatusLastLayout(t *testing.T) {
	abi, err := DeriveLinuxX64FunctionV3(
		"might_fail",
		semantics.FuncSig{
			ParamTypes:  []string{"Int"},
			ParamSlots:  1,
			ReturnType:  "Int",
			ThrowsType:  "Failure",
			ReturnSlots: 2,
			Effects:     []string{"mem"},
		},
		map[string]*semantics.TypeInfo{
			"Int":     {SlotCount: 1},
			"Failure": {SlotCount: 1},
		},
	)
	if err != nil {
		t.Fatalf("DeriveLinuxX64FunctionV3: %v", err)
	}
	if abi == nil || !abi.RequiresMemDomain || !abi.Throws ||
		abi.PhysicalParamSlots != 3 || abi.ResultSlotCount != 3 ||
		abi.StatusSlot != 2 ||
		abi.ResultSlots[0].Kind != callabi.LinuxX64SlotResultValueV2 ||
		abi.ResultSlots[1].Kind != callabi.LinuxX64SlotErrorValueV2 ||
		abi.ResultSlots[2].Kind != callabi.LinuxX64SlotStatusV2 {
		t.Fatalf("throwing CallABI v3 = %#v", abi)
	}
}

func TestDeriveLinuxX64FunctionV3BorrowedPtrCarriesExactBoundsPrefix(t *testing.T) {
	abi, err := DeriveLinuxX64FunctionV3(
		"score_cell",
		semantics.FuncSig{
			ParamTypes:     []string{"ptr", "cap.mem"},
			ParamOwnership: []string{"borrow", "borrow"},
			ParamSlots:     2,
			ReturnType:     "Int",
			ReturnSlots:    1,
			Effects:        []string{"mem"},
		},
		map[string]*semantics.TypeInfo{
			"ptr":     {SlotCount: 1},
			"cap.mem": {SlotCount: 1},
		},
	)
	if err != nil {
		t.Fatalf("DeriveLinuxX64FunctionV3 borrowed ptr: %v", err)
	}
	if abi == nil || abi.SourceValueBaseSlot != 4 || abi.PhysicalParamSlots != 6 ||
		len(abi.RawPointerBounds) != 1 ||
		abi.RawPointerBounds[0] != (callabi.LinuxX64RawPointerBoundsV3{
			ParamIndex: 0,
			BaseSlot:   2,
			UsableSlot: 3,
		}) {
		t.Fatalf("borrowed ptr CallABI v3 = %#v", abi)
	}
}

func TestDeriveLinuxX64FunctionV3MemoryBindingIsIndependentOfOwnerTokenMode(t *testing.T) {
	ref := &releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: "release:sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	sig := semantics.FuncSig{
		ParamTypes:              []string{"[]u8"},
		ParamOwnership:          []string{"consume"},
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{ref},
		ParamSlots:              2,
		ReturnType:              "[]u8",
		ReturnOwnership:         "owned",
		ReturnReleaseDescriptor: ref,
		ReturnSlots:             2,
		Effects:                 []string{"mem"},
	}
	types := map[string]*semantics.TypeInfo{"[]u8": {SlotCount: 2}}

	withoutTokens, err := DeriveLinuxX64FunctionV3WithOwnerTokenMode(
		"relay",
		sig,
		types,
		nil,
		false,
	)
	if err != nil {
		t.Fatalf("derive hidden binding without owner tokens: %v", err)
	}
	withTokens, err := DeriveLinuxX64FunctionV3WithOwnerTokenMode(
		"relay",
		sig,
		types,
		nil,
		true,
	)
	if err != nil {
		t.Fatalf("derive hidden binding with owner tokens: %v", err)
	}
	if withoutTokens == nil || withTokens == nil {
		t.Fatalf("missing CallABI v3 contract: without=%#v with=%#v", withoutTokens, withTokens)
	}
	if !withoutTokens.RequiresMemDomain || withoutTokens.MemoryDomainSlot != 0 ||
		withoutTokens.AllocatorAuthoritySlot != 1 || withoutTokens.SourceValueBaseSlot != 2 ||
		withoutTokens.PhysicalParamSlots != 4 || withoutTokens.ResultSlotCount != 2 ||
		len(withoutTokens.ParamTokenSlots) != 0 || len(withoutTokens.OwnerTokens.Lanes) != 0 {
		t.Fatalf("hidden-only CallABI v3 = %#v", withoutTokens)
	}
	if withTokens.PhysicalParamSlots != 5 || withTokens.ResultSlotCount != 3 ||
		len(withTokens.ParamTokenSlots) != 1 || len(withTokens.OwnerTokens.Lanes) != 2 {
		t.Fatalf("owner-token CallABI v3 = %#v", withTokens)
	}
	if withoutTokens.LogicalFunctionContractDigest != withTokens.LogicalFunctionContractDigest ||
		withoutTokens.LogicalDigest != withTokens.LogicalDigest {
		t.Fatalf(
			"owner-token mode changed logical identity: without=%#v with=%#v",
			withoutTokens,
			withTokens,
		)
	}
	if withoutTokens.PhysicalDigest == withTokens.PhysicalDigest {
		t.Fatalf("owner-token mode did not change physical identity: %q", withoutTokens.PhysicalDigest)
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
