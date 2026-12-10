//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

// The full provider, typed directory, domain, authority and backing mapping
// are native. Only owner creation/publication and private-root relocation are
// fixture code. These tests do not select or authorize a source consumer.
func TestLinuxX64IslandOperationReset(t *testing.T) {
	for _, debug := range []bool{false, true} {
		for _, used := range []uint64{0, 1, 7, 8, 9, 31, 32, 33, 4097, 3*4096 + 17} {
			t.Run(fmt.Sprintf("debug-%t-used-%d", debug, used), func(t *testing.T) {
				f := newIslandOperationFixtureForTest(t)
				f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					f.open(e, relocs, done, 65535, used+17, debug)
					islandOperationCallForTest(e, relocs, false, 1<<16|65535, used, 1)
					// Fill exactly the allocated bytes and a one-byte sentinel
					// immediately beyond the high-water mark.
					e.MovRdiRax()
					e.MovEcxImm32(uint32(used))
					e.MovEaxImm32(0x5a)
					e.Emit(0xf3, 0xaa, 0xc6, 0x07, 0x6b)
					if used >= 8192 {
						islandOperationPageResidencyForTest(e, done, 65535, 1)
					}
					islandOperationCallForTest(e, relocs, true, 1<<16|65535, 0, 0)
					islandOperationEqualForTest(e, done, 2<<16|65535, 61)
					if used >= 8192 {
						islandOperationPageResidencyForTest(e, done, 65535, 0)
					}
					for _, field := range []struct {
						offset int32
						want   uint64
					}{
						{8, 1}, {16, 2}, {24, used + 17}, {72, 0}, {80, 0}, {120, 1},
					} {
						islandOperationRowCheckForTest(e, done, 65535, field.offset, field.want)
					}
					emitIslandDomainRowAddressForTest(e, 65535)
					e.MovRaxFromRdiDisp(48)
					e.MovRdiRax()
					e.MovRaxFromRdiDisp(8)
					islandOperationEqualForTest(e, done, 2<<16|65535, 62)
					header := int32(32)
					if debug {
						header = 4096
					}
					e.AddRdiImm32(header)
					if used != 0 {
						e.MovEcxImm32(uint32(used))
						loop := len(e.Buf)
						e.Emit(0x80, 0x3f, 0)
						ok := e.JzRel32()
						emitLifecycleFailureForTest(e, 63, done)
						patchRuntimeJumpForTest(e, ok)
						e.AddRdiImm32(1)
						e.DecEcx()
						patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
					}
					e.Emit(0x80, 0x3f, 0x6b)
					ok := e.JzRel32()
					emitLifecycleFailureForTest(e, 64, done)
					patchRuntimeJumpForTest(e, ok)
					// A second reset accepts only the successor and preserves
					// lifecycle generation, mapping and all logical charges.
					islandOperationCallForTest(e, relocs, true, 2<<16|65535, 0, 0)
					islandOperationEqualForTest(e, done, 3<<16|65535, 65)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 1)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveLogicalBytesOffset, used+17+uint64(header))
					f.close(e, relocs, done, 65535, debug)
				})
			})
		}
	}
}

func islandOperationPageResidencyForTest(e *x64.Emitter, done *[]int, ordinal uint32, want byte) {
	emitIslandDomainRowAddressForTest(e, ordinal)
	e.MovRaxFromRdiDisp(48)
	e.MovRdiRax()
	e.AddRdiImm32(4096)
	e.MovEsiImm32(4096)
	// Use an aligned temporary byte below the caller's saved records.
	e.SubRspImm32(16)
	e.Emit(0x48, 0x89, 0xe2) // mov rdx, rsp
	e.MovEaxImm32(27)        // mincore
	e.Syscall()
	e.TestRaxRax()
	ok := e.JzRel32()
	e.AddRspImm32(16)
	emitLifecycleFailureForTest(e, 97, done)
	patchRuntimeJumpForTest(e, ok)
	e.Emit(0x0f, 0xb6, 0x04, 0x24) // movzx eax, byte [rsp]
	e.AddRspImm32(16)
	e.Emit(0x83, 0xe0, 1) // and eax, 1
	e.CmpEaxImm32(int32(want))
	resident := e.JzRel32()
	emitLifecycleFailureForTest(e, 98, done)
	patchRuntimeJumpForTest(e, resident)
}

