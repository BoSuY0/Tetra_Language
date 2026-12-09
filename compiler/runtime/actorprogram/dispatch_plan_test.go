package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"sort"
	"testing"
	"tetra_language/compiler/runtime/runtimeabi"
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

func dispatchFixtureForTestV3(t *testing.T, kinds []EntryKindV1) (RegistryV1, DispatchBindingV3) {
	t.Helper()
	r := dispatchRegistryForKindsV2(t, kinds)
	b := DispatchBindingV3{DispatchSectionAddress: 0x400000,
		RegistryAddress: 0x20000000, ProviderSectionAddress: 0x600000,
	}
	b.LeafSectionAddress = b.DispatchSectionAddress +
		uint64(DispatchSectionBytesV2(r.Header.ActorRowCount, r.Header.TaskRowCount))
	d, err := BuildLeafDirectoryV2(r, b.LeafSectionAddress, b.RegistryAddress,
		leafCodesForTestV2(r, b.LeafSectionAddress, b.RegistryAddress))
	if err != nil {
		t.Fatal(err)
	}
	p := mustProviderDirectoryForTestV2(t)
	b.LeafDirectoryBytes, b.LeafSectionBytes = d.Bytes, d.Code
	b.ProviderDirectoryBytes, b.ProviderSectionBytes = p.Bytes, p.Code
	return r, b
}

func TestDispatchPlanV3BalancedTreeAndVersionedProof(t *testing.T) {
	for _, kinds := range [][]EntryKindV1{nil, {1}, {2}, {1, 2, 1},
		repeatedDispatchKindsV2(MaxRowsV1, 1),
		append([]EntryKindV1{1}, repeatedDispatchKindsV2(MaxRowsV1-1, 2)...)} {
		t.Run(fmt.Sprintf("rows%d_first%v", len(kinds), kinds[:minLengthV3(len(kinds))]),
			func(t *testing.T) {
				r, b := dispatchFixtureForTestV3(t, kinds)
				plan, err := BuildDispatchPlanV3(r, b)
				if err != nil {
					t.Fatal(err)
				}
				if err := ValidateDispatchPlanV3(r, plan, b); err != nil {
					t.Fatal(err)
				}
				if len(plan.Rel32Sites) != len(kinds)*3+2 || plan.MaxComparisons > 13 ||
					len(plan.Code) > 94256 {
					t.Fatal("bounded dispatch geometry differs")
				}
				checkDispatchProofV3(t, r, plan)
				leaves, err := ParseLeafDirectoryV2(b.LeafDirectoryBytes, b.LeafSectionBytes,
					r, b.LeafSectionAddress, b.RegistryAddress)
				if err != nil {
					t.Fatal(err)
				}
				ids := []uint32{0, FirstEntryIDV1 - 1, LastEntryIDV1 + 1, math.MaxUint32}
				for _, row := range r.Rows {
					ids = append(ids, row.EntryID)
				}
				for _, kind := range []EntryKindV1{1, 2} {
					for _, id := range ids {
						leaf, ok := leaves.Row(id)
						want := uint64(0)
						if ok && leaf.EntryKind == kind {
							want = b.LeafSectionAddress + leaf.LeafOffset
						}
						got := walkDispatchForTestV3(t, plan, b, kind, id)
						if got != want {
							t.Fatalf("kind%d id%x target%x want%x", kind, id, got, want)
						}
					}
				}
				poison := r
				poison.Rows = append([]RowV1(nil), r.Rows...)
				poison.Header.ActorRowCount = math.MaxUint32
				if len(poison.Rows) != 0 {
					poison.Rows[0].EntryID++
				}
				fresh, err := BuildDispatchPlanV3(poison, b)
				if err != nil || !reflect.DeepEqual(plan, fresh) {
					t.Fatal("mutable registry metadata controlled the canonical bytes")
				}
			})
	}
}

func minLengthV3(length int) int {
	if length == 0 {
		return 0
	}
	return 1
}

