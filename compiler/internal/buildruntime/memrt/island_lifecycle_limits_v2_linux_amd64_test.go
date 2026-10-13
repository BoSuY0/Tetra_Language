//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64IslandLifecycleRetiresExhaustedIdentity(t *testing.T) {
	for _, test := range []struct {
		name              string
		generation, epoch uint64
	}{
		{"generation", ^uint64(0), 2}, {"epoch", 2, 1<<48 - 1},
		{"both", ^uint64(0), 1<<48 - 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				islandLifecycleNewForTest(e, relocs, 1, false)
				islandLifecycleDropForTest(e, relocs, 1<<16)
				// Seed the last legal FREE incarnation, then let native claim,
				// domain issue and terminal publication exercise the boundary.
				emitIslandDomainRowAddressForTest(e, 0)
				e.MovRaxImm64(test.generation)
				e.MovMem64RdiDispRax(8)
				e.MovRaxImm64(test.epoch)
				e.MovMem64RdiDispRax(16)
				islandLifecycleNewForTest(e, relocs, 1, false)
				islandOperationEqualForTest(e, done, test.epoch<<16, 51)
				islandLifecycleDropForTest(e, relocs, test.epoch<<16)
				islandLifecycleHeaderForTest(e, done, 1, 0, 0, 1, 0, 0, 2)
				islandOperationRowCheckForTest(e, done, 0, 0, 6)
				islandOperationRowCheckForTest(e, done, 0, 8, test.generation)
				islandOperationRowCheckForTest(e, done, 0, 16, test.epoch)
				islandOperationRowCheckForTest(e, done, 0, 80, 1<<63)
				islandLifecycleNewForTest(e, relocs, 1, false)
				islandOperationEqualForTest(e, done, 1<<16|1, 52)
				islandLifecycleDropForTest(e, relocs, 1<<16|1)
				islandLifecycleHeaderForTest(e, done, 2, 2, 1, 1, 0, 0, 3)
				f.detach(e, relocs, done)
			})
		})
	}
}

func TestLinuxX64IslandLifecycleFullRetainedMappingGovernor(t *testing.T) {
	f := newIslandLifecycleFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.attach(e, relocs, done)
		e.MovRaxImm64(4096)
		e.MovR13Rax()
		loop := len(e.Buf)
		islandLifecycleNewForTest(e, relocs, 0, true)
		e.MovRdiRax()
		emitRuntimeCallForTest(e, relocs, "island.lifecycle.test.drop")
		e.Emit(0x49, 0xff, 0xcd) // dec r13
		patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
		islandLifecycleHeaderForTest(e, done, 4096, 0, 0, 0, 0, 4096, 4096)
		for attempt := uint64(0); attempt < 2; attempt++ {
			islandOperationFatalChildForTest(e, relocs, done, func() {
				islandLifecycleNewForTest(e, relocs, 0, true)
			})
			islandLifecycleHeaderForTest(e, done, 4097, 4097, 1, 0, 0, 4096, 4097+attempt)
			islandOperationRowCheckForTest(e, done, 4096, 8, 2+attempt)
			islandOperationRowCheckForTest(e, done, 4096, 16, 2+attempt)
		}
		emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 53, done)
		for _, field := range []struct {
			offset int32
			want   uint64
		}{
			{linuxX64MemoryRootIslandDebugReservedMappingCountOffset, 4096},
			{linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 4096},
			{linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset, 4096 * 4096},
			{linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset, 4096 * 4096},
			{linuxX64MemoryRootLiveCountOffset, 0}, {linuxX64MemoryRootNonprocessCountOffset, 0},
		} {
			f.checkRoot(e, relocs, done, field.offset, field.want)
		}
		f.detach(e, relocs, done)
	})
}

func TestLinuxX64IslandLifecycleOwnerCapacityBoundary(t *testing.T) {
	for _, issued := range []uint32{65535, 65536} {
		t.Run(fmt.Sprint(issued), func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				// Build a complete valid retired prefix, not just forged header
				// counts. The last untouched row remains all-zero virgin storage.
				e.Emit(0x4c, 0x89, 0xe7)
				e.MovMem32RdiDispImm32(20, int32(issued))
				e.MovMem32RdiDispImm32(32, int32(issued))
				e.MovRaxImm64(uint64(issued))
				e.MovMem64RdiDispRax(48)
				e.AddRdiImm32(4096)
				e.XorEcxEcx()
				loop := len(e.Buf)
				e.MovMem32RdiDispImm32(0, 6)
				e.MovEaxEcx()
				e.MovMem32RdiDispEax(4)
				e.MovRaxImm64(^uint64(0))
				e.MovMem64RdiDispRax(8)
				e.MovRaxImm64(1)
				e.MovMem64RdiDispRax(16)
				e.MovRaxImm64(1 << 63)
				e.MovMem64RdiDispRax(80)
				e.AddRdiImm32(128)
				e.Emit(0xff, 0xc1) // inc ecx
				e.Emit(0x81, 0xf9)
				emitDomainUint32(e, issued)
				patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
				if issued == 65536 {
					islandOperationFatalChildForTest(e, relocs, done, func() {
						islandLifecycleNewForTest(e, relocs, 0, false)
					})
					islandLifecycleHeaderForTest(e, done, 65536, 0, 0, 65536, 0, 0, 65536)
				} else {
					islandLifecycleNewForTest(e, relocs, 0, false)
					islandOperationEqualForTest(e, done, 1<<16|65535, 54)
					islandLifecycleDropForTest(e, relocs, 1<<16|65535)
					islandLifecycleHeaderForTest(e, done, 65536, 65536, 1, 65535, 0, 0, 65536)
					islandLifecycleNewForTest(e, relocs, 0, false)
					islandOperationEqualForTest(e, done, 2<<16|65535, 55)
					islandLifecycleDropForTest(e, relocs, 2<<16|65535)
				}
				f.detach(e, relocs, done)
			})
		})
	}
}
