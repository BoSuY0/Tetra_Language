//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This is transaction evidence against the real worker, typed binder and
// domain runtime. Root inspection and owner claim/publication are test code;
// the production companion is not selected and its namespace is not exposed.
func TestLinuxX64IslandBackingTransaction(t *testing.T) {
	for _, debug := range []bool{false, true} {
		for _, capacity := range []uint64{0, 1, 4097, runtimeabi.MemoryIslandCapacityMaxBytesV2} {
			t.Run(fmt.Sprintf("debug-%t-cap-%d", debug, capacity), func(t *testing.T) {
				f := newIslandTransactionFixtureForTest(t)
				f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					f.attach(e, relocs, done)
					f.openDomain(e, relocs, done, 65535, capacity, debug)
					emitIslandBackingOpenForTest(e, relocs, 65535, capacity, debug)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 21, done)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 1)
					header := uint64(32)
					if debug {
						header = 4096
					}
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, capacity+header)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootDirectIssuedOffset, 1)
					if debug {
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedMappingCountOffset, 1)
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
							(capacity+header+4095)&^4095)
					}
					f.publishAndAdmitClose(e, relocs, done, 65535)
					emitIslandBackingCloseForTest(e, relocs, 65535, debug)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 23, done)
					// Raw success leaves the complete pair for the trusted caller.
					emitIslandDomainPairForTest(e, 65535, false, done)
					// Re-entry before the caller's final publication must reject
					// without reading a now unmapped or protected header.
					emitIslandBackingCloseForTest(e, relocs, 65535, debug)
					closedStatus := runtimeabi.MemoryRuntimeV2StatusDomainClosed
					if debug {
						closedStatus = runtimeabi.MemoryRuntimeV2StatusStaleHandle
					}
					emitLifecycleStatusCheckForTest(e, closedStatus, 57, done)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 0)
					if debug {
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 1)
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset,
							(capacity+header+4095)&^4095)
					}
					f.finishOwner(e, done, 65535, debug)
					f.detach(e, relocs, done)
				})
			})
		}
	}
}

func TestLinuxX64IslandBackingTransactionRollsBackMmap(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprintf("debug-%t", debug), func(t *testing.T) {
			f := newIslandTransactionFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				f.openDomain(e, relocs, done, 0, 64, debug)
				mapped := uint32(4096)
				if debug {
					mapped = 8192
				}
				emitDirectInstallSyscallArgErrnoFilterForTest(e, linuxSysMmap, 1, mapped, 12, 80)
				for attempt := 0; attempt < 2; attempt++ {
					emitIslandBackingOpenForTest(e, relocs, 0, 64, debug)
					f.packedStatus(e, done, uint64(12)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusOSError))
					f.zeroOutput(e, done)
					for _, offset := range []int32{linuxX64MemoryRootLiveCountOffset,
						linuxX64MemoryRootLiveLogicalBytesOffset, linuxX64MemoryRootDirectIssuedOffset,
						linuxX64MemoryRootDirectEpochOffset, linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
						linuxX64MemoryRootIslandDebugReservedMappingCountOffset} {
						f.checkRoot(e, relocs, done, offset, 0)
					}
					f.checkRoot(e, relocs, done, linuxX64MemoryRootTypedOwnerDirectoryOffset+
						linuxX64MemoryTypedOwnerDirectoryControlOffset,
						linuxX64MemoryTypedOwnerDirectoryActiveControl)
					emitIslandDomainPairForTest(e, 0, false, done)
				}
				emitIslandDomainCloseForTest(e, relocs, 0)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 30, done)
				f.detach(e, relocs, done)
			})
		})
	}
}

