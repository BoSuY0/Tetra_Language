package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/runtimeabi"
)

const RuntimeLocatorBytesV2 = 832
const RuntimeLocatorPageBytesV2 = 4_096
const RuntimeLocatorContentDomainV2 = "tetra.actor-task-program-runtime-locator.linux-x64.v2\x00"

// RuntimeLocatorV2 carries the query-enabled successor's sealed-page payload.
// Parsing this payload does not prove startup provenance or read-only mapping.
type RuntimeLocatorV2 struct {
	ActorMappingBase                uint64
	ActorMappingGeneration          uint64
	CompositeLayoutDigest           DigestV1
	IntegratedRuntimeDigest         DigestV1
	DirectoryControlGeneration      uint64
	ActorEntryControlGeneration     uint64
	TypedOwnerDirectoryLayoutDigest DigestV1
	TicketArenaBase                 uint64
	TicketLayoutDigest              DigestV1
	ActivationDescriptorDigest      DigestV1
	ExecutionKernelCombinedDigest   DigestV1
	ProgramRegistryBase             uint64
	ProgramRegistryBytes            uint64
	ProgramRegistryDigest           DigestV1
	ProviderDirectoryBase           uint64
	ProviderDirectoryDigest         DigestV1
	LeafDirectoryBase               uint64
	LeafDirectoryBytes              uint64
	LeafDirectoryDigest             DigestV1
	DispatchProofBase               uint64
	DispatchProofDigest             DigestV1
	TargetNoteV3Base                uint64
	TargetNoteV3Digest              DigestV1
	ProviderBoundPlanV3Digest       DigestV1
	CapabilityUnionDigest           DigestV1
	CallShapeTableDigest            DigestV1
	ActorEntryABIDigest             DigestV1
	ActorRuntimeIntegratedDigest    DigestV1
	QueryContractDigest             DigestV1
	QueryPhysicalDigest             DigestV1
}

func (locator RuntimeLocatorV2) PageBytes() ([]byte, error) {
	if err := validateRuntimeLocatorFieldsV2(locator); err != nil {
		return nil, err
	}
	page := make([]byte, RuntimeLocatorPageBytesV2)
	binary.LittleEndian.PutUint32(page[0:4], 2)
	binary.LittleEndian.PutUint32(page[4:8], RuntimeLocatorBytesV2)
	binary.LittleEndian.PutUint32(page[8:12], TargetIDV1)
	binary.LittleEndian.PutUint64(page[16:24], locator.ActorMappingBase)
	binary.LittleEndian.PutUint64(page[24:32], 3_670_016)
	binary.LittleEndian.PutUint32(page[32:36], 896)
	binary.LittleEndian.PutUint32(page[36:40], 4_096)
	binary.LittleEndian.PutUint64(page[40:48], locator.ActorMappingGeneration)
	copy(page[48:80], locator.CompositeLayoutDigest[:])
	copy(page[80:112], locator.IntegratedRuntimeDigest[:])
	binary.LittleEndian.PutUint64(page[112:120], locator.DirectoryControlGeneration)
	binary.LittleEndian.PutUint64(page[120:128], locator.ActorEntryControlGeneration)
	copy(page[128:160], locator.TypedOwnerDirectoryLayoutDigest[:])
	binary.LittleEndian.PutUint64(page[160:168], locator.TicketArenaBase)
	binary.LittleEndian.PutUint64(page[168:176], 1_572_864)
	binary.LittleEndian.PutUint32(page[176:180], 192)
	binary.LittleEndian.PutUint32(page[180:184], 8_192)
	binary.LittleEndian.PutUint32(page[184:188], 4_096)
	copy(page[192:224], locator.TicketLayoutDigest[:])
	copy(page[224:256], locator.ActivationDescriptorDigest[:])
	copy(page[256:288], locator.ExecutionKernelCombinedDigest[:])
	binary.LittleEndian.PutUint64(page[288:296], locator.ProgramRegistryBase)
	binary.LittleEndian.PutUint64(page[296:304], locator.ProgramRegistryBytes)
	copy(page[304:336], locator.ProgramRegistryDigest[:])
	binary.LittleEndian.PutUint64(page[336:344], locator.ProviderDirectoryBase)
	binary.LittleEndian.PutUint64(page[344:352], ProviderDirectoryBytesV2)
	copy(page[352:384], locator.ProviderDirectoryDigest[:])
	binary.LittleEndian.PutUint64(page[384:392], locator.LeafDirectoryBase)
	binary.LittleEndian.PutUint64(page[392:400], locator.LeafDirectoryBytes)
	copy(page[400:432], locator.LeafDirectoryDigest[:])
	binary.LittleEndian.PutUint64(page[432:440], locator.DispatchProofBase)
	binary.LittleEndian.PutUint64(page[440:448], 64)
	copy(page[448:480], locator.DispatchProofDigest[:])
	binary.LittleEndian.PutUint64(page[480:488], locator.TargetNoteV3Base)
	binary.LittleEndian.PutUint64(page[488:496], 224)
	copy(page[496:528], locator.TargetNoteV3Digest[:])
	copy(page[528:560], locator.ProviderBoundPlanV3Digest[:])
	copy(page[560:592], locator.CapabilityUnionDigest[:])
	copy(page[592:624], locator.CallShapeTableDigest[:])
	copy(page[624:656], locator.ActorEntryABIDigest[:])
	copy(page[656:688], locator.ActorRuntimeIntegratedDigest[:])
	copy(page[720:752], locator.QueryContractDigest[:])
	copy(page[752:784], locator.QueryPhysicalDigest[:])
	digest := runtimeLocatorContentDigestV2(page[:RuntimeLocatorBytesV2])
	copy(page[688:720], digest[:])
	return page, nil
}

