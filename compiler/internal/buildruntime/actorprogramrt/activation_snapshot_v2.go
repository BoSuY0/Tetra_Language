package actorprogramrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

const activationFrameBytesV2 = 80
const activationLocatorV2 = 0
const activationSlotV2 = 8
const activationTicketV2 = 16
const activationOrdinalV2 = 24
const activationGenerationV2 = 32
const activationControlV2 = 40
const activationLifecycleV2 = 48
const activationHandleV2 = 56
const activationProgramV2 = 64

// BuildActivationSnapshotV2 emits a read-only, owned fresh-entry check. RDI must
// be an authenticated, sealed V2 locator; R15 must be an authenticated WorkerLocal.
// Their producers must own the readable mappings. This fragment cannot prove
// that provenance and must never be exposed as an ordinary callable entry.
//
// Success returns EAX=entry ID, R10=exact slot, R11=exact ticket, R8=ticket control,
// R9=lifecycle word, RDX=full slot generation. Failure clears all six outputs.
// It preserves SysV saved
// registers. It never reads program state, grants Memory authority, publishes a
// dispatch, or replaces P61 validation and terminal revalidation after the query.
func BuildActivationSnapshotV2(kind actorprogram.EntryKindV1) ([]byte, error) {
	if kind != actorprogram.EntryKindActorV1 && kind != actorprogram.EntryKindTaskV1 {
		return nil, fmt.Errorf("P68 activation: invalid entry kind %d", kind)
	}
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, activationFrameBytesV2)
	e.mov(regBP, regSP)
	e.store(regBP, activationLocatorV2, regDI)
	emitActivationAddressesV2(e)
	emitActivationSlotV2(e, kind)
	emitActivationTicketV2(e)
	emitActivationDescriptorV2(e)
	emitActivationRecheckV2(e)
	e.load(regAX, regBP, activationProgramV2)
	e.load(10, regBP, activationSlotV2)
	e.load(11, regBP, activationTicketV2)
	e.load(regR8, regBP, activationControlV2)
	e.load(9, regBP, activationLifecycleV2)
	e.load(regDX, regBP, activationGenerationV2)
	e.branch("return", 0xe9)
	e.label("invalid")
	for _, reg := range []int{regAX, regDX, regR8, 9, 10, 11} {
		e.imm32(reg, 0)
	}
	e.label("return")
	e.arithmetic(0, regSP, activationFrameBytesV2)
	e.emit(0x5d, 0xc3)
	return e.finish()
}

func emitActivationAddressesV2(e *nativeEmitterV2) {
	// The sealed locator check precedes this helper. Check the used geometry
	// again before any contained row access, including addition and subtraction.
	e.load(regAX, regDI, 24)
	emitLocatorEqualLiteralV2(e, regAX, 3_670_016)
	e.load(regAX, regDI, 32)
	emitLocatorEqualLiteralV2(e, regAX, uint64(4096)<<32|896)
	e.load(regAX, regDI, 168)
	emitLocatorEqualLiteralV2(e, regAX, 1_572_864)
	e.load(regAX, regDI, 176)
	emitLocatorEqualLiteralV2(e, regAX, uint64(8192)<<32|192)
	e.load(regAX, regDI, 184)
	emitLocatorEqualLiteralV2(e, regAX, 4096)
	for _, field := range []struct {
		offset int
		digest [32]byte
	}{
		{192, runtimeabi.ExecutionKernelLayoutDigestBytesV1()},
		{224, runtimeabi.ActivationDescriptorDigestBytesV1()},
	} {
		for word := 0; word < 4; word++ {
			e.load(regAX, regDI, field.offset+word*8)
			emitLocatorEqualLiteralV2(e, regAX,
				binary.LittleEndian.Uint64(field.digest[word*8:word*8+8]))
		}
	}
	e.load(regR8, regDI, 16)
	emitWorkerPointerV2(e, regR8, 4096, 3_670_016)
	e.load(regAX, workerRegisterV2, 40)
	e.store(regBP, activationSlotV2, regAX)
	e.register(0x29, true, regAX, regR8)
	e.branch("invalid", 0x0f, 0x82)
	e.arithmetic(7, regAX, 3_670_016)
	e.branch("invalid", 0x0f, 0x83)
	e.imm32(regDX, 0)
	e.imm32(regCX, 896)
	e.emit(0x48, 0xf7, 0xf1) // div rcx: bounded delta / exact composite stride
	emitLocatorEqualLiteralV2(e, regDX, 0)
	e.store(regBP, activationOrdinalV2, regAX)
	e.emit(0x48, 0x69, 0xc0)
	e.u32(896)
	e.register(0x01, true, regAX, regR8)
	e.branch("invalid", 0x0f, 0x82)
	e.load(regDX, regBP, activationSlotV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regR8, regDI, 160)
	emitWorkerPointerV2(e, regR8, 4096, 1_572_864)
	e.load(regAX, regBP, activationOrdinalV2)
	e.emit(0x48, 0x69, 0xc0)
	e.u32(192)
	e.register(0x01, true, regAX, regR8)
	e.branch("invalid", 0x0f, 0x82)
	e.store(regBP, activationTicketV2, regAX)
}

