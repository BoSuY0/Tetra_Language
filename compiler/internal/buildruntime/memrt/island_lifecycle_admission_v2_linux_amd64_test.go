//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64IslandLifecycleRejectsCallerBeforeClaim(t *testing.T) {
	for _, test := range []struct {
		name                        string
		domain, authority, capacity uint64
	}{
		{"zero-domain", 0, runtimeabi.MemoryProcessRootDomainHandleV2, 64},
		{"zero-authority", runtimeabi.MemoryProcessRootDomainHandleV2, 0, 64},
		{"forged-domain", 2<<32 | 1, runtimeabi.MemoryProcessRootDomainHandleV2, 64},
		{"forged-authority", runtimeabi.MemoryProcessRootDomainHandleV2, 2<<32 | 1, 64},
		{"capacity", runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryIslandCapacityMaxBytesV2 + 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				islandOperationFatalChildForTest(e, relocs, done, func() {
					e.MovRaxImm64(test.domain)
					e.MovRdiRax()
					e.MovRaxImm64(test.authority)
					e.MovRsiRax()
					emitDomainMovRdxImm64(e, test.capacity)
					emitRuntimeCallForTest(e, relocs, islandLifecycleNewNameForTest(false))
				})
				islandLifecycleHeaderForTest(e, done, 0, 0, 0, 0, 0, 0, 0)
				f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 0)
				islandLifecycleNewForTest(e, relocs, 64, false)
				islandOperationEqualForTest(e, done, 1<<16, 41)
				islandLifecycleDropForTest(e, relocs, 1<<16)
				f.detach(e, relocs, done)
			})
		})
	}
}

func TestLinuxX64IslandLifecyclePinsExactChildCaller(t *testing.T) {
	f := newIslandLifecycleFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.attach(e, relocs, done)
		islandLifecycleNewForTest(e, relocs, 64, false)
		call := func() {
			emitIslandDomainRowAddressForTest(e, 0)
			e.MovRaxFromRdiDisp(40)
			e.MovRsiRax()
			e.MovRaxFromRdiDisp(32)
			e.MovRdiRax()
			e.MovEdxImm32(1)
			emitRuntimeCallForTest(e, relocs, islandLifecycleNewNameForTest(false))
		}
		call()
		islandOperationEqualForTest(e, done, 1<<16|1, 42)
		islandOperationFatalChildForTest(e, relocs, done, func() {
			emitDirectInstallSyscallArgErrnoFilterForTest(e, linuxSysMmap, 1, 4096, 12, 80)
			call()
		})
		islandLifecycleHeaderForTest(e, done, 3, 3, 1, 0, 2, 0, 3)
		emitMaintenanceLoadExactRootForTest(e, relocs, f.root)
		e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryDomainHeaderBytes + linuxX64MemoryDomainOperationPinsOffset)
		islandOperationEqualForTest(e, done, 0, 43)
		islandLifecycleDropForTest(e, relocs, 1<<16|1)
		islandLifecycleDropForTest(e, relocs, 1<<16)
		islandLifecycleHeaderForTest(e, done, 3, 1, 3, 0, 0, 0, 3)
		f.detach(e, relocs, done)
	})
}

func TestLinuxX64IslandLifecycleRejectsHeaderBeforeClaim(t *testing.T) {
	for _, test := range []struct {
		offset int32
		value  uint64
	}{
		{0, 0}, {8, 0}, {16, 1}, {20, 1}, {24, 1}, {28, 1}, {32, 1}, {36, 1},
		{40, 1}, {44, 2}, {48, ^uint64(0)}, {56, 2}, {64, 16}, {72, 1}, {104, 1}, {4088, 1},
	} {
		t.Run(fmt.Sprint(test.offset), func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				e.Emit(0x4c, 0x89, 0xe7)
				e.MovRaxFromRdiDisp(test.offset)
				e.MovMem64RspDispRax(72)
				e.MovRaxImm64(test.value)
				e.MovMem64RdiDispRax(test.offset)
				islandOperationFatalChildForTest(e, relocs, done, func() {
					islandLifecycleNewForTest(e, relocs, 64, false)
				})
				e.Emit(0x4c, 0x89, 0xe7)
				e.MovRaxFromRdiDisp(test.offset)
				islandOperationEqualForTest(e, done, test.value, 44)
				e.MovRaxFromRspDisp(72)
				e.MovMem64RdiDispRax(test.offset)
				islandLifecycleHeaderForTest(e, done, 0, 0, 0, 0, 0, 0, 0)
				islandLifecycleNewForTest(e, relocs, 64, false)
				islandOperationEqualForTest(e, done, 1<<16, 45)
				islandLifecycleDropForTest(e, relocs, 1<<16)
				f.detach(e, relocs, done)
			})
		})
	}
}

func TestLinuxX64IslandLifecycleNeverStealsFreeRowPin(t *testing.T) {
	for _, pin := range []uint64{1, 65535, 65536, 1 << 63} {
		t.Run(fmt.Sprint(pin), func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				islandLifecycleNewForTest(e, relocs, 1, false)
				islandLifecycleDropForTest(e, relocs, 1<<16)
				emitIslandDomainRowAddressForTest(e, 0)
				e.MovRaxImm64(pin)
				e.MovMem64RdiDispRax(80)
				islandOperationFatalChildForTest(e, relocs, done, func() {
					islandLifecycleNewForTest(e, relocs, 1, false)
				})
				islandLifecycleHeaderForTest(e, done, 1, 1, 1, 0, 0, 0, 1)
				islandOperationRowCheckForTest(e, done, 0, 80, pin)
				islandOperationRowCheckForTest(e, done, 0, 8, 2)
				islandOperationRowCheckForTest(e, done, 0, 16, 2)
				emitIslandDomainRowAddressForTest(e, 0)
				e.XorEaxEax()
				e.MovMem64RdiDispRax(80)
				islandLifecycleNewForTest(e, relocs, 1, false)
				islandOperationEqualForTest(e, done, 2<<16, 46)
				islandLifecycleDropForTest(e, relocs, 2<<16)
				f.detach(e, relocs, done)
			})
		})
	}
}

func TestLinuxX64IslandLifecycleNoWorkerRollback(t *testing.T) {
	f := newIslandLifecycleFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		islandOperationFatalChildForTest(e, relocs, done, func() {
			islandLifecycleNewForTest(e, relocs, 1, false)
		})
		islandLifecycleHeaderForTest(e, done, 1, 1, 1, 0, 0, 0, 1)
		f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 0)
		f.attach(e, relocs, done)
		islandLifecycleNewForTest(e, relocs, 1, false)
		islandOperationEqualForTest(e, done, 2<<16, 47)
		islandLifecycleDropForTest(e, relocs, 2<<16)
		f.detach(e, relocs, done)
	})
}
