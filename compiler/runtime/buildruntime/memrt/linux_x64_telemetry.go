package memrt

import (
	"encoding/binary"
	"fmt"
	"strings"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	telemetryLocalDestination int32 = -8 * (iota + 1)
	telemetryLocalCapacity
	telemetryLocalFlags
	telemetryLocalRoot
	telemetryLocalDirectoryCount
	telemetryLocalRequired
	telemetryLocalDirectoryCursor
	telemetryLocalRecordCursor
	telemetryLocalScopeCursor
	telemetryLocalScopeRemaining
	telemetryLocalValueBase
	telemetryLocalScopeID
	telemetryLocalParentID
	telemetryLocalClassID
	telemetryFrameBytes = 112
)

// Wire sizes of tetra.runtime.memory.v4: every scope row carries the 30
// shared counter records; the single process row additionally carries the
// six process-only debug Island governor records (ids 31..36).
const (
	linuxX64MemoryTelemetryHeaderBytes        = 96
	linuxX64MemoryTelemetryDirectoryBytes     = 48
	linuxX64MemoryTelemetryRecordBytes        = 16
	linuxX64MemoryTelemetryRecordsPerScope    = runtimeabi.MemoryTelemetryV4SharedCounterCount
	linuxX64MemoryTelemetryProcessOnlyRecords = runtimeabi.MemoryTelemetryV4ProcessCounterCount -
		runtimeabi.MemoryTelemetryV4SharedCounterCount
	linuxX64MemoryTelemetryBytesPerScope = linuxX64MemoryTelemetryDirectoryBytes +
		linuxX64MemoryTelemetryRecordsPerScope*
			linuxX64MemoryTelemetryRecordBytes
	linuxX64MemoryTelemetryProcessOnlyBytes = linuxX64MemoryTelemetryProcessOnlyRecords *
		linuxX64MemoryTelemetryRecordBytes
)

// telemetryProcessOnlyCounterRootOffsets maps the process-only counters
// 31..36 to the root fields that publish the debug Island governor state. It
// is built from a pair slice so the long counter and offset identifiers each
// stay on their own line.
var telemetryProcessOnlyCounterRootOffsets = buildTelemetryProcessOnlyOffsets()

func buildTelemetryProcessOnlyOffsets() map[runtimeabi.MemoryTelemetryV4CounterID]int32 {
	pairs := []struct {
		counter runtimeabi.MemoryTelemetryV4CounterID
		offset  int32
	}{
		{
			counter: runtimeabi.MemoryTelemetryV4CounterDebugIslandReservedVirtualBytes,
			offset:  linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
		},
		{
			counter: runtimeabi.MemoryTelemetryV4CounterDebugIslandReservedMappingCount,
			offset:  linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
		},
		{
			counter: runtimeabi.MemoryTelemetryV4CounterDebugIslandRetainedVirtualBytes,
			offset:  linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset,
		},
		{
			counter: runtimeabi.MemoryTelemetryV4CounterDebugIslandRetainedMappingCount,
			offset:  linuxX64MemoryRootIslandDebugRetainedMappingCountOffset,
		},
		{
			counter: runtimeabi.MemoryTelemetryV4CounterDebugIslandVirtualCap,
			offset:  linuxX64MemoryRootIslandDebugVirtualCapOffset,
		},
		{
			counter: runtimeabi.MemoryTelemetryV4CounterDebugIslandMappingCap,
			offset:  linuxX64MemoryRootIslandDebugMappingCapOffset,
		},
	}
	offsets := make(map[runtimeabi.MemoryTelemetryV4CounterID]int32, len(pairs))
	for _, pair := range pairs {
		offsets[pair.counter] = pair.offset
	}
	return offsets
}

func buildLinuxX64TelemetryCandidateObject() (*tobj.Object, error) {
	return (memoryProviderBuilder{}).buildTelemetryCandidateObject()
}

func (b memoryProviderBuilder) buildTelemetryCandidateObject() (*tobj.Object, error) {
	obj, err := b.buildTrimCandidateObject()
	if err != nil {
		return nil, err
	}
	contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(
		runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	if !ok || contract.ParamSlots != 3 || contract.ReturnSlots != 2 {
		return nil, fmt.Errorf("memory runtime v2 telemetry contract changed")
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name: contract.Name, Offset: uint32(len(emitter.Buf)),
		Section:      tobj.SymbolSectionCodeV1,
		HasSignature: true, ParamSlots: contract.ParamSlots,
		ReturnSlots: contract.ReturnSlots, HasContractDigest: true,
		ContractDigest: contract.Digest,
	})
	obj.Relocs = append(obj.Relocs, emitMemoryRuntimeTelemetrySnapshotV2(emitter)...)
	obj.Code = emitter.Buf
	orderLinuxX64MemorySymbols(obj)
	return obj, nil
}

func orderLinuxX64MemorySymbols(obj *tobj.Object) {
	required := runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols()
	byName := make(map[string]tobj.Symbol, len(required))
	other := make([]tobj.Symbol, 0, len(obj.Symbols))
	for _, symbol := range obj.Symbols {
		if strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
			byName[symbol.Name] = symbol
			continue
		}
		other = append(other, symbol)
	}
	ordered := make([]tobj.Symbol, 0, len(obj.Symbols))
	for _, name := range required {
		symbol, ok := byName[name]
		if !ok {
			continue
		}
		ordered = append(ordered, symbol)
	}
	obj.Symbols = append(ordered, other...)
}

