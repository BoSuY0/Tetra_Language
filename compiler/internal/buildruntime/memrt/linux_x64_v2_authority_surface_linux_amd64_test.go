//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

type authoritySurfaceMutationForTest struct {
	name   string
	offset int
	mask   uint64
}

// These mutations cover every identity component that an authority consumer
// must authenticate before it reads mutable domain or worker metadata.
func authoritySurfaceMutationsForTest() []authoritySurfaceMutationForTest {
	return []authoritySurfaceMutationForTest{
		{"generation", linuxX64MemoryAllocatorAuthorityControlOffset, 1 << 32},
		{"reserved-control", linuxX64MemoryAllocatorAuthorityControlOffset, 1 << 3},
		{"provider", linuxX64MemoryAllocatorAuthorityProviderIDOffset, 1},
		{"abi-major", linuxX64MemoryAllocatorAuthorityProviderIDOffset, 1 << 32},
		{"flags", linuxX64MemoryAllocatorAuthorityProviderIDOffset, 1 << 48},
		{"issuer-epoch", linuxX64MemoryAllocatorAuthorityIssuerEpochOffset, 1},
		{"digest-first", linuxX64MemoryAllocatorAuthorityDigestOffset, 1},
		{"digest-second", linuxX64MemoryAllocatorAuthorityDigestOffset + 8, 1},
		{"digest-third", linuxX64MemoryAllocatorAuthorityDigestOffset + 16, 1},
		{"digest-last", linuxX64MemoryAllocatorAuthorityDigestOffset + 24, 1 << 63},
	}
}

func TestLinuxX64DomainAndWorkerRejectMutatedAuthorityBeforeMetadata(t *testing.T) {
	provider, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider = addLifecycleRootProbeForTest(provider)
	actions := []struct {
		name  string
		build func(authoritySurfaceMutationForTest) *tobj.Object
	}{
		{"worker-attach-main", authoritySurfaceWorkerAttachMainObjectForTest},
		{"worker-attach-prepare", authoritySurfaceWorkerAttachPrepareObjectForTest},
		{"worker-attach-activate", authoritySurfaceWorkerAttachActivateObjectForTest},
		{"domain-open", authoritySurfaceDomainOpenObjectForTest},
		{"domain-open-child-parent", authoritySurfaceNestedDomainOpenObjectForTest},
		{"domain-close", authoritySurfaceDomainCloseObjectForTest},
		{"domain-move", authoritySurfaceDomainMoveObjectForTest},
		{"domain-move-child-source", authoritySurfaceDomainMoveChildSourceObjectForTest},
		{"domain-move-child-source-poisoned-metadata",
			authoritySurfaceDomainMoveChildSourcePoisonedObjectForTest},
		{"domain-move-child-source-aggregate-poisoned-metadata",
			authoritySurfaceDomainMoveChildSourceAggregatePoisonedObjectForTest},
		{"domain-move-child-destination", authoritySurfaceDomainMoveChildDestinationObjectForTest},
	}
	for _, action := range actions {
		action := action
		for _, mutation := range authoritySurfaceMutationsForTest() {
			mutation := mutation
			t.Run(fmt.Sprintf("%s/%s", action.name, mutation.name), func(t *testing.T) {
				runWorkerNativeMainForTest(
					t, provider, action.build(mutation),
					"authority-surface-"+action.name+"-"+mutation.name,
				)
			})
		}
	}
}

func authoritySurfaceWorkerAttachMainObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	return authoritySurfaceWorkerAttachObjectForTest(mutation, 0, 1)
}

func authoritySurfaceWorkerAttachPrepareObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	return authoritySurfaceWorkerAttachObjectForTest(mutation, 0, 2)
}

func authoritySurfaceWorkerAttachActivateObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	return authoritySurfaceWorkerAttachObjectForTest(mutation, -1, 3)
}

func authoritySurfaceWorkerAttachObjectForTest(
	mutation authoritySurfaceMutationForTest,
	existingRegister int,
	mode uint64,
) *tobj.Object {
	e, relocs, done := authoritySurfacePrologueForTest()
	emitAuthoritySurfaceMutateProcessRecordForTest(e, mutation)
	emitWorkerAttachForTest(e, &relocs, 7201, 0, existingRegister, mode)
	emitAuthoritySurfaceRestoreProcessRecordForTest(e, mutation)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 10, &done,
	)
	emitWorkerZeroSecondResultForTest(e, 11, &done)
	emitLifecycleRootQwordCheckForTest(
		e, linuxX64MemoryRootWorkerCountOffset, 0, 12, &done,
	)
	emitAuthoritySurfaceShutdownForTest(e, &relocs, 13, &done)
	return authoritySurfaceMainObjectForTest(e, relocs, done)
}

func authoritySurfaceDomainOpenObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	e, relocs, done := authoritySurfacePrologueForTest()
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitAuthoritySurfaceMutateProcessRecordForTest(e, mutation)
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		7202, runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitAuthoritySurfaceRestoreProcessRecordForTest(e, mutation)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 20, &done,
	)
	emitWorkerZeroSecondResultForTest(e, 21, &done)
	emitDomainRootCountsForTest(e, 0, 0, 22, &done)
	emitAuthoritySurfaceShutdownForTest(e, &relocs, 23, &done)
	return authoritySurfaceMainObjectForTest(e, relocs, done)
}

func authoritySurfaceDomainCloseObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	e, relocs, done := authoritySurfacePrologueForTest()
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		7203, runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 30, &done)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitAuthoritySurfaceMutateChildRecordForTest(e, mutation)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitAuthoritySurfaceRestoreChildRecordForTest(e, mutation)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 31, &done,
	)
	emitDomainRootCountsForTest(e, 1, 1, 32, &done)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 33, &done)
	emitAuthoritySurfaceShutdownForTest(e, &relocs, 34, &done)
	return authoritySurfaceMainObjectForTest(e, relocs, done)
}

func authoritySurfaceNestedDomainOpenObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	e, relocs, done := authoritySurfacePrologueForTest()
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		7204, runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 35, &done)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitDomainForgeNestedParentForTest(e, &relocs, 13, 7204, 7205)
	emitAuthoritySurfaceMutateChildRecordForTest(e, mutation)
	emitDomainOpenRegisterForTest(
		e, &relocs, 13, runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 7205,
		runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitAuthoritySurfaceRestoreChildRecordForTest(e, mutation)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 36, &done,
	)
	emitWorkerZeroSecondResultForTest(e, 37, &done)
	emitDomainRootCountsForTest(e, 1, 1, 38, &done)
	emitDomainRestoreNestedParentForTest(e, &relocs, 13)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 39, &done)
	emitAuthoritySurfaceShutdownForTest(e, &relocs, 40, &done)
	return authoritySurfaceMainObjectForTest(e, relocs, done)
}

func authoritySurfaceDomainMoveObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	e, relocs, done := authoritySurfacePrologueForTest()
	emitAuthoritySurfaceMutateProcessRecordForTest(e, mutation)
	emitDomainMoveImmediateForTest(
		e, &relocs, 0, 0, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferActorMessageV2, 0, 0,
	)
	emitAuthoritySurfaceRestoreProcessRecordForTest(e, mutation)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 40, &done,
	)
	emitDomainRootCountsForTest(e, 0, 0, 41, &done)
	emitAuthoritySurfaceShutdownForTest(e, &relocs, 42, &done)
	return authoritySurfaceMainObjectForTest(e, relocs, done)
}

func authoritySurfaceDomainMoveChildSourceObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	return authoritySurfaceDomainMoveChildObjectForTest(mutation, 0, false, false)
}

func authoritySurfaceDomainMoveChildSourcePoisonedObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	return authoritySurfaceDomainMoveChildObjectForTest(mutation, 0, true, false)
}

func authoritySurfaceDomainMoveChildSourceAggregatePoisonedObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	return authoritySurfaceDomainMoveChildObjectForTest(mutation, 0, true, true)
}

func authoritySurfaceDomainMoveChildDestinationObjectForTest(
	mutation authoritySurfaceMutationForTest,
) *tobj.Object {
	return authoritySurfaceDomainMoveChildObjectForTest(mutation, 1, false, false)
}