func ParseRuntimeLocatorPageV2(raw []byte) (RuntimeLocatorV2, error) {
	if len(raw) != RuntimeLocatorPageBytesV2 {
		return RuntimeLocatorV2{}, fmt.Errorf(
			"Actor program dispatch v3: runtime locator page extent %d, want %d",
			len(raw),
			RuntimeLocatorPageBytesV2,
		)
	}
	if binary.LittleEndian.Uint32(raw[0:4]) != 2 ||
		binary.LittleEndian.Uint32(raw[4:8]) != RuntimeLocatorBytesV2 ||
		binary.LittleEndian.Uint32(raw[8:12]) != TargetIDV1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != 0 ||
		binary.LittleEndian.Uint64(raw[24:32]) != 3_670_016 ||
		binary.LittleEndian.Uint32(raw[32:36]) != 896 ||
		binary.LittleEndian.Uint32(raw[36:40]) != 4_096 ||
		binary.LittleEndian.Uint64(raw[168:176]) != 1_572_864 ||
		binary.LittleEndian.Uint32(raw[176:180]) != 192 ||
		binary.LittleEndian.Uint32(raw[180:184]) != 8_192 ||
		binary.LittleEndian.Uint32(raw[184:188]) != 4_096 ||
		binary.LittleEndian.Uint32(raw[188:192]) != 0 ||
		binary.LittleEndian.Uint64(raw[344:352]) != ProviderDirectoryBytesV2 ||
		binary.LittleEndian.Uint64(raw[440:448]) != 64 ||
		binary.LittleEndian.Uint64(raw[488:496]) != 224 ||
		!allZeroV1(raw[784:]) {
		return RuntimeLocatorV2{}, fmt.Errorf(
			"Actor program dispatch v3: runtime locator schema or zero tail mismatch",
		)
	}
	wantDigest := runtimeLocatorContentDigestV2(raw[:RuntimeLocatorBytesV2])
	if !bytes.Equal(raw[688:720], wantDigest[:]) {
		return RuntimeLocatorV2{}, fmt.Errorf(
			"Actor program dispatch v3: runtime locator content digest mismatch",
		)
	}
	locator := RuntimeLocatorV2{
		ActorMappingBase:            binary.LittleEndian.Uint64(raw[16:24]),
		ActorMappingGeneration:      binary.LittleEndian.Uint64(raw[40:48]),
		DirectoryControlGeneration:  binary.LittleEndian.Uint64(raw[112:120]),
		ActorEntryControlGeneration: binary.LittleEndian.Uint64(raw[120:128]),
		TicketArenaBase:             binary.LittleEndian.Uint64(raw[160:168]),
		ProgramRegistryBase:         binary.LittleEndian.Uint64(raw[288:296]),
		ProgramRegistryBytes:        binary.LittleEndian.Uint64(raw[296:304]),
		ProviderDirectoryBase:       binary.LittleEndian.Uint64(raw[336:344]),
		LeafDirectoryBase:           binary.LittleEndian.Uint64(raw[384:392]),
		LeafDirectoryBytes:          binary.LittleEndian.Uint64(raw[392:400]),
		DispatchProofBase:           binary.LittleEndian.Uint64(raw[432:440]),
		TargetNoteV3Base:            binary.LittleEndian.Uint64(raw[480:488]),
	}
	copy(locator.CompositeLayoutDigest[:], raw[48:80])
	copy(locator.IntegratedRuntimeDigest[:], raw[80:112])
	copy(locator.TypedOwnerDirectoryLayoutDigest[:], raw[128:160])
	copy(locator.TicketLayoutDigest[:], raw[192:224])
	copy(locator.ActivationDescriptorDigest[:], raw[224:256])
	copy(locator.ExecutionKernelCombinedDigest[:], raw[256:288])
	copy(locator.ProgramRegistryDigest[:], raw[304:336])
	copy(locator.ProviderDirectoryDigest[:], raw[352:384])
	copy(locator.LeafDirectoryDigest[:], raw[400:432])
	copy(locator.DispatchProofDigest[:], raw[448:480])
	copy(locator.TargetNoteV3Digest[:], raw[496:528])
	copy(locator.ProviderBoundPlanV3Digest[:], raw[528:560])
	copy(locator.CapabilityUnionDigest[:], raw[560:592])
	copy(locator.CallShapeTableDigest[:], raw[592:624])
	copy(locator.ActorEntryABIDigest[:], raw[624:656])
	copy(locator.ActorRuntimeIntegratedDigest[:], raw[656:688])
	copy(locator.QueryContractDigest[:], raw[720:752])
	copy(locator.QueryPhysicalDigest[:], raw[752:784])
	if err := validateRuntimeLocatorFieldsV2(locator); err != nil {
		return RuntimeLocatorV2{}, err
	}
	return locator, nil
}

