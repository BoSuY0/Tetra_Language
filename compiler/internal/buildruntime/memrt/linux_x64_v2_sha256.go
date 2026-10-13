package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

// linuxX64MemorySha256Symbol is the hidden private SHA-256 routine used by
// the lifecycle freeze transaction and terminal publication. It never enters
// the provider contract: rdi = data, rsi = length, rdx = 32-byte output.
// Callee-saved registers are preserved; rax, rcx, rdx, rsi, rdi and r8..r11
// are clobbered.
const linuxX64MemorySha256Symbol = "__tetra_memrt_sha256_v1"

// The SHA-256 initial state and round constants live in the lifecycle
// read-only data after the profile and configuration records.
const (
	linuxX64MemorySha256InitialOffset = 768
	linuxX64MemorySha256RoundOffset   = 800
	linuxX64MemorySha256TableBytes    = 288
)

const (
	sha256FrameBytes   = 696
	sha256FrameW       = 0
	sha256FrameState   = 256
	sha256FramePad     = 288
	sha256FrameOut     = 416
	sha256FrameTotal   = 424
	sha256FrameCursor  = 432
	sha256FrameRemain  = 440
	sha256FrameShuffle = 448
	sha256FrameXMM     = 520
	sha256XMMCount     = 11
)

var linuxX64MemorySha256InitialState = [8]uint32{
	0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
	0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
}

var linuxX64MemorySha256RoundConstants = [64]uint32{
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1,
	0x923f82a4, 0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
	0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174, 0xe49b69c1, 0xefbe4786,
	0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147,
	0x06ca6351, 0x14292967, 0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
	0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b,
	0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a,
	0x5b9cca4f, 0x682e6ff3, 0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
	0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
}

// linuxX64MemorySha256Tables serialises the SHA-256 tables into rdata.
func linuxX64MemorySha256Tables(rdata []byte) {
	for i, word := range linuxX64MemorySha256InitialState {
		binary.LittleEndian.PutUint32(rdata[linuxX64MemorySha256InitialOffset+4*i:], word)
	}
	for i, word := range linuxX64MemorySha256RoundConstants {
		binary.LittleEndian.PutUint32(rdata[linuxX64MemorySha256RoundOffset+4*i:], word)
	}
}

func emitMemoryRuntimeRDataReloc(relocs *[]tobj.Reloc, at int, offset uint32) {
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32, At: uint32(at), Addend: offset,
	})
}

// sha256Reg numbers general registers the way ModRM does (r8..r15 = 8..15).
type sha256Reg byte

const (
	sha256Eax sha256Reg = 0
	sha256Ecx sha256Reg = 1
	sha256Edx sha256Reg = 2
	sha256Ebx sha256Reg = 3
	sha256Edi sha256Reg = 7
	sha256R8  sha256Reg = 8
	sha256R9  sha256Reg = 9
	sha256R10 sha256Reg = 10
	sha256R11 sha256Reg = 11
	sha256R12 sha256Reg = 12
	sha256R13 sha256Reg = 13
	sha256R14 sha256Reg = 14
	sha256R15 sha256Reg = 15
)

const (
	sha256OpAdd = 0x01
	sha256OpAnd = 0x21
	sha256OpXor = 0x31
	sha256OpMov = 0x89
)

func emitSha256Disp32(e *x64.Emitter, value int) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(value))
	e.Emit(raw[:]...)
}

// emitSha256RR emits a 32-bit "r/m, r" ALU form: op dst, src.
func emitSha256RR(e *x64.Emitter, op byte, dst, src sha256Reg) {
	rex := byte(0x40)
	if src >= 8 {
		rex |= 0x04
	}
	if dst >= 8 {
		rex |= 0x01
	}
	if rex != 0x40 {
		e.Emit(rex)
	}
	e.Emit(op, 0xc0|byte(src&7)<<3|byte(dst&7))
}

func emitSha256Unary(e *x64.Emitter, reg sha256Reg, op byte, modrm byte) {
	if reg >= 8 {
		e.Emit(0x41)
	}
	e.Emit(op, modrm|byte(reg&7))
}

func emitSha256RotateRight(e *x64.Emitter, reg sha256Reg, count byte) {
	emitSha256Unary(e, reg, 0xc1, 0xc8) // ror r32, imm8
	e.Emit(count)
}

func emitSha256ShiftRight(e *x64.Emitter, reg sha256Reg, count byte) {
	emitSha256Unary(e, reg, 0xc1, 0xe8) // shr r32, imm8
	e.Emit(count)
}

