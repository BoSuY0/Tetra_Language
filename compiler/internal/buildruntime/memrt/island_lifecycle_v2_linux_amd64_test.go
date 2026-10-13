//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Only the private-root relocation and canonical arena activation are fixture
// code. Creation, domain issue, backing open, reset, drop and row publication
// execute the native consumer emitters without test writes to the owner rows.
func TestLinuxX64IslandLifecycle(t *testing.T) {
	for _, debug := range []bool{false, true} {
		for _, capacity := range []uint64{0, 1, 4097, runtimeabi.MemoryIslandCapacityMaxBytesV2} {
			t.Run(fmt.Sprintf("debug-%t-cap-%d", debug, capacity), func(t *testing.T) {
				f := newIslandLifecycleFixtureForTest(t)
				f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					f.attach(e, relocs, done)
					islandLifecycleNewForTest(e, relocs, capacity, debug)
					islandOperationEqualForTest(e, done, 1<<16, 31)
					islandLifecycleHeaderForTest(e, done, 1, 0, 0, 0, 1, 0, 1)
					used := capacity
					if used > 17 {
						used = 17
					}
					islandOperationCallForTest(e, relocs, false, 1<<16, used, 1)
					e.MovRdiRax()
					e.MovEcxImm32(uint32(used))
					e.MovEaxImm32(0x5a)
					e.Emit(0xf3, 0xaa)
					islandOperationCallForTest(e, relocs, true, 1<<16, 0, 0)
					islandOperationEqualForTest(e, done, 2<<16, 32)
					islandLifecycleDropForTest(e, relocs, 2<<16)
					if debug {
						islandLifecycleHeaderForTest(e, done, 1, 0, 0, 0, 0, 1, 1)
						islandOperationRowCheckForTest(e, done, 0, 0, 5)
						islandOperationRowCheckForTest(e, done, 0, 8, 1)
						islandOperationRowCheckForTest(e, done, 0, 16, 2)
						islandOperationRowCheckForTest(e, done, 0, 80, 1<<63)
						islandOperationRowCheckForTest(e, done, 0, 104, 1)
						f.checkRoot(e, relocs, done, linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 1)
					} else {
						islandLifecycleHeaderForTest(e, done, 1, 1, 1, 0, 0, 0, 1)
						islandOperationRowCheckForTest(e, done, 0, 0, 0)
						islandOperationRowCheckForTest(e, done, 0, 8, 2)
						islandOperationRowCheckForTest(e, done, 0, 16, 3)
						for offset := int32(24); offset < 128; offset += 8 {
							islandOperationRowCheckForTest(e, done, 0, offset, 0)
						}
					}
					islandOperationRowCheckForTest(e, done, 0, 32, 0)
					islandOperationRowCheckForTest(e, done, 0, 40, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootLiveCountOffset, 0)
					f.checkRoot(e, relocs, done, linuxX64MemoryRootNonprocessCountOffset, 0)
					f.detach(e, relocs, done)
				})
			})
		}
	}
}

func TestLinuxX64IslandLifecycleReusesOnlyFreeRows(t *testing.T) {
	f := newIslandLifecycleFixtureForTest(t)
	f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
		f.attach(e, relocs, done)
		islandLifecycleNewForTest(e, relocs, 64, false)
		islandOperationEqualForTest(e, done, 1<<16, 33)
		islandLifecycleDropForTest(e, relocs, 1<<16)
		islandLifecycleNewForTest(e, relocs, 64, true)
		islandOperationEqualForTest(e, done, 2<<16, 34)
		islandOperationRowCheckForTest(e, done, 0, 8, 2)
		islandLifecycleDropForTest(e, relocs, 2<<16)
		islandLifecycleNewForTest(e, relocs, 64, false)
		islandOperationEqualForTest(e, done, 1<<16|1, 35)
		islandLifecycleHeaderForTest(e, done, 2, 0, 0, 0, 1, 1, 3)
		for _, token := range []uint64{1 << 16, 2 << 16} {
			islandOperationFatalChildForTest(e, relocs, done, func() {
				islandOperationCallForTest(e, relocs, false, token, 1, 1)
			})
		}
		islandOperationCallForTest(e, relocs, false, 1<<16|1, 64, 1)
		islandLifecycleDropForTest(e, relocs, 1<<16|1)
		islandLifecycleHeaderForTest(e, done, 2, 2, 1, 0, 0, 1, 3)
		f.detach(e, relocs, done)
	})
}