// authoritySurfaceDomainMoveChildObjectForTest first moves a live allocation
// from PROCESS into the first child. It then mutates either that child source
// authority (ordinal 0) or the second child destination authority (ordinal 1)
// before a nonempty move. Both paths must reject without moving the entry.
func authoritySurfaceDomainMoveChildObjectForTest(
	mutation authoritySurfaceMutationForTest,
	mutatedOrdinal int,
	poisonMetadata bool,
	aggregate bool,
) *tobj.Object {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitWorkerTestPrologue(e)
	frameBytes := 80
	destinationOffset := 0x38
	firstDestinationOffset := destinationOffset
	if aggregate {
		// The second move entry occupies rsp+56 through rsp+87.
		frameBytes = 112
		destinationOffset = 0x58
	}
	e.SubRspImm32(int32(frameBytes))
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 50, &done)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 7206, 0, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 51, &done)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDirectAllocateForTest(e, &relocs, 17, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 52, &done)
	e.Emit(0x48, 0x8b, 0x04, 0x24) // mov rax, [rsp]
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08) // mov rax, [rsp+8]
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	emitDomainStoreRspQwordForTest(
		e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2,
	)

	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		7206, runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 53, &done)
	e.Emit(0x49, 0x89, 0xd5)             // mov r13, rdx: source child
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x38) // save source destination
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		7207, runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 54, &done)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx: destination child

	// Move PROCESS -> source child while both child authorities are valid.
	emitDomainMoveCallForTest(e, &relocs, firstDestinationOffset, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 55, &done)
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x28) // entry.source = source child
	if aggregate {
		// Clone the authenticated entry to a second same-source entry. Its
		// authority is deliberately invalidated below, and its pointer is
		// poisoned, so the aggregate scan proves that it authenticates before
		// it looks up allocation metadata.
		for _, copy := range [][2]byte{{0x18, 0x38}, {0x20, 0x40}, {0x28, 0x48}, {0x28, 0x50}} {
			e.Emit(0x48, 0x8b, 0x44, 0x24, copy[0])
			e.Emit(0x48, 0x89, 0x44, 0x24, copy[1])
		}
	}
	e.Emit(0x4c, 0x89, 0x7c, 0x24, byte(destinationOffset)) // destination = destination child

	emitAuthoritySurfaceMutateAuthorityRecordForTest(e, mutatedOrdinal, mutation)
	if poisonMetadata {
		pointerOffset := byte(0x18)
		savedPointerOffset := byte(0x40)
		if aggregate {
			pointerOffset = 0x38
			savedPointerOffset = 0x60
		}
		e.Emit(0x48, 0x8b, 0x44, 0x24, pointerOffset)      // mov rax, entry.pointer
		e.Emit(0x48, 0x89, 0x44, 0x24, savedPointerOffset) // save entry.pointer
		e.Emit(0x48, 0xc7, 0x44, 0x24, pointerOffset, 0x00, 0x10, 0x00, 0x00)
	}
	if aggregate {
		emitAuthoritySurfaceDomainMoveTwoForTest(e, &relocs, 0x58)
	} else {
		emitDomainMoveCallForTest(e, &relocs, destinationOffset, 0)
	}
	emitAuthoritySurfaceRestoreAuthorityRecordForTest(e, mutatedOrdinal, mutation)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 56, &done,
	)
	if poisonMetadata {
		pointerOffset := byte(0x18)
		savedPointerOffset := byte(0x40)
		if aggregate {
			pointerOffset = 0x38
			savedPointerOffset = 0x60
		}
		e.Emit(0x48, 0x8b, 0x44, 0x24, savedPointerOffset) // mov rax, saved pointer
		e.Emit(0x48, 0x89, 0x44, 0x24, pointerOffset)      // restore entry.pointer
	}
	emitDomainSlotQwordCheckForTest(
		e, 0, linuxX64MemoryDomainLiveBlocksOffset, 1, 57, &done,
	)
	emitDomainSlotQwordCheckForTest(
		e, 1, linuxX64MemoryDomainLiveBlocksOffset, 0, 58, &done,
	)

	// Return the allocation to PROCESS, then close both child domains.
	emitDomainMoveCallForTest(e, &relocs, -1, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 59, &done)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 60, &done)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 61, &done)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18) // mov r13, [rsp+24]
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20) // mov r14, [rsp+32]
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 62, &done)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 63, &done)
	emitDirectDetachAndShutdownForTest(e, &relocs, 64, &done)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range done {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(int32(frameBytes))
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// emitAuthoritySurfaceDomainMoveTwoForTest calls domain_move for the two
// contiguous entries at rsp+24. The caller has already written both exact
// source pairs. It does not derive either authority, because the test must
// pass the stale second authority through to the aggregate preflight.
func emitAuthoritySurfaceDomainMoveTwoForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	destinationOffset byte,
) {
	emitTestMovRegRsp(e, testRegRdx, destinationOffset)
	e.SubRspImm32(16)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0) // flags
	e.Emit(0x48, 0x8d, 0x7c, 0x24, 0x28)       // entries = caller rsp+24
	e.MovEsiImm32(2)
	e.Emit(0x48, 0x89, 0xd1) // mov rcx, rdx
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferTaskPayloadV2))
	e.Emit(0x45, 0x31, 0xc9) // xor r9d, r9d
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(16)
}

