package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func taskOwnerProgramInputForTestV3() TaskOwnerProgramInputV3 {
	digest := func(value byte) [32]byte {
		var result [32]byte
		for index := range result {
			result[index] = value
		}
		return result
	}
	return TaskOwnerProgramInputV3{
		EntrySymbol:             "__tetra_task_program_leaf_v2_l0001",
		ProgramID:               0x1000,
		PayloadDescriptorDigest: digest(1),
		ResultDescriptorDigest:  digest(2),
		TransferPlanDigest:      digest(3),
		ProgramRowDigest:        digest(4),
		RegistryDigest:          digest(5),
		SourceObjectDigest:      digest(6),
		SourceCodeDigest:        digest(7),
		SourceManifestDigest:    digest(8),
		LocatorObjectDigest:     digest(9),
	}
}

func taskOwnerTerminalFixtureV3(t *testing.T) (
	[TaskOwnerCensusRecordBytesV3]byte,
	[TaskOwnerConstructionRecordBytesV3]byte,
	[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte,
) {
	t.Helper()
	var children [MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte
	const childDomain = uint64(0x1_0000_0003)
	const childAuthority = uint64(0x2_0000_0003)
	base := uint64(0x4000_0000)
	for index := range children {
		kind := MemoryActorChildKindV1(index + 1)
		descriptor, ok := MemoryActorChildDescriptorForKindV1(kind)
		if !ok {
			t.Fatal("child descriptor is absent")
		}
		row := &children[index]
		generation := uint64(1<<32) + uint64(kind)
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowStateOffsetV1:],
			uint64(MemoryActorChildRowChargeReleasedV1))
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowDomainOffsetV1:], childDomain)
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowAuthorityOffsetV1:], childAuthority)
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowOwnerGenerationV1:], 1)
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowMappingGenerationV1:], generation)
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowBaseOffsetV1:], base)
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowExtentOffsetV1:], descriptor.Extent)
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowTokenOffsetV1:],
			generation<<3|uint64(kind))
		binary.LittleEndian.PutUint32(row[MemoryActorChildRowKindOffsetV1:], uint32(kind))
		binary.LittleEndian.PutUint32(row[MemoryActorChildRowRankOffsetV1:], descriptor.GroupRank)
		binary.LittleEndian.PutUint32(row[MemoryActorChildRowEntryKindOffsetV1:],
			descriptor.EntryKind)
		copy(row[MemoryActorChildRowLayoutDigestOffsetV1:], descriptor.LayoutDigest[:])
		content := sha256.Sum256([]byte{byte(kind), 0xa5})
		copy(row[MemoryActorChildRowContentDigestOffsetV1:], content[:])
		binary.LittleEndian.PutUint64(row[MemoryActorChildRowLifecycleGenerationV1:], 1)
		identity := taskOwnerChildIdentityFromWireV3(*row)
		receipt := taskOwnerChildReceiptV3(identity)
		receiptDigest := sha256.Sum256(receipt[:])
		copy(row[MemoryActorChildRowReceiptDigestOffsetV1:], receiptDigest[:])
		base += (descriptor.Extent + 0xffff) &^ 0xffff
	}
	ledger := make([]byte, MemoryActorChildLedgerBytesV1)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderStateOffsetV1:],
		uint64(MemoryActorChildLedgerCommittedV1))
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderDomainOffsetV1:], childDomain)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderAuthorityOffsetV1:], childAuthority)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderOwnerGenerationV1:], 1)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderNextGenerationV1:],
		uint64(1<<32)+uint64(MemoryActorChildCountV1))
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderCreatedMaskOffsetV1:],
		MemoryActorChildRequiredMaskV1)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderInitializedMaskV1:],
		MemoryActorChildRequiredMaskV1)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderRootGenerationV1:], 1)
	for index := range children {
		start := MemoryActorChildHeaderBytesV1 + index*MemoryActorChildRowBytesV1
		copy(ledger[start:], children[index][:])
	}
	ledgerDigest := sha256.Sum256(ledger)

	var construction [TaskOwnerConstructionRecordBytesV3]byte
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{TaskOwnerRecordPhaseOffsetV3, uint64(TaskOwnerPhaseFrozenV3)},
		{TaskOwnerRecordLeaseEpochOffsetV3, 11},
		{TaskOwnerRecordRuntimeHandleOffsetV3, TaskOwnerRuntimeHandleV3},
		{TaskOwnerRecordLifecycleGenerationV3, 4},
		{TaskOwnerRecordMappingBaseOffsetV3, 0x1000_0000},
		{TaskOwnerRecordMappingBytesOffsetV3, TaskOwnerCompositeBytesV3},
		{TaskOwnerRecordMappingGenerationOffsetV3, TaskOwnerMappingGenerationV3},
		{TaskOwnerRecordTaskRowOffsetV3, 0x1000_0000},
		{TaskOwnerRecordTaskOrdinalOffsetV3, TaskOwnerTaskOrdinalV3},
		{TaskOwnerRecordTaskGenerationOffsetV3, TaskOwnerTaskGenerationV3},
		{TaskOwnerRecordDomainOffsetV3, 0x1_0000_0001},
		{TaskOwnerRecordAuthorityOffsetV3, 0x2_0000_0001},
		{TaskOwnerRecordWorkerLocalOffsetV3, 0x3000_0000},
		{TaskOwnerRecordWorkerPhysicalOffsetV3, TaskOwnerWorkerPhysicalIDV3},
		{TaskOwnerRecordWorkerGenerationOffsetV3, TaskOwnerWorkerGenerationV3},
		{TaskOwnerRecordTicketArenaOffsetV3, 0x3100_0000},
		{TaskOwnerRecordTicketOffsetV3, 0x3100_0000},
		{TaskOwnerRecordTicketGenerationOffsetV3, 2},
		{TaskOwnerRecordActivationGenerationV3, TaskOwnerActivationGenerationV3},
		{TaskOwnerRecordChildLedgerBaseOffsetV3, 0x3200_0000},
		{TaskOwnerRecordChildLedgerBytesOffsetV3, MemoryActorChildLedgerBytesV1},
		{TaskOwnerRecordChildTerminalMaskOffsetV3, MemoryActorChildRequiredMaskV1},
		{TaskOwnerRecordAllocationBirthsOffsetV3, 3},
		{TaskOwnerRecordAllocationReleasesOffsetV3, 3},
		{TaskOwnerRecordQueryCountOffsetV3, 1},
		{TaskOwnerRecordEntryCountOffsetV3, 1},
		{TaskOwnerRecordHandoffCountOffsetV3, 1},
	} {
		binary.LittleEndian.PutUint64(construction[field.offset:], field.value)
	}
	copy(construction[TaskOwnerRecordChildLedgerDigestOffsetV3:], ledgerDigest[:])
	program := sha256.Sum256([]byte("program"))
	copy(construction[TaskOwnerRecordProgramDigestOffsetV3:], program[:])
	if err := SealTaskOwnerConstructionRecordV3(&construction); err != nil {
		t.Fatal(err)
	}

	var census [TaskOwnerCensusRecordBytesV3]byte
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{TaskOwnerCensusPhaseOffsetV3, uint64(TaskOwnerPhaseDomainClosedV3)},
		{TaskOwnerCensusAllocationBirthsOffsetV3, 3},
		{TaskOwnerCensusAllocationReleasesOffsetV3, 3},
		{TaskOwnerCensusLiveMappingsOffsetV3, 2},
		{TaskOwnerCensusLeaseEpochOffsetV3, 10},
		{TaskOwnerCensusExecutedMaskOffsetV3, TaskOwnerRequiredOperationMaskV3 &^ (1 << 4)},
		{TaskOwnerCensusChildTerminalMaskOffsetV3, MemoryActorChildRequiredMaskV1},
	} {
		binary.LittleEndian.PutUint64(census[field.offset:], field.value)
	}
	if err := SealTaskOwnerCensusRecordV3(&census); err != nil {
		t.Fatal(err)
	}
	return census, construction, children
}

