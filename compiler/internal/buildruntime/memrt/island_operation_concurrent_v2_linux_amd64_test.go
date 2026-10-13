//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

func TestLinuxX64IslandOperationConcurrentMake(t *testing.T) {
	f := newIslandOperationFixtureForTest(t)
	body := func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		const allocations = 2000
		f.open(e, relocs, done, 0, allocations*2*8, false)
		e.Emit(0x4c, 0x89, 0xe8) // preserve domain and authority before using scratch registers
		e.MovMem64RspDispRax(80)
		e.Emit(0x4c, 0x89, 0xf0)
		e.MovMem64RspDispRax(88)
		emitLifecycleMmapForTest(e, lifecycleSharedBytes)
		emitLifecycleMmapCheckForTest(e, 81, done)
		e.MovR13Rax()
		emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
		emitLifecycleMmapCheckForTest(e, 82, done)
		e.Emit(0x49, 0x89, 0xc6)
		emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
		emitLifecycleMmapCheckForTest(e, 83, done)
		e.MovR15Rax()
		child0 := emitWorkerRaceCloneForTest(e, 14, 84, done)
		child1 := emitWorkerRaceCloneForTest(e, 15, 85, done)
		emitWorkerReleaseRaceChildrenForTest(e)
		emitLifecycleWaitChildForTest(e, 86, done)
		emitLifecycleWaitChildForTest(e, 87, done)
		parent := e.JmpRel32()
		for _, child := range []int{child0, child1} {
			patchMemoryRuntimeJump(e, child, len(e.Buf))
			emitWorkerRaceChildWaitForTest(e)
			e.Emit(0xbb) // mov ebx, allocations
			emitLifecycleUint32ForTest(e, allocations)
			loop := len(e.Buf)
			islandOperationCallForTest(e, relocs, false, 1<<16, 8, 8)
			e.MovRdiRax()
			e.MovEaxImm32(1)
			e.MovMem64RdiDispRax(0)
			e.Emit(0xff, 0xcb) // dec ebx
			patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
			e.MovEdiImm32(0)
			e.MovEaxImm32(linuxSysExitGroup)
			e.Syscall()
			e.Emit(0x0f, 0x0b)
		}
		patchMemoryRuntimeJump(e, parent, len(e.Buf))
		islandOperationRowCheckForTest(e, done, 0, 72, allocations*2*8)
		islandOperationRowCheckForTest(e, done, 0, 80, 0)
		emitIslandDomainRowAddressForTest(e, 0)
		e.MovRaxFromRdiDisp(48)
		e.MovRdiRax()
		e.AddRdiImm32(32)
		e.MovEcxImm32(allocations * 2)
		loop := len(e.Buf)
		e.MovRaxFromRdiDisp(0)
		islandOperationEqualForTest(e, done, 1, 88)
		e.AddRdiImm32(8)
		e.DecEcx()
		patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
		emitWorkerMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
		emitWorkerMunmapIfMappedForTest(e, 15, lifecycleChildStackBytes)
		emitWorkerMunmapIfMappedForTest(e, 13, lifecycleSharedBytes)
		e.MovRaxFromRspDisp(80)
		e.MovR13Rax()
		e.MovRaxFromRspDisp(88)
		e.Emit(0x49, 0x89, 0xc6)
		f.close(e, relocs, done, 0, false)
	}
	main := typedOwnerIslandMaintenanceNativeMainForTest(t, body)
	path := linkMemoryRuntimeObjectsForTest(t, "island-concurrent-make",
		main, f.full, f.maintenance, f.backing, f.operations)
	for round := 0; round < 10; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}
