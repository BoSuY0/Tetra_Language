package runtimeabi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestTerminalProofUsesExactWireAndOrderedChildMerkleRoot(t *testing.T) {
	receipts := make([]runtimeabi.MemrtTerminalChildReceiptV1, 4)
	for index := range receipts {
		receipts[index].Rank = uint32(index + 1)
		receipts[index].Bytes[0] = byte(index + 1)
	}
	root, err := runtimeabi.MemrtTerminalChildMerkleRootV1(
		runtimeabi.MemrtExternalOwnerSurfaceV1,
		receipts,
	)
	if err != nil {
		t.Fatal(err)
	}
	proof := runtimeabi.MemrtExternalOwnerTerminalProofV1{
		Class:                  runtimeabi.MemrtExternalOwnerSurfaceV1,
		Flags:                  runtimeabi.MemrtTerminalProofReadOnlySealedV1,
		LifecycleGeneration:    1,
		MappingGeneration:      3,
		MappingBase:            0x0000_0008_0000_0000,
		MappingBytes:           4_096,
		LayoutDigest:           sha256.Sum256([]byte("surface-layout")),
		MappingContentDigest:   sha256.Sum256(make([]byte, 4_096)),
		ChildReceiptMerkleRoot: root,
		SemanticContractDigest: sha256.Sum256([]byte("surface-terminal")),
		ChildReceiptCount:      uint32(len(receipts)),
	}
	wire, err := proof.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != runtimeabi.MemrtExternalOwnerTerminalProofBytesV1 {
		t.Fatalf("terminal proof bytes = %d", len(wire))
	}
	if err := runtimeabi.ValidateMemrtExternalOwnerTerminalProofV1(wire, proof, receipts); err != nil {
		t.Fatalf("terminal proof validation: %v", err)
	}
	reordered := append([]runtimeabi.MemrtTerminalChildReceiptV1(nil), receipts...)
	reordered[0], reordered[1] = reordered[1], reordered[0]
	if _, err := runtimeabi.MemrtTerminalChildMerkleRootV1(
		runtimeabi.MemrtExternalOwnerSurfaceV1,
		reordered,
	); err == nil {
		t.Fatal("out-of-order child receipts were accepted")
	}
	mutated := append([]byte(nil), wire...)
	mutated[80] ^= 0xff
	err = runtimeabi.ValidateMemrtExternalOwnerTerminalProofV1(mutated, proof, receipts)
	if err == nil {
		t.Fatal("terminal proof content substitution was accepted")
	}
}