func runtimeLocatorContentDigestV2(raw []byte) DigestV1 {
	logical := append([]byte(nil), raw...)
	if len(logical) == RuntimeLocatorBytesV2 {
		zeroBytesV1(logical[688:720])
	}
	return digestWithDomainV1(
		sha256.Sum256,
		RuntimeLocatorContentDomainV2,
		logical,
	)
}

func validateRuntimeLocatorFieldsV2(locator RuntimeLocatorV2) error {
	if locator.ActorMappingBase == 0 || locator.ActorMappingBase%RuntimeLocatorPageBytesV2 != 0 ||
		locator.TicketArenaBase == 0 || locator.TicketArenaBase%RuntimeLocatorPageBytesV2 != 0 ||
		locator.ProgramRegistryBase == 0 || locator.ProgramRegistryBase%64 != 0 ||
		locator.ProviderDirectoryBase == 0 || locator.ProviderDirectoryBase%64 != 0 ||
		locator.LeafDirectoryBase == 0 || locator.LeafDirectoryBase%64 != 0 ||
		locator.DispatchProofBase == 0 || locator.DispatchProofBase%64 != 0 ||
		locator.TargetNoteV3Base == 0 || locator.TargetNoteV3Base%64 != 0 {
		return fmt.Errorf(
			"Actor program dispatch v3: runtime locator base alignment mismatch",
		)
	}
	actorGenerationInvalid := locator.ActorMappingGeneration == 0 ||
		locator.ActorMappingGeneration == math.MaxUint64
	directoryGenerationInvalid := locator.DirectoryControlGeneration != 1
	entryGenerationInvalid := locator.ActorEntryControlGeneration != 1
	if actorGenerationInvalid || directoryGenerationInvalid || entryGenerationInvalid {
		return fmt.Errorf(
			"Actor program dispatch v3: runtime locator generation mismatch",
		)
	}
	if locator.ProgramRegistryBytes < HeaderBytesV1 ||
		locator.ProgramRegistryBytes > MaxRegistryExtentBytesV1 ||
		(locator.ProgramRegistryBytes-HeaderBytesV1)%RowBytesV1 != 0 {
		return fmt.Errorf(
			"Actor program dispatch v3: runtime locator registry extent mismatch",
		)
	}
	rowCount := (locator.ProgramRegistryBytes - HeaderBytesV1) / RowBytesV1
	wantLeafBytes := uint64(LeafDirectoryHeaderBytesV1) + rowCount*LeafDirectoryRowBytesV1
	if locator.LeafDirectoryBytes != wantLeafBytes {
		return fmt.Errorf(
			"Actor program dispatch v3: runtime locator leaf-directory extent mismatch",
		)
	}
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return err
	}
	compositeDigest, err := parseDigestHexV1(
		runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex,
	)
	if err != nil {
		return err
	}
	actorRuntime, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok {
		return fmt.Errorf("Actor program dispatch v3: missing Actor Runtime contract")
	}
	query := runtimeabi.MemoryRuntimeActorBindingQuerySymbolContractV1()
	if locator.QueryContractDigest != query.Digest ||
		locator.QueryPhysicalDigest != query.PhysicalDigest ||
		locator.TicketLayoutDigest != runtimeabi.ExecutionKernelLayoutDigestBytesV1() ||
		locator.ActorRuntimeIntegratedDigest != actorRuntime ||
		locator.CompositeLayoutDigest != compositeDigest ||
		locator.TypedOwnerDirectoryLayoutDigest !=
			runtimeabi.MemoryRuntimeTypedOwnerDirectoryLayoutDigest() ||
		locator.ActivationDescriptorDigest !=
			runtimeabi.ActivationDescriptorDigestBytesV1() ||
		locator.ExecutionKernelCombinedDigest !=
			runtimeabi.ExecutionKernelCombinedDigestBytesV1() ||
		locator.ActorEntryABIDigest != authority.ActorEntryABIDigest ||
		locator.IntegratedRuntimeDigest != locator.ActorRuntimeIntegratedDigest {
		return fmt.Errorf(
			"Actor program dispatch v3: runtime locator authority digest mismatch",
		)
	}
	digests := []DigestV1{
		locator.CompositeLayoutDigest,
		locator.IntegratedRuntimeDigest,
		locator.TypedOwnerDirectoryLayoutDigest,
		locator.TicketLayoutDigest,
		locator.ActivationDescriptorDigest,
		locator.ExecutionKernelCombinedDigest,
		locator.ProgramRegistryDigest,
		locator.ProviderDirectoryDigest,
		locator.LeafDirectoryDigest,
		locator.DispatchProofDigest,
		locator.TargetNoteV3Digest,
		locator.ProviderBoundPlanV3Digest,
		locator.CapabilityUnionDigest,
		locator.CallShapeTableDigest,
		locator.ActorEntryABIDigest,
		locator.ActorRuntimeIntegratedDigest,
	}
	for index, digest := range digests {
		if zeroDigestV1(digest) {
			return fmt.Errorf(
				"Actor program dispatch v3: runtime locator digest %d is zero",
				index,
			)
		}
	}
	extents := []struct {
		base  uint64
		bytes uint64
	}{
		{locator.ActorMappingBase, 3_670_016},
		{locator.TicketArenaBase, 1_572_864},
		{locator.ProgramRegistryBase, locator.ProgramRegistryBytes},
		{locator.ProviderDirectoryBase, ProviderDirectoryBytesV2},
		{locator.LeafDirectoryBase, locator.LeafDirectoryBytes},
		{locator.DispatchProofBase, 64},
		{locator.TargetNoteV3Base, 224},
	}
	for _, extent := range extents {
		if _, ok := checkedAddU64V2(extent.base, extent.bytes); !ok {
			return fmt.Errorf(
				"Actor program dispatch v3: runtime locator extent overflow",
			)
		}
	}
	for index, left := range extents {
		for _, right := range extents[index+1:] {
			if left.base < right.base+right.bytes && right.base < left.base+left.bytes {
				return fmt.Errorf("Actor program dispatch v3: runtime locator extents overlap")
			}
		}
	}
	return nil
}
