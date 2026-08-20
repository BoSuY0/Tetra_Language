package linkcore

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestRuntimeObjectManifestV1RolePermitsAreExactSingleUseAndPrivate(t *testing.T) {
	manifest, wires, declarations := testRuntimeTrustInputsV1(t)
	invocation, err := newLinkInvocationV1(manifest, runtimeobjecttrust.ProfileStandalone)
	if err != nil {
		t.Fatalf("new invocation: %v", err)
	}
	if invocation.providerPermit == nil || invocation.coordinatorPermit == nil ||
		invocation.providerPermit == invocation.coordinatorPermit {
		t.Fatal("invocation did not create two distinct heap role permits")
	}
	if _, err := newTrustedRuntimeUnitV1(invocation, nil, wires[0], declarations[0]); err == nil ||
		!strings.Contains(err.Error(), "RTM1002") {
		t.Fatalf("missing permit error = %v", err)
	}

	other, err := newLinkInvocationV1(manifest, runtimeobjecttrust.ProfileStandalone)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newTrustedRuntimeUnitV1(invocation, other.providerPermit, wires[0], declarations[0]); err == nil ||
		!strings.Contains(err.Error(), "RTM1018") {
		t.Fatalf("cross-invocation permit error = %v", err)
	}

	producerBuffer := append([]byte(nil), wires[0]...)
	provider, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.providerPermit,
		producerBuffer,
		declarations[0],
	)
	if err != nil {
		t.Fatalf("authenticate provider: %v", err)
	}
	producerBuffer[0] ^= 0xff
	if _, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.providerPermit,
		wires[0],
		declarations[0],
	); err == nil || !strings.Contains(err.Error(), "RTM1018") {
		t.Fatalf("permit reuse error = %v", err)
	}

	if _, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.coordinatorPermit,
		wires[0],
		declarations[0],
	); err == nil || !strings.Contains(err.Error(), "RTM1005") {
		t.Fatalf("cross-role bytes error = %v", err)
	}
	coordinator, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.coordinatorPermit,
		wires[2],
		declarations[2],
	)
	if err != nil {
		t.Fatalf("authenticate coordinator after rejected mismatch: %v", err)
	}

	placedProvider, err := provider.placeV1()
	if err != nil {
		t.Fatalf("place provider: %v", err)
	}
	if _, err := provider.placeV1(); err == nil || !strings.Contains(err.Error(), "RTM1018") {
		t.Fatalf("duplicate placement error = %v", err)
	}
	placedCoordinator, err := coordinator.placeV1()
	if err != nil {
		t.Fatalf("place coordinator: %v", err)
	}
	if err := patchRuntimeTrustOrdinaryRelocationsV1(runtimeTrustOrdinaryLinkV1{
		Provider: runtimeTrustUnitLocationV1{
			Unit: placedProvider, CodeVAddr: 0x1000, RDataVAddr: 0x3000, DataVAddr: 0x5000,
		},
		Coordinator: runtimeTrustUnitLocationV1{
			Unit: placedCoordinator, CodeVAddr: 0x2000, RDataVAddr: 0x4000, DataVAddr: 0x6000,
		},
	}); err != nil {
		t.Fatalf("patch ordinary trusted relocations: %v", err)
	}

	providerTargets := map[runtimeobjecttrust.PrivilegedTargetKindV1]uint64{
		runtimeobjecttrust.TargetLifecycleProfileV1: 0x8000,
	}
	providerFacts, err := placedProvider.patchPrivilegedSitesV1(0x1000, providerTargets)
	if err != nil {
		t.Fatalf("patch provider: %v", err)
	}
	if len(providerFacts) != 1 || providerFacts[0].DecodedTargetLinkVAddr != 0x8000 {
		t.Fatalf("provider patch facts = %#v", providerFacts)
	}
	coordinatorTargets := map[runtimeobjecttrust.PrivilegedTargetKindV1]uint64{
		runtimeobjecttrust.TargetPrivateFreezeHelperCodeV1: 0x1000,
	}
	coordinatorFacts, err := placedCoordinator.patchPrivilegedSitesV1(0x2000, coordinatorTargets)
	if err != nil {
		t.Fatalf("patch coordinator: %v", err)
	}
	if len(coordinatorFacts) != 1 || coordinatorFacts[0].DecodedTargetLinkVAddr != 0x1000 {
		t.Fatalf("coordinator patch facts = %#v", coordinatorFacts)
	}
	if err := invocation.closeSuccessV1(); err != nil {
		t.Fatalf("close invocation: %v", err)
	}
	if _, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.providerPermit,
		wires[0],
		declarations[0],
	); err == nil || !strings.Contains(err.Error(), "RTM1018") {
		t.Fatalf("post-close construction error = %v", err)
	}
}

