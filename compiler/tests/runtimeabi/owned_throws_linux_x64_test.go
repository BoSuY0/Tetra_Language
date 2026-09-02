package runtimeabi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestOwnedThrowsResultAndErrorUseStatusLastLinuxX64CallABIV3(t *testing.T) {
	ref := &releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: "release:sha256:" + strings.Repeat("a", 64),
	}
	sig := semantics.FuncSig{
		ReturnType:              "[]u8",
		ReturnOwnership:         "owned",
		ReturnReleaseDescriptor: ref,
		ReturnRegionParam:       semantics.SummaryParamNone,
		ReturnResourceParam:     semantics.SummaryParamNone,
		ThrowsType:              "[]u16",
		ThrowReleaseDescriptor:  ref,
		ReturnSlots:             5,
		Effects:                 []string{"mem"},
	}
	types := map[string]*semantics.TypeInfo{
		"[]u8":  {SlotCount: 2},
		"[]u16": {SlotCount: 2},
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionV3WithOwnerTokenMode(
		"owned_or_error", sig, types, nil, true,
	)
	if err != nil {
		t.Fatalf("derive owned-plus-throws CallABI v3: %v", err)
	}
	if abi == nil || !abi.Throws || !abi.RequiresMemDomain ||
		abi.ResultValueSlots != 2 || abi.ErrorValueSlots != 2 ||
		abi.ResultSlotCount != 7 || abi.StatusSlot != 6 ||
		abi.MemoryDomainSlot != 0 || abi.AllocatorAuthoritySlot != 1 ||
		abi.SourceValueBaseSlot != 2 {
		t.Fatalf("owned-plus-throws CallABI v3 = %#v", abi)
	}
	wantKinds := []callabi.LinuxX64ReturnSlotKindV2{
		callabi.LinuxX64SlotResultValueV2,
		callabi.LinuxX64SlotResultValueV2,
		callabi.LinuxX64SlotResultTokenV2,
		callabi.LinuxX64SlotErrorValueV2,
		callabi.LinuxX64SlotErrorValueV2,
		callabi.LinuxX64SlotErrorTokenV2,
		callabi.LinuxX64SlotStatusV2,
	}
	for index, want := range wantKinds {
		if abi.ResultSlots[index].Slot != index || abi.ResultSlots[index].Kind != want {
			t.Fatalf("result slot %d = %#v, want %q", index, abi.ResultSlots[index], want)
		}
	}

	tampered := *abi
	tampered.ResultSlots = append([]callabi.LinuxX64ReturnSlotV2(nil), abi.ResultSlots...)
	tampered.ResultSlots[5], tampered.ResultSlots[6] =
		tampered.ResultSlots[6], tampered.ResultSlots[5]
	if err := callabi.ValidateLinuxX64CallABIV3(tampered); err == nil {
		t.Fatal("accepted old/non-status-last owned-plus-throws slot order")
	}
	swappedBinding := *abi
	swappedBinding.MemoryDomainSlot, swappedBinding.AllocatorAuthoritySlot =
		swappedBinding.AllocatorAuthoritySlot, swappedBinding.MemoryDomainSlot
	if err := callabi.ValidateLinuxX64CallABIV3(swappedBinding); err == nil {
		t.Fatal("accepted swapped hidden Memory binding slots")
	}
	missingBinding := *abi
	missingBinding.RequiresMemDomain = false
	if err := callabi.ValidateLinuxX64CallABIV3(missingBinding); err == nil {
		t.Fatal("accepted missing hidden Memory binding slots")
	}
}

func TestActorLanguagePhysicalABIV1PreimageAndDigestAreExact(t *testing.T) {
	contract := physicalabi.ActorLanguagePhysicalABIContractV1()
	want := "e070852f92905ade5bfc98712c18fa641eec2ebafd4d55c34d3255726428eb24"
	sum := sha256.Sum256([]byte(contract.Preimage))
	if contract.Schema != "tetra.actor.language.physical-abi.v1" ||
		contract.Target != "linux-x64-sysv" || contract.Digest != want ||
		hex.EncodeToString(sum[:]) != want {
		t.Fatalf("Actor language physical ABI contract = %#v, computed=%x", contract, sum)
	}
}