func checkDispatchProofV3(t *testing.T, r RegistryV1, plan DispatchPlanV3) {
	t.Helper()
	preimage := []byte("tetra.actor-task-program-dispatch-plan.provider-bound.linux-x64.v3\x00")
	preimage = append(preimage, plan.ProviderDigest[:]...)
	preimage = append(preimage, plan.LeafDirectoryDigest[:]...)
	for _, role := range []DispatchRoleV3{3, 4} {
		abi, _ := DispatchRoleCallABIDigestV3(role)
		preimage = append(preimage, abi[:]...)
	}
	preimage = binary.LittleEndian.AppendUint32(preimage, r.Header.ActorRowCount)
	preimage = append(preimage, plan.ActorTreeEncoding...)
	preimage = binary.LittleEndian.AppendUint32(preimage, r.Header.TaskRowCount)
	preimage = append(preimage, plan.TaskTreeEncoding...)
	if sha256.Sum256(preimage) != plan.PlanDigest ||
		!bytes.Equal(plan.Proof[:32], plan.PlanDigest[:]) ||
		!bytes.Equal(plan.Proof[32:], r.Header.RegistryDigest[:]) {
		t.Fatal("independent provider/ABI/tree proof mismatch")
	}
	for i, row := range r.Rows {
		abi, _ := leafCallABIDigestV3(row.Kind)
		input := []byte("tetra.actor-task-program-dispatch-case.v2\x00")
		input = binary.LittleEndian.AppendUint32(input, row.EntryID)
		input = binary.LittleEndian.AppendUint16(input, uint16(row.Kind))
		input = binary.LittleEndian.AppendUint16(input, row.SpawnOperation)
		input = append(input, row.EntrySymbolDigest[:]...)
		input = append(input, abi[:]...)
		input = append(input, row.RowDigest[:]...)
		if sha256.Sum256(input) != plan.Cases[i].Digest {
			t.Fatal("independent case digest mismatch")
		}
	}
}

func walkDispatchForTestV3(
	t *testing.T, plan DispatchPlanV3, b DispatchBindingV3, kind EntryKindV1, id uint32,
) uint64 {
	t.Helper()
	slice := plan.ActorSlice
	if kind == EntryKindTaskV1 {
		slice = plan.TaskSlice
	}
	offset := slice.StartOffset
	for depth := 0; depth <= 13; depth++ {
		if offset == slice.FailureOffset {
			return 0
		}
		if depth == 13 || offset < slice.StartOffset || offset+23 > slice.FailureOffset {
			t.Fatal("tree exceeded its comparison or owned extent bound")
		}
		node := plan.Code[offset:][:23]
		if !bytes.Equal(node[:2], []byte{0x81, 0xff}) ||
			!bytes.Equal(node[6:8], []byte{0x0f, 0x84}) ||
			!bytes.Equal(node[12:14], []byte{0x0f, 0x82}) || node[18] != 0xe9 {
			t.Fatal("unexpected direct-tree grammar")
		}
		pivot := binary.LittleEndian.Uint32(node[2:6])
		field := 19
		if id == pivot {
			field = 8
		} else if id < pivot {
			field = 14
		}
		delta := int64(int32(binary.LittleEndian.Uint32(node[field:])))
		target := uint64(int64(b.DispatchSectionAddress+uint64(offset)+uint64(field+4)) + delta)
		if id == pivot {
			return target
		}
		if target < b.DispatchSectionAddress || target-b.DispatchSectionAddress > math.MaxUint32 {
			t.Fatal("non-leaf branch escaped dispatcher")
		}
		offset = uint32(target - b.DispatchSectionAddress)
	}
	t.Fatal("unreachable traversal limit")
	return 0
}

