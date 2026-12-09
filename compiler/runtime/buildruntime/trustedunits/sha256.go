package trustedunits

import "encoding/binary"

const (
	runtimeTrustedSHA256ScheduleOffsetV1 = 0
	runtimeTrustedSHA256StateOffsetV1    = 256
	runtimeTrustedSHA256PaddingOffsetV1  = 288
	runtimeTrustedSHA256DataOffsetV1     = 416
	runtimeTrustedSHA256RemainOffsetV1   = 424
	runtimeTrustedSHA256OutputOffsetV1   = 432
	runtimeTrustedSHA256LengthOffsetV1   = 440
	runtimeTrustedSHA256StackBytesV1     = 480
)

const (
	runtimeTrustedX64RAXV1 = iota
	runtimeTrustedX64RCXV1
	runtimeTrustedX64RDXV1
	runtimeTrustedX64RBXV1
	runtimeTrustedX64RSPV1
	runtimeTrustedX64RBPV1
	runtimeTrustedX64RSIV1
	runtimeTrustedX64RDIV1
	runtimeTrustedX64R8V1
	runtimeTrustedX64R9V1
	runtimeTrustedX64R10V1
	runtimeTrustedX64R11V1
	runtimeTrustedX64R12V1
	runtimeTrustedX64R13V1
	runtimeTrustedX64R14V1
	runtimeTrustedX64R15V1
)

var runtimeTrustedSHA256InitialV1 = [...]uint32{
	0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
	0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
}

var runtimeTrustedSHA256RoundV1 = [...]uint32{
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5,
	0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
	0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
	0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
	0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc,
	0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7,
	0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
	0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
	0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
	0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3,
	0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5,
	0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
	0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
}

// buildRuntimeTrustedSHA256V1 returns a freestanding SysV-amd64 SHA-256
// function. Its internal ABI is (data:rdi, bytes:rsi, digest32:rdx) -> eax=0.
// The function does not call another function and preserves all callee-saved
// registers. It is embedded only inside an authenticated trusted runtime unit.
func buildRuntimeTrustedSHA256V1() ([]byte, error) {
	emitter := runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	e := runtimeTrustedSHA256X64EmitterV1{gate: &emitter}

	e.push(runtimeTrustedX64RBPV1)
	e.push(runtimeTrustedX64RBXV1)
	e.push(runtimeTrustedX64R12V1)
	e.push(runtimeTrustedX64R13V1)
	e.push(runtimeTrustedX64R14V1)
	e.push(runtimeTrustedX64R15V1)
	e.sub64Imm32(runtimeTrustedX64RSPV1, runtimeTrustedSHA256StackBytesV1)
	e.mov64(runtimeTrustedX64RBPV1, runtimeTrustedX64RSPV1)
	e.store64(runtimeTrustedX64RSPV1, runtimeTrustedSHA256DataOffsetV1, runtimeTrustedX64RDIV1)
	e.store64(runtimeTrustedX64RSPV1, runtimeTrustedSHA256RemainOffsetV1, runtimeTrustedX64RSIV1)
	e.store64(runtimeTrustedX64RSPV1, runtimeTrustedSHA256OutputOffsetV1, runtimeTrustedX64RDXV1)
	e.store64(runtimeTrustedX64RSPV1, runtimeTrustedSHA256LengthOffsetV1, runtimeTrustedX64RSIV1)
	for index, value := range runtimeTrustedSHA256InitialV1 {
		e.mov32Imm(runtimeTrustedX64R14V1, value)
		e.store32(
			runtimeTrustedX64RSPV1,
			runtimeTrustedSHA256StateOffsetV1+index*4,
			runtimeTrustedX64R14V1,
		)
	}

	emitter.label("sha256_full_block")
	e.load64(runtimeTrustedX64R12V1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256DataOffsetV1)
	e.load64(runtimeTrustedX64R13V1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256RemainOffsetV1)
	e.cmp64Imm8(runtimeTrustedX64R13V1, 64)
	emitter.jb("sha256_padding")
	emitter.call("sha256_compress")
	e.add64Imm32(runtimeTrustedX64R12V1, 64)
	e.sub64Imm32(runtimeTrustedX64R13V1, 64)
	e.store64(runtimeTrustedX64RSPV1, runtimeTrustedSHA256DataOffsetV1, runtimeTrustedX64R12V1)
	e.store64(runtimeTrustedX64RSPV1, runtimeTrustedSHA256RemainOffsetV1, runtimeTrustedX64R13V1)
	emitter.jmp("sha256_full_block")

	emitter.label("sha256_padding")
	e.lea64(runtimeTrustedX64RDIV1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256PaddingOffsetV1)
	e.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	e.mov32Imm(runtimeTrustedX64RCXV1, 16)
	emitter.code = append(emitter.code, 0xf3, 0x48, 0xab) // rep stosq
	e.load64(runtimeTrustedX64RSIV1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256DataOffsetV1)
	e.mov64(runtimeTrustedX64RCXV1, runtimeTrustedX64R13V1)
	e.lea64(runtimeTrustedX64RDIV1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256PaddingOffsetV1)
	emitter.code = append(emitter.code, 0xf3, 0xa4)       // rep movsb
	emitter.code = append(emitter.code, 0xc6, 0x07, 0x80) // mov byte [rdi],0x80
	e.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256LengthOffsetV1)
	e.shift64Imm8(runtimeTrustedX64RAXV1, 4, 3) // shl rax,3
	e.bswap64(runtimeTrustedX64RAXV1)
	e.cmp64Imm8(runtimeTrustedX64R13V1, 55)
	emitter.ja("sha256_two_padding_blocks")
	e.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedSHA256PaddingOffsetV1+56,
		runtimeTrustedX64RAXV1,
	)
	e.lea64(runtimeTrustedX64R12V1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256PaddingOffsetV1)
	emitter.call("sha256_compress")
	emitter.jmp("sha256_output")

	emitter.label("sha256_two_padding_blocks")
	e.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedSHA256PaddingOffsetV1+120,
		runtimeTrustedX64RAXV1,
	)
	e.lea64(runtimeTrustedX64R12V1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256PaddingOffsetV1)
	emitter.call("sha256_compress")
	e.add64Imm32(runtimeTrustedX64R12V1, 64)
	emitter.call("sha256_compress")

	emitter.label("sha256_output")
	e.load64(runtimeTrustedX64R12V1, runtimeTrustedX64RSPV1, runtimeTrustedSHA256OutputOffsetV1)
	for index := range runtimeTrustedSHA256InitialV1 {
		e.load32(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedSHA256StateOffsetV1+index*4,
		)
		e.bswap32(runtimeTrustedX64RAXV1)
		e.store32(runtimeTrustedX64R12V1, index*4, runtimeTrustedX64RAXV1)
	}
	e.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	e.add64Imm32(runtimeTrustedX64RSPV1, runtimeTrustedSHA256StackBytesV1)
	e.pop(runtimeTrustedX64R15V1)
	e.pop(runtimeTrustedX64R14V1)
	e.pop(runtimeTrustedX64R13V1)
	e.pop(runtimeTrustedX64R12V1)
	e.pop(runtimeTrustedX64RBXV1)
	e.pop(runtimeTrustedX64RBPV1)
	emitter.code = append(emitter.code, 0xc3)
	emitter.label("sha256_compress")
	e.emitBlockV1(runtimeTrustedX64R12V1, runtimeTrustedX64RBPV1)
	emitter.code = append(emitter.code, 0xc3)
	if err := emitter.patch(); err != nil {
		return nil, err
	}
	return emitter.code, nil
}

