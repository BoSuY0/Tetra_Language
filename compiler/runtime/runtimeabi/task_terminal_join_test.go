package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func taskTerminalContractsForTestV3(t *testing.T) TaskTerminalContractSetV3 {
	t.Helper()
	fixture := actorIdentityFixtureForTestV2(t)
	catalog := actorIdentityCatalogForTestV2(t, fixture.sources)
	contracts, err := BuildTaskTerminalContractSetV3(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return contracts
}

func taskTerminalDigestForTestV3(label string) [32]byte {
	return sha256.Sum256([]byte("task-terminal-v3-test:" + label))
}

func taskTerminalCensusForTestV3(
	t *testing.T,
	contracts TaskTerminalContractSetV3,
	rank uint32,
	kind uint32,
	mappingGeneration uint64,
) TaskTerminalCensusV3 {
	t.Helper()
	spec, ok := taskTerminalLookupEntrySpecV3(rank, kind)
	if !ok || spec.mode != taskTerminalModeLogicalV3 {
		t.Fatal("test requested a nonlogical census")
	}
	layout, ok := taskTerminalExpectedLayoutV3(
		contracts,
		rank,
		kind,
		taskTerminalModeLogicalV3,
	)
	if !ok {
		t.Fatal("test census layout absent")
	}
	census := TaskTerminalCensusV3{
		rank:              rank,
		entryKind:         kind,
		recordCount:       spec.recordCount,
		sourceRecordBytes: spec.sourceRecordBytes,
		mappingGeneration: mappingGeneration,
		layoutDigest:      layout,
		digest:            taskTerminalDigestForTestV3("census"),
	}
	census.seal = taskTerminalCensusSealV3(contracts, census)
	if !census.validV3(contracts) {
		t.Fatal("test census is invalid")
	}
	return census
}

func taskTerminalEntriesForTestV3(
	t *testing.T,
	contracts TaskTerminalContractSetV3,
	rank uint32,
	parentGeneration uint64,
) []TaskTerminalInventoryEntryV3 {
	t.Helper()
	specs := taskTerminalEntrySpecsV3[rank-1]
	entries := make([]TaskTerminalInventoryEntryV3, len(specs))
	for index, spec := range specs {
		kind := uint32(index + 1)
		var entry TaskTerminalInventoryEntryV3
		var err error
		switch spec.mode {
		case taskTerminalModeSealedV3:
			entry, err = BuildTaskTerminalSealedMappingEntryV3(
				contracts,
				parentGeneration,
				0x100000,
				spec.extent,
				taskTerminalDigestForTestV3("parent-content"),
			)
		case taskTerminalModeUnmapV3:
			childKind, ok := taskTerminalUnmapChildKindV3(rank, kind)
			if !ok {
				t.Fatal("test unmap child absent")
			}
			receipt, receiptErr := BuildTaskTerminalUnmapReceiptV3(
				contracts,
				rank,
				kind,
				1,
				uint64(100+childKind),
				uint64(0x1000000+childKind*0x100000),
				spec.extent,
				taskTerminalDigestForTestV3("unmap-content"),
			)
			if receiptErr != nil {
				t.Fatal(receiptErr)
			}
			entry, err = BuildTaskTerminalUnmapEntryV3(contracts, receipt)
		case taskTerminalModeLogicalV3:
			census := taskTerminalCensusForTestV3(
				t,
				contracts,
				rank,
				kind,
				parentGeneration,
			)
			entry, err = BuildTaskTerminalLogicalEntryV3(contracts, census)
		case taskTerminalModeStaticV3:
			entry, err = BuildTaskTerminalStaticImageEntryV3(
				contracts,
				0x8000000,
				4096,
				taskTerminalDigestForTestV3("factory-image"),
			)
		default:
			t.Fatal("test inventory mode is invalid")
		}
		if err != nil {
			t.Fatalf("rank %d kind %d: %v", rank, kind, err)
		}
		entries[index] = entry
	}
	return entries
}

func taskTerminalGroupsForTestV3(
	t *testing.T,
	contracts TaskTerminalContractSetV3,
	parentGeneration uint64,
) [TaskTerminalGroupCountV3]TaskTerminalGroupReceiptV3 {
	t.Helper()
	var groups [TaskTerminalGroupCountV3]TaskTerminalGroupReceiptV3
	for index := range groups {
		rank := uint32(index + 1)
		var err error
		groups[index], err = BuildTaskTerminalGroupReceiptV3(
			contracts,
			rank,
			1,
			parentGeneration,
			taskTerminalEntriesForTestV3(t, contracts, rank, parentGeneration),
		)
		if err != nil {
			t.Fatal(err)
		}
	}
	return groups
}

func TestTaskTerminalJoinV3ContractSetAndCensusEncoding(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	if !contracts.validV3() || contracts.groupContracts[3] == ([32]byte{}) ||
		contracts.actorLayout == ([32]byte{}) ||
		contracts.actorIntegrated == ([32]byte{}) {
		t.Fatal("closed contract set is incomplete")
	}

	builder, err := BeginTaskTerminalCensusV3(contracts, 4, 1, 91)
	if err != nil {
		t.Fatal(err)
	}
	record := make([]byte, 128)
	binary.LittleEndian.PutUint32(record[0:4], 1)
	binary.LittleEndian.PutUint64(record[16:24], 1)
	if err := builder.AppendRecordV3(record); err != nil {
		t.Fatal(err)
	}
	census, err := builder.FinishV3()
	if err != nil {
		t.Fatal(err)
	}
	if !census.validV3(contracts) || census.recordCount != 1 ||
		census.sourceRecordBytes != 128 || census.mappingGeneration != 91 {
		t.Fatal("single-record census encoding differs")
	}
	if _, err := builder.FinishV3(); err == nil {
		t.Fatal("census builder finished twice")
	}
	if err := builder.AppendRecordV3(record); err == nil {
		t.Fatal("finished census accepted another record")
	}
}

func TestTaskTerminalJoinV3CensusFailureBoundaries(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	if _, err := BeginTaskTerminalCensusV3(contracts, 1, 2, 9); err == nil {
		t.Fatal("unmap entry accepted as a logical census")
	}
	if _, err := BeginTaskTerminalCensusV3(contracts, 7, 1, 9); err == nil {
		t.Fatal("out-of-range group accepted")
	}
	if _, err := BeginTaskTerminalCensusV3(contracts, 4, 1, 0); err == nil {
		t.Fatal("zero mapping generation accepted")
	}
	builder, err := BeginTaskTerminalCensusV3(contracts, 4, 1, 9)
	if err != nil {
		t.Fatal(err)
	}
	if err := builder.AppendRecordV3(make([]byte, 127)); err == nil {
		t.Fatal("short source record accepted")
	}
	if _, err := builder.FinishV3(); err == nil {
		t.Fatal("incomplete census accepted")
	}
}

func TestTaskTerminalJoinV3UnmapReceiptRefusals(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	digest := taskTerminalDigestForTestV3("unmap")
	valid := func() error {
		_, err := BuildTaskTerminalUnmapReceiptV3(
			contracts,
			3,
			1,
			1,
			17,
			0x400000,
			67_108_864,
			digest,
		)
		return err
	}
	if err := valid(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		rank      uint32
		kind      uint32
		lifecycle uint64
		mapping   uint64
		base      uint64
		extent    uint64
		digest    [32]byte
	}{
		{"wrong rank", 4, 1, 1, 17, 0x400000, 67_108_864, digest},
		{"wrong kind", 3, 3, 1, 17, 0x400000, 67_108_864, digest},
		{"wrong lifecycle", 3, 1, 2, 17, 0x400000, 67_108_864, digest},
		{"zero mapping", 3, 1, 1, 0, 0x400000, 67_108_864, digest},
		{"unaligned base", 3, 1, 1, 17, 0x400001, 67_108_864, digest},
		{"wrong extent", 3, 1, 1, 17, 0x400000, 67_104_768, digest},
		{"zero digest", 3, 1, 1, 17, 0x400000, 67_108_864, [32]byte{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := BuildTaskTerminalUnmapReceiptV3(
				contracts,
				test.rank,
				test.kind,
				test.lifecycle,
				test.mapping,
				test.base,
				test.extent,
				test.digest,
			)
			if err == nil {
				t.Fatal("invalid unmap receipt accepted")
			}
		})
	}
}

func TestTaskTerminalJoinV3BuildsSixExactGroups(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	groups := taskTerminalGroupsForTestV3(t, contracts, 71)
	wantCounts := [TaskTerminalGroupCountV3]uint32{
		16_385,
		143_394,
		794_624,
		73_857,
		41_234,
		5_120,
	}
	for index, group := range groups {
		if !group.validV3(contracts) || group.receipt.Rank != uint32(index+1) {
			t.Fatalf("group %d is not canonical", index+1)
		}
		wire := group.receipt.Bytes[:]
		if got := binary.LittleEndian.Uint32(wire[32:36]); got != wantCounts[index] {
			t.Fatalf("group %d scanned %d, want %d", index+1, got, wantCounts[index])
		}
		if group.inventoryRoot == ([32]byte{}) ||
			taskTerminalDigestAtV3(wire, 96) != contracts.groupContracts[index] {
			t.Fatalf("group %d digest chain differs", index+1)
		}
	}
}

func TestTaskTerminalJoinV3GroupFailureBoundaries(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	entries := taskTerminalEntriesForTestV3(t, contracts, 3, 71)
	if _, err := BuildTaskTerminalGroupReceiptV3(
		contracts,
		3,
		1,
		71,
		entries[:len(entries)-1],
	); err == nil {
		t.Fatal("short inventory accepted")
	}
	wrongOrder := append([]TaskTerminalInventoryEntryV3(nil), entries...)
	wrongOrder[0], wrongOrder[1] = wrongOrder[1], wrongOrder[0]
	if _, err := BuildTaskTerminalGroupReceiptV3(
		contracts,
		3,
		1,
		71,
		wrongOrder,
	); err == nil {
		t.Fatal("reordered inventory accepted")
	}
	wrongGeneration := append([]TaskTerminalInventoryEntryV3(nil), entries...)
	census := taskTerminalCensusForTestV3(t, contracts, 3, 3, 72)
	var err error
	wrongGeneration[2], err = BuildTaskTerminalLogicalEntryV3(contracts, census)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildTaskTerminalGroupReceiptV3(
		contracts,
		3,
		1,
		71,
		wrongGeneration,
	); err == nil {
		t.Fatal("detached census generation accepted")
	}
	entries[2].wire[80] ^= 1
	if _, err := BuildTaskTerminalGroupReceiptV3(
		contracts,
		3,
		1,
		71,
		entries,
	); err == nil {
		t.Fatal("altered inventory accepted")
	}
}

func TestTaskTerminalJoinV3BuildsActorProofDAG(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	groups := taskTerminalGroupsForTestV3(t, contracts, 71)
	input := TaskTerminalProofInputV3{
		LifecycleGeneration:  1,
		MappingGeneration:    71,
		MappingBase:          0x200000,
		MappingBytes:         TaskTerminalParentMappingBytesV3,
		MappingContentDigest: taskTerminalDigestForTestV3("parent"),
	}
	chain, err := BuildTaskTerminalReceiptChainV3(contracts, input, groups)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTaskTerminalReceiptChainV3(contracts, chain); err != nil {
		t.Fatal(err)
	}
	if chain.proofDigest == ([32]byte{}) ||
		binary.LittleEndian.Uint32(chain.proof[188:192]) != TaskTerminalGroupCountV3 ||
		binary.LittleEndian.Uint32(chain.rawReceipt[12:16]) != taskTerminalStateFrozenV3 ||
		taskTerminalDigestAtV3(chain.rawReceipt[:], 80) != chain.proofDigest {
		t.Fatal("Actor proof or raw receipt differs")
	}
	receipts := chain.GroupReceiptsV3()
	root, err := MemrtTerminalChildMerkleRootV1(
		MemrtExternalOwnerActorTaskV1,
		receipts[:],
	)
	if err != nil {
		t.Fatal(err)
	}
	if taskTerminalDigestAtV3(chain.proof[:], 112) != root {
		t.Fatal("six-group Merkle root differs")
	}
}

func TestTaskTerminalJoinV3ProofRefusesDetachedOrChangedEvidence(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	groups := taskTerminalGroupsForTestV3(t, contracts, 71)
	input := TaskTerminalProofInputV3{
		LifecycleGeneration:  1,
		MappingGeneration:    71,
		MappingBase:          0x200000,
		MappingBytes:         TaskTerminalParentMappingBytesV3,
		MappingContentDigest: taskTerminalDigestForTestV3("parent"),
	}
	for _, test := range []struct {
		name   string
		mutate func(*TaskTerminalProofInputV3, *[TaskTerminalGroupCountV3]TaskTerminalGroupReceiptV3)
	}{
		{"unjoined lifecycle", func(in *TaskTerminalProofInputV3, _ *[6]TaskTerminalGroupReceiptV3) {
			in.LifecycleGeneration = 0
		}},
		{"wrong mapping bytes", func(in *TaskTerminalProofInputV3, _ *[6]TaskTerminalGroupReceiptV3) {
			in.MappingBytes -= 4_096
		}},
		{"wrong mapping generation", func(
			in *TaskTerminalProofInputV3,
			_ *[6]TaskTerminalGroupReceiptV3,
		) {
			in.MappingGeneration++
		}},
		{"reordered groups", func(_ *TaskTerminalProofInputV3, gs *[6]TaskTerminalGroupReceiptV3) {
			gs[0], gs[1] = gs[1], gs[0]
		}},
		{"altered group", func(_ *TaskTerminalProofInputV3, gs *[6]TaskTerminalGroupReceiptV3) {
			gs[0].receipt.Bytes[0] ^= 1
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			changedInput := input
			changedGroups := groups
			test.mutate(&changedInput, &changedGroups)
			if _, err := BuildTaskTerminalReceiptChainV3(
				contracts,
				changedInput,
				changedGroups,
			); err == nil {
				t.Fatal("detached terminal evidence accepted")
			}
		})
	}

	chain, err := BuildTaskTerminalReceiptChainV3(contracts, input, groups)
	if err != nil {
		t.Fatal(err)
	}
	chain.proof[80] ^= 1
	if err := ValidateTaskTerminalReceiptChainV3(contracts, chain); err == nil {
		t.Fatal("changed proof validated")
	}
}

func taskTerminalProducerRecordForTestV4(t *testing.T) []byte {
	t.Helper()
	_, _, children := taskOwnerTerminalFixtureV3(t)
	wire := make([]byte, TaskTerminalProducerRecordBytesV4)
	binary.LittleEndian.PutUint32(wire[0:4], 4)
	binary.LittleEndian.PutUint32(wire[4:8], TaskTerminalProducerRecordBytesV4)
	binary.LittleEndian.PutUint64(wire[8:16], TaskTerminalProducerFrozenPhaseV4)
	binary.LittleEndian.PutUint64(
		wire[16:24],
		uint64(TaskOwnerLeaseChildrenTerminalV3),
	)
	binary.LittleEndian.PutUint64(wire[24:32], 7)
	binary.LittleEndian.PutUint64(wire[32:40], MemoryActorChildRequiredMaskV1)
	binary.LittleEndian.PutUint64(
		wire[40:48],
		binary.LittleEndian.Uint64(children[0][MemoryActorChildRowDomainOffsetV1:]),
	)
	binary.LittleEndian.PutUint64(
		wire[48:56],
		binary.LittleEndian.Uint64(children[0][MemoryActorChildRowAuthorityOffsetV1:]),
	)
	binary.LittleEndian.PutUint64(wire[56:64], 1)
	for index := range children {
		rowOffset := TaskTerminalProducerRowsOffsetV4 +
			index*TaskOwnerChildIdentityBytesV3
		copy(wire[rowOffset:], children[index][:])
		identity := taskOwnerChildIdentityFromWireV3(children[index])
		receipt := taskOwnerChildReceiptV3(identity)
		receiptOffset := TaskTerminalProducerReceiptsOffsetV4 +
			index*MemoryActorChildReceiptBytesV1
		copy(wire[receiptOffset:], receipt[:])
	}
	taskTerminalResealProducerForTestV4(wire)
	return wire
}

func taskTerminalResealProducerForTestV4(wire []byte) {
	chain := sha256.Sum256(
		wire[TaskTerminalProducerReceiptsOffsetV4:TaskTerminalProducerReceiptsEndV4],
	)
	copy(wire[TaskTerminalProducerChainDigestOffsetV4:], chain[:])
	record := sha256.Sum256(wire[:TaskTerminalProducerRecordDigestOffsetV4])
	copy(wire[TaskTerminalProducerRecordDigestOffsetV4:], record[:])
}

func TestTaskTerminalJoinV3ProofRefusesLivePendingOrPair(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	input := TaskTerminalProofInputV3{
		LifecycleGeneration:  1,
		MappingGeneration:    71,
		MappingBase:          0x200000,
		MappingBytes:         TaskTerminalParentMappingBytesV3,
		MappingContentDigest: taskTerminalDigestForTestV3("parent"),
	}
	chain, err := BuildTaskTerminalReceiptChainV3(
		contracts,
		input,
		taskTerminalGroupsForTestV3(t, contracts, input.MappingGeneration),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		offset int
	}{
		{"live", 176},
		{"pending", 180},
		{"nonzero-pair", 184},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := chain
			binary.LittleEndian.PutUint32(changed.proof[test.offset:], 1)
			changed.proofDigest = sha256.Sum256(changed.proof[:])
			buildTaskTerminalRawReceiptV3(
				&changed.rawReceipt,
				contracts,
				input,
				changed.proofDigest,
			)
			changed.seal = taskTerminalChainSealV3(contracts, changed)
			if ValidateTaskTerminalReceiptChainV3(contracts, changed) == nil {
				t.Fatal("nonterminal external proof was accepted")
			}
		})
	}
}

