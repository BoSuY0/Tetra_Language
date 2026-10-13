package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
)

const ActorProgramTargetNoteBytesV3 = 224
const ActorProgramTargetNoteSymbolV3 = "__tetra_actor_program_target_note_v3"
const ActorProgramTargetNoteSectionV3 = ".note.tetra.actor.program.v3"
const ActorProgramTargetNoteDomainV3 = "tetra.actor-program-target-note.linux-x64.v3\x00"

// TargetNoteJoinV3 describes the independently authenticated shape table and
// final capability union. Nonzero digest values alone cannot prove either.
type TargetNoteJoinV3 struct {
	CallShapeTableDigest  DigestV1
	CapabilityUnionDigest DigestV1
	CallShapeRowCount     uint32
}

type ActorProgramTargetNoteV3 struct {
	ActorEntryABIDigest     DigestV1
	IntegratedRuntimeDigest DigestV1
	CallShapeTableDigest    DigestV1
	RegistryDigest          DigestV1
	PlanDigest              DigestV1
	CapabilityUnionDigest   DigestV1
	CallShapeRowCount       uint32
	RegistryRowCount        uint32
	Digest                  DigestV1
	raw                     [ActorProgramTargetNoteBytesV3]byte
}

func (note ActorProgramTargetNoteV3) Bytes() []byte {
	return append([]byte(nil), note.raw[:]...)
}

// BuildActorProgramTargetNoteV3 joins canonical P61 and successor plan payloads.
// The caller must separately authenticate the shape table, union, provider and
// leaf provenance. No construction or parse operation installs a runtime permit.
func BuildActorProgramTargetNoteV3(
	registry RegistryV1, plan DispatchPlanV3, binding DispatchBindingV3, join TargetNoteJoinV3,
) (ActorProgramTargetNoteV3, error) {
	if err := ValidateDispatchPlanV3(registry, plan, binding); err != nil {
		return ActorProgramTargetNoteV3{}, err
	}
	parsed, err := validatedDispatchRegistryV2(registry)
	if err != nil {
		return ActorProgramTargetNoteV3{}, err
	}
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return ActorProgramTargetNoteV3{}, err
	}
	runtimeDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok {
		return ActorProgramTargetNoteV3{}, fmt.Errorf("P68 note v3: missing Actor runtime authority")
	}
	raw := make([]byte, ActorProgramTargetNoteBytesV3)
	binary.LittleEndian.PutUint32(raw, 3)
	binary.LittleEndian.PutUint32(raw[4:], ActorProgramTargetNoteBytesV3)
	binary.LittleEndian.PutUint32(raw[8:], TargetIDV1)
	copy(raw[16:48], authority.ActorEntryABIDigest[:])
	copy(raw[48:80], runtimeDigest[:])
	copy(raw[80:112], join.CallShapeTableDigest[:])
	copy(raw[112:144], parsed.Header.RegistryDigest[:])
	copy(raw[144:176], plan.PlanDigest[:])
	copy(raw[176:208], join.CapabilityUnionDigest[:])
	binary.LittleEndian.PutUint32(raw[208:], join.CallShapeRowCount)
	binary.LittleEndian.PutUint32(raw[212:], parsed.Header.RowCount)
	return ParseActorProgramTargetNoteV3(raw)
}

// ParseActorProgramTargetNoteV3 checks schema and global authorities only.
// ValidateActorProgramTargetNoteV3 additionally checks the supplied payload join.
func ParseActorProgramTargetNoteV3(raw []byte) (ActorProgramTargetNoteV3, error) {
	if len(raw) != ActorProgramTargetNoteBytesV3 || binary.LittleEndian.Uint32(raw) != 3 ||
		binary.LittleEndian.Uint32(raw[4:]) != ActorProgramTargetNoteBytesV3 ||
		binary.LittleEndian.Uint32(raw[8:]) != TargetIDV1 ||
		!allZeroV1(raw[12:16]) || !allZeroV1(raw[216:224]) {
		return ActorProgramTargetNoteV3{}, fmt.Errorf("P68 note v3: schema mismatch")
	}
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return ActorProgramTargetNoteV3{}, err
	}
	runtimeDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok || !bytes.Equal(raw[16:48], authority.ActorEntryABIDigest[:]) ||
		!bytes.Equal(raw[48:80], runtimeDigest[:]) {
		return ActorProgramTargetNoteV3{}, fmt.Errorf("P68 note v3: stale global authority")
	}
	note := ActorProgramTargetNoteV3{
		CallShapeRowCount: binary.LittleEndian.Uint32(raw[208:]),
		RegistryRowCount:  binary.LittleEndian.Uint32(raw[212:]),
	}
	if note.CallShapeRowCount == 0 || note.CallShapeRowCount > 65535 ||
		note.RegistryRowCount > MaxRowsV1 {
		return ActorProgramTargetNoteV3{}, fmt.Errorf("P68 note v3: invalid row counts")
	}
	fields := []*DigestV1{&note.ActorEntryABIDigest, &note.IntegratedRuntimeDigest,
		&note.CallShapeTableDigest, &note.RegistryDigest, &note.PlanDigest, &note.CapabilityUnionDigest}
	for i, field := range fields {
		copy(field[:], raw[16+i*32:48+i*32])
		if zeroDigestV1(*field) {
			return ActorProgramTargetNoteV3{}, fmt.Errorf("P68 note v3: zero digest %d", i)
		}
	}
	copy(note.raw[:], raw)
	note.Digest = digestWithDomainV1(sha256.Sum256, ActorProgramTargetNoteDomainV3, raw)
	return note, nil
}

func ValidateActorProgramTargetNoteV3(
	raw []byte, registry RegistryV1, plan DispatchPlanV3,
	binding DispatchBindingV3, join TargetNoteJoinV3,
) error {
	want, err := BuildActorProgramTargetNoteV3(registry, plan, binding, join)
	if err != nil {
		return err
	}
	if !bytes.Equal(raw, want.raw[:]) {
		return fmt.Errorf("P68 note v3: payload join mismatch")
	}
	return nil
}