func TestLinuxX64IslandBackingTransactionReusesMetadata(t *testing.T) {
	f := newIslandTransactionFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.attach(e, relocs, done)
		for ordinal := uint32(0); ordinal < 4; ordinal++ {
			f.openDomain(e, relocs, done, ordinal, 64, false)
			emitIslandBackingOpenForTest(e, relocs, ordinal, 64, false)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 31, done)
			f.checkRoot(e, relocs, done, linuxX64MemoryRootDirectIssuedOffset, 1)
			f.checkRoot(e, relocs, done, linuxX64MemoryRootDirectEpochOffset, uint64(ordinal)+1)
			e.MovRaxFromRspDisp(16)
			emitDomainMovRdxImm64(e, (uint64(ordinal)+1)<<32|1)
			e.Emit(0x48, 0x39, 0xd0)
			ok := e.JzRel32()
			emitLifecycleFailureForTest(e, 32, done)
			patchRuntimeJumpForTest(e, ok)
			f.publishAndAdmitClose(e, relocs, done, ordinal)
			emitIslandBackingCloseForTest(e, relocs, ordinal, false)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 33, done)
			f.finishOwner(e, done, ordinal, false)
		}
		f.detach(e, relocs, done)
	})
}

func TestLinuxX64IslandBackingTransactionEnforcesRetainedVirtualCap(t *testing.T) {
	f := newIslandTransactionFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.attach(e, relocs, done)
		capacity := runtimeabi.MemoryIslandCapacityMaxBytesV2
		f.openDomain(e, relocs, done, 0, capacity, true)
		emitIslandBackingOpenForTest(e, relocs, 0, capacity, true)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 34, done)
		f.publishAndAdmitClose(e, relocs, done, 0)
		emitIslandBackingCloseForTest(e, relocs, 0, true)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 35, done)
		f.finishOwner(e, done, 0, true)
		// Trim must leave the real retained mapping and its governor credit.
		emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 36, done)
		emitIslandDomainRowAddressForTest(e, 0)
		e.MovRaxFromRdiDisp(48)
		e.MovRdiRax()
		e.MovEsiImm32(4096)
		e.Emit(0x48, 0x8d, 0x54, 0x24, 0x60) // mincore vector in test frame
		e.MovEaxImm32(27)
		e.Syscall()
		f.packedStatus(e, done, 0) // still mapped, although PROT_NONE
		f.openDomain(e, relocs, done, 1, capacity, true)
		emitIslandBackingOpenForTest(e, relocs, 1, capacity, true)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted, 37, done)
		f.zeroOutput(e, done)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset, 0x80001000)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedMappingCountOffset, 1)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootDirectIssuedOffset, 1)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootDirectEpochOffset, 1)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 0)
		emitIslandDomainCloseForTest(e, relocs, 1)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 38, done)
		f.detach(e, relocs, done)
	})
}

func TestLinuxX64IslandBackingTransactionRejectsOwnerBeforeMapping(t *testing.T) {
	for _, test := range []struct {
		name   string
		offset int32
		value  uint64
	}{
		{"state", 0, 2}, {"generation", 8, 2}, {"epoch", 16, 2},
		{"capacity", 24, 65}, {"domain", 32, 0}, {"authority", 40, 0},
		{"base", 48, 4096}, {"logical", 56, 96}, {"token", 64, 1},
		{"bump", 72, 1}, {"gate", 80, 1}, {"header", 88, 4096},
		{"free-link", 96, 1}, {"retained-sequence", 104, 1},
		{"mapped", 112, 4096}, {"scrubbed-epoch", 120, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandTransactionFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				f.openDomain(e, relocs, done, 0, 64, false)
				emitIslandDomainRowAddressForTest(e, 0)
				e.MovRaxFromRdiDisp(test.offset)
				e.Emit(0x49, 0x89, 0xc7) // r15: original field
				e.MovRaxImm64(test.value)
				e.MovMem64RdiDispRax(test.offset)
				emitIslandBackingOpenForTest(e, relocs, 0, 64, false)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 39, done)
				f.zeroOutput(e, done)
				f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 0)
				emitIslandDomainRowAddressForTest(e, 0)
				e.Emit(0x4c, 0x89, 0xf8)
				e.MovMem64RdiDispRax(test.offset)
				emitIslandDomainCloseForTest(e, relocs, 0)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 40, done)
				f.detach(e, relocs, done)
			})
		})
	}
}

