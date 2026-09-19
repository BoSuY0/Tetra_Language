//go:build linux && amd64

package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

func sha256MessagesForTest() [][]byte {
	pseudo := func(n int) []byte {
		out := make([]byte, n)
		state := uint32(0x9e3779b9)
		for i := range out {
			state = state*1664525 + 1013904223
			out[i] = byte(state >> 24)
		}
		return out
	}
	return [][]byte{
		nil,
		[]byte("abc"),
		bytes.Repeat([]byte{'a'}, 55),
		bytes.Repeat([]byte{'b'}, 56),
		bytes.Repeat([]byte{'c'}, 63),
		bytes.Repeat([]byte{'d'}, 64),
		bytes.Repeat([]byte{'e'}, 65),
		pseudo(1000),
		pseudo(4109),
	}
}

func TestLinuxX64Sha256RoutineMatchesCryptoSha256(t *testing.T) {
	candidate, err := buildLinuxX64LifecycleCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64LifecycleCandidateObject: %v", err)
	}
	messages := sha256MessagesForTest()
	path := linkLifecycleConcurrentBinaryForTest(
		t, addLifecycleRootProbeForTest(candidate), sha256MainObjectForTest(messages),
		"sha256-routine",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	if runErr != nil {
		t.Fatalf("sha256 run = %v, output=%x", runErr, output)
	}
	var want []byte
	for _, message := range messages {
		digest := sha256.Sum256(message)
		want = append(want, digest[:]...)
	}
	if !bytes.Equal(output, want) {
		t.Fatalf("sha256 output = %x, want %x", output, want)
	}
}

// sha256MainObjectForTest hashes every message with the hidden routine and
// writes each digest to stdout; a failed write exits with its failure code.
func sha256MainObjectForTest(messages [][]byte) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	type pending struct {
		at      int
		message int
	}
	var leas []pending
	for index, message := range messages {
		e.Emit(0x48, 0x8d, 0x3d, 0, 0, 0, 0) // lea rdi, [rip+message]
		leas = append(leas, pending{at: len(e.Buf) - 4, message: index})
		e.MovEsiImm32(uint32(len(message)))
		e.Emit(0x48, 0x8d, 0x14, 0x24) // lea rdx, [rsp]
		emitRuntimeCallForTest(e, &relocs, linuxX64MemorySha256Symbol)
		e.MovEdiImm32(1)
		e.Emit(0x48, 0x8d, 0x34, 0x24) // lea rsi, [rsp]
		e.MovEdxImm32(32)
		e.MovEaxImm32(1) // write
		e.Syscall()
		e.CmpRaxImm32(32)
		written := e.JzRel32()
		emitLifecycleFailureForTest(e, uint32(180+index), &doneJumps)
		patchRuntimeJumpForTest(e, written)
	}
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(32)
	emitWorkerTestRestoreAndReturn(e)
	offsets := make([]int, len(messages))
	for index, message := range messages {
		offsets[index] = len(e.Buf)
		e.Emit(message...)
	}
	for _, lea := range leas {
		binary.LittleEndian.PutUint32(
			e.Buf[lea.at:], uint32(offsets[lea.message]-(lea.at+4)),
		)
	}
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
