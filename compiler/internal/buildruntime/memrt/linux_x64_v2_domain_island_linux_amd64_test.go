//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// These binaries use the production typed-owner binder, domain open and domain
// close. Only the future Island owner's row-claim/publication is test code.
func TestLinuxX64IslandDomainLifecycle(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name     string
		ordinal  uint32
		capacity uint64
	}{
		{"zero-first", 0, 0},
		{"small-interior", 256, 97},
		{"maximum-last", 65535, runtimeabi.MemoryIslandCapacityMaxBytesV2},
	} {
		t.Run(test.name, func(t *testing.T) {
			main := typedOwnerIslandMaintenanceNativeMainForTest(t,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					emitIslandDomainRowForTest(e, test.ordinal, test.capacity)
					emitIslandDomainOpenForTest(e, relocs, test.ordinal, 1, test.capacity)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 10, done)
					e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx: domain
					e.Emit(0x49, 0x89, 0xce) // mov r14, rcx: authority
					emitIslandDomainPairForTest(e, test.ordinal, false, done)
					// A failed backing-open rolls back the OPENING domain directly.
					emitIslandDomainCloseForTest(e, relocs, test.ordinal)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 11, done)
					emitIslandDomainPairForTest(e, test.ordinal, true, done)
					// A second issue proves that rollback released the row and slot.
					emitIslandDomainOpenForTest(e, relocs, test.ordinal, 1, test.capacity)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 12, done)
					e.Emit(0x49, 0x89, 0xd5)
					e.Emit(0x49, 0x89, 0xce)
					for _, phase := range []struct {
						state  uint32
						gate   uint64
						status runtimeabi.MemoryRuntimeV2StatusCode
					}{
						{2, 0, runtimeabi.MemoryRuntimeV2StatusBusy},
						{3, uint64(1) << 63, runtimeabi.MemoryRuntimeV2StatusStaleHandle},
						{4, 0, runtimeabi.MemoryRuntimeV2StatusStaleHandle},
						{4, uint64(1)<<63 | 1, runtimeabi.MemoryRuntimeV2StatusStaleHandle},
						{4, uint64(1) << 63, runtimeabi.MemoryRuntimeV2StatusOK},
					} {
						emitIslandDomainRowAddressForTest(e, test.ordinal)
						e.MovEaxImm32(phase.state)
						e.MovMem32RdiDispEax(0)
						e.MovRaxImm64(phase.gate)
						e.MovMem64RdiDispRax(80)
						emitIslandDomainCloseForTest(e, relocs, test.ordinal)
						emitLifecycleStatusCheckForTest(e, phase.status, 13, done)
						emitIslandDomainPairForTest(
							e, test.ordinal, phase.status == runtimeabi.MemoryRuntimeV2StatusOK, done,
						)
					}
				})
			path := linkMemoryRuntimeObjectsForTest(t, "island-domain-"+test.name,
				main, full, maintenance)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

func TestLinuxX64IslandDomainRejectsInvalidOwner(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		offset int32
		value  uint64
	}{
		{"ordinal", 0, uint64(6)<<32 | 1},
		{"generation", 8, 2},
		{"epoch-zero", 16, 0},
		{"epoch-overflow", 16, uint64(1) << 48},
		{"capacity-overflow", 24, runtimeabi.MemoryIslandCapacityMaxBytesV2 + 1},
		{"gate-pinned", 80, 1},
		{"gate-closed", 80, uint64(1) << 63},
		{"free-link", 96, 1},
		{"reserved", 96, uint64(1) << 32},
		{"retained-sequence", 104, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			main := typedOwnerIslandMaintenanceNativeMainForTest(t,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					emitIslandDomainRowForTest(e, 7, 64)
					e.MovRaxImm64(test.value)
					e.MovMem64RdiDispRax(test.offset)
					emitIslandDomainOpenForTest(e, relocs, 7, 1, 64)
					emitIslandDomainFailureForTest(
						e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, done,
					)
					emitIslandDomainPairForTest(e, 7, true, done)
					// The rejected attempt must not consume a directory operation or
					// issue a domain. Restoring the row makes the same call succeed.
					emitIslandDomainRowForTest(e, 7, 64)
					emitIslandDomainOpenForTest(e, relocs, 7, 1, 64)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 20, done)
					e.Emit(0x49, 0x89, 0xd5)
					e.Emit(0x49, 0x89, 0xce)
					emitIslandDomainCloseForTest(e, relocs, 7)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 21, done)
				})
			path := linkMemoryRuntimeObjectsForTest(t, "island-owner-"+test.name,
				main, full, maintenance)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