func emitSha256Not(e *x64.Emitter, reg sha256Reg) {
	emitSha256Unary(e, reg, 0xf7, 0xd0) // not r32
}

func emitSha256Bswap(e *x64.Emitter, reg sha256Reg) {
	if reg >= 8 {
		e.Emit(0x41)
	}
	e.Emit(0x0f, 0xc8|byte(reg&7))
}

// emitSha256RbpMem emits "op r32, [rbp+disp32]" (op 0x8b/0x03) or the store
// forms "op [rbp+disp32], r32" (op 0x89/0x01).
func emitSha256RbpMem(e *x64.Emitter, op byte, reg sha256Reg, disp int) {
	if reg >= 8 {
		e.Emit(0x44)
	}
	e.Emit(op, 0x85|byte(reg&7)<<3)
	emitSha256Disp32(e, disp)
}

func emitSha256JbRel32(e *x64.Emitter) int {
	e.Emit(0x0f, 0x82, 0x00, 0x00, 0x00, 0x00)
	return len(e.Buf) - 4
}

func emitSha256LeaRsiRsp(e *x64.Emitter) {
	e.Emit(0x48, 0x8d, 0x34, 0x24) // lea rsi, [rsp]
}

// emitMemoryRuntimeSha256 emits the hidden SHA-256 routine.
func emitMemoryRuntimeSha256(ctx memoryRuntimeLifecycleEmitter) {
	emitMemoryRuntimeSha256WithDispatch(ctx, true)
}

// allowHardware is a construction-time test seam. Production always probes
// CPUID once per digest. The choice is control flow only, with no stored flag.
func emitMemoryRuntimeSha256WithDispatch(ctx memoryRuntimeLifecycleEmitter, allowHardware bool) {
	e := ctx.e
	e.PushRbx()
	e.PushRbp()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(sha256FrameBytes)
	for reg := byte(0); reg < sha256XMMCount; reg++ {
		emitSha256XMMStack(e, false, reg, sha256FrameXMM+16*int(reg))
	}
	e.Emit(0x48, 0x89, 0x94, 0x24) // mov [rsp+out], rdx
	emitSha256Disp32(e, sha256FrameOut)
	e.Emit(0x48, 0x89, 0xb4, 0x24) // mov [rsp+total], rsi
	emitSha256Disp32(e, sha256FrameTotal)
	e.Emit(0x48, 0x89, 0xbc, 0x24) // mov [rsp+cursor], rdi
	emitSha256Disp32(e, sha256FrameCursor)
	e.Emit(0x48, 0x89, 0xb4, 0x24) // mov [rsp+remain], rsi
	emitSha256Disp32(e, sha256FrameRemain)
	emitMemoryRuntimeRDataReloc(
		ctx.relocs, e.LeaRaxRipDisp(), linuxX64MemorySha256InitialOffset,
	)
	for i := 0; i < 4; i++ {
		e.Emit(0x48, 0x8b, 0x88) // mov rcx, [rax+8i]
		emitSha256Disp32(e, 8*i)
		e.Emit(0x48, 0x89, 0x8c, 0x24) // mov [rsp+state+8i], rcx
		emitSha256Disp32(e, sha256FrameState+8*i)
	}
	// Working-frame endian mask; it never enters the hashed message or state.
	e.MovRaxImm64(0x0405060700010203)
	e.MovMem64RspDispRax(sha256FrameShuffle)
	e.MovRaxImm64(0x0c0d0e0f08090a0b)
	e.MovMem64RspDispRax(sha256FrameShuffle + 8)
	scalarAt := 0
	if allowHardware {
		scalarAt = emitSha256CPUFeatureBranch(e)
	} else {
		scalarAt = e.JmpRel32()
	}
	hardwareCalls := emitMemoryRuntimeSha256Digest(ctx)
	hardwareFinish := e.JmpRel32()
	patchMemoryRuntimeJump(e, scalarAt, len(e.Buf))
	scalarCalls := emitMemoryRuntimeSha256Digest(ctx)
	patchMemoryRuntimeJump(e, hardwareFinish, len(e.Buf))
	for reg := byte(0); reg < sha256XMMCount; reg++ {
		emitSha256XMMStack(e, true, reg, sha256FrameXMM+16*int(reg))
	}
	e.AddRspImm32(sha256FrameBytes)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbp()
	e.PopRbx()
	e.Ret()

	compressAt := len(e.Buf)
	for _, at := range scalarCalls {
		patchMemoryRuntimeJump(e, at, compressAt)
	}
	emitMemoryRuntimeSha256Compress(ctx)
	compressAt = len(e.Buf)
	for _, at := range hardwareCalls {
		patchMemoryRuntimeJump(e, at, compressAt)
	}
	emitMemoryRuntimeSha256CompressNI(ctx)
}