func TestTerminalProofRuntimeHandleReceiptBindsExactTerminalOwnerRow(t *testing.T) {
	slot := make([]byte, runtimeabi.RuntimeDomainOwnerSlotBytesV1)
	binary.LittleEndian.PutUint32(slot[0:4], uint32(runtimeabi.RuntimeDomainOwnerQuiescingV1))
	binary.LittleEndian.PutUint32(slot[4:8], 0)
	binary.LittleEndian.PutUint64(slot[8:16], 7)
	kernelContract, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(1)
	if !ok {
		t.Fatal("Kernel Runtime owner contract digest is unavailable")
	}
	copy(slot[32:64], kernelContract[:])
	terminalProof := sha256.Sum256([]byte("exact Kernel terminal proof"))

	receipt, err := runtimeabi.BuildRuntimeHandleTerminalReceiptV1(
		1,
		uint32(tobj.ObjectContractKernelCombinedV1),
		1,
		9,
		slot,
		terminalProof,
	)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Rank != 1 ||
		binary.LittleEndian.Uint32(receipt.Bytes[0:4]) != 1 ||
		binary.LittleEndian.Uint32(receipt.Bytes[4:8]) !=
			runtimeabi.MemrtTerminalChildReceiptBytesV1 ||
		binary.LittleEndian.Uint32(receipt.Bytes[8:12]) != 1 ||
		binary.LittleEndian.Uint32(receipt.Bytes[12:16]) !=
			uint32(tobj.ObjectContractKernelCombinedV1) ||
		binary.LittleEndian.Uint64(receipt.Bytes[16:24]) != 1 ||
		binary.LittleEndian.Uint64(receipt.Bytes[24:32]) != 9 ||
		binary.LittleEndian.Uint64(receipt.Bytes[32:40]) != 7 ||
		binary.LittleEndian.Uint32(receipt.Bytes[40:44]) !=
			uint32(runtimeabi.RuntimeDomainOwnerQuiescingV1) ||
		binary.LittleEndian.Uint32(receipt.Bytes[44:48]) != 0 ||
		binary.LittleEndian.Uint64(receipt.Bytes[48:56]) != 0 ||
		binary.LittleEndian.Uint64(receipt.Bytes[56:64]) != 0 ||
		!bytes.Equal(receipt.Bytes[64:96], kernelContract[:]) ||
		!bytes.Equal(receipt.Bytes[96:128], terminalProof[:]) {
		t.Fatalf("Runtime handle receipt is not exact: %x", receipt.Bytes)
	}
	if err := runtimeabi.ValidateRuntimeHandleTerminalReceiptV1(
		receipt,
		1,
		uint32(tobj.ObjectContractKernelCombinedV1),
		1,
		9,
		slot,
		terminalProof,
	); err != nil {
		t.Fatalf("valid Runtime handle receipt: %v", err)
	}

	for name, mutate := range map[string]func([]byte){
		"state": func(value []byte) {
			binary.LittleEndian.PutUint32(value[0:4], uint32(runtimeabi.RuntimeDomainOwnerActiveV1))
		},
		"ordinal": func(value []byte) {
			binary.LittleEndian.PutUint32(value[4:8], 1)
		},
		"generation": func(value []byte) {
			binary.LittleEndian.PutUint64(value[8:16], 0)
		},
		"domain": func(value []byte) {
			binary.LittleEndian.PutUint64(value[16:24], 1)
		},
		"authority": func(value []byte) {
			binary.LittleEndian.PutUint64(value[24:32], 1)
		},
		"contract": func(value []byte) {
			value[32] ^= 0xff
		},
	} {
		candidate := append([]byte(nil), slot...)
		mutate(candidate)
		if _, err := runtimeabi.BuildRuntimeHandleTerminalReceiptV1(
			1,
			uint32(tobj.ObjectContractKernelCombinedV1),
			1,
			9,
			candidate,
			terminalProof,
		); err == nil {
			t.Fatalf("Runtime terminal %s substitution was accepted", name)
		}
	}
	if _, err := runtimeabi.BuildRuntimeHandleTerminalReceiptV1(
		1,
		uint32(tobj.ObjectContractSurfaceExecutionV1),
		1,
		9,
		slot,
		terminalProof,
	); err == nil {
		t.Fatal("Runtime terminal object-kind substitution was accepted")
	}
	if _, err := runtimeabi.BuildRuntimeHandleTerminalReceiptV1(
		1,
		uint32(tobj.ObjectContractKernelCombinedV1),
		1,
		9,
		slot,
		[32]byte{},
	); err == nil {
		t.Fatal("Runtime terminal proof omission was accepted")
	}

	badRank := receipt
	badRank.Rank = 6
	if _, err := runtimeabi.MemrtTerminalChildMerkleRootV1(
		runtimeabi.MemrtExternalOwnerRuntimeV1,
		[]runtimeabi.MemrtTerminalChildReceiptV1{badRank},
	); err == nil {
		t.Fatal("out-of-range Runtime terminal receipt rank was accepted")
	}
}

func TestTerminalProofRuntimeOwnerArenaInitializesCanonicalFreeRows(t *testing.T) {
	arena := make([]byte, runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2)
	if err := runtimeabi.InitializeRuntimeDomainOwnerFreeRowsV1(arena); err != nil {
		t.Fatal(err)
	}
	for ordinal := uint32(0); ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
		start := int(ordinal) * runtimeabi.RuntimeDomainOwnerSlotBytesV1
		row := arena[start : start+runtimeabi.RuntimeDomainOwnerSlotBytesV1]
		if err := runtimeabi.ValidateRuntimeDomainOwnerFreeRowV1(row, ordinal); err != nil {
			t.Fatalf("canonical FREE row %d: %v", ordinal, err)
		}
	}
	if !bytes.Equal(
		arena[runtimeabi.RuntimeDomainOwnerSlotCountV1*runtimeabi.RuntimeDomainOwnerSlotBytesV1:],
		make([]byte, runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2-
			runtimeabi.RuntimeDomainOwnerSlotCountV1*runtimeabi.RuntimeDomainOwnerSlotBytesV1),
	) {
		t.Fatal("Runtime owner mapping tail is not zero")
	}

	for name, mutate := range map[string]func([]byte){
		"state": func(row []byte) {
			binary.LittleEndian.PutUint32(row[0:4], uint32(runtimeabi.RuntimeDomainOwnerInitializingV1))
		},
		"ordinal": func(row []byte) {
			binary.LittleEndian.PutUint32(row[4:8], 4)
		},
		"generation": func(row []byte) {
			binary.LittleEndian.PutUint64(row[8:16], 1)
		},
		"domain": func(row []byte) {
			binary.LittleEndian.PutUint64(row[16:24], 1)
		},
		"authority": func(row []byte) {
			binary.LittleEndian.PutUint64(row[24:32], 1)
		},
		"digest": func(row []byte) {
			row[32] = 1
		},
	} {
		candidate := append([]byte(nil), arena[64:128]...)
		mutate(candidate)
		if err := runtimeabi.ValidateRuntimeDomainOwnerFreeRowV1(candidate, 1); err == nil {
			t.Fatalf("noncanonical FREE-row %s was accepted", name)
		}
	}
	badArena := make([]byte, len(arena))
	badArena[len(badArena)-1] = 1
	if err := runtimeabi.InitializeRuntimeDomainOwnerFreeRowsV1(badArena); err == nil {
		t.Fatal("nonzero Runtime owner mapping tail was accepted")
	}
}