func TestRuntimeObjectManifestV1FailureRevokesRemainingPermitsAndCloses(t *testing.T) {
	manifest, wires, declarations := testRuntimeTrustInputsV1(t)
	invocation, err := newLinkInvocationV1(manifest, runtimeobjecttrust.ProfileStandalone)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.providerPermit,
		wires[0],
		declarations[0],
	); err != nil {
		t.Fatal(err)
	}
	invocation.closeFailureV1()
	if _, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.coordinatorPermit,
		wires[2],
		declarations[2],
	); err == nil || !strings.Contains(err.Error(), "RTM1018") {
		t.Fatalf("revoked permit error = %v", err)
	}
}

func testRuntimeTrustInputsV1(
	t *testing.T,
) (runtimeobjecttrust.ManifestV1, [][]byte, []runtimeobjecttrust.RuntimeTrustDeclarationV1) {
	t.Helper()
	roles := []runtimeobjecttrust.RoleV1{
		runtimeobjecttrust.RoleMemrtProvider,
		runtimeobjecttrust.RoleMemrtProvider,
		runtimeobjecttrust.RoleLifecycleCoordinator,
		runtimeobjecttrust.RoleLifecycleCoordinator,
	}
	profiles := []runtimeobjecttrust.ProfileV1{
		runtimeobjecttrust.ProfileStandalone,
		runtimeobjecttrust.ProfileKernelCombined,
		runtimeobjecttrust.ProfileStandalone,
		runtimeobjecttrust.ProfileKernelCombined,
	}
	wires := make([][]byte, 4)
	declarations := make([]runtimeobjecttrust.RuntimeTrustDeclarationV1, 4)
	entries := make([]runtimeobjecttrust.ManifestEntryV1, 4)
	sites := make([]runtimeobjecttrust.PrivilegedSiteV1, 4)
	for index := range entries {
		profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
		if err != nil {
			t.Fatal(err)
		}
		code := []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0}
		site := runtimeobjecttrust.PrivilegedSiteV1{
			EntryIndex: uint32(index), SiteOrdinal: 0,
			SourceSection:     runtimeobjecttrust.SourceSectionCodeV1,
			PatchKind:         runtimeobjecttrust.PatchX64LEAR11RIPRel32V1,
			InstructionOffset: 0, PatchOffset: 3, PatchWidth: 4,
			TargetKind:       runtimeobjecttrust.TargetLifecycleProfileV1,
			Formula:          runtimeobjecttrust.FormulaSPlusAMinusPNextV1,
			InstructionBytes: 7, DisplacementOffset: 3,
			AccessClass: runtimeobjecttrust.AccessImmutableFieldReadV1,
			AccessBytes: 4, InstructionTemplate: runtimeobjecttrust.LEATemplateDigestV1,
		}
		if roles[index] == runtimeobjecttrust.RoleLifecycleCoordinator {
			code = []byte{0xe8, 0, 0, 0, 0, 0xc3}
			site.PatchKind = runtimeobjecttrust.PatchX64CallRel32V1
			site.PatchOffset = 1
			site.PatchWidth = 4
			site.TargetKind = runtimeobjecttrust.TargetPrivateFreezeHelperCodeV1
			site.InstructionBytes = 5
			site.DisplacementOffset = 1
			site.AccessClass = runtimeobjecttrust.AccessFreezeTransactionCallV1
			site.AccessBytes = 0
			site.InstructionTemplate = runtimeobjecttrust.CallTemplateDigestV1
		}
		if index == 3 {
			code = append(code, 0x0f, 0x05, 0xc3)
		}
		object := &tobj.Object{
			Target: "linux-x64", Module: runtimeobjecttrust.ModuleForRoleV1(roles[index]),
			CompilerVersion: "test", RequirementProfile: &profile, Code: code,
			Symbols: []tobj.Symbol{{
				Name: "trusted_entry", Section: tobj.SymbolSectionCodeV1, Offset: 0,
			}},
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			t.Fatal(err)
		}
		wires[index] = wire
		table, err := tobj.ObjectContractTableBytesV1(profile)
		if err != nil {
			t.Fatal(err)
		}
		declaration := runtimeobjecttrust.RuntimeTrustDeclarationV1{
			Role: roles[index], Profile: profiles[index], Target: runtimeobjecttrust.TargetLinuxX64,
			GeneratorVersion: 1, RequirementBits: uint64(profile.Requirements), ObjectTableImage: table,
		}
		declarations[index] = declaration
		declarationDigest, err := runtimeobjecttrust.DeclarationDigestV1(declaration)
		if err != nil {
			t.Fatal(err)
		}
		targetDigest, err := runtimeobjecttrust.ClosedTargetSetDigestCheckedV1(roles[index], nil)
		if err != nil {
			t.Fatal(err)
		}
		sites[index] = site
		entries[index] = runtimeobjecttrust.ManifestEntryV1{
			Role: roles[index], Profile: profiles[index], Target: runtimeobjecttrust.TargetLinuxX64,
			Module: runtimeobjecttrust.ModuleForRoleV1(roles[index]), GeneratorVersion: 1,
			TransformVersion: 1, CodeBytes: uint32(len(code)),
			ObjectTableImageBytes: uint32(len(table)), PrivilegedSiteFirst: uint32(index),
			PrivilegedSiteCount: 1, RequirementBits: uint64(profile.Requirements),
			PreinjectionWireBytes: uint64(len(wire)), CodeDigest: sha256.Sum256(code),
			RDataDigest: sha256.Sum256(nil), DataDigest: sha256.Sum256(nil),
			ObjectTableImageDigest: sha256.Sum256(table),
			OrdinaryRelocDigest:    runtimeobjecttrust.OrdinaryRelocationDigestV1(nil),
			PrivilegedSiteDigest: runtimeobjecttrust.PrivilegedSiteDigestV1(
				[]runtimeobjecttrust.PrivilegedSiteV1{site},
			),
			PreinjectionWireDigest: sha256.Sum256(wire), AllowedTargetSetDigest: targetDigest,
			DeclarationDigest: declarationDigest,
		}
		if index == 3 {
			entries[index].EvidenceStopSyscallOffset = 6
		}
	}
	manifest := runtimeobjecttrust.ManifestV1{
		Target:                             runtimeobjecttrust.TargetLinuxX64,
		ToolchainContractDigest:            sha256.Sum256([]byte("toolchain")),
		ArchitectureContractDigest:         runtimeobjecttrust.ArchitectureContractDigestV1,
		ObjectContractRegistrySchemaDigest: sha256.Sum256([]byte("registry")),
		ProducerSetDigest:                  sha256.Sum256([]byte("producer")),
		Entries:                            entries, Sites: sites,
	}
	raw, err := runtimeobjecttrust.MarshalManifestV1(manifest)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := runtimeobjecttrust.ParseManifestV1(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed, wires, declarations
}