func TestDispatchPlanV3RejectsSubstitutionAndMutations(t *testing.T) {
	r, b := dispatchFixtureForTestV3(t, []EntryKindV1{1, 2, 1})
	plan, err := BuildDispatchPlanV3(r, b)
	if err != nil {
		t.Fatal(err)
	}
	for i := range plan.Code {
		bad := plan.Clone()
		bad.Code[i] ^= 1
		if ValidateDispatchPlanV3(r, bad, b) == nil {
			t.Fatalf("accepted Code byte %d", i)
		}
	}
	for _, mutate := range []func(*DispatchPlanV3){
		func(p *DispatchPlanV3) { p.Proof[0] ^= 1 },
		func(p *DispatchPlanV3) { p.PlanDigest[0] ^= 1 },
		func(p *DispatchPlanV3) { p.ProviderDigest[0] ^= 1 },
		func(p *DispatchPlanV3) { p.LeafDirectoryDigest[0] ^= 1 },
		func(p *DispatchPlanV3) { p.ActorTreeEncoding[0] ^= 1 },
		func(p *DispatchPlanV3) { p.TaskTreeEncoding[0] ^= 1 },
		func(p *DispatchPlanV3) { p.ActorSlice.RowCount++ },
		func(p *DispatchPlanV3) { p.TaskSlice.FailureOffset++ },
		func(p *DispatchPlanV3) { p.MaxComparisons++ },
		func(p *DispatchPlanV3) { p.Cases[0].Digest[0] ^= 1 },
		func(p *DispatchPlanV3) { p.Rel32Sites[0].TargetAddress++ },
	} {
		bad := plan.Clone()
		mutate(&bad)
		if ValidateDispatchPlanV3(r, bad, b) == nil {
			t.Fatal("accepted metadata substitution")
		}
	}
	for _, mutate := range []func(*DispatchBindingV3){
		func(b *DispatchBindingV3) { b.ProviderDirectoryBytes[128+56] ^= 1 },
		func(b *DispatchBindingV3) { b.ProviderSectionBytes[0] ^= 1 },
		func(b *DispatchBindingV3) { b.LeafDirectoryBytes[128+96] ^= 1 },
		func(b *DispatchBindingV3) { b.LeafSectionBytes[0] ^= 1 },
		func(b *DispatchBindingV3) { b.DispatchSectionAddress++ },
		func(b *DispatchBindingV3) { b.DispatchSectionAddress = math.MaxUint64 &^ 15 },
		func(b *DispatchBindingV3) { b.ProviderSectionAddress = b.DispatchSectionAddress },
		func(b *DispatchBindingV3) { b.ProviderSectionAddress = b.RegistryAddress },
		func(b *DispatchBindingV3) { b.ProviderSectionAddress = math.MaxUint64 &^ 15 },
		func(b *DispatchBindingV3) { b.LeafSectionAddress += 16 },
	} {
		bad := b.Clone()
		mutate(&bad)
		if _, err := BuildDispatchPlanV3(r, bad); err == nil {
			t.Fatal("accepted changed or overlapping bound payload")
		}
	}
	oldProviders := dispatchProviderFixtureV2(t, b.ProviderSectionAddress)
	oldLeaves, err := BuildFixtureLeafSectionV2(r, b.LeafSectionAddress, b.RegistryAddress)
	if err != nil {
		t.Fatal(err)
	}
	for _, predecessor := range []string{"provider", "leaf"} {
		bad := b.Clone()
		if predecessor == "provider" {
			bad.ProviderDirectoryBytes, bad.ProviderSectionBytes = oldProviders.Bytes, oldProviders.Code
		} else {
			bad.LeafDirectoryBytes, bad.LeafSectionBytes = oldLeaves.Bytes, oldLeaves.Code
		}
		if _, err := BuildDispatchPlanV3(r, bad); err == nil {
			t.Fatalf("accepted predecessor %s payload", predecessor)
		}
	}
	if _, err := BuildDispatchPlanV2(r, DispatchBindingV2(b)); err == nil {
		t.Fatal("predecessor accepted successor payloads")
	}
	if err := ValidateDispatchPlanV3(r, plan, b); err != nil {
		t.Fatalf("mutation leaked through clones: %v", err)
	}
}