func emitMemoryRuntimeTelemetrySnapshotV2(e *x64.Emitter) []tobj.Reloc {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(telemetryFrameBytes)
	e.MovMem64RbpDispRdi(telemetryLocalDestination)
	e.MovMem64RbpDispRsi(telemetryLocalCapacity)
	e.MovMem64RbpDispRdx(telemetryLocalFlags)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(telemetryLocalRequired)
	relocs := []tobj.Reloc{{
		Kind: tobj.RelocDataDisp32, At: uint32(emitLinuxX64MemoryRootAddress(e)),
	}}
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(telemetryLocalRoot)

	e.MovRaxFromRbpDisp(telemetryLocalFlags)
	e.TestRaxRax()
	flagsOKAt := e.JzRel32()
	emitTelemetryReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, false)
	patchMemoryRuntimeJump(e, flagsOKAt, len(e.Buf))

	emitTelemetryRequireActive(e, false, &relocs)
	emitWorkerAcquireRegistryLock(e, telemetryLocalRoot)
	emitTelemetryRequireActive(e, true, nil)
	emitTelemetryComputeSizeLocked(e)
	emitTelemetryValidateDestinationLocked(e)
	emitTelemetryWriteSnapshotLocked(e)
	emitTelemetryReturn(e, runtimeabi.MemoryRuntimeV2StatusOK, true)
	return relocs
}

func emitTelemetryRequireActive(e *x64.Emitter, locked bool, relocs *[]tobj.Reloc) {
	if relocs != nil {
		emitMemoryRuntimeLifecycleGate(
			e, relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
				emitTelemetryReturn(e, status, locked)
			},
		)
	}
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleUninitialized))
	notInitAt := e.JnzRel32()
	emitTelemetryReturn(e, runtimeabi.MemoryRuntimeV2StatusNotInitialized, locked)
	patchMemoryRuntimeJump(e, notInitAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutDown))
	notShutdownAt := e.JnzRel32()
	emitTelemetryReturn(e, runtimeabi.MemoryRuntimeV2StatusShutDown, locked)
	patchMemoryRuntimeJump(e, notShutdownAt, len(e.Buf))
	emitTelemetryReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy, locked)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitTelemetryComputeSizeLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerGenerationOffset)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootNonprocessCountOffset)
	e.Emit(0x48, 0x01, 0xd0) // add rax, rdx
	e.AddRaxImm32(1 + linuxX64MemoryTelemetryClassScopeCount)
	e.MovMem64RbpDispRax(telemetryLocalDirectoryCount)
	e.Emit(0x48, 0x69, 0xc0)
	emitTelemetryUint32(e, linuxX64MemoryTelemetryBytesPerScope)
	e.AddRaxImm32(
		linuxX64MemoryTelemetryHeaderBytes + linuxX64MemoryTelemetryProcessOnlyBytes,
	)
	e.MovMem64RbpDispRax(telemetryLocalRequired)
}

func emitTelemetryValidateDestinationLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(telemetryLocalDestination)
	e.TestRaxRax()
	hasDestinationAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(telemetryLocalCapacity)
	e.TestRaxRax()
	queryAt := e.JzRel32()
	emitTelemetryReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, true)
	patchMemoryRuntimeJump(e, queryAt, len(e.Buf))
	emitTelemetryReturn(e, runtimeabi.MemoryRuntimeV2StatusOK, true)
	patchMemoryRuntimeJump(e, hasDestinationAt, len(e.Buf))
	e.MovRaxFromRbpDisp(telemetryLocalCapacity)
	emitWorkerMovRdxFromRbpDisp(e, telemetryLocalRequired)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	capacityAt := e.JaeRel32()
	emitTelemetryReturn(e, runtimeabi.MemoryRuntimeV2StatusBufferTooSmall, true)
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
}

func emitTelemetryWriteSnapshotLocked(e *x64.Emitter) {
	emitTelemetryWriteHeader(e)
	e.MovRaxFromRbpDisp(telemetryLocalDestination)
	e.AddRaxImm32(linuxX64MemoryTelemetryHeaderBytes)
	e.MovMem64RbpDispRax(telemetryLocalDirectoryCursor)
	e.MovRaxFromRbpDisp(telemetryLocalDirectoryCount)
	e.Emit(0x48, 0x6b, 0xc0, byte(linuxX64MemoryTelemetryDirectoryBytes))
	emitWorkerMovRdxFromRbpDisp(e, telemetryLocalDirectoryCursor)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(telemetryLocalRecordCursor)
	emitTelemetryWriteProcessScope(e)
	emitTelemetryWriteShardScopes(e)
	emitTelemetryWriteDomainScopes(e)
	emitTelemetryWriteClassScopes(e)
}

