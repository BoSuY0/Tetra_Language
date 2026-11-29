//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

const activationFixtureProofV4 = uint64(0xa00000)

func TestActivationPostValidatorV4NativeDispatchAndProof(t *testing.T) {
	v3 := activationCodeForTestV2(t, actorprogram.EntryKindTaskV1)
	contradiction := newActivationFixtureV2(t, actorprogram.EntryKindTaskV1, 0, 1, 11, 29, 77)
	activationPutV2(contradiction.slot, 264, 1)
	// This is the committed V3 contradiction: its fresh snapshot rejects the
	// exact state that its own leaf requires immediately afterwards.
	runActivationNativeV2(t, v3, contradiction, false)

	post, err := BuildActivationPostValidatorSnapshotV4(actorprogram.EntryKindTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name     string
		dispatch uint64
		proof    uint64
		valid    bool
	}{
		{"exact_validator_state", 1, runtimeabi.TaskOwnerValidatorProofPublishedV4, true},
		{"terminal_recheck", 1, runtimeabi.TaskOwnerValidatorProofConsumedV4, true},
		{"dispatch_zero", 0, runtimeabi.TaskOwnerValidatorProofPublishedV4, false},
		{"dispatch_two", 2, runtimeabi.TaskOwnerValidatorProofPublishedV4, false},
		{"nonvalidator_write", 1, runtimeabi.TaskOwnerValidatorProofConstructedV4, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newActivationFixtureV2(
				t,
				actorprogram.EntryKindTaskV1,
				0,
				1,
				11,
				29,
				77,
			)
			activationPutV2(fixture.slot, 264, test.dispatch)
			runPostValidatorActivationNativeV4(t, post, fixture, test.proof, test.valid)
		})
	}
}

func TestActivationPostValidatorV4ReplayIdentity(t *testing.T) {
	first, err := BuildActivationPostValidatorSnapshotV4(actorprogram.EntryKindTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildActivationPostValidatorSnapshotV4(actorprogram.EntryKindTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Code, second.Code) ||
		first.ProofStateRel32 != second.ProofStateRel32 ||
		first.ProofStateRel32 == 0 ||
		PostValidatorActivationProofDigestV4() == ([32]byte{}) {
		t.Fatal("post-validator activation replay identity differs")
	}
	for _, kind := range []actorprogram.EntryKindV1{
		0,
		actorprogram.EntryKindActorV1,
		3,
	} {
		result, buildErr := BuildActivationPostValidatorSnapshotV4(kind)
		if buildErr == nil || result.Code != nil {
			t.Fatalf("post-validator activation accepted kind %d", kind)
		}
	}
}

func runPostValidatorActivationNativeV4(
	t *testing.T,
	helper ActivationPostValidatorSnapshotV4,
	fixture activationFixtureV2,
	proof uint64,
	valid bool,
) {
	t.Helper()
	e := &nativeEmitterV2{}
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(reg, 0x1928374655aa0000+uint64(reg))
	}
	e.imm64(15, activationFixtureWorkerV2)
	e.imm64(regDI, activationFixtureLocatorV2)
	e.branch("helper", 0xe8)
	outputs := []struct {
		reg   int
		value uint64
	}{
		{regAX, 0}, {regR8, 0}, {9, 0}, {10, 0}, {11, 0}, {regDX, 0},
	}
	if valid {
		outputs[0].value = uint64(fixture.program)
		outputs[1].value = binary.LittleEndian.Uint64(fixture.ticket[:8])
		outputs[2].value = binary.LittleEndian.Uint64(fixture.slot[8:16])
		outputs[3].value = fixture.slotAddress
		outputs[4].value = fixture.ticketAddress
		outputs[5].value = binary.LittleEndian.Uint64(fixture.slot[:8])
	}
	for _, output := range outputs {
		e.imm64(regCX, output.value)
		e.cmp(output.reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	if valid {
		e.imm64(regDX, activationFixtureProofV4)
		e.load(regAX, regDX, runtimeabi.TaskOwnerValidatorProofOffsetV4)
		e.imm64(regCX, runtimeabi.TaskOwnerValidatorProofConsumedV4)
		e.cmp(regAX, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(regCX, 0x1928374655aa0000+uint64(reg))
		e.cmp(reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.imm64(regCX, activationFixtureWorkerV2)
	e.cmp(15, regCX)
	e.branch("failure", 0x0f, 0x85)
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("helper")
	helperAt := len(e.code)
	code := append([]byte(nil), helper.Code...)
	field := helperAt + int(helper.ProofStateRel32)
	delta := int64(activationFixtureProofV4) - int64(0x401000+field+4)
	binary.LittleEndian.PutUint32(code[helper.ProofStateRel32:], uint32(int32(delta)))
	e.code = append(e.code, code...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	proofState := make([]byte, runtimeabi.TaskOwnerNativeStateBytesV3)
	activationPutV2(proofState, runtimeabi.TaskOwnerValidatorProofOffsetV4, proof)
	image := nativePostValidatorELFV4(code, []nativePayloadForTestV2{
		{activationFixtureLocatorV2, fixture.page},
		{fixture.slotAddress, fixture.slot},
		{fixture.ticketAddress, fixture.ticket},
		{activationFixtureWorkerV2, fixture.worker},
	}, proofState)
	path := filepath.Join(t.TempDir(), "activation-post-validator-v4")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil || err != nil || len(output) != 0 {
		t.Fatalf("native post-validator valid=%v timeout=%v error=%v output=%q",
			valid, ctx.Err(), err, output)
	}
}

func nativePostValidatorELFV4(
	code []byte,
	readOnly []nativePayloadForTestV2,
	proof []byte,
) []byte {
	image := make([]byte, 4096+len(code))
	copy(image[4096:], code)
	type segment struct {
		flags  uint32
		offset uint64
		base   uint64
		bytes  uint64
	}
	segments := []segment{{5, 0, 0x400000, uint64(len(image))}}
	appendSegment := func(flags uint32, base uint64, payload []byte) {
		offset := ((len(image) + 4095) &^ 4095) + int(base&4095)
		image = append(image, make([]byte, offset-len(image)+len(payload))...)
		copy(image[offset:], payload)
		segments = append(segments, segment{
			flags: flags, offset: uint64(offset), base: base, bytes: uint64(len(payload)),
		})
	}
	for _, payload := range readOnly {
		appendSegment(4, payload.base, payload.data)
	}
	appendSegment(6, activationFixtureProofV4, proof)
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], 0x401000)
	binary.LittleEndian.PutUint64(image[32:40], 64)
	binary.LittleEndian.PutUint16(image[52:54], 64)
	binary.LittleEndian.PutUint16(image[54:56], 56)
	binary.LittleEndian.PutUint16(image[56:58], uint16(len(segments)))
	for index, item := range segments {
		header := image[64+index*56:][:56]
		binary.LittleEndian.PutUint32(header[0:4], 1)
		binary.LittleEndian.PutUint32(header[4:8], item.flags)
		binary.LittleEndian.PutUint64(header[8:16], item.offset)
		binary.LittleEndian.PutUint64(header[16:24], item.base)
		binary.LittleEndian.PutUint64(header[24:32], item.base)
		binary.LittleEndian.PutUint64(header[32:40], item.bytes)
		binary.LittleEndian.PutUint64(header[40:48], item.bytes)
		binary.LittleEndian.PutUint64(header[48:56], 4096)
	}
	return image
}