func emitActivationSlotV2(e *nativeEmitterV2, kind actorprogram.EntryKindV1) {
	e.load(regR8, regBP, activationSlotV2)
	e.load(regAX, regR8, 0)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, -1)
	e.branch("invalid", 0x0f, 0x84)
	e.store(regBP, activationGenerationV2, regAX)
	for _, offset := range []int{16, 264, 448} {
		e.load(regAX, regR8, offset)
		emitLocatorEqualLiteralV2(e, regAX, 0) // fresh entry, never a saved continuation
	}
	e.load(regAX, regR8, 280)
	emitLocatorEqualLiteralV2(e, regAX, uint64(kind-actorprogram.EntryKindActorV1))
	e.memory(0x8b, false, regAX, regR8, 204)
	e.load(regDX, regBP, activationOrdinalV2)
	e.arithmetic(0, regDX, 1)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regAX, regR8, 216)
	e.arithmetic(7, regAX, 0x1000)
	e.branch("invalid", 0x0f, 0x82)
	e.arithmetic(7, regAX, 0x1fff)
	e.branch("invalid", 0x0f, 0x87)
	e.store(regBP, activationProgramV2, regAX)
	for _, offset := range []int{464, 472} {
		e.load(regAX, regR8, offset)
		emitLocatorNonzeroV2(e, regAX) // identity only; the Memory query proves ownership
	}
	e.load(regAX, regR8, 8)
	e.store(regBP, activationLifecycleV2, regAX)
	e.mov(regDX, regAX)
	e.emit(0x48, 0xc1, 0xea, 0x10) // shr rdx,16: independent 48-bit lifecycle generation
	e.arithmetic(7, regDX, 1)
	e.branch("invalid", 0x0f, 0x86) // a claim must advance a nonzero preclaim generation
	e.arithmetic(4, regAX, 0xffdf)  // pending work is valid; all other low bits are exact
	e.load(regDX, workerRegisterV2, 24)
	emitLocatorNonzeroV2(e, regDX)
	e.arithmetic(7, regDX, 64)
	e.branch("invalid", 0x0f, 0x87)
	e.emit(0x48, 0xc1, 0xe2, 9) // shl rdx,9
	e.arithmetic(0, regDX, 4)   // RUNNING on the authenticated physical CPU
	emitWorkerEqualV2(e, regAX, regDX)
}