func emitTelemetryWriteHeader(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootTelemetrySequenceOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootTelemetrySequenceOffset)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(telemetryLocalDestination)
	e.MovRdiRax()
	magic := binary.LittleEndian.Uint64([]byte(runtimeabi.MemoryRuntimeTelemetryMagicV4))
	emitTelemetryStoreImm64(e, 0, magic)
	contractWord := uint64(runtimeabi.MemoryRuntimeTelemetryVersionV4) |
		uint64(runtimeabi.MemoryRuntimeTelemetryHeaderBytesV4)<<16 |
		uint64(runtimeabi.MemoryRuntimeTelemetryEndianLittleV4)<<32 |
		uint64(runtimeabi.MemoryRuntimeTelemetryPointerBytesV4)<<40 |
		uint64(runtimeabi.MemoryRuntimeTelemetryDirectoryEntryBytesV4)<<48
	emitTelemetryStoreImm64(e, 8, contractWord)
	e.MovRaxFromRbpDisp(telemetryLocalRequired)
	e.MovMem64RdiDispRax(16)
	e.MovMem64RdiDispR8(24)
	emitTelemetryStoreImm64(e, 32, linuxX64MemoryTelemetryHeaderBytes)
	e.MovRaxFromRbpDisp(telemetryLocalDirectoryCount)
	e.MovEdxImm32(runtimeabi.MemoryRuntimeTelemetryCounterRecordBytesV4)
	e.ShlRdxImm8(32)
	e.Emit(0x48, 0x09, 0xd0) // or rax, rdx
	e.MovMem64RdiDispRax(40)
	e.MovRaxFromRbpDisp(telemetryLocalDirectoryCount)
	e.Emit(0x48, 0x6b, 0xc0, byte(linuxX64MemoryTelemetryRecordsPerScope))
	e.AddRaxImm32(linuxX64MemoryTelemetryProcessOnlyRecords)
	e.MovMem64RdiDispRax(48)
	digest := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	for word := 0; word < len(digest)/8; word++ {
		emitTelemetryStoreImm64(
			e,
			int32(runtimeabi.MemoryTelemetryV4HeaderProviderDigestOffset+word*8),
			binary.LittleEndian.Uint64(digest[word*8:]),
		)
	}
	e.XorEaxEax()
	e.MovMem64RdiDispRax(runtimeabi.MemoryTelemetryV4HeaderReservedOffset)
}

func emitTelemetryWriteProcessScope(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessHandleOffset)
	e.MovMem64RbpDispRax(telemetryLocalScopeID)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(telemetryLocalParentID)
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootTelemetryStorageOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(telemetryLocalValueBase)
	emitTelemetryWriteScope(e, runtimeabi.MemoryTelemetryV4ScopeProcess, false)
}

func emitTelemetryWriteShardScopes(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovMem64RbpDispRax(telemetryLocalScopeCursor)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerGenerationOffset)
	e.MovMem64RbpDispRax(telemetryLocalScopeRemaining)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(telemetryLocalClassID)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(telemetryLocalScopeRemaining)
	e.TestRaxRax()
	doneAt := e.JzRel32()
	e.MovRaxFromRbpDisp(telemetryLocalClassID)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(telemetryLocalScopeID)
	emitTelemetryLoadProcessHandleToParent(e)
	e.MovRaxFromRbpDisp(telemetryLocalScopeCursor)
	e.AddRaxImm32(linuxX64MemoryWorkerTelemetryStorageOffset)
	e.MovMem64RbpDispRax(telemetryLocalValueBase)
	emitTelemetryWriteScope(e, runtimeabi.MemoryTelemetryV4ScopeShard, false)
	e.MovRaxFromRbpDisp(telemetryLocalScopeCursor)
	e.AddRaxImm32(linuxX64MemoryWorkerSlotBytes)
	e.MovMem64RbpDispRax(telemetryLocalScopeCursor)
	e.MovRaxFromRbpDisp(telemetryLocalClassID)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(telemetryLocalClassID)
	e.MovRaxFromRbpDisp(telemetryLocalScopeRemaining)
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(telemetryLocalScopeRemaining)
	backAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, backAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitTelemetryWriteDomainScopes(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.TestRaxRax()
	noArenaAt := e.JzRel32()
	e.MovRdiRax()
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	e.MovMem64RbpDispRax(telemetryLocalScopeCursor)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderVirginCursorOffset)
	e.MovMem64RbpDispRax(telemetryLocalScopeRemaining)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(telemetryLocalScopeRemaining)
	e.TestRaxRax()
	doneAt := e.JzRel32()
	e.MovRaxFromRbpDisp(telemetryLocalScopeCursor)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateOpen))
	nextAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHandleOffset)
	e.MovMem64RbpDispRax(telemetryLocalScopeID)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainParentOffset)
	e.MovMem64RbpDispRax(telemetryLocalParentID)
	e.MovRaxFromRbpDisp(telemetryLocalScopeCursor)
	e.MovMem64RbpDispRax(telemetryLocalValueBase)
	emitTelemetryWriteScope(e, runtimeabi.MemoryTelemetryV4ScopeDomain, true)
	patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	e.MovRaxFromRbpDisp(telemetryLocalScopeCursor)
	e.AddRaxImm32(linuxX64MemoryDomainSlotBytes)
	e.MovMem64RbpDispRax(telemetryLocalScopeCursor)
	e.MovRaxFromRbpDisp(telemetryLocalScopeRemaining)
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(telemetryLocalScopeRemaining)
	backAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, backAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
	patchMemoryRuntimeJump(e, noArenaAt, len(e.Buf))
}

func emitTelemetryWriteClassScopes(e *x64.Emitter) {
	e.XorEaxEax()
	e.MovMem64RbpDispRax(telemetryLocalClassID)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(telemetryLocalClassID)
	e.CmpRaxImm32(linuxX64MemoryTelemetryClassScopeCount)
	doneAt := e.JaeRel32()
	e.MovMem64RbpDispRax(telemetryLocalScopeID)
	emitTelemetryLoadProcessHandleToParent(e)
	e.MovRaxFromRbpDisp(telemetryLocalClassID)
	e.AddRaxImm32(1)
	e.Emit(0x48, 0x69, 0xc0)
	emitTelemetryUint32(e, linuxX64MemoryTelemetryScopeBytes)
	emitWorkerMovRdxFromRbpDisp(e, telemetryLocalRoot)
	e.AddRaxRdx()
	e.AddRaxImm32(linuxX64MemoryRootTelemetryStorageOffset)
	e.MovMem64RbpDispRax(telemetryLocalValueBase)
	emitTelemetryWriteScope(e, runtimeabi.MemoryTelemetryV4ScopeClass, false)
	e.MovRaxFromRbpDisp(telemetryLocalClassID)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(telemetryLocalClassID)
	backAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, backAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitTelemetryLoadProcessHandleToParent(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessHandleOffset)
	e.MovMem64RbpDispRax(telemetryLocalParentID)
}