func TestLinuxX64IslandOperationMake(t *testing.T) {
	for _, debug := range []bool{false, true} {
		for _, capacity := range []uint64{0, 1, 17, 4097, runtimeabi.MemoryIslandCapacityMaxBytesV2} {
			t.Run(fmt.Sprintf("debug-%t-cap-%d", debug, capacity), func(t *testing.T) {
				f := newIslandOperationFixtureForTest(t)
				f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					f.open(e, relocs, done, 0, capacity, debug)
					allocated := capacity
					if debug && capacity == runtimeabi.MemoryIslandCapacityMaxBytesV2 {
						allocated = 17 // do not materialize 2 GiB during debug-drop scrub
					}
					islandOperationCallForTest(e, relocs, false, 1<<16, allocated, 16)
					e.Emit(0x48, 0xa9, 15, 0, 0, 0)
					aligned := e.JzRel32()
					emitLifecycleFailureForTest(e, 66, done)
					patchRuntimeJumpForTest(e, aligned)
					islandOperationRowCheckForTest(e, done, 0, 72, allocated)
					islandOperationRowCheckForTest(e, done, 0, 80, 0)
					// Empty make at the capacity boundary is valid at alignment 1.
					islandOperationCallForTest(e, relocs, false, 1<<16, 0, 1)
					islandOperationRowCheckForTest(e, done, 0, 72, allocated)
					if capacity == 0 {
						islandOperationCallForTest(e, relocs, true, 1<<16, 0, 0)
						islandOperationEqualForTest(e, done, 2<<16, 65)
					}
					f.close(e, relocs, done, 0, debug)
				})
			})
		}
	}
}

func TestLinuxX64IslandOperationMakeAlignment(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprint(debug), func(t *testing.T) {
			f := newIslandOperationFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.open(e, relocs, done, 0, 64, debug)
				islandOperationCallForTest(e, relocs, false, 1<<16, 1, 1)
				e.MovMem64RspDispRax(72)
				for _, test := range []struct{ size, alignment, start, end uint64 }{
					{3, 8, 8, 11}, {1, 4, 12, 13}, {1, 16, 16, 17}, {1, 2, 18, 19},
				} {
					islandOperationCallForTest(e, relocs, false, 1<<16, test.size, test.alignment)
					e.Emit(0x48, 0x2b, 0x44, 0x24, 72) // sub rax, [rsp+72]
					islandOperationEqualForTest(e, done, test.start, 90)
					islandOperationRowCheckForTest(e, done, 0, 72, test.end)
				}
				f.close(e, relocs, done, 0, debug)
			})
		})
	}
}

type islandOperationFixtureForTest struct {
	*islandTransactionFixtureForTest
	operations *tobj.Object
}

func newIslandOperationFixtureForTest(t *testing.T) *islandOperationFixtureForTest {
	t.Helper()
	f := &islandOperationFixtureForTest{
		islandTransactionFixtureForTest: newIslandTransactionFixtureForTest(t),
	}
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var symbols []tobj.Symbol
	for _, reset := range []bool{false, true} {
		name, slots := "island.operation.test.make", 3
		if reset {
			name, slots = "island.operation.test.reset", 1
		}
		symbols = append(symbols, tobj.Symbol{Name: name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(e.Buf)), HasSignature: true, ParamSlots: slots, ReturnSlots: 1})
		emitIslandOperationV2(islandOperationEmitterV2{e: e, reset: reset, loadRoot: func() {
			emitMaintenanceLoadExactRootForTest(e, &relocs, f.root)
		}})
	}
	f.operations = &tobj.Object{Target: "linux-x64", Module: "island.operation.test",
		Code: e.Buf, Symbols: symbols, Relocs: relocs}
	return f
}