func taskTerminalFrozenRecordForTestV3(t *testing.T) []byte {
	t.Helper()
	census, construction, _ := taskOwnerTerminalFixtureV3(t)
	producer := taskTerminalProducerRecordForTestV4(t)
	wire := make([]byte, TaskTerminalFrozenRecordBytesV3)
	binary.LittleEndian.PutUint32(wire[0:4], 3)
	binary.LittleEndian.PutUint32(wire[4:8], TaskTerminalFrozenRecordBytesV3)
	binary.LittleEndian.PutUint64(wire[8:16], TaskTerminalNativeFrozenPhaseV3)
	binary.LittleEndian.PutUint64(wire[16:24], TaskTerminalNativeOperationMaskV3)
	binary.LittleEndian.PutUint64(wire[24:32], 11)
	copy(wire[TaskTerminalFrozenCensusOffsetV3:], census[:])
	copy(wire[TaskTerminalFrozenConstructV3:], construction[:])
	copy(wire[TaskTerminalFrozenProducerOffsetV3:], producer)
	return wire
}

func TestTaskTerminalJoinV3ParsesExactNativeRecord(t *testing.T) {
	wire := taskTerminalFrozenRecordForTestV3(t)
	record, err := ParseTaskTerminalFrozenRecordV3(wire)
	if err != nil {
		t.Fatal(err)
	}
	var want [TaskTerminalFrozenRecordBytesV3]byte
	copy(want[:], wire)
	if record.BytesV3() != want || record.DigestV3() != sha256.Sum256(wire) {
		t.Fatal("frozen record copy or digest differs")
	}
	if record.CensusRecordV3().IdentityV3().LeaseEpoch != 10 ||
		record.OwnerConstructionRecordV3().IdentityV3().LeaseEpoch != 11 ||
		record.ProducerRecordV4().LeaseEpochV4() != 7 ||
		len(record.ProducerRecordV4().UnmapReceiptBytesV4()) !=
			TaskOwnerChildCountV3 {
		t.Fatal("exact getter payload changed")
	}
	entries, err := BuildTaskTerminalNativeUnmapEntriesV3(
		taskTerminalContractsForTestV3(t),
		record.ProducerRecordV4(),
	)
	if err != nil {
		t.Fatal(err)
	}
	for index := range entries {
		if !entries[index].validV3(taskTerminalContractsForTestV3(t)) {
			t.Fatalf("native unmap entry %d is invalid", index)
		}
	}
	wire[TaskTerminalFrozenCensusOffsetV3] ^= 1
	if record.BytesV3()[TaskTerminalFrozenCensusOffsetV3] == wire[TaskTerminalFrozenCensusOffsetV3] {
		t.Fatal("parsed frozen record aliases caller bytes")
	}
}

