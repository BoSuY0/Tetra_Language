//go:build linux && amd64

package memrt

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const actorDomainGenerationForTest = uint64(0x20000000b)

func TestLinuxX64ActorTaskDomainLifecycle(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	for _, task := range []bool{false, true} {
		for _, ordinal := range []uint32{0, 127, 4095} {
			for _, allocated := range []bool{false, true} {
				t.Run(fmt.Sprintf("task-%v-row-%d-allocated-%v", task, ordinal, allocated),
					func(t *testing.T) {
						main := actorTypedOwnerBindMainForTest(t, root, nil,
							func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
								emitActorDomainRowForTest(e, task, ordinal, allocated, false)
								emitActorDomainOpenForTest(e, relocs, task, ordinal)
								emitLifecycleStatusCheckForTest(e,
									runtimeabi.MemoryRuntimeV2StatusOK, 10, done)
								emitActorDomainSavePairForTest(e)
								emitActorDomainPairForTest(e, ordinal, false, done)
								emitActorDomainCloseForTest(e, relocs, task, ordinal)
								emitLifecycleStatusCheckForTest(e,
									runtimeabi.MemoryRuntimeV2StatusOK, 11, done)
								emitActorDomainPairForTest(e, ordinal, true, done)
								// Reissue, then use the distinct terminal close predicate.
								emitActorDomainOpenForTest(e, relocs, task, ordinal)
								emitLifecycleStatusCheckForTest(e,
									runtimeabi.MemoryRuntimeV2StatusOK, 12, done)
								emitActorDomainSavePairForTest(e)
								emitActorDomainRowForTest(e, task, ordinal, true, true)
								emitActorDomainCloseForTest(e, relocs, task, ordinal)
								emitLifecycleStatusCheckForTest(e,
									runtimeabi.MemoryRuntimeV2StatusOK, 13, done)
								emitActorDomainPairForTest(e, ordinal, true, done)
								// Preserve the union and persistent waiter generation.
								for _, field := range []struct {
									offset int32
									value  uint64
								}{
									{512, 23}, {640, uint64(3)<<8 | 14},
									{648, actorDomainGenerationForTest},
								} {
									e.MovRaxFromRdiDisp(field.offset)
									emitDomainMovRdxImm64(e, field.value)
									e.Emit(0x48, 0x39, 0xd0)
									matched := e.JzRel32()
									emitLifecycleFailureForTest(e, 14, done)
									patchMemoryRuntimeJump(e, matched, len(e.Buf))
								}
							})
						path := linkMemoryRuntimeObjectsForTest(
							t, "actor-task-domain", main, full, maintenance,
						)
						runLifecycleConcurrentRoundForTest(t, path, 0)
					})
			}
		}
	}
}

func emitActorDomainRowAddressForTest(e *x64.Emitter, ordinal uint32) {
	emitTestMovRegReg(e, testRegRdi, testRegR13)
	e.AddRdiImm32(int32(ordinal) * 896)
}

func emitActorDomainRowForTest(
	e *x64.Emitter, task bool, ordinal uint32, allocated, terminal bool,
) {
	emitActorDomainRowAddressForTest(e, ordinal)
	state, kind, lifecycle := uint64(1), uint64(0), uint64(41)<<16|1
	separator, digestOffset := "tetra.actor.actor-owned-region.v1\x00", 192
	if task {
		state, kind = 6, 1
		separator, digestOffset = "tetra.actor.task-owned-region.v1\x00", 224
	}
	if allocated {
		state++
	}
	if terminal {
		state, lifecycle = 14, uint64(41)<<16|uint64(1)<<9|0x1c7
		if task {
			lifecycle = uint64(41)<<16 | 8
		}
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, actorDomainGenerationForTest}, {8, lifecycle}, {280, kind}, {512, 23},
	} {
		e.MovRaxImm64(field.value)
		e.MovMem64RdiDispRax(field.offset)
	}
	var union [256]byte
	binary.LittleEndian.PutUint64(union[8:], actorDomainGenerationForTest)
	if allocated || terminal {
		binary.LittleEndian.PutUint64(union[16:], uint64(ordinal)+1)
		binary.LittleEndian.PutUint64(union[24:], actorDomainGenerationForTest)
		digest := sha256.Sum256(append([]byte(separator), union[:]...))
		copy(union[digestOffset:], digest[:])
	}
	binary.LittleEndian.PutUint64(union[:], uint64(3)<<8|state)
	for offset := 0; offset < 256; offset += 8 {
		e.MovRaxImm64(binary.LittleEndian.Uint64(union[offset:]))
		e.MovMem64RdiDispRax(int32(640 + offset))
	}
	if terminal {
		e.MovRaxImm64((uint64(ordinal) + 1) << 32)
		e.MovMem64RdiDispRax(200)
		if task {
			e.MovRaxImm64(uint64(5)<<8 | 4)
			e.MovMem64RdiDispRax(360)
		}
	}
}

func emitActorDomainOpenForTest(e *x64.Emitter, relocs *[]tobj.Reloc, task bool, ordinal uint32) {
	owner, kind, budget := runtimeabi.MemoryDomainOwnerActorV2,
		runtimeabi.MemoryDomainActorV2, runtimeabi.MemoryActorBudgetBytesV2
	if task {
		owner, kind, budget = runtimeabi.MemoryDomainOwnerTaskV2,
			runtimeabi.MemoryDomainTaskV2, runtimeabi.MemoryTaskBudgetBytesV2
	}
	emitTestMovRegImm64(e, testRegRdi, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitTestMovRegImm64(e, testRegRsi, linuxX64MemoryProcessAllocatorAuthorityHandle)
	e.MovEdxImm32(uint32(kind))
	e.MovEcxImm32(uint32(owner))
	emitTestMovRegImm64(e, testRegR8, uint64(ordinal)+1)
	emitTestMovRegImm64(e, testRegR9, actorDomainGenerationForTest)
	emitDomainOpenStackTailForTest(e, relocs, budget)
}

func emitActorDomainSavePairForTest(e *x64.Emitter) {
	emitTestMovRspReg(e, 96, testRegRdx)
	emitTestMovRspReg(e, 104, testRegRcx)
}

func emitActorDomainCloseForTest(e *x64.Emitter, relocs *[]tobj.Reloc, task bool, ordinal uint32) {
	emitTestMovRegRsp(e, testRegRdi, 96)
	emitTestMovRegRsp(e, testRegRsi, 104)
	owner := runtimeabi.MemoryDomainOwnerActorV2
	if task {
		owner = runtimeabi.MemoryDomainOwnerTaskV2
	}
	e.MovEdxImm32(uint32(owner))
	emitTestMovRegImm64(e, testRegRcx, uint64(ordinal)+1)
	emitTestMovRegImm64(e, testRegR8, actorDomainGenerationForTest)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

func emitActorDomainPairForTest(e *x64.Emitter, ordinal uint32, zero bool, done *[]int) {
	emitActorDomainRowAddressForTest(e, ordinal)
	for n := int32(0); n < 2; n++ {
		e.MovRaxFromRdiDisp(464 + n*8)
		if zero {
			e.TestRaxRax()
		} else {
			e.MovRdxFromRspDisp(96 + n*8)
			e.Emit(0x48, 0x39, 0xd0)
		}
		matched := e.JzRel32()
		emitLifecycleFailureForTest(e, 15, done)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
}
