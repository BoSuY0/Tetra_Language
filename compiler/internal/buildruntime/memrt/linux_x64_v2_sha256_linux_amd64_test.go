//go:build linux && amd64

package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64decode"
	_ "tetra_language/compiler/internal/backend/x64decode/xarchdecoder"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64Sha256InstructionsDecodeWithoutValidatorChanges(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
	}{
		{"CPUID", []byte{0x0f, 0xa2}},
		{"SHA256RNDS2", []byte{0x0f, 0x38, 0xcb, 0xd1}},
		{"SHA256MSG1", []byte{0x0f, 0x38, 0xcc, 0xdc}},
		{"SHA256MSG2", []byte{0x0f, 0x38, 0xcd, 0xde}},
	} {
		t.Run(test.name, func(t *testing.T) {
			inst, err := x64decode.Decode(test.code)
			if err != nil || inst.Len != len(test.code) || inst.Name != test.name ||
				inst.Op == x64decode.OpInvalid || inst.PCRel != 0 {
				t.Fatalf("decode %x = %+v, %v", test.code, inst, err)
			}
		})
	}
}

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
		pseudo(runtimeabi.MemoryTeardownPlanBytesV5),
	}
}

func TestLinuxX64Sha256DispatchPathsAndLifecyclePlan(t *testing.T) {
	configuration := sha256.Sum256([]byte("sha-ni lifecycle configuration test"))
	contract := sha256.Sum256([]byte("sha-ni lifecycle source contract test"))
	plan, err := runtimeabi.BuildMemoryTeardownPlanV5(1, 1, configuration,
		[]runtimeabi.MemrtTeardownEntryIdentityV1{
			{
				Stage:      runtimeabi.MemrtTeardownStageAllocatorAuthorityV1,
				SourceKind: runtimeabi.MemrtTeardownSourceAllocatorAuthorityV1,
				Base:       0x400000, Length: 4194304, Generation: 1,
				ConfigurationDigest: configuration, SourceContractDigest: contract,
			},
			{
				Stage:      runtimeabi.MemrtTeardownStageRootV1,
				SourceKind: runtimeabi.MemrtTeardownSourceRootV1,
				Base:       0x1000000, Length: 16384, Generation: 1,
				ConfigurationDigest: configuration, SourceContractDigest: contract,
			},
		})
	if err != nil {
		t.Fatal(err)
	}
	messages := append(sha256MessagesForTest(), plan.BytesV1())
	var want []byte
	for _, message := range messages {
		digest := sha256.Sum256(message)
		want = append(want, digest[:]...)
	}
	for _, test := range []struct {
		name          string
		allowHardware bool
	}{
		{"automatic", true},
		{"forced-scalar", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate, err := buildLinuxX64LifecycleCandidateObject()
			if err != nil {
				t.Fatal(err)
			}
			e := &x64.Emitter{Buf: candidate.Code}
			const symbol = "__tetra_memrt_sha256_dispatch_test"
			candidate.Symbols = append(candidate.Symbols, tobj.Symbol{
				Name: symbol, Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf)),
			})
			emitMemoryRuntimeSha256WithDispatch(memoryRuntimeLifecycleEmitter{
				e: e, relocs: &candidate.Relocs,
			}, test.allowHardware)
			candidate.Code = e.Buf
			path := linkLifecycleConcurrentBinaryForTest(t, addLifecycleRootProbeForTest(candidate),
				sha256MainObjectWithSymbolForTest(messages, symbol), "sha256-"+test.name)
			output, err := exec.Command(path).CombinedOutput()
			if err != nil {
				t.Fatalf("native digest or register preservation: %v; output=%x", err, output)
			}
			if !bytes.Equal(output, want) {
				for index, message := range messages {
					start := 32 * index
					if start+32 > len(output) || !bytes.Equal(output[start:start+32], want[start:start+32]) {
						t.Fatalf("message %d (length %d) digest mismatch: got=%x want=%x",
							index, len(message), output, want)
					}
				}
				t.Fatalf("digest output length = %d, want %d", len(output), len(want))
			}
			t.Logf("%s: %d digests, including canonical %d-byte lifecycle plan; "+
				"preserved XMM0..10 and callee-saved GPRs",
				test.name, len(messages), len(plan.BytesV1()))
		})
	}
}

