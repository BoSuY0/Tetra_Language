//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64IslandOperationRejectsOwner(t *testing.T) {
	for _, reset := range []bool{false, true} {
		for _, test := range []struct {
			name   string
			offset int32
			value  uint64
		}{
			{"free", 0, 0}, {"opening", 0, 1}, {"resetting", 0, 3},
			{"closing", 0, 4}, {"retained", 0, 5}, {"retired", 0, 6},
			{"ordinal", 0, 1<<32 | 2}, {"generation", 8, 0},
			{"generation-mismatch", 8, 2},
			{"epoch", 16, 2}, {"capacity", 24, runtimeabi.MemoryIslandCapacityMaxBytesV2 + 1},
			{"domain", 32, 0}, {"authority", 40, 0}, {"base", 48, 4096},
			{"logical", 56, 95}, {"allocation-token", 64, 0}, {"bump", 72, 65},
			{"header", 88, 4096}, {"flags", 88, 2<<32 | 32},
			{"free-link", 96, 1}, {"reserved", 96, 1 << 32},
			{"retention-sequence", 104, 1}, {"mapped", 112, 8192}, {"scrubbed", 120, 1},
		} {
			t.Run(fmt.Sprintf("reset-%t-%s", reset, test.name), func(t *testing.T) {
				f := newIslandOperationFixtureForTest(t)
				f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					f.open(e, relocs, done, 0, 64, false)
					emitIslandDomainRowAddressForTest(e, 0)
					e.MovRaxFromRdiDisp(test.offset)
					e.MovMem64RspDispRax(72)
					e.MovRaxImm64(test.value)
					e.MovMem64RdiDispRax(test.offset)
					islandOperationFatalChildForTest(e, relocs, done, func() {
						islandOperationCallForTest(e, relocs, reset, 1<<16, 1, 1)
					})
					islandOperationRowCheckForTest(e, done, 0, test.offset, test.value)
					islandOperationRowCheckForTest(e, done, 0, 80, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootTypedOwnerDirectoryOffset+
						linuxX64MemoryTypedOwnerDirectoryControlOffset,
						linuxX64MemoryTypedOwnerDirectoryActiveControl)
					emitIslandDomainRowAddressForTest(e, 0)
					e.MovRaxFromRspDisp(72)
					e.MovMem64RdiDispRax(test.offset)
					f.close(e, relocs, done, 0, false)
				})
			})
		}
	}
}

func TestLinuxX64IslandOperationGateAdmission(t *testing.T) {
	for _, reset := range []bool{false, true} {
		for _, gate := range []uint64{1, 65534, 65535, 65536, 1<<63 - 1, 1 << 63, 1<<63 | 1, ^uint64(0)} {
			t.Run(fmt.Sprintf("reset-%t-gate-%x", reset, gate), func(t *testing.T) {
				f := newIslandOperationFixtureForTest(t)
				f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					f.open(e, relocs, done, 0, 64, false)
					emitIslandDomainRowAddressForTest(e, 0)
					e.MovRaxImm64(gate)
					e.MovMem64RdiDispRax(80)
					if !reset && gate < 65535 {
						islandOperationCallForTest(e, relocs, false, 1<<16, 1, 1)
						islandOperationRowCheckForTest(e, done, 0, 72, 1)
					} else {
						islandOperationFatalChildForTest(e, relocs, done, func() {
							islandOperationCallForTest(e, relocs, reset, 1<<16, 1, 1)
						})
						islandOperationRowCheckForTest(e, done, 0, 72, 0)
					}
					// A failed exclusive promotion releases just its own pin.
					// Closed/corrupt/saturated observations do not change a bit.
					islandOperationRowCheckForTest(e, done, 0, 80, gate)
					islandOperationRowCheckForTest(e, done, 0, 16, 1)
					emitIslandDomainRowAddressForTest(e, 0)
					e.XorEaxEax()
					e.MovMem64RdiDispRax(80)
					f.close(e, relocs, done, 0, false)
				})
			})
		}
	}
}