// Separate direct-call bodies keep selection stateless and expose both paths
// to the closed instruction replay. Padding and output serialization are shared.
func emitMemoryRuntimeSha256Digest(ctx memoryRuntimeLifecycleEmitter) []int {
	e := ctx.e
	var compressCalls []int
	loopAt := len(e.Buf)
	e.MovRaxFromRspDisp(sha256FrameRemain)
	e.CmpRaxImm32(64)
	tailAt := emitSha256JbRel32(e)
	e.Emit(0x48, 0x8b, 0xbc, 0x24) // mov rdi, [rsp+cursor]
	emitSha256Disp32(e, sha256FrameCursor)
	emitSha256LeaRsiRsp(e)
	compressCalls = append(compressCalls, e.CallRel32())
	e.Emit(0x48, 0x83, 0x84, 0x24) // add qword [rsp+cursor], 64
	emitSha256Disp32(e, sha256FrameCursor)
	e.Emit(64)
	e.Emit(0x48, 0x83, 0xac, 0x24) // sub qword [rsp+remain], 64
	emitSha256Disp32(e, sha256FrameRemain)
	e.Emit(64)
	patchMemoryRuntimeJump(e, e.JmpRel32(), loopAt)

	patchMemoryRuntimeJump(e, tailAt, len(e.Buf))
	e.XorEaxEax()
	for i := 0; i < 16; i++ {
		e.MovMem64RspDispRax(int32(sha256FramePad + 8*i))
	}
	e.MovRsiFromRspDisp(sha256FrameCursor)
	e.MovRcxFromRspDisp(sha256FrameRemain)
	e.LeaRdiRspDisp(sha256FramePad)
	e.Emit(0xf3, 0xa4)       // rep movsb
	e.Emit(0xc6, 0x07, 0x80) // mov byte [rdi], 0x80
	e.MovRaxFromRspDisp(sha256FrameTotal)
	e.ShlRaxImm8(3)
	e.Emit(0x48, 0x0f, 0xc8)       // bswap rax
	e.Emit(0x48, 0x83, 0xbc, 0x24) // cmp qword [rsp+remain], 56
	emitSha256Disp32(e, sha256FrameRemain)
	e.Emit(56)
	twoBlocksAt := e.JaeRel32()
	e.MovMem64RspDispRax(sha256FramePad + 56)
	e.LeaRdiRspDisp(sha256FramePad)
	emitSha256LeaRsiRsp(e)
	compressCalls = append(compressCalls, e.CallRel32())
	finishAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, twoBlocksAt, len(e.Buf))
	e.MovMem64RspDispRax(sha256FramePad + 120)
	e.LeaRdiRspDisp(sha256FramePad)
	emitSha256LeaRsiRsp(e)
	compressCalls = append(compressCalls, e.CallRel32())
	e.LeaRdiRspDisp(sha256FramePad + 64)
	emitSha256LeaRsiRsp(e)
	compressCalls = append(compressCalls, e.CallRel32())
	patchMemoryRuntimeJump(e, finishAt, len(e.Buf))
	e.MovRdxFromRspDisp(sha256FrameOut)
	for i := 0; i < 8; i++ {
		e.MovEaxFromRspDisp(int32(sha256FrameState + 4*i))
		emitSha256Bswap(e, sha256Eax)
		e.Emit(0x89, 0x82) // mov [rdx+4i], eax
		emitSha256Disp32(e, 4*i)
	}
	return compressCalls
}

