//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// These tests execute the private mapping primitives in real native binaries.
// The test-only wrappers provide stack locals, not owner/accounting authority.
// No Island source gate or private-root linker permission is relaxed here.
func TestLinuxX64IslandBackingGeometry(t *testing.T) {
	for _, debug := range []bool{false, true} {
		for _, capacity := range []uint64{0, 1, 4064, 4065, 4095, 4096, 65537,
			runtimeabi.MemoryIslandCapacityMaxBytesV2} {
			t.Run(fmt.Sprintf("debug-%t-cap-%d", debug, capacity), func(t *testing.T) {
				f := newIslandMappingFixtureForTest(capacity, debug)
				f.call("geometry", 0)
				f.geometry(capacity, debug)
				f.run(t)
			})
		}
	}
}

func TestLinuxX64IslandBackingRejectsGeometry(t *testing.T) {
	for _, test := range []struct {
		name   string
		offset int32
		value  uint64
	}{
		{"capacity-overflow", 0, runtimeabi.MemoryIslandCapacityMaxBytesV2 + 1},
		{"capacity-high-bit", 0, 1 << 63},
		{"capacity-wrap", 0, ^uint64(0)},
		{"header-zero", 8, 0},
		{"header-debug-mismatch", 8, 4096},
		{"header-high-word", 8, 1<<32 | 32},
		{"flags-debug-mismatch", 16, 1},
		{"flags-retained", 16, 2},
		{"flags-high-word", 16, 1 << 32},
		{"flags-all", 16, ^uint64(0)},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandMappingFixtureForTest(64, false)
			f.store(test.offset, test.value)
			// Deny mmap as well: invalid geometry must return before any mapping.
			emitDirectInstallSyscallArgErrnoFilterForTest(f.e, linuxSysMmap, -1, 0, 5, 80)
			f.call("map", uint64(runtimeabi.MemoryRuntimeV2StatusInvalidArgument))
			f.check(40, 0)
			f.run(t)
		})
	}
}

func TestLinuxX64IslandBackingMapsAndCloses(t *testing.T) {
	for _, debug := range []bool{false, true} {
		for _, capacity := range []uint64{0, 1, 4064, 4065, 4096, 8193,
			runtimeabi.MemoryIslandCapacityMaxBytesV2} {
			t.Run(fmt.Sprintf("debug-%t-cap-%d", debug, capacity), func(t *testing.T) {
				f := newIslandMappingFixtureForTest(capacity, debug)
				f.call("map", 0)
				f.geometry(capacity, debug)
				f.call("validate", 0)
				f.load(40)
				f.e.TestRaxRax()
				f.require(f.e.JnzRel32(), 11)
				f.e.Emit(0x48, 0xa9, 0xff, 0x0f, 0x00, 0x00)
				f.require(f.e.JzRel32(), 12)
				// The full last page, including the rounded tail, is writable.
				f.e.MovRdiRax()
				f.load(56)
				f.e.Emit(0x48, 0x01, 0xc7, 0x48, 0xff, 0xcf) // add rdi, rax; dec rdi
				f.e.Emit(0x80, 0x3f, 0x00)                   // cmp byte [rdi], 0
				f.require(f.e.JzRel32(), 13)
				// A zero-capacity debug mapping consists entirely of its header.
				// Preserve the mandatory zero tail in that case.
				if !debug || capacity != 0 {
					f.e.Emit(0xc6, 0x07, 0x5a) // mov byte [rdi], 0x5a
				}
				f.call("close", 0)
				f.geometry(capacity, debug) // identity locals survive close
				if debug {
					f.expectInaccessible(0)
					f.expectInaccessible(f.mapped(capacity, debug) - 1)
					if capacity != 0 {
						f.expectInaccessible(4096)
					}
					f.unmap()
				} else {
					f.expectUnmapped(f.mapped(capacity, debug) - 4096)
				}
				f.run(t)
			})
		}
	}
}

func TestLinuxX64IslandBackingScrubsExactHighWater(t *testing.T) {
	for _, debug := range []bool{false, true} {
		for _, used := range []uint64{0, 1, 2, 7, 8, 9, 15, 16, 17, 31, 32, 33, 4095, 4096, 4097, 5000} {
			t.Run(fmt.Sprintf("debug-%t-used-%d", debug, used), func(t *testing.T) {
				f := newIslandMappingFixtureForTest(5000, debug)
				f.call("map", 0)
				f.store(64, used)
				f.payloadToRdi()
				f.load(56)
				f.e.AddRaxImm32(-int32(f.header(debug)))
				f.e.MovRcxRax()
				f.e.MovEaxImm32(0x5a)
				f.e.Emit(0xfc, 0xf3, 0xaa) // cld; rep stosb
				// The frozen primitive clears DF even if its caller left it set.
				f.e.Emit(0xfd) // std
				f.call("scrub", 0)
				f.e.Emit(0x9c, 0x58) // pushfq; pop rax
				f.e.Emit(0x48, 0xa9, 0x00, 0x04, 0x00, 0x00)
				f.require(f.e.JzRel32(), 14)
				f.payloadToRdi()
				f.scan(used, 0, 15)
				f.scan(f.mapped(5000, debug)-f.header(debug)-used, 0x5a, 16)
				f.call("validate", 0) // neither header nor its zero tail changed
				f.unmap()
				f.run(t)
			})
		}
	}
}

