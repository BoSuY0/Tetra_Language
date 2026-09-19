package runtimeabi

import (
	"encoding/hex"
	"math"
	"reflect"
	"testing"
	"unsafe"
)

func TestMemoryRuntimeV2ContractsFreezeExactLinuxX64ABI(t *testing.T) {
	want := []struct {
		name    string
		params  int
		returns int
		digest  string
	}{
		{MemoryRuntimeInitV2Symbol, 1, 1,
			"fbf11399b2c958f2efc5c62fcd4f56bbff9cb54e3a3ab17a07eae09dbc0449e7"},
		{MemoryRuntimeShutdownV2Symbol, 0, 1,
			"58a45303b75c3a1130dedd09f3dfa4bd0d9fe6f65df0435999956d051d76fcd9"},
		{MemoryRuntimeWorkerAttachV2Symbol, 5, 2,
			"e947f9d158651645fcfbbb815e1ced3a88f743aea2c972779a9ff1ec86d6bb86"},
		{MemoryRuntimeWorkerDetachV2Symbol, 2, 1,
			"4ed8b7c10415bd6dd6a4987e5ac2954b03677eceac530807945917639baae27b"},
		{MemoryRuntimeAllocateV2Symbol, 5, 1,
			"c2f0746b3dd8bb166f2dcaa45f23947e90c3efca9aec63b2388f3abc56628f97"},
		{MemoryRuntimeDropBeginV2Symbol, 4, 1,
			"41d492f671c837735279a41a62c920de89978c771ff454983d6b8e3a7359c423"},
		{MemoryRuntimeDropFinishV2Symbol, 4, 1,
			"de3fbc2eba183460570e0e8ac7b74d6190a5d87f076e2ebac76a7d9eb53323ec"},
		{MemoryRuntimeDomainOpenV2Symbol, 8, 1,
			"0b134adf1d5af73426588b95d77dc8d9f552c703f91a010239fa1698095f5dbb"},
		{MemoryRuntimeDomainMoveV2Symbol, 7, 1,
			"0ee78c3f5c1b13442bffd4b2ef173ff5420177244fb1f39ebda429282d907688"},
		{MemoryRuntimeDomainCloseV2Symbol, 5, 1,
			"dab602fe857c984f5d851d638a44d9df845c10ca57e0d21a9bfd9ffe96c8c741"},
		{MemoryRuntimeTrimV2Symbol, 0, 1,
			"a6a320e2587d665fe0fd8326c37fcb35b9cab9486f6cb295935dde6890930cd4"},
		{MemoryRuntimeTelemetrySnapshotV2Symbol, 3, 2,
			"f4325ddb22b7908d0291f11445ec83eb0b023f04bcce752fe8de68f8d1531cdf"},
	}
	contracts := MemoryRuntimeV2SymbolContracts()
	if len(contracts) != len(want) {
		t.Fatalf("contracts = %d, want %d", len(contracts), len(want))
	}
	for i, expected := range want {
		contract := contracts[i]
		if contract.Name != expected.name || contract.ParamSlots != expected.params ||
			contract.ReturnSlots != expected.returns {
			t.Fatalf("contract[%d] = %+v, want %+v", i, contract, expected)
		}
		// Six scalar register slots plus at most two stack slots
		// (domain_open budget and out pointer, domain_move flags).
		if contract.ParamSlots > 8 || contract.ReturnSlots > 2 {
			t.Fatalf("contract[%d] exceeds scalar SysV slots: %+v", i, contract)
		}
		if contract.Schema != MemoryRuntimeV2ContractSchema ||
			contract.Target != "linux-x64" || contract.Module != MemoryRuntimeV2Module ||
			contract.Semantics == "" {
			t.Fatalf("contract[%d] identity = %+v", i, contract)
		}
		expectedDigest, err := hex.DecodeString(expected.digest)
		if err != nil {
			t.Fatalf("decode digest for %s: %v", expected.name, err)
		}
		if string(contract.Digest[:]) != string(expectedDigest) {
			t.Fatalf("contract %s digest = %x, want %s",
				contract.Name, contract.Digest, expected.digest)
		}
		sig, ok := SignatureForSymbol(contract.Name)
		if !ok || sig.ParamSlots != expected.params || sig.ReturnSlots != expected.returns {
			t.Fatalf("SignatureForSymbol(%q) = %+v,%v", contract.Name, sig, ok)
		}
	}
	if !reflect.DeepEqual(RequiredMemoryRuntimeV2Symbols(), contractNamesV2(contracts)) {
		t.Fatalf("required v2 symbols do not preserve contract order")
	}
}

