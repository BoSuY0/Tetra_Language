//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64IslandLifecycleCloseFailureAndTrustedRetry(t *testing.T) {
	for _, test := range []struct {
		name         string
		debug        bool
		syscall, arg uint32
		value        uint32
	}{
		{"normal-munmap", false, linuxSysMunmap, 1, 4096},
		{"debug-discard", true, linuxSysMadvise, 2, 4},
		{"debug-protect", true, linuxSysMprotect, 2, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			output := f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				islandLifecycleNewForTest(e, relocs, 64, test.debug)
				islandOperationCallForTest(e, relocs, false, 1<<16, 17, 1)
				emitIslandDomainRowAddressForTest(e, 0)
				for index, offset := range []int32{32, 40, 48, 56, 64} {
					e.MovRaxFromRdiDisp(offset)
					e.MovMem64RspDispRax(72 + int32(index)*8)
				}
				islandOperationFatalChildForTest(e, relocs, done, func() {
					emitDirectInstallSyscallArgErrnoFilterForTest(e,
						test.syscall, int(test.arg), test.value, 5, 80)
					islandLifecycleDropForTest(e, relocs, 1<<16)
				})
				checkPreserved := func() {
					islandLifecycleHeaderForTest(e, done, 1, 0, 0, 0, 1, 0, 1)
					for _, field := range []struct {
						offset int32
						want   uint64
					}{{0, 4}, {8, 1}, {16, 1}, {24, 64}, {72, 17}, {80, 1 << 63}, {104, 0}} {
						islandOperationRowCheckForTest(e, done, 0, field.offset, field.want)
					}
					emitIslandDomainRowAddressForTest(e, 0)
					for index, offset := range []int32{32, 40, 48, 56, 64} {
						e.MovRaxFromRspDisp(72 + int32(index)*8)
						e.MovRdxFromRdiDisp(offset)
						e.Emit(0x48, 0x39, 0xd0)
						unchanged := e.JzRel32()
						emitLifecycleFailureForTest(e, 81, done)
						patchRuntimeJumpForTest(e, unchanged)
					}
					logical := uint64(96)
					if test.debug {
						logical = 4160
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedMappingCountOffset, 1)
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset, 8192)
					}
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 1)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, logical)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 1)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootTypedOwnerDirectoryOffset+
						linuxX64MemoryTypedOwnerDirectoryControlOffset,
						linuxX64MemoryTypedOwnerDirectoryActiveControl)
				}
				checkPreserved()
				// Source execution cannot use this consumed owner. Only the
				// status-bearing cleanup entry may retry its exact incarnation.
				islandOperationFatalChildForTest(e, relocs, done, func() {
					islandOperationCallForTest(e, relocs, false, 1<<16, 1, 1)
				})
				for _, input := range []struct{ token, generation uint64 }{{2 << 16, 1}, {1 << 16, 2}} {
					islandLifecycleRetryForTest(e, relocs, input.token, input.generation)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 82, done)
				}
				islandOperationFatalChildForTest(e, relocs, done, func() {
					emitDirectInstallSyscallArgErrnoFilterForTest(e,
						test.syscall, int(test.arg), test.value, 5, 80)
					for attempt := 0; attempt < 2; attempt++ {
						islandLifecycleRetryForTest(e, relocs, 1<<16, 1)
						emitDomainMovRdxImm64(e, uint64(5)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusOSError))
						e.Emit(0x48, 0x39, 0xd0)
						status := e.JzRel32()
						emitWorkerChildExitForTest(e, 83)
						patchRuntimeJumpForTest(e, status)
					}
					// Test-only exit after verifying two returned cleanup statuses.
					// This is not a source wrapper returning to user code.
					emitWorkerChildExitForTest(e, 70)
				})
				checkPreserved()
				islandLifecycleRetryForTest(e, relocs, 1<<16, 1)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 84, done)
				if test.debug {
					islandLifecycleHeaderForTest(e, done, 1, 0, 0, 0, 0, 1, 1)
					islandOperationRowCheckForTest(e, done, 0, 0, 5)
				} else {
					islandLifecycleHeaderForTest(e, done, 1, 1, 1, 0, 0, 0, 1)
					islandOperationRowCheckForTest(e, done, 0, 0, 0)
				}
				islandOperationRowCheckForTest(e, done, 0, 32, 0)
				islandOperationRowCheckForTest(e, done, 0, 40, 0)
				islandLifecycleRetryForTest(e, relocs, 1<<16, 1)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 85, done)
				f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 0)
				f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, 0)
				f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 0)
				f.detach(e, relocs, done)
			})
			if want := "island_drop_invalid\nisland_make_invalid\n"; output != want {
				t.Fatalf("source failure output = %q, want %q", output, want)
			}
		})
	}
}

func islandLifecycleRetryForTest(e *x64.Emitter, relocs *[]tobj.Reloc, token, generation uint64) {
	e.MovRaxImm64(token)
	e.MovRdiRax()
	e.MovRaxImm64(generation)
	e.MovRsiRax()
	emitRuntimeCallForTest(e, relocs, "island.lifecycle.test.close.retry")
}

func TestLinuxX64IslandLifecycleRetryCannotConsumeActiveOwner(t *testing.T) {
	f := newIslandLifecycleFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.attach(e, relocs, done)
		islandLifecycleNewForTest(e, relocs, 64, false)
		for _, input := range []struct{ token, generation uint64 }{
			{1 << 16, 1}, {0, 1}, {2 << 16, 1}, {1 << 16, 2}, {1<<16 | 65535, 1},
		} {
			islandLifecycleRetryForTest(e, relocs, input.token, input.generation)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 88, done)
		}
		islandLifecycleRetryForTest(e, relocs, 1<<16, 0)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 89, done)
		islandOperationRowCheckForTest(e, done, 0, 0, 2)
		islandOperationRowCheckForTest(e, done, 0, 80, 0)
		islandLifecycleHeaderForTest(e, done, 1, 0, 0, 0, 1, 0, 1)
		islandOperationCallForTest(e, relocs, false, 1<<16, 64, 1)
		islandLifecycleDropForTest(e, relocs, 1<<16)
		f.detach(e, relocs, done)
	})
}