func TestLinuxX64IslandBackingTransactionRetriesDebugClose(t *testing.T) {
	f := newIslandTransactionFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.attach(e, relocs, done)
		f.openDomain(e, relocs, done, 0, 4097, true)
		emitIslandBackingOpenForTest(e, relocs, 0, 4097, true)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 41, done)
		f.publishAndAdmitClose(e, relocs, done, 0)
		emitIslandDomainRowAddressForTest(e, 0)
		e.MovRaxFromRdiDisp(48)
		e.AddRaxImm32(4096)
		e.MovRdiRax()
		e.MovEsiImm32(4096)
		e.MovEaxImm32(149) // mlock payload page: madvise will return EINVAL
		e.Syscall()
		f.packedStatus(e, done, 0)
		emitIslandBackingCloseForTest(e, relocs, 0, true)
		f.packedStatus(e, done, uint64(22)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusOSError))
		f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 1)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, 8193)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 1)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset, 12288)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 0)
		emitIslandDomainPairForTest(e, 0, false, done)
		emitIslandDomainRowAddressForTest(e, 0)
		e.MovRaxFromRdiDisp(48)
		e.AddRaxImm32(4096)
		e.MovRdiRax()
		e.MovEsiImm32(4096)
		e.MovEaxImm32(150)
		e.Syscall()
		f.packedStatus(e, done, 0)
		emitIslandBackingCloseForTest(e, relocs, 0, true)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 42, done)
		f.finishOwner(e, done, 0, true)
		f.detach(e, relocs, done)
	})
}

func TestLinuxX64IslandBackingTransactionRequiresAttachedWorker(t *testing.T) {
	f := newIslandTransactionFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.openDomain(e, relocs, done, 0, 0, false)
		emitIslandBackingOpenForTest(e, relocs, 0, 0, false)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached, 45, done)
		f.zeroOutput(e, done)
		f.attach(e, relocs, done)
		emitIslandBackingOpenForTest(e, relocs, 0, 0, false)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 46, done)
		// The backing is a live block even with zero payload capacity, so the
		// allocating worker cannot detach and revoke its route yet.
		e.Emit(0x48, 0x89, 0xdf)
		e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
		emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusBusy, 47, done)
		f.publishAndAdmitClose(e, relocs, done, 0)
		emitIslandBackingCloseForTest(e, relocs, 0, false)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 48, done)
		f.finishOwner(e, done, 0, false)
		f.detach(e, relocs, done)
	})
}

func TestLinuxX64IslandBackingTransactionPreservesFailedClose(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprintf("debug-%t", debug), func(t *testing.T) {
			f := newIslandTransactionFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				f.openDomain(e, relocs, done, 0, 64, debug)
				emitIslandBackingOpenForTest(e, relocs, 0, 64, debug)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 55, done)
				f.publishAndAdmitClose(e, relocs, done, 0)
				syscall, arg, value := uint32(linuxSysMunmap), 1, uint32(4096)
				logical := uint64(96)
				if debug {
					syscall, arg, value = linuxSysMprotect, 2, 0
					logical = 4160
				}
				emitDirectInstallSyscallArgErrnoFilterForTest(e, syscall, arg, value, 5, 80)
				for attempt := 0; attempt < 2; attempt++ {
					emitIslandBackingCloseForTest(e, relocs, 0, debug)
					f.packedStatus(e, done, uint64(5)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusOSError))
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 1)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, logical)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 1)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootTypedOwnerDirectoryOffset+
						linuxX64MemoryTypedOwnerDirectoryControlOffset,
						linuxX64MemoryTypedOwnerDirectoryActiveControl)
					if debug {
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset, 8192)
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugReservedMappingCountOffset, 1)
					}
					emitIslandDomainPairForTest(e, 0, false, done)
				}
				e.Emit(0x48, 0x89, 0xdf)
				e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
				emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusBusy, 56, done)
				// No user wrapper resumes. Process exit ends this deliberately
				// permanently failing trusted-cleanup experiment.
			})
		})
	}
}