func emitActivationTicketV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, activationTicketV2)
	e.load(regAX, regR8, 0)
	e.store(regBP, activationControlV2, regAX)
	e.register(0x89, false, regDX, regAX)
	emitLocatorEqualLiteralV2(e, regDX, uint64(runtimeabi.ActivationTicketClaimedV1)<<16|
		uint64(runtimeabi.TicketKindActivationV1))
	e.emit(0x48, 0xc1, 0xe8, 32) // ticket generation is independent of both slot generations
	emitLocatorNonzeroV2(e, regAX)
	e.imm32(regDX, runtimeabi.ActivationTerminalFirstV1)
	e.cmp(regAX, regDX)
	e.branch("invalid", 0x0f, 0x83)
	e.emit(0x48, 0xc1, 0xe0, 32)
	e.load(regDX, regR8, 168)
	emitWorkerEqualV2(e, regAX, regDX) // exact generation and no cancellation reason
	e.load(regDX, regBP, activationOrdinalV2)
	e.arithmetic(0, regDX, 1)
	e.register(0x09, true, regAX, regDX)
	e.store(regBP, activationHandleV2, regAX)
	e.load(regDX, regBP, activationSlotV2)
	e.load(regDX, regDX, 176)
	emitWorkerEqualV2(e, regAX, regDX)
	for _, offset := range []int{8, 160, 176, 184} {
		e.load(regAX, regR8, offset)
		emitLocatorEqualLiteralV2(e, regAX, 0)
	}
	e.load(regAX, regR8, 16)
	e.load(regDX, regBP, activationSlotV2)
	e.load(regDX, regDX, 464)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 24)
	e.load(regDX, regBP, activationGenerationV2)
	emitWorkerEqualV2(e, regAX, regDX)
	digest := runtimeabi.ActivationDescriptorDigestBytesV1()
	for word := 0; word < 4; word++ {
		e.load(regAX, regR8, 32+word*8)
		emitLocatorEqualLiteralV2(e, regAX,
			binary.LittleEndian.Uint64(digest[word*8:word*8+8]))
	}
}

func emitActivationDescriptorV2(e *nativeEmitterV2) {
	e.load(regAX, regR8, 64)
	emitLocatorEqualLiteralV2(e, regAX, uint64(64)<<32|1)
	for _, field := range []struct{ offset, saved int }{
		{72, activationSlotV2}, {80, activationGenerationV2}, {96, activationHandleV2},
	} {
		e.load(regAX, regR8, field.offset)
		e.load(regDX, regBP, field.saved)
		emitWorkerEqualV2(e, regAX, regDX)
	}
	e.load(regAX, regR8, 88)
	e.load(regDX, regBP, activationLifecycleV2)
	e.emit(0x48, 0xc1, 0xea, 16)
	e.arithmetic(5, regDX, 1)
	emitWorkerEqualV2(e, regAX, regDX) // compare all 64 descriptor bits, never truncate
	for _, offset := range []int{104, 128, 136, 144, 152} {
		e.load(regAX, regR8, offset)
		emitLocatorEqualLiteralV2(e, regAX, 0)
	}
	e.memory(0x8b, false, regAX, regR8, 112)
	e.arithmetic(4, regAX, ^int32(4)) // SYSTEM may accompany TURN; cleanup never enters P68
	emitLocatorEqualLiteralV2(e, regAX, 1)
	e.memory(0x8b, false, regAX, regR8, 116)
	e.load(regDX, regBP, activationProgramV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 120)
	e.load(regDX, regBP, activationControlV2)
	e.emit(0x48, 0xc1, 0xea, 32)
	emitWorkerEqualV2(e, regAX, regDX)
}

func emitActivationRecheckV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, activationTicketV2)
	e.load(regAX, regR8, 0)
	e.load(regDX, regBP, activationControlV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 168)
	e.emit(0x48, 0xc1, 0xea, 32, 0x48, 0xc1, 0xe2, 32)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regR8, regBP, activationSlotV2)
	e.load(regAX, workerRegisterV2, 40)
	emitWorkerEqualV2(e, regAX, regR8)
	for _, field := range []struct{ offset, saved int }{
		{0, activationGenerationV2}, {8, activationLifecycleV2}, {176, activationHandleV2},
	} {
		e.load(regAX, regR8, field.offset)
		e.load(regDX, regBP, field.saved)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}