// emitSha256CPUFeatureBranch restores RAX/RBX/RCX/RDX before its fallback
// branch. SHA-NI also uses SSSE3 and SSE4.1; every required bit is checked.
func emitSha256CPUFeatureBranch(e *x64.Emitter) int {
	e.Emit(0x50, 0x53, 0x51, 0x52) // push rax, rbx, rcx, rdx
	e.XorEaxEax()
	e.Emit(0x31, 0xc9, 0x0f, 0xa2) // xor ecx, ecx; cpuid leaf 0
	e.CmpEaxImm32(7)
	noLeaf := emitSha256JbRel32(e)
	e.MovEaxImm32(1)
	e.Emit(0x31, 0xc9, 0x0f, 0xa2) // cpuid leaf 1
	const required = 1<<19 | 1<<9
	e.Emit(0x81, 0xe1) // and ecx, SSSE3 | SSE4.1
	emitSha256Disp32(e, required)
	e.Emit(0x81, 0xf9) // cmp ecx, required
	emitSha256Disp32(e, required)
	noSSE := e.JnzRel32()
	e.MovEaxImm32(7)
	e.Emit(0x31, 0xc9, 0x0f, 0xa2) // cpuid leaf 7, subleaf 0
	e.Emit(0xf7, 0xc3)             // test ebx, SHA
	emitSha256Disp32(e, 1<<29)
	noSHA := e.JzRel32()
	e.XorEaxEax()
	e.CmpEaxImm32(1) // supported: ZF = 0
	restore := e.JmpRel32()
	for _, jump := range []int{noLeaf, noSSE, noSHA} {
		patchMemoryRuntimeJump(e, jump, len(e.Buf))
	}
	e.XorEaxEax() // unsupported: ZF = 1
	patchMemoryRuntimeJump(e, restore, len(e.Buf))
	e.Emit(0x5a, 0x59, 0x5b, 0x58) // pop rdx, rcx, rbx, rax; flags unchanged
	return e.JzRel32()
}

func emitSha256XMMStack(e *x64.Emitter, load bool, reg byte, disp int) {
	op := byte(0x7f)
	if load {
		op = 0x6f
	}
	e.Emit(0xf3)
	if reg >= 8 {
		e.Emit(0x44)
	}
	e.Emit(0x0f, op, 0x84|(reg&7)<<3, 0x24) // movdqu xmm, [rsp+disp32] or inverse
	emitSha256Disp32(e, disp)
}

func emitSha256XMMRR(e *x64.Emitter, prefix byte, opcode []byte, dst, src byte) {
	if prefix != 0 {
		e.Emit(prefix)
	}
	rex := byte(0x40)
	if dst >= 8 {
		rex |= 4
	}
	if src >= 8 {
		rex |= 1
	}
	if rex != 0x40 {
		e.Emit(rex)
	}
	e.Emit(opcode...)
	e.Emit(0xc0 | (dst&7)<<3 | (src & 7))
}

func emitSha256XMMMem(e *x64.Emitter, prefix, op, reg, base byte, disp int) {
	e.Emit(prefix)
	if reg >= 8 {
		e.Emit(0x44)
	}
	e.Emit(0x0f, op, 0x80|(reg&7)<<3|base)
	emitSha256Disp32(e, disp)
}

// One SHA-NI block uses only legacy XMM encodings, with no AVX/OSXSAVE
// dependency. All used XMM registers are saved by the digest entry. RDI is
// the block and RSI the working frame; only RAX is otherwise clobbered.
func emitMemoryRuntimeSha256CompressNI(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	rr := func(op byte, dst, src byte) {
		emitSha256XMMRR(e, 0x66, []byte{0x0f, op}, dst, src)
	}
	shuffle := func(reg, imm byte) {
		rr(0x70, reg, reg)
		e.Emit(imm)
	}
	align := func(dst, src, imm byte) {
		emitSha256XMMRR(e, 0x66, []byte{0x0f, 0x3a, 0x0f}, dst, src)
		e.Emit(imm)
	}
	blend := func(dst, src byte) {
		emitSha256XMMRR(e, 0x66, []byte{0x0f, 0x3a, 0x0e}, dst, src)
		e.Emit(0xf0)
	}
	sha := func(op, dst, src byte) {
		emitSha256XMMRR(e, 0, []byte{0x0f, 0x38, op}, dst, src)
	}
	emitSha256XMMMem(e, 0xf3, 0x6f, 8, 6, sha256FrameShuffle)
	for group := 0; group < 16; group++ {
		reg := byte(3 + group%4)
		if group < 4 {
			emitSha256XMMMem(e, 0xf3, 0x6f, reg, 7, 16*group)
			emitSha256XMMRR(e, 0x66, []byte{0x0f, 0x38, 0x00}, reg, 8) // pshufb
		} else {
			next := byte(3 + (group+1)%4)
			middle := byte(3 + (group+2)%4)
			previous := byte(3 + (group+3)%4)
			sha(0xcc, reg, next) // sha256msg1
			rr(0x6f, 7, previous)
			align(7, middle, 4)
			rr(0xfe, reg, 7)
			sha(0xcd, reg, previous) // sha256msg2
		}
		emitSha256XMMMem(e, 0xf3, 0x7f, reg, 6, sha256FrameW+16*group)
	}
	emitSha256XMMMem(e, 0xf3, 0x6f, 1, 6, sha256FrameState)
	emitSha256XMMMem(e, 0xf3, 0x6f, 2, 6, sha256FrameState+16)
	shuffle(1, 0xb1)
	shuffle(2, 0x1b)
	rr(0x6f, 7, 1)
	align(1, 2, 8)
	blend(2, 7)
	rr(0x6f, 9, 1)
	rr(0x6f, 10, 2)
	emitMemoryRuntimeRDataReloc(ctx.relocs, e.LeaRaxRipDisp(), linuxX64MemorySha256RoundOffset)
	for group := 0; group < 16; group++ {
		emitSha256XMMMem(e, 0xf3, 0x6f, 0, 6, sha256FrameW+16*group)
		emitSha256XMMMem(e, 0x66, 0xfe, 0, 0, 16*group) // paddd xmm0, [rax+K]
		sha(0xcb, 2, 1)                                 // sha256rnds2, implicit xmm0
		shuffle(0, 0x0e)
		sha(0xcb, 1, 2)
	}
	rr(0xfe, 1, 9)
	rr(0xfe, 2, 10)
	shuffle(1, 0x1b)
	shuffle(2, 0xb1)
	rr(0x6f, 7, 1)
	blend(1, 2)
	align(2, 7, 8)
	emitSha256XMMMem(e, 0xf3, 0x7f, 1, 6, sha256FrameState)
	emitSha256XMMMem(e, 0xf3, 0x7f, 2, 6, sha256FrameState+16)
	e.Ret()
}