func authoritySurfacePrologueForTest() (*x64.Emitter, []tobj.Reloc, []int) {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitWorkerTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	return e, relocs, done
}

func emitAuthoritySurfaceShutdownForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	done *[]int,
) {
	emitDomainUnbindForgedOwnersForTest(e, relocs)
	emitLifecycleExitCallForTest(e, relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, done,
	)
}

func authoritySurfaceMainObjectForTest(
	e *x64.Emitter,
	relocs []tobj.Reloc,
	done []int,
) *tobj.Object {
	emitWorkerTestEpilogue(e, done)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// r14 holds the pre-mutation qword. The helpers restore it after the call,
// without changing rax, so the emitted status remains available for checking.
func emitAuthoritySurfaceMutateProcessRecordForTest(
	e *x64.Emitter,
	mutation authoritySurfaceMutationForTest,
) {
	offset := linuxX64MemoryRootProcessAuthorityRecordOffset + mutation.offset
	e.Emit(0x4d, 0x8b, 0xb4, 0x24) // mov r14, [r12+offset]
	emitWorkerUint32ForTest(e, uint32(offset))
	e.Emit(0x48, 0xb8) // movabs rax, mask
	emitWorkerUint64ForTest(e, mutation.mask)
	e.Emit(0x49, 0x31, 0x84, 0x24) // xor [r12+offset], rax
	emitWorkerUint32ForTest(e, uint32(offset))
}

func emitAuthoritySurfaceRestoreProcessRecordForTest(
	e *x64.Emitter,
	mutation authoritySurfaceMutationForTest,
) {
	offset := linuxX64MemoryRootProcessAuthorityRecordOffset + mutation.offset
	e.Emit(0x4d, 0x89, 0xb4, 0x24) // mov [r12+offset], r14
	emitWorkerUint32ForTest(e, uint32(offset))
}

// The first opened child owns authority record ordinal zero. r15 keeps the
// authority arena base across domain_close; r14 holds the original qword.
func emitAuthoritySurfaceMutateChildRecordForTest(
	e *x64.Emitter,
	mutation authoritySurfaceMutationForTest,
) {
	e.Emit(0x4d, 0x8b, 0xbc, 0x24) // mov r15, [r12+authority_arena]
	emitWorkerUint32ForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.Emit(0x4d, 0x8b, 0xb7) // mov r14, [r15+offset]
	emitWorkerUint32ForTest(e, uint32(mutation.offset))
	e.Emit(0x48, 0xb8) // movabs rax, mask
	emitWorkerUint64ForTest(e, mutation.mask)
	e.Emit(0x49, 0x31, 0x87) // xor [r15+offset], rax
	emitWorkerUint32ForTest(e, uint32(mutation.offset))
}

func emitAuthoritySurfaceRestoreChildRecordForTest(
	e *x64.Emitter,
	mutation authoritySurfaceMutationForTest,
) {
	e.Emit(0x4d, 0x89, 0xb7) // mov [r15+offset], r14
	emitWorkerUint32ForTest(e, uint32(mutation.offset))
}

// r11 is only scratch while the authority record is mutated. It is reloaded
// for restoration because domain_move may clobber caller-saved registers.
func emitAuthoritySurfaceMutateAuthorityRecordForTest(
	e *x64.Emitter,
	ordinal int,
	mutation authoritySurfaceMutationForTest,
) {
	offset := ordinal*linuxX64MemoryAllocatorAuthorityRecordBytes + mutation.offset
	e.Emit(0x4d, 0x8b, 0x9c, 0x24) // mov r11, [r12+authority_arena]
	emitWorkerUint32ForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.Emit(0x4d, 0x8b, 0xb3) // mov r14, [r11+offset]
	emitWorkerUint32ForTest(e, uint32(offset))
	e.Emit(0x48, 0xb8) // movabs rax, mask
	emitWorkerUint64ForTest(e, mutation.mask)
	e.Emit(0x49, 0x31, 0x83) // xor [r11+offset], rax
	emitWorkerUint32ForTest(e, uint32(offset))
}

func emitAuthoritySurfaceRestoreAuthorityRecordForTest(
	e *x64.Emitter,
	ordinal int,
	mutation authoritySurfaceMutationForTest,
) {
	offset := ordinal*linuxX64MemoryAllocatorAuthorityRecordBytes + mutation.offset
	e.Emit(0x4d, 0x8b, 0x9c, 0x24) // mov r11, [r12+authority_arena]
	emitWorkerUint32ForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.Emit(0x4d, 0x89, 0xb3) // mov [r11+offset], r14
	emitWorkerUint32ForTest(e, uint32(offset))
}
