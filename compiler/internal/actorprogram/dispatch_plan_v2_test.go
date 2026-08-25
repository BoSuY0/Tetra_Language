package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestDispatchPlanV2GoldenDirectRel32AndProof(t *testing.T) {
	tests := []struct {
		name         string
		kinds        []EntryKindV1
		sectionBytes int
		rootID       uint32
	}{
		{"empty", nil, 32, 0},
		{"one actor", []EntryKindV1{EntryKindActorV1}, 64, FirstEntryIDV1},
		{"one each", []EntryKindV1{EntryKindActorV1, EntryKindTaskV1}, 96, 0},
		{"two actors", []EntryKindV1{EntryKindActorV1, EntryKindActorV1}, 80, FirstEntryIDV1 + 1},
		{"maximum actors", repeatedDispatchKindsV2(MaxRowsV1, EntryKindActorV1), 94_240, 0x1800},
		{
			"maximum mixed",
			append(
				[]EntryKindV1{EntryKindActorV1},
				repeatedDispatchKindsV2(MaxRowsV1-1, EntryKindTaskV1)...,
			),
			94_256,
			0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			registry := dispatchRegistryForKindsV2(t, tc.kinds)
			const (
				dispatchAddress = uint64(0x0040_0000)
				registryAddress = uint64(0x2000_0000)
				providerAddress = uint64(0x0060_0000)
			)
			if got := DispatchSectionBytesV2(
				registry.Header.ActorRowCount,
				registry.Header.TaskRowCount,
			); got != tc.sectionBytes {
				t.Fatalf("dispatch section bytes = %d, want %d", got, tc.sectionBytes)
			}
			leafAddress := dispatchAddress + uint64(tc.sectionBytes)
			leaves, err := BuildFixtureLeafSectionV2(
				registry,
				leafAddress,
				registryAddress,
			)
			if err != nil {
				t.Fatalf("BuildFixtureLeafSectionV2: %v", err)
			}
			providers := dispatchProviderFixtureV2(t, providerAddress)
			plan, err := BuildDispatchPlanV2(registry, DispatchBindingV2{
				DispatchSectionAddress: dispatchAddress,
				RegistryAddress:        registryAddress,
				ProviderSectionAddress: providerAddress,
				ProviderDirectoryBytes: providers.Bytes,
				ProviderSectionBytes:   providers.Code,
				LeafSectionAddress:     leafAddress,
				LeafDirectoryBytes:     leaves.Bytes,
				LeafSectionBytes:       leaves.Code,
			})
			if err != nil {
				t.Fatalf("BuildDispatchPlanV2: %v", err)
			}
			if err := ValidateDispatchPlanV2(registry, plan, DispatchBindingV2{
				DispatchSectionAddress: dispatchAddress,
				RegistryAddress:        registryAddress,
				ProviderSectionAddress: providerAddress,
				ProviderDirectoryBytes: providers.Bytes,
				ProviderSectionBytes:   providers.Code,
				LeafSectionAddress:     leafAddress,
				LeafDirectoryBytes:     leaves.Bytes,
				LeafSectionBytes:       leaves.Code,
			}); err != nil {
				t.Fatalf("ValidateDispatchPlanV2: %v", err)
			}
			if len(plan.Code) != tc.sectionBytes {
				t.Fatalf("Code bytes = %d, want %d", len(plan.Code), tc.sectionBytes)
			}
			if got, want := len(plan.Rel32Sites), 3*len(tc.kinds)+2; got != want {
				t.Fatalf("rel32 sites = %d, want %d", got, want)
			}
			if plan.MaxComparisons > 13 {
				t.Fatalf("comparison bound = %d", plan.MaxComparisons)
			}
			if !bytes.Equal(plan.Proof[0:32], plan.PlanDigest[:]) ||
				!bytes.Equal(plan.Proof[32:64], registry.Header.RegistryDigest[:]) {
				t.Fatal("proof does not bind plan and unchanged registry")
			}
			if tc.rootID != 0 {
				if got := binary.LittleEndian.Uint32(plan.Code[2:6]); got != tc.rootID {
					t.Fatalf("root ID = %#x, want %#x", got, tc.rootID)
				}
			}
			if len(tc.kinds) == MaxRowsV1 {
				if got := len(plan.ActorTreeEncoding) + len(plan.TaskTreeEncoding); got != 172_034 {
					t.Fatalf("canonical tree bytes = %d, want 172034", got)
				}
				if got := len(plan.Rel32Sites); got != 12_290 {
					t.Fatalf("maximum rel32 sites = %d, want 12290", got)
				}
			}
			for _, site := range plan.Rel32Sites {
				if site.Kind != DirectRel32EqualityV2 {
					continue
				}
				row, ok := leaves.Row(site.EntryID)
				if !ok {
					t.Fatalf("equality site has no leaf row %#x", site.EntryID)
				}
				want := leafAddress + row.LeafOffset
				if site.TargetAddress != want {
					t.Fatalf("leaf target %#x = %#x, want %#x", site.EntryID, site.TargetAddress, want)
				}
			}
		})
	}
}