func TestMemoryRuntimeV2FullProviderDigestIncludesV1AndV2(t *testing.T) {
	wantSymbols := append([]string(nil), RequiredMemoryBackendSymbols()...)
	wantSymbols = append(wantSymbols, RequiredMemoryRuntimeV2Symbols()...)
	if got := RequiredMemoryRuntimeV2FullProviderSymbols(); !reflect.DeepEqual(got, wantSymbols) {
		t.Fatalf("full provider symbols = %#v, want %#v", got, wantSymbols)
	}
	// Every live row is on the successor contract, so the live full-provider
	// digest is the generated MemrtSuccessorFullProviderSHA256V3.
	const wantDigest = "7388830e6fa9f9604bf27fcd935db87b" +
		"b25f2e93cbc1f536717709b7d8a05c61"
	if wantDigest != MemrtSuccessorFullProviderSHA256V3 {
		t.Fatalf("successor full digest = %s, want %s",
			MemrtSuccessorFullProviderSHA256V3, wantDigest)
	}
	if got := MemoryRuntimeV2FullProviderDigest(); hex.EncodeToString(got[:]) != wantDigest {
		t.Fatalf("full provider digest = %x, want %s", got, wantDigest)
	}
}

func TestMemoryRuntimeV2ContractsReturnDefensiveCopies(t *testing.T) {
	contracts := MemoryRuntimeV2SymbolContracts()
	contracts[0].Name = "mutated"
	if MemoryRuntimeV2SymbolContracts()[0].Name == "mutated" {
		t.Fatal("MemoryRuntimeV2SymbolContracts leaked mutable state")
	}
	classes := WorkerSpanHeapV2SizeClasses()
	classes[0] = 999
	if WorkerSpanHeapV2SizeClasses()[0] == 999 {
		t.Fatal("WorkerSpanHeapV2SizeClasses leaked mutable state")
	}
}

func TestMemoryRuntimeV2StatusWordAndCodesAreStable(t *testing.T) {
	want := []MemoryRuntimeV2StatusCode{
		MemoryRuntimeV2StatusOK,
		MemoryRuntimeV2StatusInvalidArgument,
		MemoryRuntimeV2StatusSizeOverflow,
		MemoryRuntimeV2StatusUnsupportedAlignment,
		MemoryRuntimeV2StatusResourceExhausted,
		MemoryRuntimeV2StatusBudgetExceeded,
		MemoryRuntimeV2StatusNotInitialized,
		MemoryRuntimeV2StatusShutDown,
		MemoryRuntimeV2StatusWorkerAlreadyAttached,
		MemoryRuntimeV2StatusWorkerNotAttached,
		MemoryRuntimeV2StatusStaleHandle,
		MemoryRuntimeV2StatusDomainClosed,
		MemoryRuntimeV2StatusDomainNotEmpty,
		MemoryRuntimeV2StatusDomainMismatch,
		MemoryRuntimeV2StatusBufferTooSmall,
		MemoryRuntimeV2StatusBusy,
		MemoryRuntimeV2StatusOSError,
	}
	for i, code := range want {
		if code != MemoryRuntimeV2StatusCode(i) {
			t.Fatalf("status[%d] = %d", i, code)
		}
	}
	word := PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusOSError, 12)
	if word != 0x0000000c00000010 {
		t.Fatalf("packed status = %#x", word)
	}
	code, detail := UnpackMemoryRuntimeV2Status(word)
	if code != MemoryRuntimeV2StatusOSError || detail != 12 {
		t.Fatalf("unpacked status = %d,%d", code, detail)
	}
}