func TestLinuxX64IslandBackingRejectsCorruptCanary(t *testing.T) {
	for _, debug := range []bool{false, true} {
		offsets := []int32{0, 7, 8, 15, 16, 23, 24, 27, 28, 31}
		if debug {
			offsets = append(offsets, 32, 2048, 4088, 4095)
		}
		for _, offset := range offsets {
			t.Run(fmt.Sprintf("debug-%t-offset-%d", debug, offset), func(t *testing.T) {
				f := newIslandMappingFixtureForTest(64, debug)
				f.call("map", 0)
				f.load(40)
				f.e.MovRdiRax()
				f.e.AddRdiImm32(offset)
				f.e.Emit(0x80, 0x37, 0x01) // xor byte [rdi], 1
				f.call("close", uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
				// Restore the canary and retry the exact same close.
				f.load(40)
				f.e.MovRdiRax()
				f.e.AddRdiImm32(offset)
				f.e.Emit(0x80, 0x37, 0x01)
				f.call("close", 0)
				if debug {
					f.unmap()
				}
				f.run(t)
			})
		}
	}
}

func TestLinuxX64IslandBackingRejectsExtentBeforeHeaderRead(t *testing.T) {
	for _, test := range []struct {
		name   string
		offset int32
		value  uint64
	}{
		{"null", 40, 0}, {"unaligned", 40, 1},
		{"extent-wrap", 40, ^uint64(4095)},
		{"used-over-capacity", 64, 65}, {"used-negative", 64, ^uint64(0)},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandMappingFixtureForTest(64, true)
			// A deliberately unmapped base proves the bounds check precedes
			// the first in-band read, including when only used is invalid.
			f.store(40, 4096)
			f.store(test.offset, test.value)
			f.call("close", uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
			f.run(t)
		})
	}
}

func TestLinuxX64IslandBackingMmapFailure(t *testing.T) {
	f := newIslandMappingFixtureForTest(0, true)
	emitDirectInstallSyscallArgErrnoFilterForTest(f.e, linuxSysMmap, -1, 0, 12, 80)
	f.call("map", uint64(12)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusOSError))
	f.check(40, 0)
	f.run(t)
}

func TestLinuxX64IslandBackingStopsAtFirstSyscallFailure(t *testing.T) {
	for _, test := range []struct {
		name    string
		debug   bool
		failing uint32
		forbid  uint32
	}{
		{"normal-unmap", false, linuxSysMunmap, linuxSysMadvise},
		{"debug-madvise", true, linuxSysMadvise, linuxSysMprotect},
		{"debug-mprotect", true, linuxSysMprotect, linuxSysMunmap},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandMappingFixtureForTest(8193, test.debug)
			f.call("map", 0)
			f.store(64, 9)
			f.payloadToRdi()
			f.e.Emit(0xc6, 0x07, 0x5a)
			// The forbidden next syscall kills this test if close continues
			// after its first OS error. The filter is local to this binary.
			filter := []uint64{
				0x20,
				uint64(test.failing)<<32 | 1<<24 | 0x15,
				uint64(0x00050000|5)<<32 | 0x06,
				uint64(test.forbid)<<32 | 1<<24 | 0x15,
				uint64(0x00030000)<<32 | 0x06,
				uint64(0x7fff0000)<<32 | 0x06,
			}
			emitDirectInstallSeccompFilterForTest(f.e, filter, 80)
			for attempt := 0; attempt < 2; attempt++ {
				f.call("close", uint64(5)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusOSError))
				f.call("validate", 0) // CLOSING mapping is still readable
				f.geometry(8193, test.debug)
				f.check(24, 0x123456789abcffff)
				f.check(32, 0xfedcba9876543210)
				f.check(64, 9)
				f.payloadToRdi()
				want := byte(0x5a)
				if test.debug {
					want = 0
				}
				f.e.Emit(0x80, 0x3f, want)
				f.require(f.e.JzRel32(), 17)
			}
			f.run(t) // process exit releases mappings and the syscall filter
		})
	}
}