func TestDispatchPlanV2RejectsDirectEdgeAndDirectoryMutations(t *testing.T) {
	registry := dispatchRegistryForKindsV2(t, []EntryKindV1{
		EntryKindActorV1,
		EntryKindTaskV1,
		EntryKindActorV1,
	})
	const (
		dispatchAddress = uint64(0x0040_0000)
		registryAddress = uint64(0x2000_0000)
		providerAddress = uint64(0x0060_0000)
	)
	leafAddress := dispatchAddress + uint64(DispatchSectionBytesV2(
		registry.Header.ActorRowCount,
		registry.Header.TaskRowCount,
	))
	leaves, err := BuildFixtureLeafSectionV2(registry, leafAddress, registryAddress)
	if err != nil {
		t.Fatal(err)
	}
	providers := dispatchProviderFixtureV2(t, providerAddress)
	binding := DispatchBindingV2{
		DispatchSectionAddress: dispatchAddress,
		RegistryAddress:        registryAddress,
		ProviderSectionAddress: providerAddress,
		ProviderDirectoryBytes: providers.Bytes,
		ProviderSectionBytes:   providers.Code,
		LeafSectionAddress:     leafAddress,
		LeafDirectoryBytes:     leaves.Bytes,
		LeafSectionBytes:       leaves.Code,
	}
	plan, err := BuildDispatchPlanV2(registry, binding)
	if err != nil {
		t.Fatal(err)
	}

	mutations := []struct {
		name   string
		mutate func(*DispatchPlanV2, *DispatchBindingV2)
	}{
		{"indirect opcode", func(plan *DispatchPlanV2, _ *DispatchBindingV2) {
			plan.Code[6] = 0xff
		}},
		{"wrong equality relocation", func(plan *DispatchPlanV2, _ *DispatchBindingV2) {
			plan.Code[8]++
		}},
		{"plan proof substitution", func(plan *DispatchPlanV2, _ *DispatchBindingV2) {
			plan.Proof[0]++
		}},
		{"leaf sentinel drift", func(_ *DispatchPlanV2, binding *DispatchBindingV2) {
			binding.LeafSectionBytes = append([]byte(nil), binding.LeafSectionBytes...)
			binding.LeafSectionBytes[10] = 0xcc
		}},
		{"provider substitution", func(_ *DispatchPlanV2, binding *DispatchBindingV2) {
			binding.ProviderSectionBytes = append([]byte(nil), binding.ProviderSectionBytes...)
			binding.ProviderSectionBytes[0] ^= 1
		}},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			badPlan := plan.Clone()
			badBinding := binding.Clone()
			tc.mutate(&badPlan, &badBinding)
			if err := ValidateDispatchPlanV2(registry, badPlan, badBinding); err == nil {
				t.Fatal("mutation accepted")
			}
		})
	}
}

func TestDirectRel32V2TrampolineLeafAndBounds(t *testing.T) {
	const trampolineAddress = uint64(0x0040_0000)
	raw, err := BuildProgramEntryTrampolineV2(
		trampolineAddress,
		trampolineAddress+0x100,
		trampolineAddress+0x200,
	)
	if err != nil {
		t.Fatalf("BuildProgramEntryTrampolineV2: %v", err)
	}
	wantPrefix := []byte{0xfc, 0x48, 0x83, 0xec, 0x08, 0xe8}
	if !bytes.Equal(raw[:6], wantPrefix) ||
		!bytes.Equal(raw[10:13], []byte{0x89, 0xc7, 0xe8}) ||
		!bytes.Equal(raw[17:], []byte{0x48, 0x83, 0xc4, 0x08, 0xc3}) {
		t.Fatalf("trampoline bytes = %x", raw)
	}
	if err := ValidateProgramEntryTrampolineV2(
		raw[:],
		trampolineAddress,
		trampolineAddress+0x100,
		trampolineAddress+0x200,
	); err != nil {
		t.Fatalf("ValidateProgramEntryTrampolineV2: %v", err)
	}
	if _, err := DirectRel32V2(0, uint64(math.MaxInt32)+1); err == nil {
		t.Fatal("accepted positive rel32 overflow")
	}
	if _, err := DirectRel32V2(uint64(math.MaxInt32)+2, 0); err == nil {
		t.Fatal("accepted negative rel32 overflow")
	}
	if got, err := DirectRel32V2(100, 0); err != nil || got != -100 {
		t.Fatalf("negative rel32 = %d, %v", got, err)
	}
}

