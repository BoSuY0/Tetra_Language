//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Both halves are substituted in the caller AND the expected ActorSlot. A
// pair-equality-only query would accept them. The independent Memory owner
// identity must reject a process pair or another live Actor/Task's valid pair.
func TestLinuxX64ActorBindingQueryRejectsWholePairV1(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	query := actorBindingQueryFixtureV1(t, root)
	for _, task := range []bool{false, true} {
		for _, process := range []bool{false, true} {
			t.Run(fmt.Sprintf("task-%v-process-%v", task, process), func(t *testing.T) {
				main := actorTypedOwnerBindMainForTest(t, root, nil,
					func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
						emitActorQuerySetupForTest(e, relocs, done, task, 127)
						if !process {
							emitActorDomainRowForTest(e, task, 128, true, false)
							emitActorDomainOpenForTest(e, relocs, task, 128)
							emitLifecycleStatusCheckForTest(e,
								runtimeabi.MemoryRuntimeV2StatusOK, 70, done)
						} else {
							emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
							emitTestMovRegImm64(e, testRegRcx,
								linuxX64MemoryProcessAllocatorAuthorityHandle)
						}
						emitTestMovRspReg(e, 64, testRegRdx)
						emitTestMovRspReg(e, 72, testRegRcx)
						emitActorQuerySnapshotForTest(e, 127, true, done)
						emitActorDomainRowAddressForTest(e, 127)
						for n := int32(0); n < 2; n++ {
							e.MovRaxFromRspDisp(96 + n*8)
							e.MovMem64RspDispRax(48 + n*8)
							e.MovRaxFromRspDisp(64 + n*8)
							e.MovMem64RspDispRax(96 + n*8)
							e.MovMem64RdiDispRax(464 + n*8)
						}
						emitActorQueryCallForTest(e, relocs, task, 127, nil)
						emitLifecycleStatusCheckForTest(e,
							runtimeabi.MemoryRuntimeV2StatusStaleHandle, 71, done)
						emitActorDomainRowAddressForTest(e, 127)
						for n := int32(0); n < 2; n++ {
							e.MovRaxFromRspDisp(48 + n*8)
							e.MovMem64RspDispRax(96 + n*8)
							e.MovMem64RdiDispRax(464 + n*8)
						}
						emitActorQuerySnapshotForTest(e, 127, false, done)
						emitActorDomainUnlockedForTest(e, done)
						emitActorQueryCallForTest(e, relocs, task, 127, nil)
						emitLifecycleStatusCheckForTest(e,
							runtimeabi.MemoryRuntimeV2StatusOK, 72, done)
						emitActorDomainCloseForTest(e, relocs, task, 127)
						emitLifecycleStatusCheckForTest(e,
							runtimeabi.MemoryRuntimeV2StatusOK, 73, done)
						if !process {
							for n := int32(0); n < 2; n++ {
								e.MovRaxFromRspDisp(64 + n*8)
								e.MovMem64RspDispRax(96 + n*8)
							}
							emitActorDomainCloseForTest(e, relocs, task, 128)
							emitLifecycleStatusCheckForTest(e,
								runtimeabi.MemoryRuntimeV2StatusOK, 74, done)
						}
					})
				path := linkMemoryRuntimeObjectsForTest(t, "query-pair", main, full, maintenance, query)
				runLifecycleConcurrentRoundForTest(t, path, 0)
			})
		}
	}
}