func TestLinuxX64IslandBackingZeroDebugSkipsMadvise(t *testing.T) {
	f := newIslandMappingFixtureForTest(0, true)
	f.call("map", 0)
	emitDirectInstallSyscallArgErrnoFilterForTest(f.e, linuxSysMadvise, -1, 0, 5, 80)
	f.call("close", 0)
	f.expectInaccessible(0)
	f.expectInaccessible(4095)
	f.unmap()
	f.run(t)
}

func TestLinuxX64IslandBackingRetriesAfterTransientMadviseFailure(t *testing.T) {
	f := newIslandMappingFixtureForTest(4097, true)
	f.call("map", 0)
	f.store(64, 9)
	f.payloadToRdi()
	f.e.Emit(0xc6, 0x07, 0x5a)
	// Linux rejects MADV_DONTNEED on a locked page. Unlocking it removes the
	// failure without changing any argument to the backing close operation.
	f.e.MovEsiImm32(4096)
	f.e.MovEaxImm32(149) // mlock(payload, 4096)
	f.e.Syscall()
	f.e.TestRaxRax()
	f.require(f.e.JzRel32(), 23)
	f.call("close", uint64(22)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusOSError))
	f.call("validate", 0)
	f.payloadToRdi()
	f.scan(9, 0, 24) // scrub completed before the failed madvise
	f.payloadToRdi()
	f.e.MovEsiImm32(4096)
	f.e.MovEaxImm32(150) // munlock(payload, 4096)
	f.e.Syscall()
	f.e.TestRaxRax()
	f.require(f.e.JzRel32(), 25)
	f.call("close", 0)
	f.expectInaccessible(0)
	f.expectInaccessible(4096)
	f.expectInaccessible(f.mapped(4097, true) - 1)
	f.unmap()
	f.run(t)
}

type islandMappingFixtureForTest struct {
	e      *x64.Emitter
	relocs []tobj.Reloc
	done   []int
}

func newIslandMappingFixtureForTest(capacity uint64, debug bool) *islandMappingFixtureForTest {
	f := &islandMappingFixtureForTest{e: &x64.Emitter{}}
	emitWorkerTestPrologue(f.e)
	f.e.SubRspImm32(96)
	f.e.Emit(0x49, 0x89, 0xe4) // mov r12, rsp: 72-byte argument record
	for offset := int32(0); offset < 96; offset += 8 {
		f.store(offset, 0)
	}
	f.store(0, capacity)
	f.store(8, f.header(debug))
	if debug {
		f.store(16, 1)
	}
	f.store(24, 0x123456789abcffff)
	f.store(32, 0xfedcba9876543210)
	return f
}

func (f *islandMappingFixtureForTest) header(debug bool) uint64 {
	if debug {
		return 4096
	}
	return 32
}

func (f *islandMappingFixtureForTest) mapped(capacity uint64, debug bool) uint64 {
	return (capacity + f.header(debug) + 4095) &^ 4095
}

func (f *islandMappingFixtureForTest) geometry(capacity uint64, debug bool) {
	f.check(48, capacity+f.header(debug))
	f.check(56, f.mapped(capacity, debug))
}

func (f *islandMappingFixtureForTest) load(offset int32) {
	f.e.Emit(0x4c, 0x89, 0xe2) // mov rdx, r12
	f.e.Emit(0x48, 0x8b, 0x82) // mov rax, [rdx+disp32]
	emitDomainUint32(f.e, uint32(offset))
}

func (f *islandMappingFixtureForTest) store(offset int32, value uint64) {
	f.e.Emit(0x4c, 0x89, 0xe7)
	f.e.MovRaxImm64(value)
	f.e.MovMem64RdiDispRax(offset)
}

func (f *islandMappingFixtureForTest) check(offset int32, value uint64) {
	f.load(offset)
	emitDomainMovRdxImm64(f.e, value)
	f.e.Emit(0x48, 0x39, 0xd0)
	f.require(f.e.JzRel32(), 18)
}

func (f *islandMappingFixtureForTest) require(jump int, code uint32) {
	emitLifecycleFailureForTest(f.e, code, &f.done)
	patchRuntimeJumpForTest(f.e, jump)
}

func (f *islandMappingFixtureForTest) call(op string, status uint64) {
	f.e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitRuntimeCallForTest(f.e, &f.relocs, "island.mapping.test."+op)
	emitDomainMovRdxImm64(f.e, status)
	f.e.Emit(0x48, 0x39, 0xd0)
	f.require(f.e.JzRel32(), 19)
}

func (f *islandMappingFixtureForTest) payloadToRdi() {
	f.load(40)
	f.e.MovRdiRax()
	f.load(8)
	f.e.Emit(0x48, 0x01, 0xc7)
}