func TestLocatorV1ExactSelfZeroedDigestAndTail(t *testing.T) {
	locator := validRuntimeLocatorForTestV1()
	page, err := locator.PageBytes()
	if err != nil {
		t.Fatalf("PageBytes: %v", err)
	}
	if len(page) != RuntimeLocatorPageBytesV1 {
		t.Fatalf("page bytes = %d", len(page))
	}
	if !allZeroV1(page[720:]) {
		t.Fatal("locator required-zero tail is not zero")
	}
	wantPreimage := append(
		[]byte(RuntimeLocatorContentDomainV1),
		page[:RuntimeLocatorBytesV1]...,
	)
	digestOffset := len(RuntimeLocatorContentDomainV1) + 688
	zeroBytesForTestV1(wantPreimage[digestOffset : digestOffset+32])
	wantDigest := sha256.Sum256(wantPreimage)
	if !bytes.Equal(page[688:720], wantDigest[:]) {
		t.Fatal("locator content digest does not use the self-zero rule")
	}
	parsed, err := ParseRuntimeLocatorPageV1(page)
	if err != nil {
		t.Fatalf("ParseRuntimeLocatorPageV1: %v", err)
	}
	if parsed != locator {
		t.Fatalf("locator round trip differs\n got: %#v\nwant: %#v", parsed, locator)
	}

	for _, offset := range []int{16, 352, 688, 720, RuntimeLocatorPageBytesV1 - 1} {
		bad := append([]byte(nil), page...)
		bad[offset] ^= 1
		if _, err := ParseRuntimeLocatorPageV1(bad); err == nil {
			t.Fatalf("accepted locator mutation at %d", offset)
		}
	}
}

func dispatchRegistryForKindsV2(t *testing.T, kinds []EntryKindV1) RegistryV1 {
	t.Helper()
	actorInput := mustProgramInputV1(t, testEntryDefinitionV1(t, EntryKindActorV1, "dispatch-actor"))
	taskInput := mustProgramInputV1(t, testEntryDefinitionV1(t, EntryKindTaskV1, "dispatch-task"))
	authority, err := CurrentAuthorityV1()
	if err != nil {
		t.Fatal(err)
	}
	rowImages := make([][]byte, len(kinds))
	for index, kind := range kinds {
		template := actorInput.RowBytes
		if kind == EntryKindTaskV1 {
			template = taskInput.RowBytes
		}
		row := make([]byte, RowBytesV1)
		copy(row, template)
		unique := sha256.Sum256([]byte(fmt.Sprintf("dispatch-row-%08d", index)))
		copy(row[96:128], unique[:])
		key := digestWithDomainV1(sha256.Sum256, ProgramKeyDigestDomainV1, row[4:384])
		copy(row[384:416], key[:])
		rowImages[index] = row
	}
	sort.Slice(rowImages, func(left, right int) bool {
		return bytes.Compare(rowImages[left][384:416], rowImages[right][384:416]) < 0
	})
	rows := make([]byte, len(kinds)*RowBytesV1)
	actorCount := uint32(0)
	for index, image := range rowImages {
		row := rows[index*RowBytesV1:][:RowBytesV1]
		copy(row, image)
		binary.LittleEndian.PutUint32(row[0:4], FirstEntryIDV1+uint32(index))
		if EntryKindV1(binary.LittleEndian.Uint16(row[6:8])) == EntryKindActorV1 {
			actorCount++
		}
		digest := digestWithDomainV1(sha256.Sum256, ProgramRowDigestDomainV1, row[:416])
		copy(row[416:448], digest[:])
	}
	header := make([]byte, HeaderBytesV1)
	copy(header[0:8], []byte(RegistryMagicV1))
	binary.LittleEndian.PutUint32(header[8:12], HeaderVersionV1)
	binary.LittleEndian.PutUint32(header[12:16], HeaderBytesV1)
	binary.LittleEndian.PutUint32(header[16:20], RowBytesV1)
	binary.LittleEndian.PutUint32(header[20:24], uint32(len(kinds)))
	binary.LittleEndian.PutUint32(header[24:28], actorCount)
	binary.LittleEndian.PutUint32(header[28:32], uint32(len(kinds))-actorCount)
	binary.LittleEndian.PutUint32(header[32:36], TargetIDV1)
	binary.LittleEndian.PutUint64(header[40:48], uint64(len(rows)))
	copy(header[80:112], authority.ActorEntryABIDigest[:])
	raw := append(header, rows...)
	digest := digestWithDomainV1(sha256.Sum256, RegistryDigestDomainV1, raw)
	copy(raw[48:80], digest[:])
	registry, err := ParseActorTaskProgramRegistryV1(raw)
	if err != nil {
		t.Fatalf("ParseActorTaskProgramRegistryV1: %v", err)
	}
	return registry
}

