package memrt

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DomainRootArenaAndSlotLayoutsAreBounded(t *testing.T) {
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	if err := validateLinuxX64MemoryDomainLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryDomainLayout: %v", err)
	}
	if linuxX64MemoryRootReservedZeroTeardownLegacyOffset != 408 ||
		linuxX64MemoryRootDomainArenaGenerationOffset != 208 ||
		linuxX64MemoryRootDomainArenaOffset != 216 ||
		linuxX64MemoryRootBytes != 16384 {
		t.Fatalf(
			"domain root layout = reserved:%d generation:%d arena:%d bytes:%d",
			linuxX64MemoryRootReservedZeroTeardownLegacyOffset,
			linuxX64MemoryRootDomainArenaGenerationOffset,
			linuxX64MemoryRootDomainArenaOffset,
			linuxX64MemoryRootBytes,
		)
	}
	if linuxX64MemoryDomainHeaderBytes != 4096 ||
		linuxX64MemoryDomainSlotBytes != 128 ||
		linuxX64MemoryDomainSlotCount != 65536 ||
		linuxX64MemoryDomainArenaBytes != 8_392_704 ||
		linuxX64MemoryDomainHeaderABIVersion != 2 ||
		linuxX64MemoryDomainIssueSequenceInitial != 1 ||
		linuxX64MemoryDomainArenaGenerationInitial != 1 {
		t.Fatalf(
			"domain arena = header:%d slot:%d count:%d bytes:%d",
			linuxX64MemoryDomainHeaderBytes,
			linuxX64MemoryDomainSlotBytes,
			linuxX64MemoryDomainSlotCount,
			linuxX64MemoryDomainArenaBytes,
		)
	}
	schema := runtimeabi.MemrtSuccessorDomainOwnerLayoutSchemaV1
	headerRecord, ok := runtimeabi.MemrtSuccessorRecordV3(schema, "MemoryDomainArenaHeaderV2")
	if !ok || headerRecord.Size != linuxX64MemoryDomainHeaderBytes {
		t.Fatalf("MemoryDomainArenaHeaderV2 = %+v, %v", headerRecord, ok)
	}
	headerFields := map[string]int{
		"abi_version":        linuxX64MemoryDomainHeaderABIVersionOffset,
		"header_bytes":       linuxX64MemoryDomainHeaderBytesOffset,
		"slot_bytes":         linuxX64MemoryDomainHeaderSlotBytesOffset,
		"slot_count":         linuxX64MemoryDomainHeaderSlotCountOffset,
		"virgin_cursor":      linuxX64MemoryDomainHeaderVirginCursorOffset,
		"free_head_plus_one": linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset,
		"free_count":         linuxX64MemoryDomainHeaderFreeCountOffset,
		"retired_count":      linuxX64MemoryDomainHeaderRetiredCountOffset,
		"live_slot_count":    linuxX64MemoryDomainHeaderLiveSlotCountOffset,
		"registry_lock":      linuxX64MemoryDomainHeaderRegistryLockOffset,
		"issue_sequence":     linuxX64MemoryDomainHeaderIssueSequenceOffset,
		"arena_generation":   linuxX64MemoryDomainHeaderArenaGenerationOffset,
		"layout_digest":      linuxX64MemoryDomainHeaderLayoutDigestOffset,
		"reserved_zero":      linuxX64MemoryDomainHeaderReservedZeroOffset,
	}
	for name, offset := range headerFields {
		field, ok := runtimeabi.MemrtSuccessorFieldV3(schema, "domain_header", name)
		if !ok || int(field.Offset) != offset {
			t.Fatalf("header field %s = %+v, %v, want offset %d", name, field, ok, offset)
		}
	}
	slotRecord, ok := runtimeabi.MemrtSuccessorRecordV3(schema, "MemoryDomainSlotV2")
	if !ok || slotRecord.Size != linuxX64MemoryDomainSlotBytes {
		t.Fatalf("MemoryDomainSlotV2 = %+v, %v", slotRecord, ok)
	}
	slotFields := map[string]int{
		"control":                 linuxX64MemoryDomainControlOffset,
		"domain_handle":           linuxX64MemoryDomainHandleOffset,
		"parent_domain":           linuxX64MemoryDomainParentOffset,
		"parent_authority":        linuxX64MemoryDomainParentAuthorityOffset,
		"kind_owner":              linuxX64MemoryDomainKindOwnerOffset,
		"owner_handle":            linuxX64MemoryDomainOwnerHandleOffset,
		"owner_generation":        linuxX64MemoryDomainOwnerGenerationOffset,
		"budget_bytes":            linuxX64MemoryDomainBudgetOffset,
		"operation_pins":          linuxX64MemoryDomainOperationPinsOffset,
		"live_blocks":             linuxX64MemoryDomainLiveBlocksOffset,
		"live_logical_bytes":      linuxX64MemoryDomainLiveBytesOffset,
		"remote_pending":          linuxX64MemoryDomainRemotePendingOffset,
		"child_count":             linuxX64MemoryDomainChildCountOffset,
		"requested_bytes":         linuxX64MemoryDomainRequestedBytesOffset,
		"usable_bytes":            linuxX64MemoryDomainUsableBytesOffset,
		"peak_live_logical_bytes": linuxX64MemoryDomainPeakLiveBytesOffset,
	}
	for name, offset := range slotFields {
		field, ok := runtimeabi.MemrtSuccessorFieldV3(schema, "slot", name)
		if !ok || int(field.Offset) != offset {
			t.Fatalf("slot field %s = %+v, %v, want offset %d", name, field, ok, offset)
		}
	}
	// Leaf line: control|state|bits=0..2|UNUSED=0|OPENING=1|OPEN=2|CLOSING=3|
	// CLOSED=4|RETIRED=5. The projection generators do not expand this
	// multi-value control line into the enum table, so the values are pinned.
	if linuxX64MemoryDomainStateUnused != 0 || linuxX64MemoryDomainStateOpening != 1 ||
		linuxX64MemoryDomainStateOpen != 2 || linuxX64MemoryDomainStateClosing != 3 ||
		linuxX64MemoryDomainStateClosed != 4 || linuxX64MemoryDomainStateRetired != 5 ||
		linuxX64MemoryDomainGenerationShift != 32 {
		t.Fatal("domain slot control encoding changed")
	}
}