func TestLinuxX64IslandLifecycleRollsBackBackingFailure(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprint(debug), func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				islandOperationFatalChildForTest(e, relocs, done, func() {
					mapped := uint32(4096)
					if debug {
						mapped = 8192
					}
					emitDirectInstallSyscallArgErrnoFilterForTest(e, linuxSysMmap, 1, mapped, 12, 80)
					islandLifecycleNewForTest(e, relocs, 64, debug)
				})
				islandLifecycleHeaderForTest(e, done, 1, 1, 1, 0, 0, 0, 1)
				islandOperationRowCheckForTest(e, done, 0, 8, 2)
				islandOperationRowCheckForTest(e, done, 0, 16, 2)
				for _, offset := range []int32{linuxX64MemoryRootLiveCountOffset,
					linuxX64MemoryRootLiveLogicalBytesOffset, linuxX64MemoryRootNonprocessCountOffset,
					linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
					linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset} {
					f.checkRoot(e, relocs, done, offset, 0)
				}
				islandLifecycleNewForTest(e, relocs, 64, debug)
				islandOperationEqualForTest(e, done, 2<<16, 36)
				islandLifecycleDropForTest(e, relocs, 2<<16)
				f.detach(e, relocs, done)
			})
		})
	}
}

func newIslandLifecycleFixtureForTest(t *testing.T) *islandOperationFixtureForTest {
	t.Helper()
	f := newIslandOperationFixtureForTest(t)
	e := &x64.Emitter{Buf: append([]byte(nil), f.operations.Code...)}
	relocs := append([]tobj.Reloc(nil), f.operations.Relocs...)
	symbols := append([]tobj.Symbol(nil), f.operations.Symbols...)
	loadRoot := func() { emitMaintenanceLoadExactRootForTest(e, &relocs, f.root) }
	call := func(name string) {
		switch name {
		case runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol:
			name = "island.backing.test.open"
		case runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol:
			name = "island.backing.test.close"
		}
		emitRuntimeCallForTest(e, &relocs, name)
	}
	for _, debug := range []bool{false, true} {
		symbols = append(symbols, tobj.Symbol{Name: islandLifecycleNewNameForTest(debug),
			Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf)),
			HasSignature: true, ParamSlots: 3, ReturnSlots: 1})
		emitIslandNewV2(islandNewEmitterV2{e: e, loadRoot: loadRoot, call: call, debug: debug})
	}
	symbols = append(symbols, tobj.Symbol{
		Name: "island.lifecycle.test.drop", Section: tobj.SymbolSectionCodeV1,
		Offset: uint32(len(e.Buf)), HasSignature: true, ParamSlots: 1, ReturnSlots: 0})
	emitIslandOperationV2(islandOperationEmitterV2{e: e, loadRoot: loadRoot, call: call, drop: true})
	symbols = append(symbols, tobj.Symbol{
		Name: "island.lifecycle.test.close.retry", Section: tobj.SymbolSectionCodeV1,
		Offset: uint32(len(e.Buf)), HasSignature: true, ParamSlots: 2, ReturnSlots: 1})
	emitIslandCloseRetryV2(e, loadRoot, call)
	f.operations = &tobj.Object{Target: "linux-x64", Module: "island.lifecycle.test",
		Code: e.Buf, Symbols: symbols, Relocs: relocs}
	return f
}

func islandLifecycleNewNameForTest(debug bool) string {
	if debug {
		return "island.lifecycle.test.new.debug"
	}
	return "island.lifecycle.test.new.normal"
}

func islandLifecycleNewForTest(e *x64.Emitter, relocs *[]tobj.Reloc, capacity uint64, debug bool) {
	e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRdiRax()
	e.MovRsiRax()
	emitDomainMovRdxImm64(e, capacity)
	emitRuntimeCallForTest(e, relocs, islandLifecycleNewNameForTest(debug))
}

func islandLifecycleDropForTest(e *x64.Emitter, relocs *[]tobj.Reloc, token uint64) {
	e.MovRaxImm64(token)
	e.MovRdiRax()
	emitRuntimeCallForTest(e, relocs, "island.lifecycle.test.drop")
}

func islandLifecycleHeaderForTest(e *x64.Emitter, done *[]int,
	virgin, head, free, retired, live, retained, issue uint64) {
	e.Emit(0x4c, 0x89, 0xe7) // r12 is the canonical owner mapping, including header
	for _, field := range []struct {
		offset int32
		want   uint64
	}{
		{20, virgin}, {24, head}, {28, free}, {32, retired}, {36, live}, {40, retained}, {44, 0},
	} {
		e.MovEaxFromRdiDisp(field.offset)
		islandOperationEqualForTest(e, done, field.want, uint32(field.offset)+100)
	}
	e.MovRaxFromRdiDisp(48)
	islandOperationEqualForTest(e, done, issue, 148)
}