func TestLinuxX64IslandDomainRequiresExactCapacityBudget(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatal(err)
	}
	main := typedOwnerIslandMaintenanceNativeMainForTest(t,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			emitIslandDomainRowForTest(e, 0, 64)
			for _, budget := range []uint64{0, 63, 65, 1 << 31, ^uint64(0)} {
				emitIslandDomainOpenForTest(e, relocs, 0, 1, budget)
				emitIslandDomainFailureForTest(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, done)
				emitIslandDomainPairForTest(e, 0, true, done)
			}
		})
	path := linkMemoryRuntimeObjectsForTest(t, "island-domain-budget", main, full, maintenance)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64IslandDomainRevalidatesDirectory(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	for _, test := range []struct {
		name   string
		offset int32
		xor    uint64
		header bool
	}{
		{"entry-state", 0, 1, false},
		{"entry-reserved", 0, 8, false},
		{"entry-generation", 0, uint64(1) << 32, false},
		{"row-alignment", 16, 8, false},
		{"arena-generation", 24, 3, false},
		{"arena-extent", 32, 128, false},
		{"row-stride", 32, uint64(192) << 32, false},
		{"row-count", 40, 1, false},
		{"domain-offset", 48, uint64(8) << 32, false},
		{"authority-offset", 56, 8, false},
		{"layout-word0", 64, 1, false},
		{"layout-word1", 72, 1, false},
		{"layout-word2", 80, 1, false},
		{"layout-word3", 88, 1, false},
		{"header-generation", 56, 3, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			main := typedOwnerIslandMaintenanceNativeMainForTest(t,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					emitIslandDomainRowForTest(e, 0, 64)
					address := func() {
						if test.header {
							e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
						} else {
							emitMaintenanceLoadExactRootForTest(e, relocs, root)
							e.AddRdiImm32(linuxX64MemoryRootIslandDirectoryEntryOffset)
						}
					}
					address()
					e.MovRaxFromRdiDisp(test.offset)
					e.Emit(0x49, 0x89, 0xc7) // mov r15, rax: original word
					emitDomainMovRdxImm64(e, test.xor)
					e.Emit(0x48, 0x31, 0xd0) // xor rax, rdx
					e.MovMem64RdiDispRax(test.offset)
					emitIslandDomainOpenForTest(e, relocs, 0, 1, 64)
					emitIslandDomainFailureForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, done)
					emitIslandDomainPairForTest(e, 0, true, done)
					address()
					e.Emit(0x4c, 0x89, 0xf8) // mov rax, r15
					e.MovMem64RdiDispRax(test.offset)
					emitIslandDomainOpenForTest(e, relocs, 0, 1, 64)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 40, done)
					e.Emit(0x49, 0x89, 0xd5)
					e.Emit(0x49, 0x89, 0xce)
					emitIslandDomainCloseForTest(e, relocs, 0)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 41, done)
					emitMaintenanceLoadExactRootForTest(e, relocs, root)
					e.MovRaxFromRdiDisp(linuxX64MemoryRootTypedOwnerDirectoryOffset +
						linuxX64MemoryTypedOwnerDirectoryControlOffset)
					emitDomainMovRdxImm64(e, linuxX64MemoryTypedOwnerDirectoryActiveControl)
					e.Emit(0x48, 0x39, 0xd0) // no leaked directory operations
					releasedAt := e.JzRel32()
					emitLifecycleFailureForTest(e, 42, done)
					patchRuntimeJumpForTest(e, releasedAt)
				})
			path := linkMemoryRuntimeObjectsForTest(t, "island-directory-"+test.name,
				main, full, maintenance)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

func emitIslandDomainRowAddressForTest(e *x64.Emitter, ordinal uint32) {
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12: owner mapping
	e.AddRdiImm32(4096 + int32(ordinal)*128)
}

func emitIslandDomainRowForTest(e *x64.Emitter, ordinal uint32, capacity uint64) {
	emitIslandDomainRowAddressForTest(e, ordinal)
	e.XorEaxEax()
	for offset := int32(0); offset < 128; offset += 8 {
		e.MovMem64RdiDispRax(offset)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, uint64(ordinal)<<32 | 1}, {8, 1}, {16, 1}, {24, capacity}, {88, 32},
	} {
		e.MovRaxImm64(field.value)
		e.MovMem64RdiDispRax(field.offset)
	}
}

func emitIslandDomainOpenForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, ordinal uint32, generation, capacity uint64,
) {
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRsiRdi()
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainIslandV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryDomainOwnerIslandV2))
	e.MovR8dImm32(ordinal + 1)
	e.MovRaxImm64(generation)
	e.Emit(0x49, 0x89, 0xc1) // mov r9, rax
	e.SubRspImm32(32)
	e.MovRaxImm64(capacity)
	e.MovMem64RspDispRax(0)
	e.Emit(0x48, 0x8d, 0x44, 0x24, 0x10) // lea rax, [rsp+16]
	e.MovMem64RspDispRax(8)
	e.MovRaxImm64(^uint64(0))
	e.MovMem64RspDispRax(16)
	e.MovMem64RspDispRax(24)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
	emitTestMovRegRsp(e, testRegRdx, 16)
	emitTestMovRegRsp(e, testRegRcx, 24)
	e.AddRspImm32(32)
}

func emitIslandDomainCloseForTest(e *x64.Emitter, relocs *[]tobj.Reloc, ordinal uint32) {
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerIslandV2))
	e.MovEcxImm32(ordinal + 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

func emitIslandDomainPairForTest(e *x64.Emitter, ordinal uint32, zero bool, done *[]int) {
	emitIslandDomainRowAddressForTest(e, ordinal)
	for _, field := range []struct {
		offset int32
		reg    byte
	}{{32, 13}, {40, 14}} {
		e.MovRaxFromRdiDisp(field.offset)
		if zero {
			e.TestRaxRax()
		} else {
			e.Emit(0x4c, 0x39, 0xc0|(field.reg&7)<<3) // cmp rax, domain/authority
		}
		equalAt := e.JzRel32()
		emitLifecycleFailureForTest(e, 30, done)
		patchRuntimeJumpForTest(e, equalAt)
	}
}

func emitIslandDomainFailureForTest(
	e *x64.Emitter, status runtimeabi.MemoryRuntimeV2StatusCode, done *[]int,
) {
	emitLifecycleStatusCheckForTest(e, status, 31, done)
	e.MovRaxRdx()
	e.Emit(0x48, 0x09, 0xc8) // or rax, rcx
	e.TestRaxRax()
	zeroAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 32, done)
	patchRuntimeJumpForTest(e, zeroAt)
}