func emitTelemetryWriteScope(
	e *x64.Emitter,
	kind runtimeabi.MemoryTelemetryV4ScopeKind,
	domain bool,
) {
	e.MovRaxFromRbpDisp(telemetryLocalDirectoryCursor)
	e.MovRdiRax()
	emitTelemetryStoreImm64(e, 0, uint64(kind))
	e.MovRaxFromRbpDisp(telemetryLocalScopeID)
	e.MovMem64RdiDispRax(8)
	e.MovRaxFromRbpDisp(telemetryLocalParentID)
	e.MovMem64RdiDispRax(16)
	e.MovRaxFromRbpDisp(telemetryLocalRecordCursor)
	emitWorkerMovRdxFromRbpDisp(e, telemetryLocalDestination)
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.MovMem64RdiDispRax(24)
	budgetMode := runtimeabi.MemoryTelemetryV4BudgetNA
	switch kind {
	case runtimeabi.MemoryTelemetryV4ScopeProcess:
		budgetMode = runtimeabi.MemoryTelemetryV4BudgetUnlimited
	case runtimeabi.MemoryTelemetryV4ScopeDomain:
		budgetMode = runtimeabi.MemoryTelemetryV4BudgetFinite
	}
	entryTail := uint64(runtimeabi.MemoryTelemetryV4ScopeCounterCount(kind)) |
		uint64(linuxX64MemoryTelemetryRecordBytes)<<32 |
		uint64(budgetMode)<<48
	emitTelemetryStoreImm64(
		e, runtimeabi.MemoryTelemetryV4DirectoryRecordCountOffset, entryTail,
	)
	if domain {
		// The domain row publishes the exact slot budget, zero included.
		e.MovRaxFromRbpDisp(telemetryLocalValueBase)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryDomainBudgetOffset)
		e.MovRdxRax()
		e.MovRaxFromRbpDisp(telemetryLocalDirectoryCursor)
		e.MovRdiRax()
		e.MovMem64RdiDispRdx(runtimeabi.MemoryTelemetryV4DirectoryBudgetBytesOffset)
	} else {
		e.XorEaxEax()
		e.MovMem64RdiDispRax(runtimeabi.MemoryTelemetryV4DirectoryBudgetBytesOffset)
	}
	e.MovRaxFromRbpDisp(telemetryLocalDirectoryCursor)
	e.AddRaxImm32(linuxX64MemoryTelemetryDirectoryBytes)
	e.MovMem64RbpDispRax(telemetryLocalDirectoryCursor)
	emitTelemetryWriteCounterRecords(e, domain, kind)
}

func emitTelemetryWriteCounterRecords(
	e *x64.Emitter,
	domain bool,
	kind runtimeabi.MemoryTelemetryV4ScopeKind,
) {
	count := int(runtimeabi.MemoryTelemetryV4ScopeCounterCount(kind))
	for counter := 1; counter <= count; counter++ {
		e.MovRaxFromRbpDisp(telemetryLocalRecordCursor)
		e.MovRdiRax()
		e.MovEaxImm32(uint32(counter))
		e.MovMem64RdiDispRax(0)
		if counter > linuxX64MemoryTelemetryCounterCount {
			// Process-only debug Island governor counters read the root
			// fields directly; they have no per-scope storage.
			id := runtimeabi.MemoryTelemetryV4CounterID(counter)
			rootOffset, ok := telemetryProcessOnlyCounterRootOffsets[id]
			if !ok {
				panic("memory telemetry v4 counter without a root field")
			}
			emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
			e.MovRaxFromRdiDisp(rootOffset)
		} else if domain {
			emitTelemetryLoadDomainCounter(e, counter)
		} else if runtimeabi.MemoryTelemetryV4CounterID(counter) ==
			runtimeabi.MemoryTelemetryV4CounterAllocatorMode {
			e.MovEaxImm32(1)
		} else if kind == runtimeabi.MemoryTelemetryV4ScopeProcess &&
			emitTelemetryLoadProcessCurrentCounter(e, counter) {
		} else {
			e.MovRaxFromRbpDisp(telemetryLocalValueBase)
			e.MovRdiRax()
			e.MovRaxFromRdiDisp(int32((counter - 1) * 8))
		}
		e.MovRdxRax()
		e.MovRaxFromRbpDisp(telemetryLocalRecordCursor)
		e.MovRdiRax()
		e.MovMem64RdiDispRdx(8)
		e.AddRaxImm32(linuxX64MemoryTelemetryRecordBytes)
		e.MovMem64RbpDispRax(telemetryLocalRecordCursor)
	}
}

func emitTelemetryLoadProcessCurrentCounter(e *x64.Emitter, counter int) bool {
	rootOffset := int32(-1)
	switch runtimeabi.MemoryTelemetryV4CounterID(counter) {
	case runtimeabi.MemoryTelemetryV4CounterLiveAllocations:
		rootOffset = linuxX64MemoryRootLiveCountOffset
	case runtimeabi.MemoryTelemetryV4CounterRemotePending,
		runtimeabi.MemoryTelemetryV4CounterQueueDepth:
		rootOffset = linuxX64MemoryRootRemoteCountOffset
	case runtimeabi.MemoryTelemetryV4CounterWorkerCount:
		rootOffset = linuxX64MemoryRootWorkerCountOffset
	}
	if rootOffset < 0 {
		return false
	}
	emitWorkerLoadRootToRdi(e, telemetryLocalRoot)
	e.MovRaxFromRdiDisp(rootOffset)
	return true
}