type runtimeTrustedSHA256X64EmitterV1 struct {
	gate *runtimeTrustedGateEmitterV1
}

func (emitter runtimeTrustedSHA256X64EmitterV1) emitBlockV1(base, stackBase int) {
	for index := 0; index < 16; index++ {
		emitter.load32(runtimeTrustedX64R15V1, base, index*4)
		emitter.bswap32(runtimeTrustedX64R15V1)
		emitter.store32(
			stackBase,
			runtimeTrustedSHA256ScheduleOffsetV1+index*4,
			runtimeTrustedX64R15V1,
		)
	}
	for index := 16; index < 64; index++ {
		emitter.load32(runtimeTrustedX64R14V1, stackBase, (index-15)*4)
		emitter.rotate32Imm8(runtimeTrustedX64R14V1, 7)
		emitter.load32(runtimeTrustedX64R15V1, stackBase, (index-15)*4)
		emitter.rotate32Imm8(runtimeTrustedX64R15V1, 18)
		emitter.xor32(runtimeTrustedX64R14V1, runtimeTrustedX64R15V1)
		emitter.load32(runtimeTrustedX64RAXV1, stackBase, (index-15)*4)
		emitter.shift32Imm8(runtimeTrustedX64RAXV1, 5, 3)
		emitter.xor32(runtimeTrustedX64R14V1, runtimeTrustedX64RAXV1)
		emitter.add32Mem(runtimeTrustedX64R14V1, stackBase, (index-16)*4)

		emitter.load32(runtimeTrustedX64R15V1, stackBase, (index-2)*4)
		emitter.rotate32Imm8(runtimeTrustedX64R15V1, 17)
		emitter.load32(runtimeTrustedX64RAXV1, stackBase, (index-2)*4)
		emitter.rotate32Imm8(runtimeTrustedX64RAXV1, 19)
		emitter.xor32(runtimeTrustedX64R15V1, runtimeTrustedX64RAXV1)
		emitter.load32(runtimeTrustedX64RAXV1, stackBase, (index-2)*4)
		emitter.shift32Imm8(runtimeTrustedX64RAXV1, 5, 10)
		emitter.xor32(runtimeTrustedX64R15V1, runtimeTrustedX64RAXV1)
		emitter.add32(runtimeTrustedX64R14V1, runtimeTrustedX64R15V1)
		emitter.add32Mem(runtimeTrustedX64R14V1, stackBase, (index-7)*4)
		emitter.store32(stackBase, index*4, runtimeTrustedX64R14V1)
	}

	state := []int{
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedX64R9V1,
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R11V1,
	}
	for index, register := range state {
		emitter.load32(register, stackBase, runtimeTrustedSHA256StateOffsetV1+index*4)
	}
	for round, constant := range runtimeTrustedSHA256RoundV1 {
		a, b, c, d := state[0], state[1], state[2], state[3]
		e, f, g, h := state[4], state[5], state[6], state[7]

		emitter.mov32(runtimeTrustedX64R14V1, e)
		emitter.rotate32Imm8(runtimeTrustedX64R14V1, 6)
		emitter.mov32(runtimeTrustedX64R15V1, e)
		emitter.rotate32Imm8(runtimeTrustedX64R15V1, 11)
		emitter.xor32(runtimeTrustedX64R14V1, runtimeTrustedX64R15V1)
		emitter.mov32(runtimeTrustedX64R15V1, e)
		emitter.rotate32Imm8(runtimeTrustedX64R15V1, 25)
		emitter.xor32(runtimeTrustedX64R14V1, runtimeTrustedX64R15V1)
		emitter.add32(runtimeTrustedX64R14V1, h)
		emitter.mov32(runtimeTrustedX64R15V1, f)
		emitter.xor32(runtimeTrustedX64R15V1, g)
		emitter.and32(runtimeTrustedX64R15V1, e)
		emitter.xor32(runtimeTrustedX64R15V1, g)
		emitter.add32(runtimeTrustedX64R14V1, runtimeTrustedX64R15V1)
		emitter.add32Imm32(runtimeTrustedX64R14V1, constant)
		emitter.add32Mem(runtimeTrustedX64R14V1, stackBase, round*4)
		emitter.add32(d, runtimeTrustedX64R14V1)

		emitter.mov32(h, a)
		emitter.rotate32Imm8(h, 2)
		emitter.mov32(runtimeTrustedX64R15V1, a)
		emitter.rotate32Imm8(runtimeTrustedX64R15V1, 13)
		emitter.xor32(h, runtimeTrustedX64R15V1)
		emitter.mov32(runtimeTrustedX64R15V1, a)
		emitter.rotate32Imm8(runtimeTrustedX64R15V1, 22)
		emitter.xor32(h, runtimeTrustedX64R15V1)
		emitter.store32(stackBase, round*4, h)
		emitter.mov32(h, a)
		emitter.and32(h, b)
		emitter.mov32(runtimeTrustedX64R15V1, a)
		emitter.and32(runtimeTrustedX64R15V1, c)
		emitter.xor32(h, runtimeTrustedX64R15V1)
		emitter.mov32(runtimeTrustedX64R15V1, b)
		emitter.and32(runtimeTrustedX64R15V1, c)
		emitter.xor32(h, runtimeTrustedX64R15V1)
		emitter.add32Mem(h, stackBase, round*4)
		emitter.add32(h, runtimeTrustedX64R14V1)
		state = []int{h, a, b, c, d, e, f, g}
	}
	for index, register := range state {
		emitter.add32Mem(register, stackBase, runtimeTrustedSHA256StateOffsetV1+index*4)
		emitter.store32(stackBase, runtimeTrustedSHA256StateOffsetV1+index*4, register)
	}
}