func TestTaskOwnerTerminalJoinV3RejectsDetachedOrMutatedRecords(t *testing.T) {
	census, construction, children := taskOwnerTerminalFixtureV3(t)
	if err := ValidateTaskOwnerTerminalJoinV3(census, construction, children); err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseTaskOwnerConstructionRecordV3(construction[:]); err != nil ||
		parsed.IdentityV3().ChildTerminalMask != MemoryActorChildRequiredMaskV1 {
		t.Fatalf("construction parser lost child identity: %v", err)
	}
	if parsed, err := ParseTaskOwnerCensusRecordV3(census[:]); err != nil ||
		parsed.IdentityV3().ExecutedMask != TaskOwnerRequiredOperationMaskV3&^(1<<4) {
		t.Fatalf("census parser lost operation identity: %v", err)
	}
	for index := range children {
		parsed, err := ParseTaskOwnerChildIdentityRecordV3(
			MemoryActorChildKindV1(index+1),
			children[index][:],
		)
		if err != nil || parsed.IdentityV3().State != MemoryActorChildRowChargeReleasedV1 {
			t.Fatalf("child %d parser differs: %v", index+1, err)
		}
	}
	resealCensus := func(record *[TaskOwnerCensusRecordBytesV3]byte) {
		digest := taskOwnerCensusDigestV3(record[:TaskOwnerCensusDigestOffsetV3])
		copy(record[TaskOwnerCensusDigestOffsetV3:], digest[:])
	}
	resealConstruction := func(record *[TaskOwnerConstructionRecordBytesV3]byte) {
		digest := taskOwnerRecordDigestV3(record[:TaskOwnerRecordDigestOffsetV3])
		copy(record[TaskOwnerRecordDigestOffsetV3:], digest[:])
	}

	for name, mutate := range map[string]func(
		*[TaskOwnerCensusRecordBytesV3]byte,
		*[TaskOwnerConstructionRecordBytesV3]byte,
		*[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte,
	){
		"census-phase": func(c *[TaskOwnerCensusRecordBytesV3]byte,
			_ *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(c[TaskOwnerCensusPhaseOffsetV3:],
				uint64(TaskOwnerPhaseWorkerJoinedV3))
			resealCensus(c)
		},
		"census-upper-phase-bits": func(c *[TaskOwnerCensusRecordBytesV3]byte,
			_ *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(c[TaskOwnerCensusPhaseOffsetV3:],
				uint64(TaskOwnerPhaseDomainClosedV3)|1<<32)
			resealCensus(c)
		},
		"census-live-mapping": func(c *[TaskOwnerCensusRecordBytesV3]byte,
			_ *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(c[TaskOwnerCensusLiveMappingsOffsetV3:], 1)
			resealCensus(c)
		},
		"census-executed-mask": func(c *[TaskOwnerCensusRecordBytesV3]byte,
			_ *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(c[TaskOwnerCensusExecutedMaskOffsetV3:], 0)
			resealCensus(c)
		},
		"lease-generation": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			r *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(r[TaskOwnerRecordLeaseEpochOffsetV3:], 12)
			resealConstruction(r)
		},
		"construction-upper-phase-bits": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			r *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(r[TaskOwnerRecordPhaseOffsetV3:],
				uint64(TaskOwnerPhaseFrozenV3)|1<<32)
			resealConstruction(r)
		},
		"mapping-generation": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			r *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(r[TaskOwnerRecordMappingGenerationOffsetV3:], 2)
			resealConstruction(r)
		},
		"task-generation": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			r *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(r[TaskOwnerRecordTaskGenerationOffsetV3:], 3)
			resealConstruction(r)
		},
		"worker-generation": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			r *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(r[TaskOwnerRecordWorkerGenerationOffsetV3:], 2)
			resealConstruction(r)
		},
		"ticket-generation": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			r *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(r[TaskOwnerRecordTicketGenerationOffsetV3:], 3)
			resealConstruction(r)
		},
		"task-row": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			r *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(r[TaskOwnerRecordTaskRowOffsetV3:], 0x1000_1000)
			resealConstruction(r)
		},
		"child-reserved": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			_ *[TaskOwnerConstructionRecordBytesV3]byte,
			rows *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			rows[0][76] = 1
		},
		"child-generation": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			_ *[TaskOwnerConstructionRecordBytesV3]byte,
			rows *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(rows[2][MemoryActorChildRowMappingGenerationV1:], 7)
		},
		"mixed-ledger": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			_ *[TaskOwnerConstructionRecordBytesV3]byte,
			rows *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			binary.LittleEndian.PutUint64(rows[5][MemoryActorChildRowDomainOffsetV1:],
				0x1_0000_0004)
		},
		"receipt": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			_ *[TaskOwnerConstructionRecordBytesV3]byte,
			rows *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			rows[3][MemoryActorChildRowReceiptDigestOffsetV1] ^= 1
		},
		"ledger-digest": func(_ *[TaskOwnerCensusRecordBytesV3]byte,
			r *[TaskOwnerConstructionRecordBytesV3]byte,
			_ *[MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte) {
			r[TaskOwnerRecordChildLedgerDigestOffsetV3] ^= 1
			resealConstruction(r)
		},
	} {
		t.Run(name, func(t *testing.T) {
			changedCensus, changedConstruction, changedChildren := census, construction, children
			mutate(&changedCensus, &changedConstruction, &changedChildren)
			if ValidateTaskOwnerTerminalJoinV3(
				changedCensus,
				changedConstruction,
				changedChildren,
			) == nil {
				t.Fatal("mutated terminal join was accepted")
			}
		})
	}
}