func emitTelemetryLoadDomainCounter(e *x64.Emitter, counter int) {
	offset := int32(-1)
	switch runtimeabi.MemoryTelemetryV4CounterID(counter) {
	case runtimeabi.MemoryTelemetryV4CounterRequestedBytes:
		offset = linuxX64MemoryDomainRequestedBytesOffset
	case runtimeabi.MemoryTelemetryV4CounterUsableBytes:
		offset = linuxX64MemoryDomainUsableBytesOffset
	case runtimeabi.MemoryTelemetryV4CounterLiveBytes:
		offset = linuxX64MemoryDomainLiveBytesOffset
	case runtimeabi.MemoryTelemetryV4CounterPeakLiveBytes:
		offset = linuxX64MemoryDomainPeakLiveBytesOffset
	case runtimeabi.MemoryTelemetryV4CounterLiveAllocations:
		offset = linuxX64MemoryDomainLiveBlocksOffset
	case runtimeabi.MemoryTelemetryV4CounterRemotePending:
		offset = linuxX64MemoryDomainRemotePendingOffset
	}
	if offset < 0 {
		e.XorEaxEax()
		return
	}
	e.MovRaxFromRbpDisp(telemetryLocalValueBase)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(offset)
}

func emitTelemetryReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
	locked bool,
) {
	if locked {
		emitWorkerReleaseRegistryLock(e, telemetryLocalRoot)
	}
	emitWorkerMovRdxFromRbpDisp(e, telemetryLocalRequired)
	emitMemoryRuntimeV2Status(e, status)
	e.Leave()
	e.Ret()
}

func emitTelemetryStoreImm64(e *x64.Emitter, offset int32, value uint64) {
	emitTelemetryMovRaxImm64(e, value)
	e.MovMem64RdiDispRax(offset)
}

func emitTelemetryMovRaxImm64(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xb8)
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}

func emitTelemetryUint32(e *x64.Emitter, value int) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(value))
	e.Emit(raw[:]...)
}

func emitTelemetryLoadProcessBase(e *x64.Emitter, rootLocal int32) {
	e.MovRaxFromRbpDisp(rootLocal)
	e.AddRaxImm32(linuxX64MemoryRootTelemetryStorageOffset)
	e.MovRdiRax()
}

func emitTelemetryLoadWorkerBase(e *x64.Emitter, workerLocal int32) {
	e.MovRaxFromRbpDisp(workerLocal)
	e.AddRaxImm32(linuxX64MemoryWorkerTelemetryStorageOffset)
	e.MovRdiRax()
}

func emitTelemetryLoadClassBase(
	e *x64.Emitter,
	rootLocal int32,
	classLocal int32,
	classID int,
) {
	if classLocal != 0 {
		e.MovRaxFromRbpDisp(classLocal)
	} else {
		e.MovEaxImm32(uint32(classID))
	}
	e.AddRaxImm32(1)
	e.Emit(0x48, 0x69, 0xc0)
	emitTelemetryUint32(e, linuxX64MemoryTelemetryScopeBytes)
	emitWorkerMovRdxFromRbpDisp(e, rootLocal)
	e.AddRaxRdx()
	e.AddRaxImm32(linuxX64MemoryRootTelemetryStorageOffset)
	e.MovRdiRax()
}

func emitTelemetryAddLocalCounter(
	e *x64.Emitter,
	counter runtimeabi.MemoryTelemetryV4CounterID,
	valueLocal int32,
	value uint32,
	subtract bool,
) {
	offset := int32(counter-1) * linuxX64MemoryTelemetryCounterBytes
	if valueLocal != 0 {
		emitWorkerMovRdxFromRbpDisp(e, valueLocal)
	} else {
		e.MovEdxImm32(value)
	}
	if subtract {
		e.Emit(0xf0, 0x48, 0x29, 0x97) // lock sub [rdi + disp32], rdx
	} else {
		e.Emit(0xf0, 0x48, 0x01, 0x97) // lock add [rdi + disp32], rdx
	}
	emitWorkerUint32(e, int(offset))
}

func emitTelemetryUpdatePeak(e *x64.Emitter) {
	liveOffset := int32(runtimeabi.MemoryTelemetryV4CounterLiveBytes-1) * 8
	peakOffset := int32(runtimeabi.MemoryTelemetryV4CounterPeakLiveBytes-1) * 8
	e.MovRaxFromRdiDisp(liveOffset)
	e.MovR8Rax()
	e.MovRaxFromRdiDisp(peakOffset)
	retryAt := len(e.Buf)
	e.Emit(0x49, 0x39, 0xc0) // cmp r8, rax
	notPeakAt := emitAllocateJbeRel32(e)
	e.Emit(0xf0, 0x4c, 0x0f, 0xb1, 0x87) // lock cmpxchg [rdi + disp32], r8
	emitWorkerUint32(e, int(peakOffset))
	patchMemoryRuntimeJump(e, e.JnzRel32(), retryAt)
	patchMemoryRuntimeJump(e, notPeakAt, len(e.Buf))
}