func TestTerminalProofKernelCombinedHandoffIsExactUpstreamPreimage(t *testing.T) {
	proof := runtimeabi.KernelCombinedTerminalProofV1{
		RequestBase:         0x0000_0001_0000_0000,
		IslandBase:          0x0000_0002_0000_0000,
		RuntimeBase:         0x0000_0003_0000_0000,
		RequestLayoutDigest: sha256.Sum256([]byte("request-owner-layout")),
		IslandLayoutDigest:  sha256.Sum256([]byte("island-owner-layout")),
		RuntimeLayoutDigest: sha256.Sum256([]byte("runtime-owner-layout")),
	}
	wire, err := proof.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != runtimeabi.KernelCombinedTerminalProofBytesV1 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 1 ||
		binary.LittleEndian.Uint32(wire[4:8]) !=
			runtimeabi.KernelCombinedTerminalProofBytesV1 ||
		binary.LittleEndian.Uint64(wire[8:16]) != 0x0e ||
		binary.LittleEndian.Uint64(wire[16:24]) != 0x1c ||
		binary.LittleEndian.Uint64(wire[24:32]) != proof.RequestBase ||
		binary.LittleEndian.Uint64(wire[32:40]) !=
			uint64(runtimeabi.MemoryTypedOwnerRequestMappingBytesV2) ||
		binary.LittleEndian.Uint64(wire[40:48]) != 1 ||
		binary.LittleEndian.Uint64(wire[48:56]) != proof.IslandBase ||
		binary.LittleEndian.Uint64(wire[56:64]) !=
			uint64(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2) ||
		binary.LittleEndian.Uint64(wire[64:72]) != 1 ||
		binary.LittleEndian.Uint64(wire[72:80]) != proof.RuntimeBase ||
		binary.LittleEndian.Uint64(wire[80:88]) !=
			uint64(runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2) ||
		binary.LittleEndian.Uint64(wire[88:96]) != 1 ||
		!bytes.Equal(wire[96:128], proof.RequestLayoutDigest[:]) ||
		!bytes.Equal(wire[128:160], proof.IslandLayoutDigest[:]) ||
		!bytes.Equal(wire[160:192], proof.RuntimeLayoutDigest[:]) {
		t.Fatalf("KernelCombinedTerminalProofV1 is not exact: %x", wire)
	}
	digest, err := proof.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	if digest != sha256.Sum256(wire) {
		t.Fatal("KernelCombinedTerminalProofV1 digest does not hash exact bytes")
	}
	if err := runtimeabi.ValidateKernelCombinedTerminalProofV1(wire, proof); err != nil {
		t.Fatalf("valid KernelCombinedTerminalProofV1: %v", err)
	}
	for _, offset := range []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96, 128, 160} {
		candidate := append([]byte(nil), wire...)
		candidate[offset] ^= 0x01
		if err := runtimeabi.ValidateKernelCombinedTerminalProofV1(candidate, proof); err == nil {
			t.Fatalf("KernelCombinedTerminalProofV1 substitution at %d was accepted", offset)
		}
	}
	overlap := proof
	overlap.IslandBase = proof.RequestBase
	if _, err := overlap.MarshalBinary(); err == nil {
		t.Fatal("overlapping KernelCombinedTerminalProofV1 extents were accepted")
	}
}

