//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64IslandLifecycleForeignWorkerDrop(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprint(debug), func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				islandLifecycleNewForTest(e, relocs, 64, debug)
				islandOperationCallForTest(e, relocs, false, 1<<16, 17, 1)
				islandLifecycleWorkersForTest(e, relocs, done, 1, func(_ int) {
					// The current TLS/route belongs to worker 912. The backing
					// credits belong to worker 123 and must debit that route.
					islandLifecycleDropForTest(e, relocs, 1<<16)
				})
				f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 0)
				f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, 0)
				f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 0)
				if debug {
					islandLifecycleHeaderForTest(e, done, 1, 0, 0, 0, 0, 1, 1)
				} else {
					islandLifecycleHeaderForTest(e, done, 1, 1, 1, 0, 0, 0, 1)
				}
				// Detach proves no live credit remains on the allocating route.
				f.detach(e, relocs, done)
			})
		})
	}
}

func TestLinuxX64IslandLifecycleConcurrentOwners(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprint(debug), func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			main := typedOwnerIslandMaintenanceNativeMainForTest(t,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					const iterations = 256
					f.attach(e, relocs, done)
					islandLifecycleWorkersForTest(e, relocs, done, 2, func(_ int) {
						e.SubRspImm32(16)
						e.MovRaxImm64(iterations)
						e.Emit(0x49, 0x89, 0xc6) // r14 = iteration count
						loop := len(e.Buf)
						islandLifecycleNewForTest(e, relocs, 64, debug)
						e.MovMem64RspDispRax(0)
						e.MovRdiRax()
						e.MovEsiImm32(64)
						e.MovEdxImm32(8)
						emitRuntimeCallForTest(e, relocs, "island.operation.test.make")
						e.MovRdiRax()
						e.MovEaxImm32(0x1234)
						e.MovMem64RdiDispRax(0)
						e.MovRaxFromRspDisp(0)
						e.MovRdiRax()
						emitRuntimeCallForTest(e, relocs, "island.operation.test.reset")
						e.MovMem64RspDispRax(0)
						e.MovRdiRax()
						e.MovEsiImm32(64)
						e.MovEdxImm32(8)
						emitRuntimeCallForTest(e, relocs, "island.operation.test.make")
						e.MovRdiRax()
						emitDomainCmpQwordZeroAtRdi(e, 0)
						zero := e.JzRel32()
						emitWorkerChildExitForTest(e, 83)
						patchRuntimeJumpForTest(e, zero)
						e.MovRaxFromRspDisp(0)
						e.MovRdiRax()
						emitRuntimeCallForTest(e, relocs, "island.lifecycle.test.drop")
						e.Emit(0x49, 0xff, 0xce) // dec r14
						patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
						e.AddRspImm32(16)
					})
					if debug {
						islandLifecycleHeaderForTest(e, done, iterations*2, 0, 0, 0, 0, iterations*2, iterations*2)
						f.checkRoot(e, relocs, done,
							linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, iterations*2)
					} else {
						e.Emit(0x4c, 0x89, 0xe7)
						e.MovEaxFromRdiDisp(20)
						e.CmpEaxImm32(2)
						bounded := emitAllocateJbeRel32(e)
						emitLifecycleFailureForTest(e, 84, done)
						patchRuntimeJumpForTest(e, bounded)
						e.MovEdxFromRdiDisp(28)
						e.Emit(0x39, 0xd0)
						allFree := e.JzRel32()
						emitLifecycleFailureForTest(e, 85, done)
						patchRuntimeJumpForTest(e, allFree)
						for _, offset := range []int32{32, 36, 40, 44} {
							e.MovEaxFromRdiDisp(offset)
							islandOperationEqualForTest(e, done, 0, 86)
						}
						e.MovRaxFromRdiDisp(48)
						islandOperationEqualForTest(e, done, iterations*2, 87)
					}
					for _, offset := range []int32{linuxX64MemoryRootLiveCountOffset,
						linuxX64MemoryRootLiveLogicalBytesOffset, linuxX64MemoryRootNonprocessCountOffset} {
						f.checkRoot(e, relocs, done, offset, 0)
					}
					f.detach(e, relocs, done)
				})
			path := linkMemoryRuntimeObjectsForTest(t, "island-concurrent-lifecycle",
				main, f.full, f.maintenance, f.backing, f.operations)
			for round := 0; round < 10; round++ {
				runLifecycleConcurrentRoundForTest(t, path, round)
			}
		})
	}
}