func TestLinuxX64IslandBackingTransactionRejectsDuplicateOpen(t *testing.T) {
	f := newIslandTransactionFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.attach(e, relocs, done)
		f.openDomain(e, relocs, done, 0, 16, false)
		emitIslandBackingOpenForTest(e, relocs, 0, 16, false)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 49, done)
		for offset := int32(0); offset < 32; offset += 8 {
			e.MovRaxFromRspDisp(offset)
			e.MovMem64RspDispRax(32 + offset)
		}
		// The owner is still OPENING with no copied backing fields. The
		// domain reservation must prevent a second issue at this boundary.
		emitIslandBackingOpenForTest(e, relocs, 0, 16, false)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 50, done)
		f.zeroOutput(e, done)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 1)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootDirectIssuedOffset, 1)
		for offset := int32(0); offset < 32; offset += 8 {
			e.MovRaxFromRspDisp(32 + offset)
			e.MovMem64RspDispRax(offset)
		}
		f.publishAndAdmitClose(e, relocs, done, 0)
		emitIslandBackingCloseForTest(e, relocs, 0, false)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 51, done)
		f.finishOwner(e, done, 0, false)
		f.detach(e, relocs, done)
	})
}

func TestLinuxX64IslandBackingTransactionClosePreflight(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		offset int32
		value  uint64
	}{
		{"owner-opening", "owner", 0, 1}, {"owner-resetting", "owner", 0, 3},
		{"owner-retained", "owner", 0, 5}, {"owner-retired", "owner", 0, 6},
		{"generation", "owner", 8, 2}, {"epoch", "owner", 16, 2},
		{"base", "owner", 48, 4096}, {"logical", "owner", 56, 64},
		{"token", "owner", 64, 1}, {"used", "owner", 72, 65},
		{"gate-open", "owner", 80, 0}, {"gate-pinned", "owner", 80, 1<<63 | 1},
		{"mapped", "owner", 112, 16384}, {"sequence", "owner", 104, 1},
		{"metadata-state", "metadata", 0, 1<<32 | 2},
		{"metadata-authority", "metadata", 24, 0},
		{"metadata-capacity", "metadata", 32, 65},
		{"metadata-logical", "metadata", 40, 64},
		{"metadata-domain", "metadata", 48, 0},
		{"metadata-route", "metadata", 56, 0},
		{"root-live-count", "root", linuxX64MemoryRootLiveCountOffset, 0},
		{"root-live-bytes", "root", linuxX64MemoryRootLiveLogicalBytesOffset, 0},
		{"root-reserved-count", "root", linuxX64MemoryRootIslandDebugReservedMappingCountOffset, 0},
		{"root-reserved-bytes", "root", linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset, 0},
		{"root-retained-count", "root", linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 2},
		{"root-retained-bytes", "root", linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset, 16384},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandTransactionFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				f.openDomain(e, relocs, done, 0, 64, true)
				emitIslandBackingOpenForTest(e, relocs, 0, 64, true)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 52, done)
				f.publishAndAdmitClose(e, relocs, done, 0)
				address := func() {
					if test.target == "owner" {
						emitIslandDomainRowAddressForTest(e, 0)
					} else {
						emitMaintenanceLoadExactRootForTest(e, relocs, f.root)
						if test.target == "metadata" {
							e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
							e.MovRdiRax()
						}
					}
				}
				address()
				e.MovRaxFromRdiDisp(test.offset)
				e.Emit(0x49, 0x89, 0xc7)
				e.MovRaxImm64(test.value)
				e.MovMem64RdiDispRax(test.offset)
				emitIslandBackingCloseForTest(e, relocs, 0, true)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 53, done)
				emitIslandDomainPairForTest(e, 0, false, done)
				address()
				e.Emit(0x4c, 0x89, 0xf8)
				e.MovMem64RdiDispRax(test.offset)
				emitIslandBackingCloseForTest(e, relocs, 0, true)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 54, done)
				f.finishOwner(e, done, 0, true)
				f.detach(e, relocs, done)
			})
		})
	}
}