func (emitter runtimeTrustedSHA256X64EmitterV1) rex(w bool, reg, index, base int) {
	value := byte(0x40)
	if w {
		value |= 0x08
	}
	if reg >= 8 {
		value |= 0x04
	}
	if index >= 8 {
		value |= 0x02
	}
	if base >= 8 {
		value |= 0x01
	}
	if value != 0x40 {
		emitter.gate.code = append(emitter.gate.code, value)
	}
}

func (emitter runtimeTrustedSHA256X64EmitterV1) modRM(mod, reg, rm int) {
	emitter.gate.code = append(emitter.gate.code, byte(mod<<6|(reg&7)<<3|(rm&7)))
}

func (emitter runtimeTrustedSHA256X64EmitterV1) memoryDisp32(
	opcode byte,
	w bool,
	reg, base, disp int,
) {
	emitter.rex(w, reg, 0, base)
	emitter.gate.code = append(emitter.gate.code, opcode)
	emitter.modRM(2, reg, base)
	if base&7 == runtimeTrustedX64RSPV1 {
		emitter.gate.code = append(emitter.gate.code, 0x24)
	}
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, uint32(int32(disp)))
}

func (emitter runtimeTrustedSHA256X64EmitterV1) push(register int) {
	if register >= 8 {
		emitter.gate.code = append(emitter.gate.code, 0x41)
	}
	emitter.gate.code = append(emitter.gate.code, byte(0x50|register&7))
}