func TestRuntimeObjectManifestV1PrivilegedRelocationBounds(t *testing.T) {
	if got, err := checkedPrivilegedDisplacementV1(uint64(1<<31)+3, 0, 0); err != nil ||
		got != 1<<31-1 {
		t.Fatalf("upper bound: %v", err)
	}
	if _, err := checkedPrivilegedDisplacementV1(uint64(1<<31)+4, 0, 0); err == nil ||
		!strings.Contains(err.Error(), "RTM1008") {
		t.Fatalf("upper overflow error = %v", err)
	}
	if got, err := checkedPrivilegedDisplacementV1(0, 0, uint64(1<<31)-4); err != nil ||
		got != -1<<31 {
		t.Fatalf("lower bound = %d/%v", got, err)
	}
	if _, err := checkedPrivilegedDisplacementV1(0, 0, uint64(1<<31)-3); err == nil ||
		!strings.Contains(err.Error(), "RTM1008") {
		t.Fatalf("lower overflow error = %v", err)
	}
	var encoded [4]byte
	negativeFour := int32(-4)
	binary.LittleEndian.PutUint32(encoded[:], uint32(negativeFour))
	if got := int32(binary.LittleEndian.Uint32(encoded[:])); got != -4 {
		t.Fatalf("signed encoding = %d", got)
	}
}