func (f *islandMappingFixtureForTest) scan(count uint64, value byte, code uint32) {
	if count == 0 {
		return
	}
	f.e.MovRaxImm64(count)
	f.e.MovRcxRax()
	f.e.MovEaxImm32(uint32(value))
	f.e.Emit(0xf3, 0xae) // repe scasb; advances rdi to the next range
	f.require(f.e.JzRel32(), code)
}

func (f *islandMappingFixtureForTest) unmap() {
	f.load(40)
	f.e.MovRdiRax()
	f.load(56)
	f.e.MovRsiRax()
	f.e.MovEaxImm32(linuxSysMunmap)
	f.e.Syscall()
	f.e.TestRaxRax()
	f.require(f.e.JzRel32(), 20)
}

func (f *islandMappingFixtureForTest) expectInaccessible(offset uint64) {
	f.load(40)
	f.e.MovRsiRax()
	f.e.MovRaxImm64(offset)
	f.e.Emit(0x48, 0x01, 0xc6)
	f.e.MovEdiImm32(1) // write(stdout, address, 1) must fail with EFAULT
	f.e.MovEdxImm32(1)
	f.e.MovEaxImm32(1)
	f.e.Syscall()
	f.e.CmpRaxImm32(-14)
	f.require(f.e.JzRel32(), 21)
}

func (f *islandMappingFixtureForTest) expectUnmapped(offset uint64) {
	f.load(40)
	f.e.MovRdiRax()
	f.e.MovRaxImm64(offset)
	f.e.Emit(0x48, 0x01, 0xc7)
	f.e.MovEsiImm32(4096)
	f.e.Emit(0x49, 0x8d, 0x54, 0x24, 0x50) // lea rdx, [r12+80]: mincore vector
	f.e.MovEaxImm32(27)                    // mincore
	f.e.Syscall()
	f.e.CmpRaxImm32(-12) // ENOMEM, not merely PROT_NONE
	f.require(f.e.JzRel32(), 22)
}

func (f *islandMappingFixtureForTest) run(t *testing.T) {
	t.Helper()
	f.e.XorEaxEax()
	for _, jump := range f.done {
		patchMemoryRuntimeJump(f.e, jump, len(f.e.Buf))
	}
	f.e.AddRspImm32(96)
	emitWorkerTestRestoreAndReturn(f.e)
	main := memoryRuntimeMainObjectForTest(f.e.Buf, f.relocs)
	path := linkMemoryRuntimeObjectsForTest(t, "island-mapping", main, islandMappingWrappersForTest())
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func islandMappingWrappersForTest() *tobj.Object {
	e := &x64.Emitter{}
	var symbols []tobj.Symbol
	for _, op := range []string{"geometry", "map", "validate", "scrub", "close"} {
		symbols = append(symbols, tobj.Symbol{
			Name: "island.mapping.test." + op, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(e.Buf)), HasSignature: true, ParamSlots: 1, ReturnSlots: 1,
		})
		e.PushRbp()
		e.MovRbpRsp()
		e.SubRspImm32(96)
		e.MovMem64RbpDispRdi(-80)
		for index := int32(0); index < 9; index++ {
			e.MovRaxFromRdiDisp(index * 8)
			e.MovMem64RbpDispRax(-8 * (index + 1))
		}
		bodyAt := e.JmpRel32()
		returnAt := len(e.Buf)
		e.MovMem64RbpDispRax(-88)
		e.MovRaxFromRbpDisp(-80)
		e.MovRdiRax()
		for index := int32(0); index < 9; index++ {
			e.MovRaxFromRbpDisp(-8 * (index + 1))
			e.MovMem64RdiDispRax(index * 8)
		}
		e.MovRaxFromRbpDisp(-88)
		e.Leave()
		e.Ret()
		patchMemoryRuntimeJump(e, bodyAt, len(e.Buf))
		l := islandBackingMappingLocalsV1{
			capacity: -8, header: -16, flags: -24, capability: -32,
			generation: -40, base: -48, logical: -56, mapped: -64, used: -72,
			failAt: returnAt,
		}
		emitIslandBackingGeometryV1(e, l)
		switch op {
		case "map":
			emitIslandBackingMapV1(e, l)
		case "validate", "scrub", "close":
			emitIslandBackingValidateMappingV1(e, l)
			if op == "scrub" {
				emitIslandBackingScrubV1(e, l)
			} else if op == "close" {
				emitIslandBackingCloseMappingV1(e, l)
			}
		}
		e.XorEaxEax()
		patchMemoryRuntimeJump(e, e.JmpRel32(), returnAt)
	}
	return &tobj.Object{
		Target: "linux-x64", Module: "island.mapping.test", Code: e.Buf, Symbols: symbols,
	}
}