func (emitter runtimeTrustedSHA256X64EmitterV1) pop(register int) {
	if register >= 8 {
		emitter.gate.code = append(emitter.gate.code, 0x41)
	}
	emitter.gate.code = append(emitter.gate.code, byte(0x58|register&7))
}

func (emitter runtimeTrustedSHA256X64EmitterV1) mov32(destination, source int) {
	emitter.rex(false, source, 0, destination)
	emitter.gate.code = append(emitter.gate.code, 0x89)
	emitter.modRM(3, source, destination)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) mov64(destination, source int) {
	emitter.rex(true, source, 0, destination)
	emitter.gate.code = append(emitter.gate.code, 0x89)
	emitter.modRM(3, source, destination)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) mov32Imm(register int, value uint32) {
	emitter.rex(false, 0, 0, register)
	emitter.gate.code = append(emitter.gate.code, byte(0xb8|register&7))
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, value)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) load32(destination, base, disp int) {
	emitter.memoryDisp32(0x8b, false, destination, base, disp)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) load64(destination, base, disp int) {
	emitter.memoryDisp32(0x8b, true, destination, base, disp)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) store32(base, disp, source int) {
	emitter.memoryDisp32(0x89, false, source, base, disp)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) store64(base, disp, source int) {
	emitter.memoryDisp32(0x89, true, source, base, disp)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) lea64(destination, base, disp int) {
	emitter.memoryDisp32(0x8d, true, destination, base, disp)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) register32(opcode byte, destination, source int) {
	emitter.rex(false, source, 0, destination)
	emitter.gate.code = append(emitter.gate.code, opcode)
	emitter.modRM(3, source, destination)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) add32(destination, source int) {
	emitter.register32(0x01, destination, source)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) xor32(destination, source int) {
	emitter.register32(0x31, destination, source)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) and32(destination, source int) {
	emitter.register32(0x21, destination, source)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) add32Mem(destination, base, disp int) {
	emitter.memoryDisp32(0x03, false, destination, base, disp)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) groupImm32(
	w bool,
	group, register int,
	value uint32,
) {
	emitter.rex(w, 0, 0, register)
	emitter.gate.code = append(emitter.gate.code, 0x81)
	emitter.modRM(3, group, register)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, value)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) add32Imm32(register int, value uint32) {
	emitter.groupImm32(false, 0, register, value)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) add64Imm32(register, value int) {
	emitter.groupImm32(true, 0, register, uint32(int32(value)))
}

func (emitter runtimeTrustedSHA256X64EmitterV1) sub64Imm32(register, value int) {
	emitter.groupImm32(true, 5, register, uint32(int32(value)))
}

func (emitter runtimeTrustedSHA256X64EmitterV1) groupShift32(register, group int, count byte) {
	emitter.rex(false, 0, 0, register)
	emitter.gate.code = append(emitter.gate.code, 0xc1)
	emitter.modRM(3, group, register)
	emitter.gate.code = append(emitter.gate.code, count)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) rotate32Imm8(register int, count byte) {
	emitter.groupShift32(register, 1, count)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) shift32Imm8(register, group int, count byte) {
	emitter.groupShift32(register, group, count)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) shift64Imm8(register, group int, count byte) {
	emitter.rex(true, 0, 0, register)
	emitter.gate.code = append(emitter.gate.code, 0xc1)
	emitter.modRM(3, group, register)
	emitter.gate.code = append(emitter.gate.code, count)
}

func (emitter runtimeTrustedSHA256X64EmitterV1) bswap32(register int) {
	emitter.rex(false, 0, 0, register)
	emitter.gate.code = append(emitter.gate.code, 0x0f, byte(0xc8|register&7))
}

func (emitter runtimeTrustedSHA256X64EmitterV1) bswap64(register int) {
	emitter.rex(true, 0, 0, register)
	emitter.gate.code = append(emitter.gate.code, 0x0f, byte(0xc8|register&7))
}

func (emitter runtimeTrustedSHA256X64EmitterV1) cmp64Imm8(register int, value byte) {
	emitter.rex(true, 0, 0, register)
	emitter.gate.code = append(emitter.gate.code, 0x83)
	emitter.modRM(3, 7, register)
	emitter.gate.code = append(emitter.gate.code, value)
}
