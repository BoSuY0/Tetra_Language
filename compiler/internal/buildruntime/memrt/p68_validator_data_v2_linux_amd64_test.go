//go:build linux && amd64

package memrt

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const p68ValidatorSymbolV2 = "test_p68_validator_v2"
const p68LocatorSymbolV2 = "test_p68_locator_v2"
const p68RDataSymbolV2 = "test_p68_rdata_v2"
const p68SHA256SymbolV2 = "test_p68_sha256_v2"
const p68FatalSymbolV2 = "test_p68_fatal_v2"
const p68TemplateOffsetV2 = 4096
const p68MessageOffsetV2 = 8192
const p68ProviderOffsetV2 = 8256
const p68LeafOffsetV2 = 9536
const p68ProofOffsetV2 = 9856
const p68TargetOffsetV2 = 9920

func p68PutV2(raw []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(raw[offset:offset+8], value)
}

// This is a payload fixture, not compiler source/leaf provenance. The complete
// native startup/provider closure remains unselected. Runtime Memory lookup is
// real; the new test must not confuse those two proof boundaries.
func p68FixtureRDataV2(t *testing.T, kind actorprogram.EntryKindV1) []byte {
	t.Helper()
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, p68TargetOffsetV2+224)
	registry := raw[:128+448]
	copy(registry, actorprogram.RegistryMagicV1)
	p68PutV2(registry, 8, 128<<32|1)
	p68PutV2(registry, 16, 1<<32|448)
	binary.LittleEndian.PutUint32(registry[24+int(kind-1)*4:], 1)
	p68PutV2(registry, 32, 1)
	p68PutV2(registry, 40, 448)
	copy(registry[80:112], authority.ActorEntryABIDigest[:])
	row := registry[128:]
	p68PutV2(row, 0, uint64(kind)<<48|1<<32|0x1000)
	operation, mask := actorprogram.SpawnOperationActorV1, actorprogram.BindingMaskActorV1
	if kind == actorprogram.EntryKindTaskV1 {
		operation, mask = actorprogram.SpawnOperationTaskV1, actorprogram.BindingMaskTaskV1
	}
	p68PutV2(row, 8, uint64(operation)<<32|448)
	p68PutV2(row, 16, uint64(tobj.SymbolSectionCodeV1)<<32|uint64(mask))
	digest := sha256.Sum256([]byte("P68 integration fixture, not source provenance"))
	for offset := 32; offset <= 256; offset += 32 {
		if (kind == 1 && (offset == 160 || offset == 192)) || (kind == 2 && offset == 224) {
			continue
		}
		copy(row[offset:offset+32], digest[:])
	}
	copy(row[288:320], authority.ActorEntryABIDigest[:])
	copy(row[320:352], authority.ActorSourceAPIDigest[:])
	copy(row[352:384], authority.MemoryCallABIDigest[:])
	key := sha256.Sum256(append([]byte(actorprogram.ProgramKeyDigestDomainV1), row[4:384]...))
	copy(row[384:416], key[:])
	rowDigest := sha256.Sum256(append([]byte(actorprogram.ProgramRowDigestDomainV1), row[:416]...))
	copy(row[416:448], rowDigest[:])
	registryDigest := sha256.Sum256(append([]byte(actorprogram.RegistryDigestDomainV1), registry...))
	copy(registry[48:80], registryDigest[:])
	if _, err := actorprogram.ParseActorTaskProgramRegistryV1(registry); err != nil {
		t.Fatal(err)
	}
	actorRuntime, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok {
		t.Fatal("missing Actor Runtime authority")
	}
	composite, err := hex.DecodeString(runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex)
	if err != nil {
		t.Fatal(err)
	}
	query := runtimeabi.MemoryRuntimeActorBindingQuerySymbolContractV1()
	locator := actorprogram.RuntimeLocatorV2{
		ActorMappingBase:            0x10000000,
		ActorMappingGeneration:      actorBindGenerationForTest,
		IntegratedRuntimeDigest:     actorRuntime,
		DirectoryControlGeneration:  1,
		ActorEntryControlGeneration: 1,
		TypedOwnerDirectoryLayoutDigest: runtimeabi.
			MemoryRuntimeTypedOwnerDirectoryLayoutDigest(),
		TicketArenaBase:               0x20000000,
		TicketLayoutDigest:            runtimeabi.ExecutionKernelLayoutDigestBytesV1(),
		ActivationDescriptorDigest:    runtimeabi.ActivationDescriptorDigestBytesV1(),
		ExecutionKernelCombinedDigest: runtimeabi.ExecutionKernelCombinedDigestBytesV1(),
		ProgramRegistryBase:           0x30000000,
		ProgramRegistryBytes:          uint64(len(registry)),
		ProgramRegistryDigest:         registryDigest,
		ProviderDirectoryBase:         0x40000000,
		ProviderDirectoryDigest:       digest,
		LeafDirectoryBase:             0x50000000,
		LeafDirectoryBytes:            128 + 192,
		LeafDirectoryDigest:           digest,
		DispatchProofBase:             0x60000000,
		DispatchProofDigest:           digest,
		TargetNoteV3Base:              0x70000000,
		TargetNoteV3Digest:            digest,
		ProviderBoundPlanV3Digest:     digest,
		CapabilityUnionDigest:         digest,
		CallShapeTableDigest:          digest,
		ActorEntryABIDigest:           authority.ActorEntryABIDigest,
		ActorRuntimeIntegratedDigest:  actorRuntime,
		QueryContractDigest:           query.Digest,
		QueryPhysicalDigest:           query.PhysicalDigest,
	}
	copy(locator.CompositeLayoutDigest[:], composite)
	page, err := locator.PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	copy(raw[p68TemplateOffsetV2:], page)
	copy(raw[p68MessageOffsetV2:], "tetra: actor/task dispatch corruption\n")
	return raw
}