func TestMemoryRuntimeV2WireLayoutsAndEnumsAreStable(t *testing.T) {
	if MemoryAllocationRecordV2PayloadOffset != 0 ||
		MemoryAllocationRecordV2TokenOffset != 8 ||
		MemoryAllocationRecordV2UsableBytesOffset != 16 ||
		MemoryAllocationRecordV2DomainOffset != 24 ||
		MemoryAllocationRecordV2AuthorityOffset != 32 ||
		MemoryAllocationRecordV2Size != 40 || MemoryAllocationRecordV2Alignment != 8 {
		t.Fatalf("allocation record layout changed")
	}
	allocation := MemoryRawAllocationV1{}
	if unsafe.Sizeof(allocation) != MemoryAllocationRecordV2Size ||
		unsafe.Offsetof(allocation.PayloadPtr) != MemoryAllocationRecordV2PayloadOffset ||
		unsafe.Offsetof(allocation.Token) != MemoryAllocationRecordV2TokenOffset ||
		unsafe.Offsetof(allocation.UsableBytes) !=
			MemoryAllocationRecordV2UsableBytesOffset ||
		unsafe.Offsetof(allocation.DomainHandle) != MemoryAllocationRecordV2DomainOffset ||
		unsafe.Offsetof(allocation.AllocatorAuthority) !=
			MemoryAllocationRecordV2AuthorityOffset {
		t.Fatalf("allocation record Go layout changed")
	}
	if MemoryMoveEntryV2PointerOffset != 0 || MemoryMoveEntryV2TokenOffset != 8 ||
		MemoryMoveEntryV2SourceDomainOffset != 16 ||
		MemoryMoveEntryV2SourceAuthorityOffset != 24 || MemoryMoveEntryV2Size != 32 ||
		MemoryMoveEntryV2Alignment != 8 {
		t.Fatalf("move entry layout changed")
	}
	move := MemoryMoveEntryV2{}
	if unsafe.Sizeof(move) != MemoryMoveEntryV2Size ||
		unsafe.Offsetof(move.Pointer) != MemoryMoveEntryV2PointerOffset ||
		unsafe.Offsetof(move.Token) != MemoryMoveEntryV2TokenOffset ||
		unsafe.Offsetof(move.SourceDomain) !=
			MemoryMoveEntryV2SourceDomainOffset ||
		unsafe.Offsetof(move.SourceAuthority) !=
			MemoryMoveEntryV2SourceAuthorityOffset {
		t.Fatalf("move entry Go layout changed")
	}
	if MemoryDomainProcessV2 != 1 || MemoryDomainTaskV2 != 2 ||
		MemoryDomainActorV2 != 3 || MemoryDomainIslandV2 != 4 ||
		MemoryDomainRequestV2 != 5 || MemoryDomainExternalV2 != 6 ||
		MemoryDomainSurfaceRenderV2 != 7 || MemoryDomainSurfaceTextV2 != 8 {
		t.Fatalf("domain kind enum changed")
	}
	if MemoryWorkerAttachCurrentMainV2 != 1 ||
		MemoryWorkerAttachPrepareCloneV2 != 2 ||
		MemoryWorkerAttachActivateCloneV2 != 3 ||
		MemoryWorkerDetachCurrentV2 != 1 ||
		MemoryWorkerDetachAbortPreparedV2 != 2 {
		t.Fatalf("worker mode enum changed")
	}
	if MemoryTransferActorMessageV2 != 1 || MemoryTransferTaskPayloadV2 != 2 ||
		MemoryTransferTaskResultV2 != 3 {
		t.Fatalf("transfer enum changed")
	}
	if MemoryRuntimeTelemetrySchemaV4 != "tetra.runtime.memory.v4" {
		t.Fatalf("telemetry schema = %q", MemoryRuntimeTelemetrySchemaV4)
	}
}