func taskTerminalRewriteProducerReceiptForTestV4(wire []byte, index int) {
	rowOffset := TaskTerminalProducerRowsOffsetV4 +
		index*TaskOwnerChildIdentityBytesV3
	var row [TaskOwnerChildIdentityBytesV3]byte
	copy(row[:], wire[rowOffset:rowOffset+TaskOwnerChildIdentityBytesV3])
	identity := taskOwnerChildIdentityFromWireV3(row)
	receipt := taskOwnerChildReceiptV3(identity)
	receiptDigest := sha256.Sum256(receipt[:])
	copy(
		wire[rowOffset+MemoryActorChildRowReceiptDigestOffsetV1:],
		receiptDigest[:],
	)
	receiptOffset := TaskTerminalProducerReceiptsOffsetV4 +
		index*MemoryActorChildReceiptBytesV1
	copy(wire[receiptOffset:], receipt[:])
}

func TestTaskTerminalProducerV4RefusesMutatedEvidence(t *testing.T) {
	tests := []struct {
		name   string
		reseal bool
		mutate func([]byte)
	}{
		{"version", true, func(wire []byte) {
			binary.LittleEndian.PutUint32(wire[0:4], 3)
		}},
		{"size", true, func(wire []byte) {
			binary.LittleEndian.PutUint32(wire[4:8], 2_047)
		}},
		{"phase", true, func(wire []byte) {
			binary.LittleEndian.PutUint64(wire[8:16], 1)
		}},
		{"operation", true, func(wire []byte) {
			binary.LittleEndian.PutUint64(wire[16:24], 5)
		}},
		{"epoch", true, func(wire []byte) {
			binary.LittleEndian.PutUint64(wire[24:32], 0)
		}},
		{"mask", true, func(wire []byte) {
			binary.LittleEndian.PutUint64(wire[32:40], 0x1f)
		}},
		{"mixed-ledger", true, func(wire []byte) {
			row := TaskTerminalProducerRowsOffsetV4 +
				5*TaskOwnerChildIdentityBytesV3
			binary.LittleEndian.PutUint64(
				wire[row+MemoryActorChildRowDomainOffsetV1:],
				0x9_0000_0001,
			)
		}},
		{"wrong-generation", true, func(wire []byte) {
			row := TaskTerminalProducerRowsOffsetV4 +
				2*TaskOwnerChildIdentityBytesV3
			binary.LittleEndian.PutUint64(
				wire[row+MemoryActorChildRowMappingGenerationV1:],
				7,
			)
		}},
		{"row-order", true, func(wire []byte) {
			first := TaskTerminalProducerRowsOffsetV4
			second := first + TaskOwnerChildIdentityBytesV3
			copy(
				wire[first:first+TaskOwnerChildIdentityBytesV3],
				wire[second:second+TaskOwnerChildIdentityBytesV3],
			)
		}},
		{"overlap", true, func(wire []byte) {
			first := TaskTerminalProducerRowsOffsetV4
			second := first + TaskOwnerChildIdentityBytesV3
			base := binary.LittleEndian.Uint64(
				wire[first+MemoryActorChildRowBaseOffsetV1:],
			)
			binary.LittleEndian.PutUint64(
				wire[second+MemoryActorChildRowBaseOffsetV1:],
				base,
			)
			taskTerminalRewriteProducerReceiptForTestV4(wire, 1)
		}},
		{"row-reserved", true, func(wire []byte) {
			wire[TaskTerminalProducerRowsOffsetV4+76] = 1
		}},
		{"receipt", true, func(wire []byte) {
			wire[TaskTerminalProducerReceiptsOffsetV4+80] ^= 1
		}},
		{"chain-digest", false, func(wire []byte) {
			wire[TaskTerminalProducerChainDigestOffsetV4] ^= 1
			record := sha256.Sum256(
				wire[:TaskTerminalProducerRecordDigestOffsetV4],
			)
			copy(wire[TaskTerminalProducerRecordDigestOffsetV4:], record[:])
		}},
		{"record-digest", false, func(wire []byte) {
			wire[TaskTerminalProducerRecordDigestOffsetV4] ^= 1
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wire := taskTerminalProducerRecordForTestV4(t)
			test.mutate(wire)
			if test.reseal {
				taskTerminalResealProducerForTestV4(wire)
			}
			if _, err := ParseTaskTerminalProducerRecordV4(wire); err == nil {
				t.Fatal("mutated producer evidence was accepted")
			}
		})
	}
}

