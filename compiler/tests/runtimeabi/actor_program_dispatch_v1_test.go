package runtimeabi_test

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorProgramDispatchV1ReconstructsEveryDirectLeafEdge(t *testing.T) {
	registry := actorProgramDispatchRegistryV1(t)
	const (
		dispatchAddress = uint64(0x0040_0000)
		registryAddress = uint64(0x2000_0000)
		providerAddress = uint64(0x0060_0000)
	)
	leafAddress := dispatchAddress + uint64(actorprogram.DispatchSectionBytesV2(
		registry.Header.ActorRowCount,
		registry.Header.TaskRowCount,
	))
	leaves, err := actorprogram.BuildFixtureLeafSectionV2(
		registry,
		leafAddress,
		registryAddress,
	)
	if err != nil {
		t.Fatalf("BuildFixtureLeafSectionV2: %v", err)
	}
	providers := actorProgramDispatchProvidersV1(t, providerAddress)
	binding := actorprogram.DispatchBindingV2{
		DispatchSectionAddress: dispatchAddress,
		RegistryAddress:        registryAddress,
		ProviderSectionAddress: providerAddress,
		ProviderDirectoryBytes: providers.Bytes,
		ProviderSectionBytes:   providers.Code,
		LeafSectionAddress:     leafAddress,
		LeafDirectoryBytes:     leaves.Bytes,
		LeafSectionBytes:       leaves.Code,
	}
	plan, err := actorprogram.BuildDispatchPlanV2(registry, binding)
	if err != nil {
		t.Fatalf("BuildDispatchPlanV2: %v", err)
	}
	if len(plan.Code) != 96 || plan.ActorSlice.StartOffset != 0 ||
		plan.ActorSlice.EndOffset != 34 || plan.TaskSlice.StartOffset != 48 ||
		plan.TaskSlice.EndOffset != 82 {
		t.Fatalf(
			"unexpected one-each layout: %#v, %#v, bytes=%d",
			plan.ActorSlice,
			plan.TaskSlice,
			len(plan.Code),
		)
	}
	for _, row := range registry.Rows {
		slice := plan.ActorSlice
		if row.Kind == actorprogram.EntryKindTaskV1 {
			slice = plan.TaskSlice
		}
		offset := int(slice.StartOffset)
		got := plan.Code[offset : offset+6]
		if got[0] != 0x81 || got[1] != 0xff ||
			binary.LittleEndian.Uint32(got[2:]) != row.EntryID {
			t.Fatalf("row %#x comparison bytes = %x", row.EntryID, got)
		}
		if plan.Code[offset+6] != 0x0f || plan.Code[offset+7] != 0x84 {
			t.Fatalf("row %#x equality is not a direct near JE", row.EntryID)
		}
		displacement := int32(binary.LittleEndian.Uint32(plan.Code[offset+8 : offset+12]))
		target := addSignedRel32ForTestV1(
			dispatchAddress+uint64(offset+12),
			displacement,
		)
		leaf, ok := leaves.Row(row.EntryID)
		if !ok || target != leafAddress+leaf.LeafOffset {
			t.Fatalf(
				"row %#x JE target = %#x, leaf=%#v",
				row.EntryID,
				target,
				leaf,
			)
		}
	}
	for _, extent := range [][2]int{{34, 48}, {82, 96}} {
		for offset := extent[0]; offset < extent[1]; offset++ {
			if plan.Code[offset] != 0x90 {
				t.Fatalf(
					"dispatch padding byte %d = %#x",
					offset,
					plan.Code[offset],
				)
			}
		}
	}
	if len(plan.Rel32Sites) != 8 {
		t.Fatalf("rel32 count = %d, want 8", len(plan.Rel32Sites))
	}
	if plan.MaxComparisons != 1 {
		t.Fatalf("comparison bound = %d, want 1", plan.MaxComparisons)
	}
}

