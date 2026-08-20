package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func runtimeTrustProviderFixtureV1(t *testing.T) *tobj.Object {
	t.Helper()
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	return provider
}

func TestRuntimeObjectManifestV1PlanAuthenticatesAndPatchesBothRoles(t *testing.T) {
	plan, err := PrepareRuntimeTrustPlanV1(
		runtimeobjecttrust.ProfileStandalone,
		runtimeTrustProviderFixtureV1(t),
	)
	if err != nil {
		t.Fatalf("PrepareRuntimeTrustPlanV1: %v", err)
	}
	roots, err := plan.RequirementRootsV1()
	if err != nil {
		t.Fatalf("RequirementRootsV1: %v", err)
	}
	if len(roots) != 2 {
		t.Fatalf("requirement roots = %d, want 2", len(roots))
	}

	profile := make([]byte, 256)
	configuration := make([]byte, 512)
	layout, err := plan.SectionLayoutV1(19, 37, 11, profile, configuration)
	if err != nil {
		t.Fatalf("SectionLayoutV1: %v", err)
	}
	if layout.ProviderCodeOffset%16 != 0 || layout.CoordinatorCodeOffset%16 != 0 ||
		layout.ProfileRDataOffset%64 != 0 || layout.ConfigurationRDataOffset%64 != 0 {
		t.Fatalf("runtime trust layout is not canonically aligned: %+v", layout)
	}

	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: []byte("ordinary-code-bytes"), RData: make([]byte, 37), Data: make([]byte, 11),
		ProfileBytes: profile, ConfigurationBytes: configuration,
		CodeVAddr: 0x4000_1000, RDataVAddr: 0x4000_4000, DataVAddr: 0x4000_6000,
		ControlVAddr: 0x4000_8000, EvidenceVAddr: 0x4000_9000,
		PlanVAddr:             0x4000_a000,
		CapabilityUnionDigest: sha256.Sum256([]byte("union")),
	})
	if err != nil {
		t.Fatalf("LinkV1: %v", err)
	}
	if len(linked.SelectedEntries) != 2 || len(linked.InjectionSites) == 0 {
		t.Fatalf(
			"linked trust facts are incomplete: entries=%d sites=%d",
			len(linked.SelectedEntries),
			len(linked.InjectionSites),
		)
	}
	if linked.SelectedEntries[0].Role != runtimeobjecttrust.RoleMemrtProvider ||
		linked.SelectedEntries[1].Role != runtimeobjecttrust.RoleLifecycleCoordinator {
		t.Fatalf(
			"selected role order = %d,%d, want provider,coordinator",
			linked.SelectedEntries[0].Role,
			linked.SelectedEntries[1].Role,
		)
	}
	for _, selected := range linked.SelectedEntries {
		if !selected.PermitConsumed || !selected.PlacementConsumed {
			t.Fatalf("entry %d did not consume its exact origin and placement", selected.EntryIndex)
		}
	}
	for _, site := range linked.InjectionSites {
		if site.FinalTargetLinkVAddr != site.DecodedTargetLinkVAddr {
			t.Fatalf("site %d target decode mismatch", site.SiteOrdinal)
		}
	}
	if _, err := plan.LinkV1(RuntimeTrustLinkInputV1{}); err == nil {
		t.Fatal("reused runtime trust plan was accepted")
	}
}

func TestRuntimeObjectManifestV1OrdinaryMemoryCallsBindOnlyAuthenticatedProvider(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	probe := &tobj.Object{
		Target: "linux-x64", Module: "probe",
		RequirementProfile: &profile,
		Code:               []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, At: 1,
			Name: runtimeabi.MemoryRuntimeInitV2Symbol,
		}},
	}
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileStandalone, provider)
	if err != nil {
		t.Fatal(err)
	}
	entryStub := []byte{0xe8, 0, 0, 0, 0, 0xc3}
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan,
		[]*tobj.Object{probe, provider},
		"main",
		entryStub,
		1,
		0,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	_, ordinaryProvider := ordinary.Symbols[runtimeabi.MemoryRuntimeInitV2Symbol]
	if ordinaryProvider {
		t.Fatal("ordinary link retained the replaceable Memory provider symbol")
	}
	profileBytes := make([]byte, 256)
	configurationBytes := make([]byte, 512)
	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: ordinary.Text, RData: ordinary.RData, Data: ordinary.Data,
		ProfileBytes: profileBytes, ConfigurationBytes: configurationBytes,
		CodeVAddr: 0x4000_1000, RDataVAddr: 0x4000_4000, DataVAddr: 0x4000_6000,
		ControlVAddr: 0x4000_8000, EvidenceVAddr: 0x4000_9000,
		PlanVAddr:             0x4000_a000,
		CapabilityUnionDigest: ordinary.CapabilityUnionDigest,
		OrdinaryResult:        ordinary,
	})
	if err != nil {
		t.Fatal(err)
	}
	callPatchAt := ordinary.Symbols["main"] + 1
	displacement := int32(binary.LittleEndian.Uint32(linked.Code[callPatchAt : callPatchAt+4]))
	target := int64(callPatchAt+4) + int64(displacement)
	trustedInit := -1
	for _, symbol := range plan.provider.symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeInitV2Symbol {
			trustedInit = linked.Layout.ProviderCodeOffset + int(symbol.Offset)
			break
		}
	}
	if trustedInit < 0 || target != int64(trustedInit) {
		t.Fatalf(
			"ordinary Memory call target = %d, want authenticated provider %d",
			target,
			trustedInit,
		)
	}
}

