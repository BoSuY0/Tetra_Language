//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64ActorTaskDomainRetainsPairUntilAllocationCleanup(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	for _, task := range []bool{false, true} {
		for _, requested := range []uint32{33, 2 * 1048576} {
			t.Run(fmt.Sprintf("task-%v-bytes-%d", task, requested), func(t *testing.T) {
				main := actorTypedOwnerBindMainForTest(t, root, nil,
					func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
						emitActorDomainAllocationLifecycleForTest(e, relocs, done, task, requested)
					})
				path := linkMemoryRuntimeObjectsForTest(
					t, "actor-allocation", main, full, maintenance,
				)
				runLifecycleConcurrentRoundForTest(t, path, 0)
			})
		}
	}
}

func emitActorDomainAllocationLifecycleForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int, task bool, requested uint32,
) {
	const ordinal = 4095
	emitActorDomainRowForTest(e, task, ordinal, false, false)
	emitActorDomainOpenForTest(e, relocs, task, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 30, done)
	emitActorDomainSavePairForTest(e)
	emitWorkerAttachForTest(e, relocs, 7310, 0, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 31, done)
	emitTestMovRspReg(e, 80, testRegRdx)
	emitActorDomainAllocateForTest(e, relocs, requested)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 32, done)
	for n := int32(0); n < 2; n++ {
		e.MovRaxFromRspDisp(24 + n*8)
		e.MovRdxFromRspDisp(96 + n*8)
		e.Emit(0x48, 0x39, 0xd0)
		emitChildRequireEqualForTest(e, 33, done)
		e.MovRaxFromRspDisp(n * 8)
		e.MovMem64RspDispRax(48 + n*8) // live pointer and token, outside out40
	}
	emitActorDomainRowForTest(e, task, ordinal, true, true)
	// Hold a fixture operation pin to exercise the production close admission.
	// The allocation and its accounting above are production runtime state.
	emitActorDomainSlotAddressForTest(e)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	emitActorDomainCloseForTest(e, relocs, task, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusBusy, 34, done)
	emitActorDomainPairForTest(e, ordinal, false, done)
	emitActorDomainUnlockedForTest(e, done)
	emitActorDomainSlotAddressForTest(e)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	emitActorDomainCloseForTest(e, relocs, task, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty, 35, done)
	emitActorDomainPairForTest(e, ordinal, false, done)
	emitActorDomainUnlockedForTest(e, done)
	emitActorDomainAllocateForTest(e, relocs, requested)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusBusy, 36, done)
	emitDirectAllocationZeroRecordCheckForTest(e, 37, done)
	for _, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		emitTestMovRegRsp(e, testRegRdi, 48)
		emitTestMovRegRsp(e, testRegRsi, 56)
		emitTestMovRegRsp(e, testRegRdx, 96)
		emitTestMovRegRsp(e, testRegRcx, 104)
		emitRuntimeCallForTest(e, relocs, symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 38, done)
	}
	emitActorDomainCloseForTest(e, relocs, task, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 39, done)
	emitActorDomainPairForTest(e, ordinal, true, done)
	emitActorDomainUnlockedForTest(e, done)
	emitActorDomainAllocateForTest(e, relocs, requested)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusDomainClosed, 40, done)
	emitDirectAllocationZeroRecordCheckForTest(e, 41, done)
	emitTestMovRegRsp(e, testRegRdi, 80)
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 42, done)
}

func emitActorDomainAllocateForTest(e *x64.Emitter, relocs *[]tobj.Reloc, requested uint32) {
	e.MovEdiImm32(requested)
	e.MovEsiImm32(16)
	emitTestMovRegRsp(e, testRegRdx, 96)
	emitTestMovRegRsp(e, testRegRcx, 104)
	e.Emit(0x49, 0x89, 0xe0) // mov r8, rsp: out40
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
}

func emitActorDomainSlotAddressForTest(e *x64.Emitter) {
	e.MovRaxFromRspDisp(96)
	e.Emit(0x89, 0xc0) // low ordinal plus one
	e.SubEaxImm32(1)
	e.ShlRaxImm8(7)
	e.AddRaxImm32(4096)
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.AddRaxRdx()
	e.MovRdiRax()
}