func (f *islandTransactionFixtureForTest) packedStatus(e *x64.Emitter, done *[]int, want uint64) {
	emitDomainMovRdxImm64(e, want)
	e.Emit(0x48, 0x39, 0xd0)
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, 43, done)
	patchRuntimeJumpForTest(e, ok)
}

func (f *islandTransactionFixtureForTest) zeroOutput(e *x64.Emitter, done *[]int) {
	for offset := int32(0); offset < 32; offset += 8 {
		e.MovRaxFromRspDisp(offset)
		e.TestRaxRax()
		ok := e.JzRel32()
		emitLifecycleFailureForTest(e, 44, done)
		patchRuntimeJumpForTest(e, ok)
	}
}

type islandTransactionFixtureForTest struct {
	t           *testing.T
	full        *tobj.Object
	maintenance *tobj.Object
	backing     *tobj.Object
	root        maintenanceRootProbeForTest
}

func newIslandTransactionFixtureForTest(t *testing.T) *islandTransactionFixtureForTest {
	t.Helper()
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatal(err)
	}
	f := &islandTransactionFixtureForTest{t: t, full: full, maintenance: maintenance}
	f.root = maintenanceExactRootProbeForTest(t, full)
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var symbols []tobj.Symbol
	for _, closing := range []bool{false, true} {
		name, slots := "island.backing.test.open", 9
		if closing {
			name, slots = "island.backing.test.close", 8
		}
		symbols = append(symbols, tobj.Symbol{Name: name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(e.Buf)), HasSignature: true, ParamSlots: slots, ReturnSlots: 1})
		emitIslandBackingV1(islandBackingEmitterV1{e: e, closing: closing, loadRoot: func() {
			emitMaintenanceLoadExactRootForTest(e, &relocs, f.root)
		}})
	}
	f.backing = &tobj.Object{Target: "linux-x64", Module: "island.backing.test",
		Code: e.Buf, Symbols: symbols, Relocs: relocs}
	return f
}

func (f *islandTransactionFixtureForTest) run(body func(*x64.Emitter, *[]tobj.Reloc, *[]int)) {
	f.t.Helper()
	main := typedOwnerIslandMaintenanceNativeMainForTest(f.t, body)
	path := linkMemoryRuntimeObjectsForTest(f.t, "island-transaction",
		main, f.full, f.maintenance, f.backing)
	runLifecycleConcurrentRoundForTest(f.t, path, 0)
}

func (f *islandTransactionFixtureForTest) attach(e *x64.Emitter,
	relocs *[]tobj.Reloc, done *[]int) {
	emitWorkerAttachForTest(e, relocs, 123, 0x1234, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 10, done)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx: worker TLS
}

func (f *islandTransactionFixtureForTest) detach(e *x64.Emitter,
	relocs *[]tobj.Reloc, done *[]int) {
	e.Emit(0x48, 0x89, 0xdf)
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 11, done)
}

func (f *islandTransactionFixtureForTest) openDomain(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int, ordinal uint32, capacity uint64, debug bool,
) {
	emitIslandDomainRowForTest(e, ordinal, capacity)
	if debug {
		e.MovRaxImm64(uint64(1)<<32 | 4096)
		e.MovMem64RdiDispRax(88)
	}
	emitIslandDomainOpenForTest(e, relocs, ordinal, 1, capacity)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 20, done)
	e.Emit(0x49, 0x89, 0xd5, 0x49, 0x89, 0xce) // r13=domain, r14=authority
}