func TestLifecycleCapsulePlanV5FullCapacityRootLastAndZeroTail(t *testing.T) {
	configuration := sha256.Sum256([]byte("configuration-v3"))
	entries := fullMemrtPlanEntriesV1(configuration)
	plan, err := runtimeabi.BuildMemoryTeardownPlanV5(1, 1, configuration, entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.BytesV1()) != runtimeabi.MemoryTeardownPlanBytesV5 ||
		plan.EntryCountV1() != runtimeabi.MemoryTeardownPlanCapacityEntriesV5 ||
		plan.SerializedBytesV1() != runtimeabi.MemoryTeardownPlanBytesV5 {
		t.Fatalf("full PlanV5 shape = bytes %d entries %d serialized %d",
			len(plan.BytesV1()), plan.EntryCountV1(), plan.SerializedBytesV1())
	}
	last := plan.EntriesV1()[len(entries)-1]
	if last.Stage != runtimeabi.MemrtTeardownStageRootV1 ||
		last.SourceKind != runtimeabi.MemrtTeardownSourceRootV1 {
		t.Fatalf("last PlanV5 entry = %#v", last)
	}
	if err := runtimeabi.ValidateMemoryTeardownPlanV5(plan.BytesV1(), configuration); err != nil {
		t.Fatalf("ValidateMemoryTeardownPlanV5: %v", err)
	}

	smallEntries := []runtimeabi.MemrtTeardownEntryIdentityV1{
		entries[4_096],
		entries[len(entries)-1],
	}
	small, err := runtimeabi.BuildMemoryTeardownPlanV5(1, 1, configuration, smallEntries)
	if err != nil {
		t.Fatal(err)
	}
	wire := small.BytesV1()
	serialized := small.SerializedBytesV1()
	if !bytes.Equal(wire[serialized:], make([]byte, len(wire)-serialized)) {
		t.Fatal("unused PlanV5 rows are not zero")
	}
	wire[len(wire)-1] = 1
	if err := runtimeabi.ValidateMemoryTeardownPlanV5(wire, configuration); err == nil {
		t.Fatal("nonzero unused PlanV5 byte was accepted")
	}
}