func emitTelemetryAllocationForBase(
	e *x64.Emitter,
	requestedLocal int32,
	usableLocal int32,
	mappingLocal int32,
	reserved bool,
	committed bool,
	reused bool,
) {
	emitTelemetryAddLocalCounter(
		e, runtimeabi.MemoryTelemetryV4CounterRequestedBytes,
		requestedLocal, 0, false,
	)
	for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
		runtimeabi.MemoryTelemetryV4CounterUsableBytes,
		runtimeabi.MemoryTelemetryV4CounterLiveBytes,
	} {
		emitTelemetryAddLocalCounter(e, counter, usableLocal, 0, false)
	}
	emitTelemetryAddLocalCounter(
		e, runtimeabi.MemoryTelemetryV4CounterLiveAllocations, 0, 1, false,
	)
	emitTelemetryAddLocalCounter(
		e, runtimeabi.MemoryTelemetryV4CounterAllocSuccess, 0, 1, false,
	)
	if reused {
		emitTelemetryAddLocalCounter(
			e, runtimeabi.MemoryTelemetryV4CounterReuse, 0, 1, false,
		)
	}
	if reserved {
		emitTelemetryAddLocalCounter(
			e, runtimeabi.MemoryTelemetryV4CounterReservedBytes,
			mappingLocal, 0, false,
		)
	}
	if committed {
		emitTelemetryAddLocalCounter(
			e, runtimeabi.MemoryTelemetryV4CounterCommittedBytes,
			mappingLocal, 0, false,
		)
	}
	emitTelemetryUpdatePeak(e)
}

func emitTelemetryDirectAllocationCommitted(
	e *x64.Emitter,
	reused bool,
	reserved bool,
	cacheDecrease bool,
) {
	for _, loadBase := range []func(*x64.Emitter){
		func(out *x64.Emitter) {
			emitTelemetryLoadProcessBase(out, allocateLocalRoot)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadWorkerBase(out, allocateLocalWorkerTLS)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadClassBase(
				out, allocateLocalRoot, 0,
				int(runtimeabi.MemoryTelemetryV4DirectClassID),
			)
		},
	} {
		loadBase(e)
		emitTelemetryAllocationForBase(
			e,
			allocateLocalRequested,
			allocateLocalUsable,
			allocateLocalUsable,
			reserved,
			true,
			reused,
		)
		if cacheDecrease {
			emitTelemetryAddLocalCounter(
				e,
				runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes,
				allocateLocalUsable,
				0,
				true,
			)
		}
	}
}

func emitTelemetryDirectDropBegin(e *x64.Emitter) {
	for _, loadBase := range []func(*x64.Emitter){
		func(out *x64.Emitter) {
			emitTelemetryLoadProcessBase(out, dropLocalRoot)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadWorkerBase(out, dropLocalCurrentTLS)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadClassBase(
				out, dropLocalRoot, 0,
				int(runtimeabi.MemoryTelemetryV4DirectClassID),
			)
		},
	} {
		loadBase(e)
		emitTelemetryAddLocalCounter(
			e, runtimeabi.MemoryTelemetryV4CounterDropBegin, 0, 1, false,
		)
	}
}

func emitTelemetryDirectDropComplete(e *x64.Emitter, cached bool) {
	for _, loadBase := range []func(*x64.Emitter){
		func(out *x64.Emitter) {
			emitTelemetryLoadProcessBase(out, dropLocalRoot)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadWorkerBase(out, dropLocalCurrentTLS)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadClassBase(
				out, dropLocalRoot, 0,
				int(runtimeabi.MemoryTelemetryV4DirectClassID),
			)
		},
	} {
		loadBase(e)
		emitTelemetryAddLocalCounter(
			e, runtimeabi.MemoryTelemetryV4CounterRequestedBytes,
			dropLocalSpanBlockSize, 0, true,
		)
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterUsableBytes,
			runtimeabi.MemoryTelemetryV4CounterLiveBytes,
			runtimeabi.MemoryTelemetryV4CounterCommittedBytes,
		} {
			emitTelemetryAddLocalCounter(
				e, counter, dropLocalUsable, 0, true,
			)
		}
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterLiveAllocations,
			0,
			1,
			true,
		)
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterFreeComplete,
			runtimeabi.MemoryTelemetryV4CounterLocalFree,
			runtimeabi.MemoryTelemetryV4CounterDropComplete,
		} {
			emitTelemetryAddLocalCounter(e, counter, 0, 1, false)
		}
		if cached {
			for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
				runtimeabi.MemoryTelemetryV4CounterDecommittedBytes,
				runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes,
			} {
				emitTelemetryAddLocalCounter(
					e, counter, dropLocalUsable, 0, false,
				)
			}
		} else {
			emitTelemetryAddLocalCounter(
				e, runtimeabi.MemoryTelemetryV4CounterReservedBytes,
				dropLocalUsable, 0, true,
			)
			emitTelemetryAddLocalCounter(
				e, runtimeabi.MemoryTelemetryV4CounterReleasedBytes,
				dropLocalUsable, 0, false,
			)
		}
	}
}

func emitTelemetrySpanAllocationCommitted(
	e *x64.Emitter,
	reserved bool,
	committed bool,
	reused bool,
	cacheDecrease bool,
) {
	for _, loadBase := range []func(*x64.Emitter){
		func(out *x64.Emitter) {
			emitTelemetryLoadProcessBase(out, allocateLocalRoot)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadWorkerBase(out, allocateLocalWorkerTLS)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadClassBase(
				out,
				allocateLocalRoot,
				allocateLocalSpanClassIndex,
				0,
			)
		},
	} {
		loadBase(e)
		emitTelemetryAllocationForBase(
			e,
			allocateLocalRequested,
			allocateLocalSpanBlockSize,
			allocateLocalSpanBytes,
			reserved,
			committed,
			reused,
		)
		if cacheDecrease {
			emitTelemetryAddLocalCounter(
				e,
				runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes,
				allocateLocalSpanBytes,
				0,
				true,
			)
		}
	}
}