func TestMemoryRuntimeV2TokenAndDomainHandlesRejectZeroAndWrap(t *testing.T) {
	token, err := PackMemoryAllocationTokenV2(7, 9)
	if err != nil || token != 0x0000000700000009 {
		t.Fatalf("PackMemoryAllocationTokenV2 = %#x,%v", token, err)
	}
	epoch, generation, err := UnpackMemoryAllocationTokenV2(token)
	if err != nil || epoch != 7 || generation != 9 {
		t.Fatalf("UnpackMemoryAllocationTokenV2 = %d,%d,%v", epoch, generation, err)
	}
	for _, pair := range [][2]uint32{{0, 1}, {1, 0}, {0, 0}} {
		if _, err := PackMemoryAllocationTokenV2(pair[0], pair[1]); err == nil {
			t.Fatalf("token pair %v accepted", pair)
		}
	}
	if err := ValidateMemoryAllocationIdentityV2(0, 0); err != nil {
		t.Fatalf("empty allocation identity rejected: %v", err)
	}
	for _, pair := range [][2]uint64{{1, 0}, {0, token}} {
		if err := ValidateMemoryAllocationIdentityV2(pair[0], pair[1]); err == nil {
			t.Fatalf("malformed allocation identity %v accepted", pair)
		}
	}
	if next, ok := NextMemoryAllocationGenerationV2(math.MaxUint32); ok || next != 0 {
		t.Fatalf("generation wrap = %d,%v, want retired", next, ok)
	}
	if next, ok := NextMemorySpanOrExtentEpochV2(math.MaxUint32); ok || next != 0 {
		t.Fatalf("span epoch wrap = %d,%v, want retired", next, ok)
	}

	handle, err := PackMemoryDomainHandleV2(5, 3)
	if err != nil || handle != 0x0000000500000003 {
		t.Fatalf("PackMemoryDomainHandleV2 = %#x,%v", handle, err)
	}
	domainEpoch, index, err := UnpackMemoryDomainHandleV2(handle)
	if err != nil || domainEpoch != 5 || index != 3 {
		t.Fatalf("UnpackMemoryDomainHandleV2 = %d,%d,%v", domainEpoch, index, err)
	}
	if MemoryProcessRootDomainHandleV2 != 0x0000000100000001 {
		t.Fatalf("process root domain = %#x", MemoryProcessRootDomainHandleV2)
	}
	if _, err := PackMemoryDomainHandleV2(0, 1); err == nil {
		t.Fatal("zero domain epoch accepted")
	}
	if next, ok := NextMemoryDomainEpochV2(math.MaxUint32); ok || next != 0 {
		t.Fatalf("domain epoch wrap = %d,%v, want retired", next, ok)
	}
}

