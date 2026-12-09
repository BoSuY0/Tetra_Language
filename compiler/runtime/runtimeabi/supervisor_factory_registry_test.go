package runtimeabi

import (
	"bytes"
	"testing"
)

func TestSupervisorFactoryRegistryIsPermutationInvariantAndDenseV1(t *testing.T) {
	definitions := []SupervisorFactoryDefinitionV1{
		supervisorFactoryDefinitionForTestV1(2, []byte("beta")),
		supervisorFactoryDefinitionForTestV1(1, []byte("alpha")),
		supervisorFactoryDefinitionForTestV1(3, nil),
	}
	objectDigest := [32]byte{0x44}
	first, err := BuildSupervisorFactoryRegistryV1(0x2000, objectDigest, definitions)
	if err != nil {
		t.Fatal(err)
	}
	permuted := []SupervisorFactoryDefinitionV1{definitions[2], definitions[0], definitions[1]}
	second, err := BuildSupervisorFactoryRegistryV1(0x2000, objectDigest, permuted)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Image, second.Image) || len(first.Rows) != 3 {
		t.Fatal("supervisor registry changed with source order")
	}
	for index, row := range first.Rows {
		if row.FactoryID != uint32(SupervisorFactoryFirstIDV1+index) ||
			row.ResultMinBytes != SupervisorFactoryResultBytesV1 ||
			row.FactoryKeyDigest == ([32]byte{}) || row.FactoryDigest == ([32]byte{}) ||
			row.DispatchCaseDigest == ([32]byte{}) {
			t.Fatalf("supervisor registry row %d = %#v", index, row)
		}
	}
	bad := append([]byte(nil), first.Image...)
	bad[SupervisorFactoryRegistryHeaderBytesV1+224] ^= 1
	if _, err := ValidateSupervisorFactoryRegistryImageV1(bad, 0x2000, objectDigest); err == nil {
		t.Fatal("supervisor registry accepted a final-digest substitution")
	}
}

func TestSupervisorFactoryRegistryRejectsBoundsAndDuplicateDriftV1(t *testing.T) {
	definition := supervisorFactoryDefinitionForTestV1(1, nil)
	bad := definition
	bad.Config = make([]byte, SupervisorFactoryMaxConfigBytesV1+1)
	if _, err := BuildSupervisorFactoryRegistryV1(
		0x2000, [32]byte{1}, []SupervisorFactoryDefinitionV1{bad},
	); err == nil {
		t.Fatal("accepted config byte 65,537")
	}
	bad = definition
	bad.StateAlign = 32
	if _, err := BuildSupervisorFactoryRegistryV1(
		0x2000, [32]byte{1}, []SupervisorFactoryDefinitionV1{bad},
	); err == nil {
		t.Fatal("accepted state alignment 32")
	}
	tooMany := make([]SupervisorFactoryDefinitionV1, SupervisorFactoryMaxRowsV1+1)
	if _, err := BuildSupervisorFactoryRegistryV1(0x2000, [32]byte{1}, tooMany); err == nil {
		t.Fatal("accepted factory row 4,097")
	}
	duplicate := definition
	duplicate.StateMaxBytes++
	if _, err := BuildSupervisorFactoryRegistryV1(
		0x2000,
		[32]byte{1},
		[]SupervisorFactoryDefinitionV1{definition, duplicate},
	); err == nil {
		t.Fatal("accepted divergent duplicate factory key")
	}
}

func TestSupervisorFactoryDispatchTreeHasFrozenMaximumShapeV1(t *testing.T) {
	root, comparisons, err := SupervisorFactoryDispatchShapeV1(4_096)
	if err != nil {
		t.Fatal(err)
	}
	if root != 0x1800 || comparisons != 13 {
		t.Fatalf("4,096-row dispatch shape = root %#x comparisons %d", root, comparisons)
	}
	root, comparisons, err = SupervisorFactoryDispatchShapeV1(0)
	if err != nil || root != 0 || comparisons != 0 {
		t.Fatalf("zero-row dispatch shape = %#x/%d/%v", root, comparisons, err)
	}
}