func TestActorProgramDispatchV1RejectsDirectoryAndPlacementSubstitution(t *testing.T) {
	registry := actorProgramDispatchRegistryV1(t)
	const (
		dispatchAddress = uint64(0x0040_0000)
		registryAddress = uint64(0x2000_0000)
		providerAddress = uint64(0x0060_0000)
	)
	leafAddress := dispatchAddress + uint64(actorprogram.DispatchSectionBytesV2(
		registry.Header.ActorRowCount,
		registry.Header.TaskRowCount,
	))
	leaves, err := actorprogram.BuildFixtureLeafSectionV2(registry, leafAddress, registryAddress)
	if err != nil {
		t.Fatal(err)
	}
	providers := actorProgramDispatchProvidersV1(t, providerAddress)
	binding := actorprogram.DispatchBindingV2{
		DispatchSectionAddress: dispatchAddress,
		RegistryAddress:        registryAddress,
		ProviderSectionAddress: providerAddress,
		ProviderDirectoryBytes: providers.Bytes,
		ProviderSectionBytes:   providers.Code,
		LeafSectionAddress:     leafAddress,
		LeafDirectoryBytes:     leaves.Bytes,
		LeafSectionBytes:       leaves.Code,
	}
	badDirectory := binding.Clone()
	badDirectory.LeafDirectoryBytes[4] ^= 1
	if _, err := actorprogram.BuildDispatchPlanV2(registry, badDirectory); err == nil {
		t.Fatal("accepted a leaf-directory schema mutation")
	}
	badPlacement := binding.Clone()
	badPlacement.LeafSectionAddress += 16
	if _, err := actorprogram.BuildDispatchPlanV2(registry, badPlacement); err == nil {
		t.Fatal("accepted a non-adjacent leaf section")
	}
	badKind := binding.Clone()
	badKind.LeafDirectoryBytes[128+4] ^= 0x03
	if _, err := actorprogram.BuildDispatchPlanV2(registry, badKind); err == nil {
		t.Fatal("accepted a swapped Actor/Task directory row")
	}
}

func actorProgramDispatchRegistryV1(t *testing.T) actorprogram.RegistryV1 {
	t.Helper()
	inputs := make([]actorprogram.ProgramInputV1, 0, 2)
	for index, kind := range []actorprogram.EntryKindV1{
		actorprogram.EntryKindActorV1,
		actorprogram.EntryKindTaskV1,
	} {
		seed := fmt.Sprintf("runtime-dispatch-%d", index)
		logical := sha256.Sum256([]byte("logical:" + seed))
		entryABI := mustActorProgramDigestV1(t, runtimeabi.ActorStaticABIEntryArchitectureSHA256V1)
		operation := uint16(actorprogram.SpawnOperationActorV1)
		flags := uint32(actorprogram.CallShapeFlagsActorSpawnV1)
		if kind == actorprogram.EntryKindTaskV1 {
			operation = actorprogram.SpawnOperationTaskV1
			flags = actorprogram.CallShapeFlagsTaskSpawnV1
		}
		shape := make([]byte, actorprogram.CallShapeRowBytesV1)
		binary.LittleEndian.PutUint16(shape[0:2], actorprogram.CallShapeRowVersionV1)
		binary.LittleEndian.PutUint16(shape[2:4], actorprogram.CallShapeRowBytesV1)
		binary.LittleEndian.PutUint16(shape[4:6], operation)
		binary.LittleEndian.PutUint16(shape[6:8], uint16(kind))
		binary.LittleEndian.PutUint32(shape[8:12], 8)
		binary.LittleEndian.PutUint32(shape[16:20], 48)
		shape[22] = 16
		binary.LittleEndian.PutUint32(shape[24:28], flags)
		copy(shape[32:64], logical[:])
		inputLayout := sha256.Sum256([]byte("input:" + seed))
		resultLayout := sha256.Sum256([]byte("result:" + seed))
		copy(shape[64:96], inputLayout[:])
		copy(shape[128:160], resultLayout[:])
		copy(shape[192:224], entryABI[:])
		shapeDigest := sha256.Sum256(append(
			[]byte(actorprogram.CallShapeDigestDomainV1),
			shape[:224]...,
		))
		copy(shape[224:256], shapeDigest[:])
		requirements, err := tobj.NewObjectRequirementProfileV1(
			actorprogram.TargetObjectV1,
			tobj.ObjectRequirementActorEntryABIV1,
		)
		if err != nil {
			t.Fatal(err)
		}
		definition := actorprogram.EntryDefinitionV1{
			Target: actorprogram.TargetObjectV1,
			Kind:   kind,
			EntrySymbol: tobj.Symbol{
				Name:              "app.runtime." + seed,
				Section:           tobj.SymbolSectionCodeV1,
				HasSignature:      true,
				ReturnSlots:       1,
				HasContractDigest: true,
				ContractDigest:    logical,
				HasCallABIDigest:  true,
				CallABIDigest:     sha256.Sum256([]byte("physical:" + seed)),
			},
			StateOrPayloadDescriptorDigest: sha256.Sum256([]byte("primary:" + seed)),
			MessageOrErrorDescriptorDigest: sha256.Sum256([]byte("secondary:" + seed)),
			CallShapeBytes:                 shape,
			ObjectRequirements:             requirements,
		}
		if kind == actorprogram.EntryKindActorV1 {
			definition.ActorSendableRegistryDigest = sha256.Sum256([]byte("sendable:" + seed))
		} else {
			definition.TaskResultDescriptorDigest = sha256.Sum256([]byte("task-result:" + seed))
			definition.TaskResultTransferPlanDigest = sha256.Sum256([]byte("task-transfer:" + seed))
		}
		input, err := actorprogram.BuildActorTaskProgramInputV1(definition)
		if err != nil {
			t.Fatalf("BuildActorTaskProgramInputV1: %v", err)
		}
		inputs = append(inputs, input)
	}
	registry, err := actorprogram.GenerateActorTaskProgramRegistryV1(inputs)
	if err != nil {
		t.Fatalf("GenerateActorTaskProgramRegistryV1: %v", err)
	}
	return registry
}