func dispatchProviderFixtureV2(t *testing.T, address uint64) ProviderDirectoryV1 {
	t.Helper()
	unit := testDigestV1("dispatch provider unit")
	providers := make([]ProviderCodeV1, ProviderRoleCountV1)
	for index := range providers {
		providers[index] = ProviderCodeV1{
			Role:                   ProviderRoleV1(index + 1),
			Code:                   []byte{0x31, 0xc0, 0xc3},
			SymbolIdentityDigest:   testDigestV1(fmt.Sprintf("provider symbol %d", index+1)),
			PreInjectionUnitDigest: unit,
			EdgeManifestDigest:     testDigestV1(fmt.Sprintf("provider edges %d", index+1)),
			EdgeCount:              1,
		}
	}
	actorTrampoline, err := BuildProgramEntryTrampolineV2(address, address+0x100, address+0x200)
	if err != nil {
		t.Fatal(err)
	}
	providers[0].Code = actorTrampoline[:]
	taskAddress := address + uint64(alignUp16V2(len(actorTrampoline)))
	taskTrampoline, err := BuildProgramEntryTrampolineV2(taskAddress, address+0x300, address+0x400)
	if err != nil {
		t.Fatal(err)
	}
	providers[1].Code = taskTrampoline[:]
	directory, err := BuildProviderDirectoryV1(providers)
	if err != nil {
		t.Fatalf("BuildProviderDirectoryV1: %v", err)
	}
	return directory
}

func validRuntimeLocatorForTestV1() RuntimeLocatorV1 {
	digest := func(label string) DigestV1 { return sha256.Sum256([]byte(label)) }
	authority, err := CurrentAuthorityV1()
	if err != nil {
		panic(err)
	}
	composite, err := parseDigestHexV1(
		runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex,
	)
	if err != nil {
		panic(err)
	}
	kind32 := digest("kind32")
	return RuntimeLocatorV1{
		ActorMappingBase:            0x4000_0000,
		ActorMappingGeneration:      1,
		CompositeLayoutDigest:       composite,
		IntegratedRuntimeDigest:     kind32,
		DirectoryControlGeneration:  2,
		ActorEntryControlGeneration: 3,
		TypedOwnerDirectoryLayoutDigest: runtimeabi.
			MemoryRuntimeTypedOwnerDirectoryLayoutDigest(),
		TicketArenaBase:               0x5000_0000,
		TicketLayoutDigest:            digest("ticket"),
		ActivationDescriptorDigest:    runtimeabi.ActivationDescriptorDigestBytesV1(),
		ExecutionKernelCombinedDigest: runtimeabi.ExecutionKernelCombinedDigestBytesV1(),
		ProgramRegistryBase:           0x6000_0000,
		ProgramRegistryBytes:          HeaderBytesV1 + 2*RowBytesV1,
		ProgramRegistryDigest:         digest("registry"),
		ProviderDirectoryBase:         0x7000_0000,
		ProviderDirectoryDigest:       digest("provider directory"),
		LeafDirectoryBase:             0x7000_1000,
		LeafDirectoryBytes:            LeafDirectoryHeaderBytesV1 + 2*LeafDirectoryRowBytesV1,
		LeafDirectoryDigest:           digest("leaf directory"),
		DispatchProofBase:             0x7000_2000,
		DispatchProofDigest:           digest("proof"),
		TargetNoteV2Base:              0x7000_3000,
		TargetNoteV2Digest:            digest("note"),
		ProviderBoundPlanV2Digest:     digest("plan"),
		CapabilityUnionDigest:         digest("union"),
		CallShapeTableDigest:          digest("shape"),
		ActorEntryABIDigest:           authority.ActorEntryABIDigest,
		ActorRuntimeIntegratedDigest:  kind32,
	}
}

func repeatedDispatchKindsV2(count int, kind EntryKindV1) []EntryKindV1 {
	result := make([]EntryKindV1, count)
	for index := range result {
		result[index] = kind
	}
	return result
}