func emitTelemetrySpanDropBegin(e *x64.Emitter) {
	emitTelemetrySpanForEachDropBase(e, func(out *x64.Emitter) {
		emitTelemetryAddLocalCounter(
			out, runtimeabi.MemoryTelemetryV4CounterDropBegin, 0, 1, false,
		)
	})
}

func emitTelemetrySpanDropComplete(e *x64.Emitter) {
	emitTelemetrySpanForEachDropBase(e, func(out *x64.Emitter) {
		emitTelemetryAddLocalCounter(
			out,
			runtimeabi.MemoryTelemetryV4CounterRequestedBytes,
			dropLocalRequested,
			0,
			true,
		)
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterUsableBytes,
			runtimeabi.MemoryTelemetryV4CounterLiveBytes,
		} {
			emitTelemetryAddLocalCounter(
				out, counter, dropLocalSpanBlockSize, 0, true,
			)
		}
		emitTelemetryAddLocalCounter(
			out,
			runtimeabi.MemoryTelemetryV4CounterLiveAllocations,
			0,
			1,
			true,
		)
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterFreeComplete,
			runtimeabi.MemoryTelemetryV4CounterLocalFree,
			runtimeabi.MemoryTelemetryV4CounterDropComplete,
		} {
			emitTelemetryAddLocalCounter(out, counter, 0, 1, false)
		}
	})
}

func emitTelemetrySpanMappingDecommitted(e *x64.Emitter, cached bool) {
	emitTelemetrySpanForEachDropBase(e, func(out *x64.Emitter) {
		emitTelemetryAddLocalCounter(
			out,
			runtimeabi.MemoryTelemetryV4CounterCommittedBytes,
			dropLocalSpanMapping,
			0,
			true,
		)
		emitTelemetryAddLocalCounter(
			out,
			runtimeabi.MemoryTelemetryV4CounterDecommittedBytes,
			dropLocalSpanMapping,
			0,
			false,
		)
		if cached {
			emitTelemetryAddLocalCounter(
				out,
				runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes,
				dropLocalSpanMapping,
				0,
				false,
			)
		}
	})
}

func emitTelemetrySpanMappingReleased(e *x64.Emitter) {
	emitTelemetrySpanForEachDropBase(e, func(out *x64.Emitter) {
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterReservedBytes,
			runtimeabi.MemoryTelemetryV4CounterCommittedBytes,
		} {
			emitTelemetryAddLocalCounter(
				out, counter, dropLocalSpanMapping, 0, true,
			)
		}
		emitTelemetryAddLocalCounter(
			out,
			runtimeabi.MemoryTelemetryV4CounterReleasedBytes,
			dropLocalSpanMapping,
			0,
			false,
		)
	})
}

func emitTelemetrySpanForEachDropBase(
	e *x64.Emitter,
	emit func(*x64.Emitter),
) {
	for _, loadBase := range []func(*x64.Emitter){
		func(out *x64.Emitter) {
			emitTelemetryLoadProcessBase(out, dropLocalRoot)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadWorkerBase(out, dropLocalCurrentTLS)
		},
		func(out *x64.Emitter) {
			emitTelemetryLoadClassBase(
				out, dropLocalRoot, dropLocalSpanClassIndex, 0,
			)
		},
	} {
		loadBase(e)
		emit(e)
	}
}

func emitTelemetryTrimRelease(e *x64.Emitter) {
	for scope := 0; scope < 3; scope++ {
		skipAt := -1
		switch scope {
		case 0:
			emitTelemetryLoadProcessBase(e, allocateLocalRoot)
		case 1:
			// The final process trim runs after every worker has detached, and
			// a foreign caller has no slot at all: that release belongs to no
			// worker scope and is reported in the process and class scopes only.
			e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
			e.TestRaxRax()
			skipAt = e.JzRel32()
			emitTelemetryLoadWorkerBase(e, allocateLocalWorkerTLS)
		case 2:
			e.MovRaxFromRbpDisp(allocateLocalAuthority)
			e.TestRaxRax()
			spanAt := e.JnzRel32()
			emitTelemetryLoadClassBase(
				e,
				allocateLocalRoot,
				0,
				int(runtimeabi.MemoryTelemetryV4DirectClassID),
			)
			classDoneAt := e.JmpRel32()
			patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
			emitTelemetryLoadClassBase(
				e,
				allocateLocalRoot,
				allocateLocalSpanClassIndex,
				0,
			)
			patchMemoryRuntimeJump(e, classDoneAt, len(e.Buf))
		}
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterReservedBytes,
			runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes,
		} {
			emitTelemetryAddLocalCounter(
				e, counter, allocateLocalRemoteMapping, 0, true,
			)
		}
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterReleasedBytes,
			allocateLocalRemoteMapping,
			0,
			false,
		)
		if skipAt >= 0 {
			patchMemoryRuntimeJump(e, skipAt, len(e.Buf))
		}
	}
}

func emitTelemetryRemoteEnqueue(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	addProcessAndClass := func(out *x64.Emitter) {
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterRemoteEnqueue,
			runtimeabi.MemoryTelemetryV4CounterRemotePending,
			runtimeabi.MemoryTelemetryV4CounterQueueDepth,
			runtimeabi.MemoryTelemetryV4CounterDropComplete,
		} {
			emitTelemetryAddLocalCounter(out, counter, 0, 1, false)
		}
	}
	emitTelemetryLoadProcessBase(e, dropLocalRoot)
	addProcessAndClass(e)
	if span {
		emitTelemetryLoadClassBase(
			e, dropLocalRoot, dropLocalSpanClassIndex, 0,
		)
	} else {
		emitTelemetryLoadClassBase(
			e,
			dropLocalRoot,
			0,
			int(runtimeabi.MemoryTelemetryV4DirectClassID),
		)
	}
	addProcessAndClass(e)
	emitTelemetryLoadWorkerBase(e, dropLocalRemoteOwnerTLS)
	for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
		runtimeabi.MemoryTelemetryV4CounterRemoteEnqueue,
		runtimeabi.MemoryTelemetryV4CounterRemotePending,
		runtimeabi.MemoryTelemetryV4CounterQueueDepth,
	} {
		emitTelemetryAddLocalCounter(e, counter, 0, 1, false)
	}
	emitTelemetryLoadWorkerBase(e, dropLocalCurrentTLS)
	emitTelemetryAddLocalCounter(
		e, runtimeabi.MemoryTelemetryV4CounterDropComplete, 0, 1, false,
	)
}