func TestRuntimeObjectManifestV1ClosedOrdinaryRelocationsUseSelectedProvenance(t *testing.T) {
	providerContract := sha256.Sum256([]byte("provider-contract"))
	providerCallABI := sha256.Sum256([]byte("provider-call-abi"))
	newLink := func() runtimeTrustOrdinaryLinkV1 {
		invocation := &linkInvocationV1{
			profile: runtimeobjecttrust.ProfileStandalone,
		}
		invocation.providerPermit = &rolePermitV1{
			invocation: invocation, role: runtimeobjecttrust.RoleMemrtProvider, entryIndex: 0,
		}
		invocation.coordinatorPermit = &rolePermitV1{
			invocation: invocation, role: runtimeobjecttrust.RoleLifecycleCoordinator, entryIndex: 2,
		}
		provider := &placedRuntimeUnitV1{
			invocation: invocation,
			entry: runtimeobjecttrust.ManifestEntryV1{
				Role: runtimeobjecttrust.RoleMemrtProvider, Profile: runtimeobjecttrust.ProfileStandalone,
				Target: runtimeobjecttrust.TargetLinuxX64,
			},
			entryIndex: 0,
			declaration: runtimeobjecttrust.RuntimeTrustDeclarationV1{
				Role: runtimeobjecttrust.RoleMemrtProvider, Profile: runtimeobjecttrust.ProfileStandalone,
				Target: runtimeobjecttrust.TargetLinuxX64,
				ClosedTargets: []runtimeobjecttrust.ClosedTargetV1{{
					Namespace:     runtimeobjecttrust.ClosedTargetNamespaceLocalV1,
					RelocKindMask: 1 << 7,
					Name:          "provider_data",
					UseMask:       runtimeobjecttrust.ClosedTargetUseDataV1,
				}},
			},
			symbols: []tobj.Symbol{
				{
					Name: "provider_entry", Section: tobj.SymbolSectionCodeV1, Offset: 4,
					HasSignature: true, HasContractDigest: true, ContractDigest: providerContract,
					HasCallABIDigest: true, CallABIDigest: providerCallABI,
				},
				{Name: "provider_data", Section: tobj.SymbolSectionDataV1, Offset: 2},
			},
			relocations: []tobj.Reloc{{Kind: tobj.RelocDataDisp32, At: 0, Name: "provider_data"}},
			Code:        []byte{0, 0, 0, 0, 0xc3},
			Data:        make([]byte, 8),
		}
		coordinator := &placedRuntimeUnitV1{
			invocation: invocation,
			entry: runtimeobjecttrust.ManifestEntryV1{
				Role:    runtimeobjecttrust.RoleLifecycleCoordinator,
				Profile: runtimeobjecttrust.ProfileStandalone,
				Target:  runtimeobjecttrust.TargetLinuxX64,
			},
			entryIndex: 2,
			declaration: runtimeobjecttrust.RuntimeTrustDeclarationV1{
				Role:    runtimeobjecttrust.RoleLifecycleCoordinator,
				Profile: runtimeobjecttrust.ProfileStandalone,
				Target:  runtimeobjecttrust.TargetLinuxX64,
				ClosedTargets: []runtimeobjecttrust.ClosedTargetV1{{
					Namespace:     runtimeobjecttrust.ClosedTargetNamespaceOtherRoleV1,
					RelocKindMask: 1, Name: "provider_entry", UseMask: runtimeobjecttrust.ClosedTargetUseCallV1,
					ContractDigest: providerContract, CallABIDigest: providerCallABI,
				}},
			},
			relocations: []tobj.Reloc{{Kind: tobj.RelocCallRel32, At: 1, Name: "provider_entry"}},
			Code:        []byte{0xe8, 0, 0, 0, 0, 0xc3},
		}
		provider.patchState.Store(outputUnpatchedV1)
		coordinator.patchState.Store(outputUnpatchedV1)
		return runtimeTrustOrdinaryLinkV1{
			Provider: runtimeTrustUnitLocationV1{
				Unit: provider, CodeVAddr: 0x1000, RDataVAddr: 0x3000, DataVAddr: 0x5000,
			},
			Coordinator: runtimeTrustUnitLocationV1{
				Unit: coordinator, CodeVAddr: 0x2000, RDataVAddr: 0x4000, DataVAddr: 0x6000,
			},
		}
	}

	link := newLink()
	if err := patchRuntimeTrustOrdinaryRelocationsV1(link); err != nil {
		t.Fatalf("patch closed relocations: %v", err)
	}
	providerGot := int32(binary.LittleEndian.Uint32(link.Provider.Unit.Code[:4]))
	providerWant := int32(0x3ffe)
	if providerGot != providerWant {
		t.Fatalf("provider data displacement = %d, want %d", providerGot, providerWant)
	}
	coordinatorGot := int32(binary.LittleEndian.Uint32(link.Coordinator.Unit.Code[1:5]))
	coordinatorWant := int32(-0x1001)
	if coordinatorGot != coordinatorWant {
		t.Fatalf("coordinator call displacement = %d, want %d", coordinatorGot, coordinatorWant)
	}

	wrongOrigin := newLink()
	wrongOrigin.Provider.Unit.invocation = &linkInvocationV1{}
	if err := patchRuntimeTrustOrdinaryRelocationsV1(wrongOrigin); err == nil ||
		!strings.Contains(err.Error(), "RTM1016") {
		t.Fatalf("cross-invocation provider error = %v", err)
	}

	wrongContract := newLink()
	wrongContract.Provider.Unit.symbols[0].ContractDigest[0] ^= 0xff
	if err := patchRuntimeTrustOrdinaryRelocationsV1(wrongContract); err == nil ||
		!strings.Contains(err.Error(), "RTM1016") {
		t.Fatalf("provider contract error = %v", err)
	}

	nonzeroPlaceholder := newLink()
	nonzeroPlaceholder.Provider.Unit.Code[0] = 1
	if err := patchRuntimeTrustOrdinaryRelocationsV1(nonzeroPlaceholder); err == nil ||
		!strings.Contains(err.Error(), "RTM1007") {
		t.Fatalf("ordinary placeholder error = %v", err)
	}
}