func emitIslandBackingOpenForTest(e *x64.Emitter, relocs *[]tobj.Reloc,
	ordinal uint32, capacity uint64, debug bool) {
	e.SubRspImm32(32)
	header, flags := uint64(32), uint64(0)
	if debug {
		header, flags = 4096, 1
	}
	emitDomainStoreRspQwordForTest(e, 0, header)
	emitDomainStoreRspQwordForTest(e, 8, flags)
	e.Emit(0x48, 0x8d, 0x44, 0x24, 0x20) // output in enclosing test frame
	e.MovMem64RspDispRax(16)
	e.Emit(0x4c, 0x89, 0xef, 0x4c, 0x89, 0xf6)
	e.MovEdxImm32(ordinal + 1)
	e.MovEcxImm32(1)
	e.MovR8dImm32(1<<16 | ordinal)
	e.MovRaxImm64(capacity)
	e.MovR9Rax()
	emitRuntimeCallForTest(e, relocs, "island.backing.test.open")
	e.AddRspImm32(32)
}

func (f *islandTransactionFixtureForTest) publishAndAdmitClose(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int, ordinal uint32,
) {
	emitIslandDomainRowAddressForTest(e, ordinal)
	for _, field := range []struct{ out, row int32 }{{0, 48}, {8, 56}, {16, 64}, {24, 112}} {
		e.MovRaxFromRspDisp(field.out)
		e.MovMem64RdiDispRax(field.row)
	}
	e.MovEaxImm32(2)
	e.MovMem32RdiDispEax(0) // caller publishes ACTIVE after complete out32 copy
	e.MovEaxImm32(4)
	e.MovMem32RdiDispEax(0) // caller holds exclusive admission for this test
	e.MovRaxImm64(uint64(1) << 63)
	e.MovMem64RdiDispRax(80)
	emitIslandDomainCloseForTest(e, relocs, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty, 22, done)
}

func emitIslandBackingCloseForTest(e *x64.Emitter, relocs *[]tobj.Reloc,
	ordinal uint32, debug bool) {
	e.SubRspImm32(16)
	emitIslandDomainRowAddressForTest(e, ordinal)
	e.MovRaxFromRdiDisp(64)
	e.MovMem64RspDispRax(0)
	flags := uint64(0)
	if debug {
		flags = 1
	}
	emitDomainStoreRspQwordForTest(e, 8, flags)
	emitIslandDomainRowAddressForTest(e, ordinal)
	e.MovRaxFromRdiDisp(48)
	e.MovR9Rax()
	e.Emit(0x4c, 0x89, 0xef, 0x4c, 0x89, 0xf6)
	e.MovEdxImm32(ordinal + 1)
	e.MovEcxImm32(1)
	e.MovR8dImm32(1<<16 | ordinal)
	emitRuntimeCallForTest(e, relocs, "island.backing.test.close")
	e.AddRspImm32(16)
}

func (f *islandTransactionFixtureForTest) checkRoot(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int, offset int32, want uint64,
) {
	emitMaintenanceLoadExactRootForTest(e, relocs, f.root)
	e.MovRaxFromRdiDisp(offset)
	emitDomainMovRdxImm64(e, want)
	e.Emit(0x48, 0x39, 0xd0)
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 24, done)
	patchRuntimeJumpForTest(e, okAt)
}

func (f *islandTransactionFixtureForTest) finishOwner(e *x64.Emitter, done *[]int,
	ordinal uint32, debug bool) {
	emitIslandDomainRowAddressForTest(e, ordinal)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(40)
	e.MovMem64RdiDispRax(32)
	if debug {
		e.MovEaxImm32(3)
		e.MovMem32RdiDispEax(92)
		e.MovEaxImm32(5)
		e.MovMem32RdiDispEax(0)
	} else {
		for offset := int32(24); offset < 128; offset += 8 {
			e.MovMem64RdiDispRax(offset)
		}
		e.MovMem32RdiDispEax(0)
	}
	emitIslandDomainPairForTest(e, ordinal, true, done)
}