func TestTaskOwnerConstructionV3ContractIsClosed(t *testing.T) {
	contract := BuildTaskOwnerConstructionContractV3()
	if err := ValidateTaskOwnerConstructionContractV3(contract); err != nil {
		t.Fatal(err)
	}
	if contract.ABIVersion != 3 || contract.StateBytes != 512 ||
		contract.RecordBytes != 336 || contract.CensusBytes != 128 ||
		contract.LayoutDigest == ([32]byte{}) || contract.ContractDigest == ([32]byte{}) {
		t.Fatal("Task owner construction contract geometry changed")
	}
	seen := map[string]bool{}
	for _, endpoint := range contract.Endpoints {
		if endpoint.Name == "" || seen[endpoint.Name] || endpoint.ContractDigest == ([32]byte{}) ||
			endpoint.PhysicalDigest == ([32]byte{}) {
			t.Fatal("Task owner endpoint inventory is incomplete")
		}
		seen[endpoint.Name] = true
	}
	for index, mutate := range []func(*TaskOwnerConstructionContractV3){
		func(value *TaskOwnerConstructionContractV3) { value.StateBytes-- },
		func(value *TaskOwnerConstructionContractV3) { value.Endpoints[1].ParamSlots-- },
		func(value *TaskOwnerConstructionContractV3) { value.Endpoints[5].Name += "_other" },
		func(value *TaskOwnerConstructionContractV3) { value.LayoutDigest[0] ^= 1 },
		func(value *TaskOwnerConstructionContractV3) { value.ContractDigest[0] ^= 1 },
	} {
		changed := contract
		mutate(&changed)
		if ValidateTaskOwnerConstructionContractV3(changed) == nil {
			t.Fatalf("contract mutation %d was accepted", index)
		}
	}
}

