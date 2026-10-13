package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestLocatorV2RoundTripAndSelfZeroDigest(t *testing.T) {
	locator := validRuntimeLocatorForTestV2()
	page, err := locator.PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRuntimeLocatorPageV2(page)
	if err != nil || parsed != locator {
		t.Fatalf("round trip: equal=%v error=%v", parsed == locator, err)
	}
	if len(page) != 4096 || !allZeroV1(page[784:]) {
		t.Fatal("page geometry or reserved bytes differ")
	}
	preimage := append([]byte(RuntimeLocatorContentDomainV2), page[:832]...)
	offset := len(RuntimeLocatorContentDomainV2) + 688
	zeroBytesV1(preimage[offset : offset+32])
	digest := sha256.Sum256(preimage)
	if !bytes.Equal(page[688:720], digest[:]) {
		t.Fatal("content digest differs from independent self-zero calculation")
	}
	if _, err := ParseRuntimeLocatorPageV1(page); err == nil {
		t.Fatal("predecessor accepted successor page")
	}
	oldPage, err := validRuntimeLocatorForTestV1().PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseRuntimeLocatorPageV2(oldPage); err == nil {
		t.Fatal("successor accepted predecessor page")
	}
}

func TestLocatorV2RejectsEveryByteMutation(t *testing.T) {
	page, err := validRuntimeLocatorForTestV2().PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	for offset := range page {
		page[offset] ^= 1
		_, err := ParseRuntimeLocatorPageV2(page)
		page[offset] ^= 1
		if err == nil {
			t.Fatalf("accepted byte mutation at %d", offset)
		}
	}
	for _, size := range []int{0, 719, 768, 831, 832, 4095, 4097} {
		bad := make([]byte, size)
		copy(bad, page)
		if _, err := ParseRuntimeLocatorPageV2(bad); err == nil {
			t.Fatalf("accepted page extent %d", size)
		}
	}
}

func TestLocatorV2RejectsRehashedSchemaAndAuthorityMutations(t *testing.T) {
	page, err := validRuntimeLocatorForTestV2().PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	offsets := []int{
		0, 4, 8, 12, 16, 24, 32, 36, 40, 112, 120,
		160, 168, 176, 180, 184, 188, 288, 296, 336, 344,
		384, 392, 432, 440, 480, 488, 784, 831, 832, 4095,
	}
	for _, base := range []int{48, 80, 128, 192, 224, 256, 624, 656, 720, 752} {
		for word := 0; word < 4; word++ {
			offsets = append(offsets, base+8*word)
		}
	}
	for _, offset := range offsets {
		t.Run(fmt.Sprint(offset), func(t *testing.T) {
			bad := append([]byte(nil), page...)
			bad[offset] ^= 1
			rehashRuntimeLocatorForTestV2(bad)
			if _, err := ParseRuntimeLocatorPageV2(bad); err == nil {
				t.Fatal("accepted rehashed invalid schema or authority")
			}
		})
	}
	for _, generation := range []uint64{0, math.MaxUint64} {
		bad := append([]byte(nil), page...)
		binary.LittleEndian.PutUint64(bad[40:48], generation)
		rehashRuntimeLocatorForTestV2(bad)
		if _, err := ParseRuntimeLocatorPageV2(bad); err == nil {
			t.Fatalf("accepted mapping generation %d", generation)
		}
	}
	bad := append([]byte(nil), page...)
	for _, offset := range []int{80, 656} {
		bad[offset] ^= 1
	}
	rehashRuntimeLocatorForTestV2(bad)
	if _, err := ParseRuntimeLocatorPageV2(bad); err == nil {
		t.Fatal("equal but forged integrated digests were accepted")
	}
}

func TestLocatorV2RejectsRehashedOverlapsAndOverflow(t *testing.T) {
	page, err := validRuntimeLocatorForTestV2().PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	bases := []int{16, 160, 288, 336, 384, 432, 480}
	for index, left := range bases {
		for _, right := range bases[index+1:] {
			bad := append([]byte(nil), page...)
			copy(bad[right:right+8], bad[left:left+8])
			rehashRuntimeLocatorForTestV2(bad)
			if _, err := ParseRuntimeLocatorPageV2(bad); err == nil {
				t.Fatalf("accepted overlap at %d and %d", left, right)
			}
		}
	}
	for _, offset := range bases {
		bad := append([]byte(nil), page...)
		alignment := uint64(64)
		if offset == 16 || offset == 160 {
			alignment = 4096
		}
		binary.LittleEndian.PutUint64(bad[offset:offset+8],
			math.MaxUint64&^(alignment-1))
		rehashRuntimeLocatorForTestV2(bad)
		if _, err := ParseRuntimeLocatorPageV2(bad); err == nil {
			t.Fatalf("accepted overflowing extent at %d", offset)
		}
	}
}

func TestLocatorV2BuilderRejectsFalseAuthority(t *testing.T) {
	for _, mutate := range []func(*RuntimeLocatorV2){
		func(l *RuntimeLocatorV2) { l.QueryContractDigest[0] ^= 1 },
		func(l *RuntimeLocatorV2) { l.QueryPhysicalDigest[31] ^= 1 },
		func(l *RuntimeLocatorV2) { l.TicketLayoutDigest[8] ^= 1 },
		func(l *RuntimeLocatorV2) { l.ActorEntryControlGeneration = 2 },
		func(l *RuntimeLocatorV2) { l.DirectoryControlGeneration = 2 },
		func(l *RuntimeLocatorV2) { l.ProgramRegistryDigest = DigestV1{} },
		func(l *RuntimeLocatorV2) { l.ActorMappingGeneration = 0 },
		func(l *RuntimeLocatorV2) { l.ProviderDirectoryBase = l.ActorMappingBase },
	} {
		locator := validRuntimeLocatorForTestV2()
		mutate(&locator)
		if _, err := locator.PageBytes(); err == nil {
			t.Fatal("builder accepted invalid authority")
		}
	}
}

func rehashRuntimeLocatorForTestV2(page []byte) {
	digest := runtimeLocatorContentDigestV2(page[:RuntimeLocatorBytesV2])
	copy(page[688:720], digest[:])
}

func validRuntimeLocatorForTestV2() RuntimeLocatorV2 {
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
	kind32, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok {
		panic("missing Actor Runtime contract")
	}
	query := runtimeabi.MemoryRuntimeActorBindingQuerySymbolContractV1()
	return RuntimeLocatorV2{
		ActorMappingBase:            0x4000_0000,
		ActorMappingGeneration:      1,
		CompositeLayoutDigest:       composite,
		IntegratedRuntimeDigest:     kind32,
		DirectoryControlGeneration:  1,
		ActorEntryControlGeneration: 1,
		TypedOwnerDirectoryLayoutDigest: runtimeabi.
			MemoryRuntimeTypedOwnerDirectoryLayoutDigest(),
		TicketArenaBase:               0x5000_0000,
		TicketLayoutDigest:            runtimeabi.ExecutionKernelLayoutDigestBytesV1(),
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
		TargetNoteV3Base:              0x7000_3000,
		TargetNoteV3Digest:            digest("note"),
		ProviderBoundPlanV3Digest:     digest("plan"),
		CapabilityUnionDigest:         digest("union"),
		CallShapeTableDigest:          digest("shape"),
		ActorEntryABIDigest:           authority.ActorEntryABIDigest,
		ActorRuntimeIntegratedDigest:  kind32,
		QueryContractDigest:           query.Digest,
		QueryPhysicalDigest:           query.PhysicalDigest,
	}
}