func TestTaskTerminalNativeReceiptChainBindsSixUnmaps(t *testing.T) {
	contracts := taskTerminalContractsForTestV3(t)
	terminal, err := ParseTaskTerminalFrozenRecordV3(
		taskTerminalFrozenRecordForTestV3(t),
	)
	if err != nil {
		t.Fatal(err)
	}
	native, err := BuildTaskTerminalNativeUnmapEntriesV3(
		contracts,
		terminal.ProducerRecordV4(),
	)
	if err != nil {
		t.Fatal(err)
	}
	construction := terminal.OwnerConstructionRecordV3().IdentityV3()
	parentDigest := taskTerminalDigestForTestV3("native-parent")
	input := TaskTerminalProofInputV3{
		LifecycleGeneration:  1,
		MappingGeneration:    construction.MappingGeneration,
		MappingBase:          construction.MappingBase,
		MappingBytes:         construction.MappingBytes,
		MappingContentDigest: parentDigest,
	}
	var inventories [TaskTerminalGroupCountV3][]TaskTerminalInventoryEntryV3
	var detached TaskTerminalInventoryEntryV3
	for rankIndex := range inventories {
		rank := uint32(rankIndex + 1)
		inventories[rankIndex] = taskTerminalEntriesForTestV3(t, contracts, rank, 1)
		for entryIndex := range inventories[rankIndex] {
			kind, unmap := taskTerminalUnmapChildKindV3(
				rank,
				uint32(entryIndex+1),
			)
			if !unmap {
				continue
			}
			if kind == 1 {
				detached = inventories[rankIndex][entryIndex]
			}
			inventories[rankIndex][entryIndex] = native[kind-1]
		}
	}
	inventories[0][0], err = BuildTaskTerminalSealedMappingEntryV3(
		contracts,
		construction.MappingGeneration,
		construction.MappingBase,
		construction.MappingBytes,
		parentDigest,
	)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := BuildTaskTerminalNativeReceiptChainV3(
		contracts,
		terminal,
		input,
		inventories,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTaskTerminalNativeReceiptChainV3(
		contracts,
		terminal,
		inventories,
		chain,
	); err != nil {
		t.Fatal(err)
	}
	detachedInventories := inventories
	detachedInventories[0] = append(
		[]TaskTerminalInventoryEntryV3(nil),
		inventories[0]...,
	)
	detachedInventories[0][1] = detached
	if _, err := BuildTaskTerminalNativeReceiptChainV3(
		contracts,
		terminal,
		input,
		detachedInventories,
	); err == nil {
		t.Fatal("detached unmap inventory was accepted")
	}
	input.MappingGeneration++
	if _, err := BuildTaskTerminalNativeReceiptChainV3(
		contracts,
		terminal,
		input,
		inventories,
	); err == nil {
		t.Fatal("detached parent generation was accepted")
	}
	input.MappingGeneration--
	input.MappingContentDigest = taskTerminalDigestForTestV3("detached-parent")
	if _, err := BuildTaskTerminalNativeReceiptChainV3(
		contracts,
		terminal,
		input,
		inventories,
	); err == nil {
		t.Fatal("detached parent content digest was accepted")
	}
	input.MappingContentDigest = parentDigest
	detachedInventories = inventories
	detachedInventories[0] = append(
		[]TaskTerminalInventoryEntryV3(nil),
		inventories[0]...,
	)
	detachedInventories[0][0], err = BuildTaskTerminalSealedMappingEntryV3(
		contracts,
		construction.MappingGeneration,
		construction.MappingBase+4_096,
		construction.MappingBytes,
		parentDigest,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildTaskTerminalNativeReceiptChainV3(
		contracts,
		terminal,
		input,
		detachedInventories,
	); err == nil {
		t.Fatal("detached parent mapping inventory was accepted")
	}
}

func TestTaskTerminalJoinV3FrozenRecordRefusesMutation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{"version", func(wire []byte) { binary.LittleEndian.PutUint32(wire[0:4], 2) }},
		{"size", func(wire []byte) { binary.LittleEndian.PutUint32(wire[4:8], 2_559) }},
		{"phase", func(wire []byte) { binary.LittleEndian.PutUint64(wire[8:16], 5) }},
		{"operations", func(wire []byte) { binary.LittleEndian.PutUint64(wire[16:24], 0x0f) }},
		{"epoch", func(wire []byte) { binary.LittleEndian.PutUint64(wire[24:32], 0) }},
		{"census", func(wire []byte) {
			clear(wire[TaskTerminalFrozenCensusOffsetV3:TaskTerminalFrozenCensusEndV3])
		}},
		{"construction", func(wire []byte) {
			clear(wire[TaskTerminalFrozenConstructV3:TaskTerminalFrozenConstructEndV3])
		}},
		{"producer", func(wire []byte) {
			clear(wire[TaskTerminalFrozenProducerOffsetV3:TaskTerminalFrozenProducerEndV3])
		}},
		{"producer-epoch", func(wire []byte) {
			producer := wire[TaskTerminalFrozenProducerOffsetV3:TaskTerminalFrozenProducerEndV3]
			binary.LittleEndian.PutUint64(producer[24:32], 8)
			taskTerminalResealProducerForTestV4(producer)
		}},
		{"retained-order", func(wire []byte) {
			binary.LittleEndian.PutUint64(wire[24:32], 10)
		}},
		{"reserved", func(wire []byte) { wire[len(wire)-1] = 1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wire := taskTerminalFrozenRecordForTestV3(t)
			test.mutate(wire)
			if _, err := ParseTaskTerminalFrozenRecordV3(wire); err == nil {
				t.Fatal("mutated frozen record was accepted")
			}
		})
	}
}