// Prepare separate native workers before clone, then activate their exact TLS
// in the children. This tests real worker routes, not inherited parent TLS.
// r12 remains the owner arena and rbx remains the parent's current worker.
func islandLifecycleWorkersForTest(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int,
	count int, body func(int), afterJoin ...func()) {
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 71, done)
	e.MovR15Rax()
	var children []int
	for index := 0; index < count; index++ {
		emitWorkerAttachForTest(e, relocs, uint32(912+index), uint32(0x1200+index), 0, 2)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 72, done)
		e.Emit(0x49, 0x89, 0xd5) // r13 = prepared TLS
		emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
		emitLifecycleMmapCheckForTest(e, 73, done)
		e.Emit(0x49, 0x89, 0xc6, 0x4c, 0x89, 0xff) // r14 = stack; rdi = shared
		e.MovMem64RdiDispRax(int32(8 + index*8))
		children = append(children, emitWorkerCloneSetTLSForTest(e, 74, done))
	}
	e.Emit(0x41, 0xc7, 0x07, 1, 0, 0, 0) // start both workers
	for index := 0; index < count; index++ {
		emitRemoteWaitChildForTest(e, 75, done)
	}
	for _, check := range afterJoin {
		check()
	}
	for index := 0; index < count; index++ {
		e.Emit(0x4c, 0x89, 0xff)
		e.MovRaxFromRdiDisp(int32(8 + index*8))
		e.Emit(0x49, 0x89, 0xc6)
		emitWorkerMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	}
	emitWorkerMunmapIfMappedForTest(e, 15, lifecycleSharedBytes)
	parent := e.JmpRel32()
	for index, at := range children {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
		wait := len(e.Buf)
		e.Emit(0x41, 0x83, 0x3f, 0)
		ready := e.JnzRel32()
		e.Emit(0xf3, 0x90)
		patchMemoryRuntimeJump(e, e.JmpRel32(), wait)
		patchRuntimeJumpForTest(e, ready)
		emitWorkerAttachForTest(e, relocs, uint32(912+index), uint32(0x1200+index), 13, 3)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 76)
		emitWorkerFSSelfCheckForChildForTest(e, 77)
		body(index)
		e.Emit(0x4c, 0x89, 0xef) // current child TLS
		e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
		emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 78)
		emitWorkerChildExitForTest(e, 0)
	}
	patchMemoryRuntimeJump(e, parent, len(e.Buf))
}

func TestLinuxX64IslandLifecycleConcurrentCloseRetry(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprint(debug), func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			main := typedOwnerIslandMaintenanceNativeMainForTest(t,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					f.attach(e, relocs, done)
					islandLifecycleNewForTest(e, relocs, 64, debug)
					islandOperationFatalChildForTest(e, relocs, done, func() {
						syscall, arg, value := uint32(linuxSysMunmap), 1, uint32(4096)
						if debug {
							syscall, arg, value = linuxSysMprotect, 2, 0
						}
						emitDirectInstallSyscallArgErrnoFilterForTest(e, syscall, arg, value, 5, 80)
						islandLifecycleDropForTest(e, relocs, 1<<16)
					})
					islandLifecycleWorkersForTest(e, relocs, done, 2, func(index int) {
						islandLifecycleRetryForTest(e, relocs, 1<<16, 1)
						e.Emit(0x4c, 0x89, 0xff)
						e.MovMem64RdiDispRax(int32(32 + index*8))
						e.TestRaxRax()
						ok := e.JzRel32()
						emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 90)
						patchRuntimeJumpForTest(e, ok)
					}, func() {
						e.Emit(0x4c, 0x89, 0xff)
						e.MovRaxFromRdiDisp(32)
						e.MovRdxFromRdiDisp(40)
						e.AddRaxRdx()
						islandOperationEqualForTest(e, done, uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle), 91)
					})
					if debug {
						islandLifecycleHeaderForTest(e, done, 1, 0, 0, 0, 0, 1, 1)
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 1)
					} else {
						islandLifecycleHeaderForTest(e, done, 1, 1, 1, 0, 0, 0, 1)
					}
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 0)
					f.detach(e, relocs, done)
				})
			path := linkMemoryRuntimeObjectsForTest(t, "island-concurrent-retry",
				main, f.full, f.maintenance, f.backing, f.operations)
			for round := 0; round < 10; round++ {
				runLifecycleConcurrentRoundForTest(t, path, round)
			}
		})
	}
}