func TestWorkerSpanHeapV2ClassesAndBoundariesAreExact(t *testing.T) {
	wantClasses := []uint64{
		16, 20, 24, 28, 32, 40, 48, 56, 64, 80, 96, 112, 128,
		160, 192, 224, 256, 320, 384, 448, 512, 640, 768, 896,
		1024, 1280, 1536, 1792, 2048, 2560, 3072, 3584, 4096,
		5120, 6144, 7168, 8192, 10240, 12288, 14336, 16384,
		20480, 24576, 28672, 32768,
	}
	if got := WorkerSpanHeapV2SizeClasses(); !reflect.DeepEqual(got, wantClasses) {
		t.Fatalf("size classes = %#v, want %#v", got, wantClasses)
	}
	if len(wantClasses) != 45 {
		t.Fatalf("test fixture classes = %d, want 45", len(wantClasses))
	}
	tests := []struct {
		requested uint64
		status    MemoryRuntimeV2StatusCode
		kind      MemoryAllocationClassKindV2
		usable    uint64
		span      uint64
		index     int
	}{
		{0, MemoryRuntimeV2StatusOK, MemoryAllocationClassEmptyV2, 0, 0, -1},
		{1, MemoryRuntimeV2StatusOK, MemoryAllocationClassSmallSpanV2, 16, 65536, 0},
		{16, MemoryRuntimeV2StatusOK, MemoryAllocationClassSmallSpanV2, 16, 65536, 0},
		{17, MemoryRuntimeV2StatusOK, MemoryAllocationClassSmallSpanV2, 20, 65536, 1},
		{4096, MemoryRuntimeV2StatusOK, MemoryAllocationClassSmallSpanV2, 4096, 65536, 32},
		{4097, MemoryRuntimeV2StatusOK, MemoryAllocationClassMediumSpanV2,
			5120, 262144, 33},
		{32768, MemoryRuntimeV2StatusOK, MemoryAllocationClassMediumSpanV2,
			32768, 262144, 44},
		{32769, MemoryRuntimeV2StatusOK, MemoryAllocationClassDirectV2,
			32784, 0, -1},
		{math.MaxInt64, MemoryRuntimeV2StatusSizeOverflow,
			MemoryAllocationClassEmptyV2, 0, 0, -1},
	}
	for _, test := range tests {
		class, status := MemoryAllocationClassForRequestV2(test.requested)
		if status != test.status || class.Kind != test.kind ||
			class.UsableBytes != test.usable || class.SpanBytes != test.span ||
			class.ClassIndex != test.index {
			t.Fatalf("class(%d) = %+v,%d, want kind=%d usable=%d span=%d index=%d status=%d",
				test.requested, class, status, test.kind, test.usable, test.span,
				test.index, test.status)
		}
	}
}

func TestMemoryRuntimeV2AlignmentAndSizeValidationAreExact(t *testing.T) {
	for _, alignment := range []uint64{1, 2, 4, 8, 16} {
		if got := ValidateMemoryAllocationAlignmentV2(alignment); got != MemoryRuntimeV2StatusOK {
			t.Fatalf("alignment %d = %d", alignment, got)
		}
	}
	for _, alignment := range []uint64{0, 3, 32} {
		got := ValidateMemoryAllocationAlignmentV2(alignment)
		if got != MemoryRuntimeV2StatusUnsupportedAlignment {
			t.Fatalf("alignment %d = %d", alignment, got)
		}
	}
	if got := ValidateMemoryAllocationSizeV2(math.MaxInt64); got != MemoryRuntimeV2StatusSizeOverflow {
		t.Fatalf("MaxInt64 size validation = %d", got)
	}
	class, status := ValidateMemoryAllocationRequestV2(17, 16)
	if status != MemoryRuntimeV2StatusOK || class.UsableBytes != 20 {
		t.Fatalf("request validation = %+v,%d", class, status)
	}
}

func TestMemoryRuntimeV2FatalDiagnosticsAreStable(t *testing.T) {
	want := []MemoryRuntimeV2FatalDiagnostic{
		{Code: "MEMRT2001", Slug: "foreign_pointer"},
		{Code: "MEMRT2002", Slug: "offset_pointer"},
		{Code: "MEMRT2003", Slug: "zero_or_malformed_token"},
		{Code: "MEMRT2004", Slug: "stale_span_or_extent_epoch"},
		{Code: "MEMRT2005", Slug: "allocation_generation_mismatch"},
		{Code: "MEMRT2006", Slug: "double_drop_or_invalid_block_state"},
		{Code: "MEMRT2007", Slug: "drop_domain_mismatch"},
		{Code: "MEMRT2008", Slug: "page_map_or_metadata_corruption"},
		{Code: "MEMRT2015", Slug: "drop_authority_mismatch"},
	}
	if got := MemoryRuntimeV2FatalDiagnostics(); !reflect.DeepEqual(got, want) {
		t.Fatalf("fatal diagnostics = %#v, want %#v", got, want)
	}
	if MemoryRuntimeV2FatalExitCode != 70 {
		t.Fatalf("fatal exit code = %d, want 70", MemoryRuntimeV2FatalExitCode)
	}
	for _, diagnostic := range want {
		message, ok := MemoryRuntimeV2FatalMessage(diagnostic.Code)
		wantMessage := "tetra: fatal memory " + diagnostic.Code + " " +
			diagnostic.Slug + "\n"
		if !ok || message != wantMessage {
			t.Fatalf("fatal message for %s = %q,%v, want %q",
				diagnostic.Code, message, ok, wantMessage)
		}
	}
	if message, ok := MemoryRuntimeV2FatalMessage("MEMRT2999"); ok || message != "" {
		t.Fatalf("unknown fatal code formatted as %q,%v", message, ok)
	}
}