// emitMemoryRuntimeSha256Compress emits one block compression: rdi = 64-byte
// block, rsi = frame base (W at 0, state at 256). rbp, rbx, r8..r15 and the
// argument registers are clobbered; the caller owns their preservation.
func emitMemoryRuntimeSha256Compress(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	e.Emit(0x48, 0x89, 0xf5) // mov rbp, rsi
	for i := 0; i < 16; i++ {
		e.Emit(0x8b, 0x87) // mov eax, [rdi+4i]
		emitSha256Disp32(e, 4*i)
		emitSha256Bswap(e, sha256Eax)
		emitSha256RbpMem(e, 0x89, sha256Eax, sha256FrameW+4*i)
	}
	for t := 16; t < 64; t++ {
		w := func(index int) int { return sha256FrameW + 4*index }
		emitSha256RbpMem(e, 0x8b, sha256Eax, w(t-15))
		emitSha256RR(e, sha256OpMov, sha256Ecx, sha256Eax)
		emitSha256RotateRight(e, sha256Eax, 7)
		emitSha256RotateRight(e, sha256Ecx, 18)
		emitSha256RR(e, sha256OpXor, sha256Eax, sha256Ecx)
		emitSha256RbpMem(e, 0x8b, sha256Ecx, w(t-15))
		emitSha256ShiftRight(e, sha256Ecx, 3)
		emitSha256RR(e, sha256OpXor, sha256Eax, sha256Ecx)
		emitSha256RbpMem(e, 0x8b, sha256Edx, w(t-2))
		emitSha256RR(e, sha256OpMov, sha256Ecx, sha256Edx)
		emitSha256RotateRight(e, sha256Edx, 17)
		emitSha256RotateRight(e, sha256Ecx, 19)
		emitSha256RR(e, sha256OpXor, sha256Edx, sha256Ecx)
		emitSha256RbpMem(e, 0x8b, sha256Ecx, w(t-2))
		emitSha256ShiftRight(e, sha256Ecx, 10)
		emitSha256RR(e, sha256OpXor, sha256Edx, sha256Ecx)
		emitSha256RR(e, sha256OpAdd, sha256Eax, sha256Edx)
		emitSha256RbpMem(e, 0x03, sha256Eax, w(t-16))
		emitSha256RbpMem(e, 0x03, sha256Eax, w(t-7))
		emitSha256RbpMem(e, 0x89, sha256Eax, w(t))
	}
	state := []sha256Reg{
		sha256Eax, sha256Ebx, sha256Ecx, sha256Edx,
		sha256R9, sha256R10, sha256R11, sha256R12,
	}
	for i, reg := range state {
		emitSha256RbpMem(e, 0x8b, reg, sha256FrameState+4*i)
	}
	emitMemoryRuntimeRDataReloc(
		ctx.relocs, e.LeaRsiRipDisp(), linuxX64MemorySha256RoundOffset,
	)
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	roundAt := len(e.Buf)
	// T1 = h + S1(e) + Ch(e, f, g) + K[t] + W[t] -> r13d
	emitSha256RR(e, sha256OpMov, sha256R13, sha256R9)
	emitSha256RotateRight(e, sha256R13, 6)
	emitSha256RR(e, sha256OpMov, sha256R14, sha256R9)
	emitSha256RotateRight(e, sha256R14, 11)
	emitSha256RR(e, sha256OpXor, sha256R13, sha256R14)
	emitSha256RR(e, sha256OpMov, sha256R14, sha256R9)
	emitSha256RotateRight(e, sha256R14, 25)
	emitSha256RR(e, sha256OpXor, sha256R13, sha256R14)
	emitSha256RR(e, sha256OpMov, sha256R14, sha256R9)
	emitSha256RR(e, sha256OpAnd, sha256R14, sha256R10)
	emitSha256RR(e, sha256OpMov, sha256R15, sha256R9)
	emitSha256Not(e, sha256R15)
	emitSha256RR(e, sha256OpAnd, sha256R15, sha256R11)
	emitSha256RR(e, sha256OpXor, sha256R14, sha256R15)
	emitSha256RR(e, sha256OpAdd, sha256R13, sha256R14)
	emitSha256RR(e, sha256OpAdd, sha256R13, sha256R12)
	e.Emit(0x46, 0x03, 0x2c, 0x86)       // add r13d, [rsi+r8*4]
	e.Emit(0x46, 0x03, 0x6c, 0x85, 0x00) // add r13d, [rbp+r8*4]
	// T2 = S0(a) + Maj(a, b, c) -> r14d
	emitSha256RR(e, sha256OpMov, sha256R14, sha256Eax)
	emitSha256RotateRight(e, sha256R14, 2)
	emitSha256RR(e, sha256OpMov, sha256R15, sha256Eax)
	emitSha256RotateRight(e, sha256R15, 13)
	emitSha256RR(e, sha256OpXor, sha256R14, sha256R15)
	emitSha256RR(e, sha256OpMov, sha256R15, sha256Eax)
	emitSha256RotateRight(e, sha256R15, 22)
	emitSha256RR(e, sha256OpXor, sha256R14, sha256R15)
	emitSha256RR(e, sha256OpMov, sha256R15, sha256Eax)
	emitSha256RR(e, sha256OpAnd, sha256R15, sha256Ebx)
	emitSha256RR(e, sha256OpMov, sha256Edi, sha256Eax)
	emitSha256RR(e, sha256OpAnd, sha256Edi, sha256Ecx)
	emitSha256RR(e, sha256OpXor, sha256R15, sha256Edi)
	emitSha256RR(e, sha256OpMov, sha256Edi, sha256Ebx)
	emitSha256RR(e, sha256OpAnd, sha256Edi, sha256Ecx)
	emitSha256RR(e, sha256OpXor, sha256R15, sha256Edi)
	emitSha256RR(e, sha256OpAdd, sha256R14, sha256R15)
	// Rotate the working variables.
	emitSha256RR(e, sha256OpMov, sha256R12, sha256R11)
	emitSha256RR(e, sha256OpMov, sha256R11, sha256R10)
	emitSha256RR(e, sha256OpMov, sha256R10, sha256R9)
	emitSha256RR(e, sha256OpMov, sha256R9, sha256Edx)
	emitSha256RR(e, sha256OpAdd, sha256R9, sha256R13)
	emitSha256RR(e, sha256OpMov, sha256Edx, sha256Ecx)
	emitSha256RR(e, sha256OpMov, sha256Ecx, sha256Ebx)
	emitSha256RR(e, sha256OpMov, sha256Ebx, sha256Eax)
	emitSha256RR(e, sha256OpMov, sha256Eax, sha256R13)
	emitSha256RR(e, sha256OpAdd, sha256Eax, sha256R14)
	e.Emit(0x49, 0xff, 0xc0)       // inc r8
	e.Emit(0x49, 0x83, 0xf8, 0x40) // cmp r8, 64
	patchMemoryRuntimeJump(e, emitSha256JbRel32(e), roundAt)
	for i, reg := range state {
		emitSha256RbpMem(e, 0x01, reg, sha256FrameState+4*i)
	}
	e.Ret()
}