func TestTaskOwnerProgramBindingV3CopiesAndSeals(t *testing.T) {
	input := taskOwnerProgramInputForTestV3()
	binding, err := BuildTaskOwnerProgramBindingV3(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := binding.ValidateV3(); err != nil {
		t.Fatal(err)
	}
	bytes := binding.BytesV3()
	if binary.LittleEndian.Uint64(bytes[24:32]) != TaskOwnerPayloadAllocationBytesV3 ||
		binary.LittleEndian.Uint64(bytes[32:40]) != TaskOwnerResultReserveBytesV3 ||
		binary.LittleEndian.Uint64(bytes[40:48]) != TaskOwnerCandidateBytesV3 ||
		binding.EntrySymbolV3() != input.EntrySymbol || binding.ProgramIDV3() != input.ProgramID ||
		binding.DigestV3() == ([32]byte{}) {
		t.Fatal("Task owner program binding lost physical identity")
	}
	bytes[80] ^= 1
	if binding.BytesV3()[80] == bytes[80] {
		t.Fatal("Task owner program binding exposes mutable bytes")
	}
	for index, mutate := range []func(*TaskOwnerProgramBindingV3){
		func(value *TaskOwnerProgramBindingV3) { value.wire[80] ^= 1 },
		func(value *TaskOwnerProgramBindingV3) { value.entrySymbol += "_other" },
		func(value *TaskOwnerProgramBindingV3) { value.seal[0] ^= 1 },
	} {
		changed := binding
		mutate(&changed)
		if changed.ValidateV3() == nil {
			t.Fatalf("program binding mutation %d was accepted", index)
		}
	}
}

func TestTaskOwnerObjectSetAndConstructionRecordV3(t *testing.T) {
	program, err := BuildTaskOwnerProgramBindingV3(taskOwnerProgramInputForTestV3())
	if err != nil {
		t.Fatal(err)
	}
	var objects [TaskOwnerObjectRoleCountV3][32]byte
	for index := range objects {
		objects[index][0] = byte(index + 1)
	}
	var identity, children, edges [32]byte
	identity[0], children[0], edges[0] = 1, 2, 3
	set, err := BuildTaskOwnerObjectDigestSetV3(objects, program, identity, children, edges)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ValidateV3(); err != nil {
		t.Fatal(err)
	}
	if set.ObjectDigestV3(TaskOwnerObjectSchedulerV3) !=
		objects[TaskOwnerObjectSchedulerV3-1] || set.ProgramDigestV3() != program.DigestV3() {
		t.Fatal("Task owner object role mapping changed")
	}

	var record [TaskOwnerConstructionRecordBytesV3]byte
	binary.LittleEndian.PutUint32(record[TaskOwnerRecordPhaseOffsetV3:],
		uint32(TaskOwnerPhaseActivatedV3))
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{TaskOwnerRecordRuntimeHandleOffsetV3, TaskOwnerRuntimeHandleV3},
		{TaskOwnerRecordLeaseEpochOffsetV3, 1},
		{TaskOwnerRecordLifecycleGenerationV3, 2},
		{TaskOwnerRecordMappingBaseOffsetV3, 0x1000_0000},
		{TaskOwnerRecordMappingBytesOffsetV3, TaskOwnerCompositeBytesV3},
		{TaskOwnerRecordMappingGenerationOffsetV3, 1},
		{TaskOwnerRecordTaskRowOffsetV3, 0x1000_0000},
		{TaskOwnerRecordTaskGenerationOffsetV3, 2},
		{TaskOwnerRecordDomainOffsetV3, 0x1_0000_0001},
		{TaskOwnerRecordAuthorityOffsetV3, 0x1234},
		{TaskOwnerRecordWorkerLocalOffsetV3, 0x2000_0000},
		{TaskOwnerRecordWorkerPhysicalOffsetV3, 1},
		{TaskOwnerRecordWorkerGenerationOffsetV3, 1},
		{TaskOwnerRecordTicketArenaOffsetV3, 0x3000_0000},
		{TaskOwnerRecordTicketOffsetV3, 0x3000_0000},
		{TaskOwnerRecordTicketGenerationOffsetV3, 1},
		{TaskOwnerRecordActivationGenerationV3, 2},
		{TaskOwnerRecordPayloadPointerOffsetV3, 0x4000_0000},
		{TaskOwnerRecordPayloadTokenOffsetV3, 1},
		{TaskOwnerRecordPayloadBytesOffsetV3, 1},
		{TaskOwnerRecordResultPointerOffsetV3, 0x5000_0000},
		{TaskOwnerRecordResultTokenOffsetV3, 2},
		{TaskOwnerRecordResultBytesOffsetV3, 136},
		{TaskOwnerRecordScopeGenerationOffsetV3, 1},
		{TaskOwnerRecordAllocationBirthsOffsetV3, 2},
	} {
		binary.LittleEndian.PutUint64(record[field.offset:], field.value)
	}
	programDigest := program.DigestV3()
	copy(record[TaskOwnerRecordProgramDigestOffsetV3:], programDigest[:])
	if err := SealTaskOwnerConstructionRecordV3(&record); err != nil {
		t.Fatal(err)
	}
	record[TaskOwnerRecordDomainOffsetV3] ^= 1
	if ValidateTaskOwnerConstructionRecordV3(record) == nil {
		t.Fatal("mutated native construction record was accepted")
	}
}