func TestMemoryRuntimeV2DomainFatalDiagnosticsAreStable(t *testing.T) {
	want := []MemoryRuntimeV2FatalDiagnostic{
		{Code: "MEMRT2016", Slug: "domain_close_owner_mismatch"},
		{Code: "MEMRT2017", Slug: "domain_close_accounting_violation"},
		{Code: "MEMRT2018", Slug: "domain_directory_operation_violation"},
	}
	if got := MemoryRuntimeV2DomainFatalDiagnostics(); !reflect.DeepEqual(got, want) {
		t.Fatalf("domain fatal diagnostics = %#v, want %#v", got, want)
	}
	for _, diagnostic := range want {
		wantMessage := "tetra: fatal memory " + diagnostic.Code + " " +
			diagnostic.Slug + "\n"
		message, ok := MemoryRuntimeV2DomainFatalMessage(diagnostic.Code)
		if !ok || message != wantMessage {
			t.Fatalf("domain fatal message for %s = %q,%v, want %q",
				diagnostic.Code, message, ok, wantMessage)
		}
		if _, ok := MemoryRuntimeV2FatalMessage(diagnostic.Code); ok {
			t.Fatalf("domain diagnostic %s must stay outside the drop catalog",
				diagnostic.Code)
		}
		if _, ok := MemoryRuntimeV2LifecycleFatalMessage(diagnostic.Code); ok {
			t.Fatalf("domain diagnostic %s must stay outside the lifecycle catalog",
				diagnostic.Code)
		}
	}
	if MemoryRuntimeV2DomainCloseOwnerFatalMessage !=
		"tetra: fatal memory MEMRT2016 domain_close_owner_mismatch\n" ||
		MemoryRuntimeV2DomainCloseAccountingFatalMessage !=
			"tetra: fatal memory MEMRT2017 domain_close_accounting_violation\n" ||
		MemoryRuntimeV2DomainDirectoryFatalMessage !=
			"tetra: fatal memory MEMRT2018 domain_directory_operation_violation\n" {
		t.Fatalf("domain fatal constants changed")
	}
	if message, ok := MemoryRuntimeV2DomainFatalMessage("MEMRT2999"); ok || message != "" {
		t.Fatalf("unknown domain fatal code formatted as %q,%v", message, ok)
	}
}