func TestLifecycleCapsulePlanV5AcceptsZeroDirectEpochOnly(t *testing.T) {
	configuration := sha256.Sum256([]byte("configuration-v3"))
	entries := fullMemrtPlanEntriesV1(configuration)
	const directIndex = 4_101
	entries[directIndex].Generation = 0
	plan, err := runtimeabi.BuildMemoryTeardownPlanV5(1, 1, configuration, entries)
	if err != nil {
		t.Fatalf("zero direct epoch was rejected: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTeardownPlanV5(plan.BytesV1(), configuration); err != nil {
		t.Fatalf("zero direct epoch wire was rejected: %v", err)
	}

	for _, index := range []int{0, 4_096, 4_103} {
		candidate := fullMemrtPlanEntriesV1(configuration)
		candidate[index].Generation = 0
		if _, err := runtimeabi.BuildMemoryTeardownPlanV5(
			1,
			1,
			configuration,
			candidate,
		); err == nil {
			t.Fatalf("zero generation was accepted for source kind %d", candidate[index].SourceKind)
		}
	}
}

func TestTeardownRetryUsesOneDeadlineFailureBudgetAndSeventeenProductiveBatches(t *testing.T) {
	configuration := sha256.Sum256([]byte("configuration-v3"))
	plan, err := runtimeabi.BuildMemoryTeardownPlanV5(
		1,
		1,
		configuration,
		fullMemrtPlanEntriesV1(configuration),
	)
	if err != nil {
		t.Fatal(err)
	}
	controller, err := runtimeabi.NewKernelMemrtTeardownRetryV1(plan, 30_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	for {
		result, err := controller.RunBatchV1(
			1,
			func(runtimeabi.MemrtTeardownEntryIdentityV1) uint32 {
				return 0
			},
		)
		if err != nil {
			t.Fatal(err)
		}
		if result.RootGone {
			break
		}
	}
	snapshot := controller.SnapshotV1()
	if snapshot.ProductiveBatches != 17 || snapshot.UnmapCount != 4_104 ||
		!snapshot.RootGone || snapshot.FailureCount != 0 {
		t.Fatalf("teardown completion snapshot = %#v", snapshot)
	}

	small, err := runtimeabi.BuildMemoryTeardownPlanV5(
		1,
		1,
		configuration,
		[]runtimeabi.MemrtTeardownEntryIdentityV1{
			fullMemrtPlanEntriesV1(configuration)[4_096],
			fullMemrtPlanEntriesV1(configuration)[4_103],
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	failing, err := runtimeabi.NewKernelMemrtTeardownRetryV1(small, 30_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 65; attempt++ {
		_, runErr := failing.RunBatchV1(1, func(runtimeabi.MemrtTeardownEntryIdentityV1) uint32 {
			return 5
		})
		if attempt <= 64 && runErr != nil {
			t.Fatalf("failure %d rejected early: %v", attempt, runErr)
		}
		if attempt == 65 && runErr == nil {
			t.Fatal("65th teardown failure was accepted")
		}
	}
}

func TestPostRootTeardownNeverCallsOrReadsPlanAgain(t *testing.T) {
	configuration := sha256.Sum256([]byte("configuration-v3"))
	all := fullMemrtPlanEntriesV1(configuration)
	plan, err := runtimeabi.BuildMemoryTeardownPlanV5(
		1,
		1,
		configuration,
		[]runtimeabi.MemrtTeardownEntryIdentityV1{
			all[4_096],
			all[4_103],
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	controller, err := runtimeabi.NewKernelMemrtTeardownRetryV1(plan, 30_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	result, err := controller.RunBatchV1(1, func(runtimeabi.MemrtTeardownEntryIdentityV1) uint32 {
		calls++
		return 0
	})
	if err != nil || !result.RootGone || calls != 2 {
		t.Fatalf("root batch = (%#v,%v), calls=%d", result, err, calls)
	}
	if _, err := controller.RunBatchV1(1, func(runtimeabi.MemrtTeardownEntryIdentityV1) uint32 {
		calls++
		return 0
	}); err == nil {
		t.Fatal("post-root teardown re-entered Memory")
	}
	if calls != 2 {
		t.Fatalf("post-root callback count = %d", calls)
	}
}

func fullMemrtPlanEntriesV1(configuration [32]byte) []runtimeabi.MemrtTeardownEntryIdentityV1 {
	entries := make([]runtimeabi.MemrtTeardownEntryIdentityV1, 0, 4_104)
	for ordinal := uint32(0); ordinal < 4_096; ordinal++ {
		entries = append(entries, runtimeabi.MemrtTeardownEntryIdentityV1{
			Stage:                runtimeabi.MemrtTeardownStageRetainedIslandV1,
			Ordinal:              ordinal,
			Base:                 0x0000_0010_0000_0000 + uint64(ordinal)*4_096,
			Length:               4_096,
			Generation:           1,
			SourceKind:           runtimeabi.MemrtTeardownSourceRetainedIslandV1,
			ConfigurationDigest:  configuration,
			SourceContractDigest: sha256.Sum256([]byte("retained-island")),
			SourceIdentity0:      uint64(ordinal + 1),
			SourceIdentity1:      uint64(ordinal + 1),
		})
	}
	fixed := []struct {
		stage  runtimeabi.MemrtTeardownStageV1
		kind   runtimeabi.MemrtTeardownSourceKindV1
		base   uint64
		length uint64
	}{
		{
			runtimeabi.MemrtTeardownStageAllocatorAuthorityV1,
			runtimeabi.MemrtTeardownSourceAllocatorAuthorityV1,
			0x0000_0020_0000_0000,
			4_194_304,
		},
		{
			runtimeabi.MemrtTeardownStageRemoteArenaV1,
			runtimeabi.MemrtTeardownSourceRemoteArenaV1,
			0x0000_0030_0000_0000,
			17_825_792,
		},
		{
			runtimeabi.MemrtTeardownStageWorkerArenaV1,
			runtimeabi.MemrtTeardownSourceWorkerArenaV1,
			0x0000_0040_0000_0000,
			8_388_608,
		},
		{
			runtimeabi.MemrtTeardownStageDomainArenaV1,
			runtimeabi.MemrtTeardownSourceDomainArenaV1,
			0x0000_0050_0000_0000,
			8_392_704,
		},
		{
			runtimeabi.MemrtTeardownStagePageMapArenaV1,
			runtimeabi.MemrtTeardownSourcePageMapArenaV1,
			0x0000_0060_0000_0000,
			536_870_912,
		},
		{
			runtimeabi.MemrtTeardownStageDirectMetadataV1,
			runtimeabi.MemrtTeardownSourceDirectMetadataV1,
			0x0000_0080_0000_0000,
			4_194_304,
		},
		{
			runtimeabi.MemrtTeardownStageSpanBlockV1,
			runtimeabi.MemrtTeardownSourceSpanBlockV1,
			0x0000_0090_0000_0000,
			536_870_912,
		},
		{
			runtimeabi.MemrtTeardownStageRootV1,
			runtimeabi.MemrtTeardownSourceRootV1,
			0x0000_00b0_0000_0000,
			16_384,
		},
	}
	for _, item := range fixed {
		entries = append(entries, runtimeabi.MemrtTeardownEntryIdentityV1{
			Stage:                item.stage,
			Base:                 item.base,
			Length:               item.length,
			Generation:           1,
			SourceKind:           item.kind,
			ConfigurationDigest:  configuration,
			SourceContractDigest: sha256.Sum256([]byte{byte(item.kind)}),
		})
	}
	return entries
}