func TestLinuxX64IslandOperationRejectsMakeArguments(t *testing.T) {
	for _, test := range []struct {
		name                   string
		token, size, alignment uint64
	}{
		{"zero-token", 0, 0, 1}, {"zero-epoch", 65535, 0, 1},
		{"wrong-owner", 1<<16 | 1, 0, 1}, {"wrong-epoch", 2 << 16, 0, 1},
		{"zero-alignment", 1 << 16, 0, 0}, {"odd-alignment", 1 << 16, 0, 3},
		{"unsupported-alignment", 1 << 16, 0, 32}, {"high-alignment", 1 << 16, 0, 1 << 63},
		{"budget", 1 << 16, 65, 1}, {"overflow", 1 << 16, ^uint64(0), 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandOperationFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.open(e, relocs, done, 0, 64, false)
				islandOperationCallForTest(e, relocs, false, 1<<16, 1, 1)
				islandOperationFatalChildForTest(e, relocs, done, func() {
					islandOperationCallForTest(e, relocs, false, test.token, test.size, test.alignment)
				})
				islandOperationRowCheckForTest(e, done, 0, 72, 1)
				islandOperationRowCheckForTest(e, done, 0, 80, 0)
				f.close(e, relocs, done, 0, false)
			})
		})
	}
}

func TestLinuxX64IslandOperationRejectsStaleAfterResetAndRetention(t *testing.T) {
	f := newIslandOperationFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.open(e, relocs, done, 0, 64, true)
		islandOperationCallForTest(e, relocs, true, 1<<16, 0, 0)
		for _, reset := range []bool{false, true} {
			islandOperationFatalChildForTest(e, relocs, done, func() {
				islandOperationCallForTest(e, relocs, reset, 1<<16, 1, 1)
			})
		}
		islandOperationCallForTest(e, relocs, false, 2<<16, 1, 1)
		f.close(e, relocs, done, 0, true)
		for _, reset := range []bool{false, true} {
			islandOperationFatalChildForTest(e, relocs, done, func() {
				islandOperationCallForTest(e, relocs, reset, 2<<16, 1, 1)
			})
		}
		islandOperationRowCheckForTest(e, done, 0, 80, 1<<63)
		islandOperationRowCheckForTest(e, done, 0, 16, 2)
	})
}

func TestLinuxX64IslandOperationEpochExhaustion(t *testing.T) {
	f := newIslandOperationFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.open(e, relocs, done, 0, 64, false)
		// The fixture installs the last valid incarnation in both authorities.
		emitIslandDomainRowAddressForTest(e, 0)
		e.MovRaxImm64(1<<48 - 1)
		e.MovMem64RdiDispRax(16)
		e.MovRaxFromRdiDisp(48)
		e.MovRdiRax()
		e.MovRaxImm64(^uint64(65535))
		e.MovMem64RdiDispRax(8)
		islandOperationFatalChildForTest(e, relocs, done, func() {
			islandOperationCallForTest(e, relocs, true, ^uint64(65535), 0, 0)
		})
		islandOperationRowCheckForTest(e, done, 0, 16, 1<<48-1)
		islandOperationRowCheckForTest(e, done, 0, 80, 0)
		islandOperationRowCheckForTest(e, done, 0, 120, 0)
		f.close(e, relocs, done, 0, false)
	})
}