func TestLinuxX64Sha256FeatureProbePreservesCPUIDRegisters(t *testing.T) {
	candidate, err := buildLinuxX64LifecycleCandidateObject()
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	emitWorkerTestPrologue(e)
	registers := []byte{0, 3, 1, 2}
	for _, reg := range registers {
		emitSha256TestRegisterImmediate(e, reg, sha256RegisterMarkerForTest(reg))
	}
	scalarAt := emitSha256CPUFeatureBranch(e)
	e.SubRspImm32(8)
	e.Emit(0xc6, 0x04, 0x24, 1) // one-byte SHA-NI capability result
	readyAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, scalarAt, len(e.Buf))
	e.SubRspImm32(8)
	e.Emit(0xc6, 0x04, 0x24, 0)
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	var failures []int
	// Compare RAX last because the comparisons below use it as a scratch register.
	e.Emit(0x48, 0x89, 0xc7) // keep restored rax in rdi
	for _, reg := range []byte{3, 1, 2, 7} {
		marker := reg
		if reg == 7 {
			marker = 0
		}
		e.MovRaxImm64(sha256RegisterMarkerForTest(marker))
		e.Emit(0x48, 0x39, 0xc0|reg)
		ok := e.JzRel32()
		emitLifecycleFailureForTest(e, 99, &failures)
		patchMemoryRuntimeJump(e, ok, len(e.Buf))
	}
	e.MovEaxImm32(1)
	e.MovEdiImm32(1)
	e.Emit(0x48, 0x89, 0xe6)
	e.MovEdxImm32(1)
	e.Syscall()
	e.XorEaxEax()
	done := len(e.Buf)
	for _, at := range failures {
		patchMemoryRuntimeJump(e, at, done)
	}
	e.AddRspImm32(8)
	emitWorkerTestRestoreAndReturn(e)
	path := linkLifecycleConcurrentBinaryForTest(t, addLifecycleRootProbeForTest(candidate),
		memoryRuntimeMainObjectForTest(e.Buf, nil), "sha256-cpuid-preservation")
	output, err := exec.Command(path).CombinedOutput()
	if err != nil || len(output) != 1 || output[0] > 1 {
		t.Fatalf("CPUID preservation/capability: %v; output=%x", err, output)
	}
	t.Logf("native SHA-NI+SSE4.1+SSSE3 capability = %d; CPUID RAX/RBX/RCX/RDX preserved", output[0])
}

func sha256RegisterMarkerForTest(reg byte) uint64 {
	return 0xa50e39cd710b2600 | uint64(reg)
}

func emitSha256TestRegisterImmediate(e *x64.Emitter, reg byte, value uint64) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	e.Emit(rex, 0xb8|(reg&7))
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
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
	return sha256MainObjectWithSymbolForTest(messages, linuxX64MemorySha256Symbol)
}

func sha256MainObjectWithSymbolForTest(messages [][]byte, symbol string) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(256)
	e.Emit(0x48, 0x89, 0xe8) // mov rax, rbp: the caller's incoming callee-saved value
	e.MovMem64RspDispRax(240)
	type pending struct {
		at      int
		message int
	}
	var leas []pending
	for index, message := range messages {
		for reg := byte(0); reg < sha256XMMCount; reg++ {
			for lane := 0; lane < 2; lane++ {
				e.MovRaxImm64(sha256XMMMarkerForTest(reg, lane))
				e.MovMem64RspDispRax(int32(32 + 16*int(reg) + 8*lane))
			}
			emitSha256XMMStack(e, true, reg, 32+16*int(reg))
		}
		for _, reg := range []byte{3, 5, 12, 13, 14, 15} {
			emitSha256TestRegisterImmediate(e, reg, sha256RegisterMarkerForTest(reg))
		}
		e.Emit(0x48, 0x8d, 0x3d, 0, 0, 0, 0) // lea rdi, [rip+message]
		leas = append(leas, pending{at: len(e.Buf) - 4, message: index})
		e.MovEsiImm32(uint32(len(message)))
		e.Emit(0x48, 0x8d, 0x14, 0x24) // lea rdx, [rsp]
		emitRuntimeCallForTest(e, &relocs, symbol)
		for reg := byte(0); reg < sha256XMMCount; reg++ {
			emitSha256XMMStack(e, false, reg, 32+16*int(reg))
			for lane := 0; lane < 2; lane++ {
				e.MovRaxImm64(sha256XMMMarkerForTest(reg, lane))
				e.MovRcxFromRspDisp(int32(32 + 16*int(reg) + 8*lane))
				e.Emit(0x48, 0x39, 0xc8)
				ok := e.JzRel32()
				emitLifecycleFailureForTest(e, uint32(200+reg), &doneJumps)
				patchMemoryRuntimeJump(e, ok, len(e.Buf))
			}
		}
		for _, reg := range []byte{3, 5, 12, 13, 14, 15} {
			e.MovRaxImm64(sha256RegisterMarkerForTest(reg))
			rex := byte(0x48)
			if reg >= 8 {
				rex |= 1
			}
			e.Emit(rex, 0x39, 0xc0|(reg&7))
			ok := e.JzRel32()
			emitLifecycleFailureForTest(e, uint32(220+reg), &doneJumps)
			patchMemoryRuntimeJump(e, ok, len(e.Buf))
		}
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
	e.Emit(0x48, 0x8b, 0xac, 0x24) // restore incoming rbp without changing the result
	emitSha256Disp32(e, 240)
	e.AddRspImm32(256)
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

func sha256XMMMarkerForTest(reg byte, lane int) uint64 {
	return 0x1020304050607080 ^ uint64(reg)<<40 ^ uint64(lane)<<56
}
