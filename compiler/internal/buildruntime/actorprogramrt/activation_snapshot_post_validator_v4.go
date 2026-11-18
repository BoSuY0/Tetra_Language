package actorprogramrt

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

// ActivationPostValidatorSnapshotV4 is an owned helper plus its one exact
// scheduler-state displacement. The enclosing source object binds that field.
type ActivationPostValidatorSnapshotV4 struct {
	Code            []byte
	ProofStateRel32 uint32
}

// BuildActivationPostValidatorSnapshotV4 replays the V2 Task snapshot after
// the exact validator. Dispatch count must be one. A one-way scheduler proof
// shows that the protected caller returned from that validator before entry.
func BuildActivationPostValidatorSnapshotV4(
	kind actorprogram.EntryKindV1,
) (ActivationPostValidatorSnapshotV4, error) {
	if kind != actorprogram.EntryKindTaskV1 {
		return ActivationPostValidatorSnapshotV4{}, fmt.Errorf(
			"P68 post-validator activation: invalid entry kind %d",
			kind,
		)
	}
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, activationFrameBytesV2)
	e.mov(regBP, regSP)
	e.store(regBP, activationLocatorV2, regDI)

	// The first call consumes PUBLISHED -> CONSUMED. The terminal recheck sees
	// CONSUMED. No other closed object writes either value.
	e.emit(0x48, 0x8d, 0x15) // lea rdx,[rip+private scheduler state]
	proofAt := uint32(len(e.code))
	e.u32(0)
	e.imm32(regAX, runtimeabi.TaskOwnerValidatorProofPublishedV4)
	e.imm32(regCX, runtimeabi.TaskOwnerValidatorProofConsumedV4)
	e.emit(0xf0, 0x48, 0x0f, 0xb1, 0x8a) // lock cmpxchg [rdx+proof],rcx
	e.u32(runtimeabi.TaskOwnerValidatorProofOffsetV4)
	e.branch("proof_ok", 0x0f, 0x84)
	e.imm32(regCX, runtimeabi.TaskOwnerValidatorProofConsumedV4)
	e.cmp(regAX, regCX)
	e.branch("invalid", 0x0f, 0x85)
	e.label("proof_ok")

	emitActivationAddressesV2(e)
	emitActivationSlotPostValidatorV4(e)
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
	code, err := e.finish()
	if err != nil {
		return ActivationPostValidatorSnapshotV4{}, err
	}
	return ActivationPostValidatorSnapshotV4{
		Code:            code,
		ProofStateRel32: proofAt,
	}, nil
}

func emitActivationSlotPostValidatorV4(e *nativeEmitterV2) {
	e.load(regR8, regBP, activationSlotV2)
	e.load(regAX, regR8, 0)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, -1)
	e.branch("invalid", 0x0f, 0x84)
	e.store(regBP, activationGenerationV2, regAX)
	for _, offset := range []int{16, 448} {
		e.load(regAX, regR8, offset)
		emitLocatorEqualLiteralV2(e, regAX, 0)
	}
	e.load(regAX, regR8, 264)
	emitLocatorEqualLiteralV2(e, regAX, 1)
	e.load(regAX, regR8, 280)
	emitLocatorEqualLiteralV2(
		e,
		regAX,
		uint64(actorprogram.EntryKindTaskV1-actorprogram.EntryKindActorV1),
	)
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
		emitLocatorNonzeroV2(e, regAX)
	}
	e.load(regAX, regR8, 8)
	e.store(regBP, activationLifecycleV2, regAX)
	e.mov(regDX, regAX)
	e.emit(0x48, 0xc1, 0xea, 0x10)
	e.arithmetic(7, regDX, 1)
	e.branch("invalid", 0x0f, 0x86)
	e.arithmetic(4, regAX, 0xffdf)
	e.load(regDX, workerRegisterV2, 24)
	emitLocatorNonzeroV2(e, regDX)
	e.arithmetic(7, regDX, 64)
	e.branch("invalid", 0x0f, 0x87)
	e.emit(0x48, 0xc1, 0xe2, 9)
	e.arithmetic(0, regDX, 4)
	emitWorkerEqualV2(e, regAX, regDX)
}

func PostValidatorActivationProofDigestV4() [32]byte {
	result, err := BuildActivationPostValidatorSnapshotV4(actorprogram.EntryKindTaskV1)
	if err != nil {
		panic(err)
	}
	return actorprogramDigestV4(result)
}

func actorprogramDigestV4(result ActivationPostValidatorSnapshotV4) [32]byte {
	wire := make([]byte, 4+len(result.Code))
	binary.LittleEndian.PutUint32(wire, result.ProofStateRel32)
	copy(wire[4:], result.Code)
	return sha256.Sum256(wire)
}