func (f *islandOperationFixtureForTest) run(body func(*x64.Emitter, *[]tobj.Reloc, *[]int)) string {
	f.t.Helper()
	main := typedOwnerIslandMaintenanceNativeMainForTest(f.t, body)
	path := linkMemoryRuntimeObjectsForTest(f.t, "island-operation",
		main, f.full, f.maintenance, f.backing, f.operations)
	return runLifecycleConcurrentRoundForTest(f.t, path, 0)
}

func (f *islandOperationFixtureForTest) open(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int,
	ordinal uint32, capacity uint64, debug bool) {
	f.attach(e, relocs, done)
	f.openDomain(e, relocs, done, ordinal, capacity, debug)
	emitIslandBackingOpenForTest(e, relocs, ordinal, capacity, debug)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 60, done)
	emitIslandDomainRowAddressForTest(e, ordinal)
	for _, field := range []struct{ out, row int32 }{{0, 48}, {8, 56}, {16, 64}, {24, 112}} {
		e.MovRaxFromRspDisp(field.out)
		e.MovMem64RdiDispRax(field.row)
	}
	e.MovEaxImm32(2)
	e.MovMem32RdiDispEax(0)
}

func (f *islandOperationFixtureForTest) close(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int,
	ordinal uint32, debug bool) {
	emitIslandDomainRowAddressForTest(e, ordinal)
	e.MovRaxImm64(uint64(1) << 63)
	e.MovMem64RdiDispRax(80)
	e.MovEaxImm32(4)
	e.MovMem32RdiDispEax(0)
	emitIslandDomainCloseForTest(e, relocs, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty, 67, done)
	e.SubRspImm32(16)
	emitIslandDomainRowAddressForTest(e, ordinal)
	e.MovRaxFromRdiDisp(64)
	e.MovMem64RspDispRax(0)
	e.MovEaxFromRdiDisp(92)
	e.MovMem64RspDispRax(8)
	e.MovRaxFromRdiDisp(48)
	e.MovR9Rax()
	e.MovRaxFromRdiDisp(16)
	e.ShlRaxImm8(16)
	e.MovEdxImm32(ordinal)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovR8Rax()
	e.MovRaxFromRdiDisp(8)
	e.MovRcxRax()
	e.MovRaxFromRdiDisp(40)
	e.MovRsiRax()
	e.MovRaxFromRdiDisp(32)
	e.MovRdiRax()
	e.MovEdxImm32(ordinal + 1)
	emitRuntimeCallForTest(e, relocs, "island.backing.test.close")
	e.AddRspImm32(16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 68, done)
	f.finishOwner(e, done, ordinal, debug)
	f.detach(e, relocs, done)
}

func islandOperationCallForTest(e *x64.Emitter, relocs *[]tobj.Reloc,
	reset bool, token, size, alignment uint64) {
	e.MovRaxImm64(token)
	e.MovRdiRax()
	e.MovRaxImm64(size)
	e.MovRsiRax()
	emitDomainMovRdxImm64(e, alignment)
	name := "island.operation.test.make"
	if reset {
		name = "island.operation.test.reset"
	}
	emitRuntimeCallForTest(e, relocs, name)
}

func islandOperationEqualForTest(e *x64.Emitter, done *[]int, want uint64, code uint32) {
	emitDomainMovRdxImm64(e, want)
	e.Emit(0x48, 0x39, 0xd0)
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, code, done)
	patchRuntimeJumpForTest(e, ok)
}

func islandOperationRowCheckForTest(e *x64.Emitter, done *[]int,
	ordinal uint32, offset int32, want uint64) {
	emitIslandDomainRowAddressForTest(e, ordinal)
	e.MovRaxFromRdiDisp(offset)
	islandOperationEqualForTest(e, done, want, 69)
}