func TestLinuxX64DomainCandidateRemainsPartialAndFailClosed(t *testing.T) {
	candidate, err := buildLinuxX64DomainCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainCandidateObject: %v", err)
	}
	v1Count := len(runtimeabi.MemoryRuntimeV1SymbolContracts())
	v2Contracts := runtimeabi.MemoryRuntimeV2SymbolContracts()
	wantV2 := []runtimeabi.MemoryRuntimeV2SymbolContract{
		v2Contracts[0],
		v2Contracts[1],
		v2Contracts[2],
		v2Contracts[3],
		v2Contracts[7],
		v2Contracts[9],
	}
	if len(providerSymbolsForTest(candidate)) != v1Count+len(wantV2) {
		t.Fatalf("candidate symbols = %d, want v1 plus six v2", len(providerSymbolsForTest(candidate)))
	}
	for index, contract := range wantV2 {
		symbol := providerSymbolsForTest(candidate)[v1Count+index]
		if symbol.Name != contract.Name || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest {
			t.Fatalf("candidate symbol %d = %+v, want %+v", index, symbol, contract)
		}
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("domain candidate validation = %v, want MEMRT1003", err)
	}
	mainObject := domainCandidateReferenceMainForTest()
	selected, err := SelectProvider("linux-x64", []*tobj.Object{mainObject})
	if err != nil || len(selected) != 2 {
		t.Fatalf("production domain selection = %#v, error = %v", selected, err)
	}
	if _, err := SelectProvider(
		"linux-x64",
		[]*tobj.Object{mainObject, candidate},
	); err == nil || !strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("domain candidate entered production selection: %v", err)
	}
	path := filepath.Join(t.TempDir(), "memrt-domain-candidate.tobj")
	if err := tobj.WriteObject(path, candidate); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	roundTripped, err := tobj.ReadObject(path)
	if err != nil {
		t.Fatalf("ReadObject: %v", err)
	}
	if !reflect.DeepEqual(roundTripped.Symbols, candidate.Symbols) ||
		!reflect.DeepEqual(roundTripped.Relocs, candidate.Relocs) ||
		!reflect.DeepEqual(roundTripped.Code, candidate.Code) ||
		!reflect.DeepEqual(roundTripped.Data, candidate.Data) {
		t.Fatal("domain candidate TOBJ round trip changed the object")
	}
}

func domainCandidateReferenceMainForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
	e.XorEaxEax()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