func actorProgramDispatchProvidersV1(
	t *testing.T,
	address uint64,
) actorprogram.ProviderDirectoryV1 {
	t.Helper()
	unit := sha256.Sum256([]byte("runtime dispatch provider unit"))
	providers := make([]actorprogram.ProviderCodeV1, actorprogram.ProviderRoleCountV1)
	for index := range providers {
		providers[index] = actorprogram.ProviderCodeV1{
			Role:                   actorprogram.ProviderRoleV1(index + 1),
			Code:                   []byte{0x31, 0xc0, 0xc3},
			SymbolIdentityDigest:   sha256.Sum256([]byte(fmt.Sprintf("provider-symbol-%d", index))),
			PreInjectionUnitDigest: unit,
			EdgeManifestDigest:     sha256.Sum256([]byte(fmt.Sprintf("provider-edges-%d", index))),
			EdgeCount:              1,
		}
	}
	actorTrampoline, err := actorprogram.BuildProgramEntryTrampolineV2(
		address,
		address+0x100,
		address+0x200,
	)
	if err != nil {
		t.Fatal(err)
	}
	providers[0].Code = actorTrampoline[:]
	taskTrampoline, err := actorprogram.BuildProgramEntryTrampolineV2(
		address+32,
		address+0x300,
		address+0x400,
	)
	if err != nil {
		t.Fatal(err)
	}
	providers[1].Code = taskTrampoline[:]
	directory, err := actorprogram.BuildProviderDirectoryV1(providers)
	if err != nil {
		t.Fatalf("BuildProviderDirectoryV1: %v", err)
	}
	return directory
}

func mustActorProgramDigestV1(t *testing.T, text string) [32]byte {
	t.Helper()
	raw, err := hex.DecodeString(text)
	if err != nil || len(raw) != 32 {
		t.Fatalf("decode digest %q: %v", text, err)
	}
	var result [32]byte
	copy(result[:], raw)
	return result
}

func addSignedRel32ForTestV1(next uint64, displacement int32) uint64 {
	if displacement >= 0 {
		return next + uint64(displacement)
	}
	return next - uint64(-int64(displacement))
}