func TestLinuxX64IslandOperationAuthenticatesBackingAndDomain(t *testing.T) {
	for _, test := range []struct {
		name, target string
		offset       int32
		value        uint64
	}{
		{"header-magic", "header", 0, 0}, {"header-token", "header", 8, 2 << 16},
		{"header-generation", "header", 16, 2}, {"header-size", "header", 24, 1<<32 | 32},
		{"header-flags", "header", 24, 4096}, {"header-tail", "header", 4088, 1},
		{"metadata-control", "metadata", 0, 1<<32 | 2},
		{"metadata-token", "metadata", 8, 0}, {"metadata-base", "metadata", 16, 4096},
		{"metadata-authority", "metadata", 24, 0}, {"metadata-capacity", "metadata", 32, 63},
		{"metadata-logical", "metadata", 40, 64}, {"metadata-domain", "metadata", 48, 0},
		{"domain-control", "domain", linuxX64MemoryDomainControlOffset, 0},
		{"domain-handle", "domain", linuxX64MemoryDomainHandleOffset, 0},
		{"domain-kind", "domain", linuxX64MemoryDomainKindOwnerOffset, 0},
		{"domain-owner", "domain", linuxX64MemoryDomainOwnerHandleOffset, 2},
		{"domain-generation", "domain", linuxX64MemoryDomainOwnerGenerationOffset, 2},
		{"domain-budget", "domain", linuxX64MemoryDomainBudgetOffset, 63},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandOperationFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.open(e, relocs, done, 0, 64, true)
				address := func() {
					if test.target == "header" {
						emitIslandDomainRowAddressForTest(e, 0)
						e.MovRaxFromRdiDisp(48)
					} else {
						emitMaintenanceLoadExactRootForTest(e, relocs, f.root)
						if test.target == "metadata" {
							e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
						} else {
							e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
							// The process domain is embedded in the root. The
							// first child uses arena ordinal zero, not one.
							e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
						}
					}
					e.MovRdiRax()
				}
				address()
				e.MovRaxFromRdiDisp(test.offset)
				e.MovMem64RspDispRax(72)
				e.MovRaxImm64(test.value)
				e.MovMem64RdiDispRax(test.offset)
				for _, reset := range []bool{false, true} {
					islandOperationFatalChildForTest(e, relocs, done, func() {
						islandOperationCallForTest(e, relocs, reset, 1<<16, 1, 1)
					})
					islandOperationRowCheckForTest(e, done, 0, 80, 0)
					islandOperationRowCheckForTest(e, done, 0, 16, 1)
					islandOperationRowCheckForTest(e, done, 0, 72, 0)
				}
				address()
				e.MovRaxFromRdiDisp(test.offset)
				islandOperationEqualForTest(e, done, test.value, 91)
				e.MovRaxFromRspDisp(72)
				e.MovMem64RdiDispRax(test.offset)
				f.close(e, relocs, done, 0, true)
			})
		})
	}
}

// CLONE_VM without CLONE_THREAD lets the parent prove the exact gate/row
// suffix after exit_group(70). A segfault or an unexpected return is failure.
func islandOperationFatalChildForTest(e *x64.Emitter, relocs *[]tobj.Reloc,
	done *[]int, operation func()) {
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 74, done)
	e.MovR15Rax()
	child := emitWorkerRaceCloneForTest(e, 15, 75, done)
	emitLifecycleWait4ForTest(e)
	e.TestRaxRax()
	waited := e.JgRel32()
	emitLifecycleFailureForTest(e, 76, done)
	patchRuntimeJumpForTest(e, waited)
	e.Emit(0x81, 0x3c, 0x24)
	emitLifecycleUint32ForTest(e, lifecycleFatalWaitStatus)
	fatal := e.JzRel32()
	emitLifecycleFailureForTest(e, 77, done)
	patchRuntimeJumpForTest(e, fatal)
	emitWorkerMunmapIfMappedForTest(e, 15, lifecycleChildStackBytes)
	parent := e.JmpRel32()
	patchMemoryRuntimeJump(e, child, len(e.Buf))
	operation()
	e.MovEdiImm32(71)
	e.MovEaxImm32(linuxSysExitGroup)
	e.Syscall()
	e.Emit(0x0f, 0x0b)
	patchMemoryRuntimeJump(e, parent, len(e.Buf))
}