func TestRuntimeObjectManifestV1MaintenanceRootBindsAuthenticatedProviderData(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := memrt.BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "main",
		RequirementProfile: &profile,
		Code:               []byte{0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
	}
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileKernelCombined, provider)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan,
		[]*tobj.Object{mainObject, maintenance, provider},
		"main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3},
		1,
		0,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	maintenanceBase := -1
	for _, symbol := range maintenance.Symbols {
		if symbol.Section != tobj.SymbolSectionCodeV1 {
			continue
		}
		finalOffset, ok := ordinary.Symbols[symbol.Name]
		if ok {
			maintenanceBase = finalOffset - int(symbol.Offset)
			break
		}
	}
	privateRootPatchAt := -1
	for _, relocation := range maintenance.Relocs {
		if relocation.Name == runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 {
			privateRootPatchAt = maintenanceBase + int(relocation.At)
			break
		}
	}
	if maintenanceBase < 0 || privateRootPatchAt < 0 {
		t.Fatal("maintenance object lacks its authenticated private-root relocation")
	}
	profileBytes := make([]byte, 256)
	configurationBytes := make([]byte, 512)
	const codeVAddr = uint64(0x4000_1000)
	const dataVAddr = uint64(0x4000_6000)
	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: ordinary.Text, RData: ordinary.RData, Data: ordinary.Data,
		ProfileBytes: profileBytes, ConfigurationBytes: configurationBytes,
		CodeVAddr: codeVAddr, RDataVAddr: 0x4000_4000, DataVAddr: dataVAddr,
		ControlVAddr: 0x4000_8000, EvidenceVAddr: 0x4000_9000,
		PlanVAddr:             0x4000_a000,
		CapabilityUnionDigest: ordinary.CapabilityUnionDigest,
		OrdinaryResult:        ordinary,
	})
	if err != nil {
		t.Fatal(err)
	}
	rootLoadAt := privateRootPatchAt - 3
	if !bytes.Equal(
		linked.Code[rootLoadAt:privateRootPatchAt],
		[]byte{0x48, 0x8b, 0x3d},
	) {
		t.Fatalf(
			"maintenance root load opcode = %x, want mov rdi,[rip+disp32]",
			linked.Code[rootLoadAt:privateRootPatchAt],
		)
	}
	for offset, value := range linked.Code[privateRootPatchAt+4 : rootLoadAt+21] {
		if value != 0x90 {
			t.Fatalf("maintenance root load padding byte %d = %#x, want NOP", offset, value)
		}
	}
	displacement := int32(binary.LittleEndian.Uint32(
		linked.Code[privateRootPatchAt : privateRootPatchAt+4],
	))
	target := codeVAddr + uint64(privateRootPatchAt+4)
	if displacement >= 0 {
		target += uint64(displacement)
	} else {
		target -= uint64(-int64(displacement))
	}
	want := dataVAddr + uint64(linked.Layout.ProviderDataOffset)
	if target != want || linked.Layout.ProviderDataOffset < len(ordinary.Data) {
		t.Fatalf(
			"maintenance root target = %#x at data offset %d, want authenticated provider "+
				"%#x after ordinary data bytes %d",
			target,
			linked.Layout.ProviderDataOffset,
			want,
			len(ordinary.Data),
		)
	}
}

func TestRuntimeObjectManifestV1MaintenanceRootRejectsNoncanonicalLoad(t *testing.T) {
	code := []byte{
		0x49, 0x8d, 0x3d, 0, 0, 0, 0,
		0x48, 0x81, 0xc7, 0x3f, 0, 0, 0,
		0x48, 0x81, 0xe7, 0xc0, 0xff, 0xff, 0xff,
	}
	plan := &RuntimeTrustPlanV1{
		ordinaryBinding: &runtimeTrustOrdinaryBindingV1{
			deferredPrivateRoots: []int{3},
		},
	}
	err := plan.patchRuntimeTrustOrdinaryInputV1(
		RuntimeTrustLinkInputV1{
			Code: code, CodeVAddr: 0x4000_1000, DataVAddr: 0x4000_6000,
		},
		RuntimeTrustSectionLayoutV1{ProviderDataOffset: 0, DataBytes: 1},
		append([]byte(nil), code...),
	)
	if err == nil ||
		!strings.Contains(err.Error(), "RTM1007 placeholder_mismatch: private root load") {
		t.Fatalf("noncanonical private-root load error = %v", err)
	}
}

func TestRuntimeObjectManifestV1OrdinaryProviderBindingRejectsPostLinkMutation(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "main",
		RequirementProfile: &profile,
		Code:               []byte{0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
	}
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileStandalone, provider)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan,
		[]*tobj.Object{mainObject, provider},
		"main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3},
		1,
		0,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	ordinary.Text[ordinary.Symbols["main"]] ^= 1
	_, err = plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: ordinary.Text, RData: ordinary.RData, Data: ordinary.Data,
		ProfileBytes: make([]byte, 256), ConfigurationBytes: make([]byte, 512),
		CodeVAddr: 0x4000_1000, RDataVAddr: 0x4000_4000, DataVAddr: 0x4000_6000,
		ControlVAddr: 0x4000_8000, EvidenceVAddr: 0x4000_9000,
		PlanVAddr:             0x4000_a000,
		CapabilityUnionDigest: ordinary.CapabilityUnionDigest,
		OrdinaryResult:        ordinary,
	})
	if err == nil || !strings.Contains(err.Error(), "RTM1009 post_lto_mutation") {
		t.Fatalf("post-link ordinary mutation error = %v", err)
	}
}