func TestSupervisorFactoryInvocationAndResultAreAuthenticatedNonownersV1(t *testing.T) {
	registry, err := BuildSupervisorFactoryRegistryV1(
		0x2000,
		[32]byte{7},
		[]SupervisorFactoryDefinitionV1{supervisorFactoryDefinitionForTestV1(1, nil)},
	)
	if err != nil {
		t.Fatal(err)
	}
	row := registry.Rows[0]
	binding := MemoryDomainBindingV1{DomainHandle: 0x101, AllocatorAuthority: 0x202}
	invocation := SupervisorFactoryInvocationV1{
		Operation:           uint32(SupervisorFactoryOperationInitV1),
		FactoryRegistryID:   row.FactoryID,
		StateAlign:          row.StateAlign,
		CallSequence:        1,
		SupervisorRef:       ActorRefV1{ActorSlot: 1, Generation: 1},
		ProvisionalChildRef: ActorRefV1{ActorSlot: 2, Generation: 1},
		ChildBinding:        binding,
		ConfigRDataPtr:      row.ConfigRDataOffset,
		ConfigBytes:         uint64(row.ConfigBytes),
		ResultPtr:           0x8000,
		ResultCapacity:      SupervisorFactoryResultBytesV1,
		OwnedRegionPtr:      0x9000,
		OwnedRegionBytes:    256,
		RootAllocation: MemoryRawAllocationV1{
			PayloadPtr: 0xa000, Token: 1, UsableBytes: 1,
			DomainHandle:       binding.DomainHandle,
			AllocatorAuthority: binding.AllocatorAuthority,
		},
		ExpectedFactoryDigest:         row.FactoryDigest,
		ExpectedConfigDigest:          row.PackagedConfigDigest,
		ExpectedStateDescriptorDigest: row.StateDescriptorDigest,
		ExpectedCallABIDigest:         row.CallABIDigest,
	}
	if err := FinalizeSupervisorFactoryInvocationV1(&invocation); err != nil {
		t.Fatal(err)
	}
	if status := ValidateSupervisorFactoryInvocationV1(invocation, row); status != RawCallStatusOKV1 {
		t.Fatalf("supervisor INIT status = %d", status)
	}
	bad := invocation
	bad.FactoryRegistryID++
	if status := ValidateSupervisorFactoryInvocationV1(bad, row); status == RawCallStatusOKV1 {
		t.Fatal("accepted substituted factory ID")
	}
	result := SupervisorFactoryResultV1{
		Outcome:               uint32(SupervisorFactorySuccessV1),
		FactoryRegistryID:     row.FactoryID,
		StateAlign:            row.StateAlign,
		CallSequence:          invocation.CallSequence,
		StateBytes:            row.StateBytes,
		RootAllocation:        invocation.RootAllocation,
		FactoryDigest:         row.FactoryDigest,
		ConfigDigest:          row.PackagedConfigDigest,
		StateDescriptorDigest: row.StateDescriptorDigest,
		CallABIDigest:         row.CallABIDigest,
	}
	if err := FinalizeSupervisorFactoryResultV1(&result); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSupervisorFactoryResultV1(result, invocation, row); err != nil {
		t.Fatal(err)
	}
	result.RootAllocation.Token++
	if err := ValidateSupervisorFactoryResultV1(result, invocation, row); err == nil {
		t.Fatal("accepted result allocation-owner substitution")
	}
}

func TestSupervisorSpecRegistryNameAndBackoffAreClosedV1(t *testing.T) {
	name := "root.worker-1"
	nameDigest, err := SupervisorRegistryNameDigestV1(name)
	if err != nil {
		t.Fatal(err)
	}
	child := SupervisorChildSpecV1{
		ChildIDDigest: [32]byte{1}, FactoryDigest: [32]byte{2},
		EntryDigest: [32]byte{3}, StateDescriptorDigest: [32]byte{4},
		MessageDescriptorDigest: [32]byte{5}, PackagedConfigDigest: [32]byte{6},
		RegistryNameDigest:    nameDigest,
		RestartPolicy:         uint32(SupervisorRestartPermanentV1),
		ShutdownTimeoutMillis: SupervisorShutdownTimeoutMillisV1,
		Flags:                 SupervisorChildFlagHasRegistryNameV1,
		MaxStateBytes:         1, MaxMailboxBytes: 64,
		RegistryNameLength: uint32(len(name)), FactoryRegistryID: SupervisorFactoryFirstIDV1,
	}
	copy(child.RegistryNameBytes[:], name)
	header := SupervisorSpecHeaderV1{
		ApplicationIDDigest: [32]byte{7}, Strategy: uint32(SupervisorStrategyRestForOneV1),
		ChildCount: 1, TreeDepth: 1, ChildSpecsImageOffset: 0x4000,
		ChildSpecsBytes: SupervisorChildSpecBytesV1, RootNameDigest: [32]byte{8},
	}
	header.SpecDigest = SupervisorSpecDigestV1(header, encodeSupervisorChildSpecV1(child))
	if err := ValidateSupervisorSpecV1(header, []SupervisorChildSpecV1{child}); err != nil {
		t.Fatal(err)
	}
	child.RegistryNameBytes[4] = '/'
	if err := ValidateSupervisorSpecV1(header, []SupervisorChildSpecV1{child}); err == nil {
		t.Fatal("accepted noncanonical registry name")
	}
	delay, err := SupervisorBackoffMillisV1(
		ActorRefV1{ActorSlot: 1, Generation: 1},
		0,
		6,
		header.SpecDigest,
	)
	if err != nil || delay < 100 || delay > 5_000 {
		t.Fatalf("supervisor backoff = %d/%v", delay, err)
	}
}

func supervisorFactoryDefinitionForTestV1(
	seed byte,
	config []byte,
) SupervisorFactoryDefinitionV1 {
	return SupervisorFactoryDefinitionV1{
		InitializerLogicalDigest:   [32]byte{seed, 1},
		EntryLogicalDigest:         [32]byte{seed, 2},
		StateDescriptorDigest:      [32]byte{seed, 3},
		MessageDescriptorDigest:    [32]byte{seed, 4},
		Config:                     append([]byte(nil), config...),
		StateAlign:                 1,
		StateBytes:                 0,
		StateMaxBytes:              8,
		StateDescriptorRDataOffset: 0x1000 + uint64(seed)*64,
	}
}