func TestMemoryRuntimeV2LifecycleFatalDiagnosticsAreStable(t *testing.T) {
	want := []MemoryRuntimeV2FatalDiagnostic{
		{Code: "MEMRT2010", Slug: "lifecycle_authority_control_violation"},
		{Code: "MEMRT2011", Slug: "lifecycle_freeze_transaction_violation"},
		{Code: "MEMRT2012", Slug: "lifecycle_freeze_coordinator_violation"},
		{Code: "MEMRT2013", Slug: "lifecycle_teardown_plan_violation"},
		{Code: "MEMRT2014", Slug: "lifecycle_control_seal_violation"},
		{Code: "MEMRT2019", Slug: "lifecycle_exit_coordinator_violation"},
	}
	if got := MemoryRuntimeV2LifecycleFatalDiagnostics(); !reflect.DeepEqual(got, want) {
		t.Fatalf("lifecycle fatal diagnostics = %#v, want %#v", got, want)
	}
	const wantMessage = "tetra: fatal memory MEMRT2010 lifecycle_authority_control_violation\n"
	message, ok := MemoryRuntimeV2LifecycleFatalMessage("MEMRT2010")
	if !ok || message != wantMessage {
		t.Fatalf("lifecycle fatal message = %q (ok=%v), want %q", message, ok, wantMessage)
	}
	if MemoryRuntimeV2LifecycleAuthorityFatalMessage != wantMessage {
		t.Fatalf("lifecycle fatal constant = %q", MemoryRuntimeV2LifecycleAuthorityFatalMessage)
	}
	for _, code := range []string{
		"MEMRT2010", "MEMRT2011", "MEMRT2012", "MEMRT2013", "MEMRT2014", "MEMRT2019",
	} {
		if _, ok := MemoryRuntimeV2FatalMessage(code); ok {
			t.Fatalf("lifecycle diagnostic %s must stay outside the allocation/drop catalog", code)
		}
	}
	const wantFreeze = "tetra: fatal memory MEMRT2011 lifecycle_freeze_transaction_violation\n"
	if MemoryRuntimeV2LifecycleFreezeFatalMessage != wantFreeze {
		t.Fatalf("freeze fatal constant = %q", MemoryRuntimeV2LifecycleFreezeFatalMessage)
	}
	const wantTeardown = "tetra: fatal memory MEMRT2013 lifecycle_teardown_plan_violation\n"
	if MemoryRuntimeV2LifecycleTeardownFatalMessage != wantTeardown {
		t.Fatalf("teardown fatal constant = %q", MemoryRuntimeV2LifecycleTeardownFatalMessage)
	}
	const wantSeal = "tetra: fatal memory MEMRT2014 lifecycle_control_seal_violation\n"
	if MemoryRuntimeV2LifecycleSealFatalMessage != wantSeal {
		t.Fatalf("seal fatal constant = %q", MemoryRuntimeV2LifecycleSealFatalMessage)
	}
	const wantExit = "tetra: fatal memory MEMRT2019 lifecycle_exit_coordinator_violation\n"
	if MemoryRuntimeV2LifecycleExitFatalMessage != wantExit {
		t.Fatalf("exit fatal constant = %q", MemoryRuntimeV2LifecycleExitFatalMessage)
	}
	if MemoryRuntimeV2ExitCoordinatorSymbol != "__tetra_memrt_exit_coordinator_v1" {
		t.Fatalf("exit coordinator symbol = %q", MemoryRuntimeV2ExitCoordinatorSymbol)
	}
}

func TestMemoryRuntimeV2WorkerFatalDiagnosticsAreStable(t *testing.T) {
	want := []MemoryRuntimeV2FatalDiagnostic{
		{
			Code: "MEMRT2009",
			Slug: "worker_tls_fs_restore_failure",
		},
	}
	if got := MemoryRuntimeV2WorkerFatalDiagnostics(); !reflect.DeepEqual(got, want) {
		t.Fatalf("worker fatal diagnostics = %#v, want %#v", got, want)
	}
	const wantMessage = "tetra: fatal memory MEMRT2009 worker_tls_fs_restore_failure\n"
	for _, diagnostic := range want {
		message, ok := MemoryRuntimeV2WorkerFatalMessage(diagnostic.Code)
		if !ok || message != wantMessage {
			t.Fatalf("worker fatal message for %s = %q,%v, want %q",
				diagnostic.Code, message, ok, wantMessage)
		}
	}
	if MemoryRuntimeV2WorkerFSRestoreFatalMessage != wantMessage {
		t.Fatalf("worker fatal message constant = %q, want %q",
			MemoryRuntimeV2WorkerFSRestoreFatalMessage, wantMessage)
	}
	if message, ok := MemoryRuntimeV2WorkerFatalMessage("MEMRT2999"); ok || message != "" {
		t.Fatalf("unknown worker fatal code formatted as %q,%v", message, ok)
	}
}

func contractNamesV2(contracts []MemoryRuntimeV2SymbolContract) []string {
	out := make([]string, 0, len(contracts))
	for _, contract := range contracts {
		out = append(out, contract.Name)
	}
	return out
}