func emitTelemetryRemoteDrain(e *x64.Emitter, span bool) {
	if span {
		emitTelemetrySelectRemoteSpanClass(e)
	}
	for scope := 0; scope < 3; scope++ {
		switch scope {
		case 0:
			emitTelemetryLoadProcessBase(e, allocateLocalRoot)
		case 1:
			emitTelemetryLoadWorkerBase(e, allocateLocalWorkerTLS)
		case 2:
			if span {
				emitTelemetryLoadClassBase(
					e,
					allocateLocalRoot,
					allocateLocalSpanClassIndex,
					0,
				)
			} else {
				emitTelemetryLoadClassBase(
					e,
					allocateLocalRoot,
					0,
					int(runtimeabi.MemoryTelemetryV4DirectClassID),
				)
			}
		}
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterRequestedBytes,
			allocateLocalTelemetryRequested,
			0,
			true,
		)
		usableLocal := allocateLocalRemoteMapping
		if span {
			usableLocal = allocateLocalSpanBlockSize
		}
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterUsableBytes,
			runtimeabi.MemoryTelemetryV4CounterLiveBytes,
		} {
			emitTelemetryAddLocalCounter(
				e, counter, usableLocal, 0, true,
			)
		}
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterLiveAllocations,
			runtimeabi.MemoryTelemetryV4CounterRemotePending,
			runtimeabi.MemoryTelemetryV4CounterQueueDepth,
		} {
			emitTelemetryAddLocalCounter(e, counter, 0, 1, true)
		}
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterFreeComplete,
			runtimeabi.MemoryTelemetryV4CounterRemoteDrain,
		} {
			emitTelemetryAddLocalCounter(e, counter, 0, 1, false)
		}
	}
}

func emitTelemetrySelectRemoteSpanClass(e *x64.Emitter) {
	matched := make([]int, 0, linuxX64MemorySpanCacheClassCount)
	for index, sizeClass := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		e.MovRaxFromRbpDisp(allocateLocalSpanBlockSize)
		e.CmpRaxImm32(int32(sizeClass))
		nextAt := e.JnzRel32()
		e.MovEaxImm32(uint32(index))
		e.MovMem64RbpDispRax(allocateLocalSpanClassIndex)
		matched = append(matched, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitAllocateRemoteCorruptReturn(e)
	doneAt := len(e.Buf)
	for _, jump := range matched {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
}

func emitTelemetryRemoteMappingTransition(
	e *x64.Emitter,
	span bool,
	cached bool,
) {
	for scope := 0; scope < 3; scope++ {
		switch scope {
		case 0:
			emitTelemetryLoadProcessBase(e, allocateLocalRoot)
		case 1:
			emitTelemetryLoadWorkerBase(e, allocateLocalWorkerTLS)
		case 2:
			if span {
				emitTelemetryLoadClassBase(
					e,
					allocateLocalRoot,
					allocateLocalSpanClassIndex,
					0,
				)
			} else {
				emitTelemetryLoadClassBase(
					e,
					allocateLocalRoot,
					0,
					int(runtimeabi.MemoryTelemetryV4DirectClassID),
				)
			}
		}
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterCommittedBytes,
			allocateLocalRemoteMapping,
			0,
			true,
		)
		if cached {
			for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
				runtimeabi.MemoryTelemetryV4CounterDecommittedBytes,
				runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes,
			} {
				emitTelemetryAddLocalCounter(
					e,
					counter,
					allocateLocalRemoteMapping,
					0,
					false,
				)
			}
			continue
		}
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterReservedBytes,
			allocateLocalRemoteMapping,
			0,
			true,
		)
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterReleasedBytes,
			allocateLocalRemoteMapping,
			0,
			false,
		)
	}
}

func emitTelemetryDomainMoveCommit(e *x64.Emitter) {
	emitTelemetryLoadProcessBase(e, domainMoveLocalRoot)
	e.MovRaxFromRbpDisp(domainMoveLocalTransferKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryTransferActorMessageV2))
	actorAt := e.JzRel32()
	emitTelemetryAddLocalCounter(
		e,
		runtimeabi.MemoryTelemetryV4CounterTaskMovedBytes,
		domainMoveLocalMovedBytes,
		0,
		false,
	)
	emitTelemetryAddLocalCounter(
		e,
		runtimeabi.MemoryTelemetryV4CounterTaskLogicalPayloadBytes,
		domainMoveLocalLogicalBytes,
		0,
		false,
	)
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, actorAt, len(e.Buf))
	emitTelemetryAddLocalCounter(
		e,
		runtimeabi.MemoryTelemetryV4CounterActorMovedBytes,
		domainMoveLocalMovedBytes,
		0,
		false,
	)
	emitTelemetryAddLocalCounter(
		e,
		runtimeabi.MemoryTelemetryV4CounterActorLogicalPayloadBytes,
		domainMoveLocalLogicalBytes,
		0,
		false,
	)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}
