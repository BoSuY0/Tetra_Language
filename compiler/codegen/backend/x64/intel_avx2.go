package x64

func (e *Emitter) VpadddYmm0Ymm0FromR8RcxScale4() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xc1, 0x7d, 0xfe, 0x04, 0x88)
}

func (e *Emitter) VpsubdYmm0Ymm0FromR8RcxScale4() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xc1, 0x7d, 0xfa, 0x04, 0x88)
}

func (e *Emitter) VpmulldYmm0Ymm0FromR8RcxScale4() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xc2, 0x7d, 0x40, 0x04, 0x88)
}

// VmovdquYmm0FromR9Rcx emits vmovdqu ymm0,[r9+rcx].
func (e *Emitter) VmovdquYmm0FromR9Rcx() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC4, 0xC1, 0x7E, 0x6F, 0x04, 0x09)
}

// VmovdquRdiRcxFromYmm0 emits vmovdqu [rdi+rcx],ymm0.
func (e *Emitter) VmovdquRdiRcxFromYmm0() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC5, 0xFE, 0x7F, 0x04, 0x0F)
}

// VmovdquYmm0FromR9RcxScale4 emits vmovdqu ymm0,[r9+rcx*4].
func (e *Emitter) VmovdquYmm0FromR9RcxScale4() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC4, 0xC1, 0x7E, 0x6F, 0x04, 0x89)
}

// VmovdquR9RcxScale4FromYmm0 emits vmovdqu [r9+rcx*4],ymm0.
func (e *Emitter) VmovdquR9RcxScale4FromYmm0() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC4, 0xC1, 0x7E, 0x7F, 0x04, 0x89)
}

// VpbroadcastdYmm1FromXmm1 emits vpbroadcastd ymm1,xmm1.
func (e *Emitter) VpbroadcastdYmm1FromXmm1() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC4, 0xE2, 0x7D, 0x58, 0xC9)
}

// VpadddYmm0Ymm0Ymm1 emits vpaddd ymm0,ymm0,ymm1.
func (e *Emitter) VpadddYmm0Ymm0Ymm1() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC5, 0xFD, 0xFE, 0xC1)
}

// VpadddYmm1Ymm1Ymm0 emits vpaddd ymm1,ymm1,ymm0.
func (e *Emitter) VpadddYmm1Ymm1Ymm0() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC5, 0xF5, 0xFE, 0xC8)
}

// Vextracti128Xmm0Ymm1High emits vextracti128 xmm0,ymm1,1.
func (e *Emitter) Vextracti128Xmm0Ymm1High() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC4, 0xE3, 0x7D, 0x39, 0xC8, 0x01)
}

// VpadddXmm1Xmm1Xmm0 emits vpaddd xmm1,xmm1,xmm0.
func (e *Emitter) VpadddXmm1Xmm1Xmm0() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC5, 0xF1, 0xFE, 0xC8)
}

// VpxorYmm0Ymm0Ymm0 emits vpxor ymm0,ymm0,ymm0.
func (e *Emitter) VpxorYmm0Ymm0Ymm0() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC5, 0xFD, 0xEF, 0xC0)
}

// VpxorYmm1Ymm1Ymm1 emits vpxor ymm1,ymm1,ymm1.
func (e *Emitter) VpxorYmm1Ymm1Ymm1() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC5, 0xF5, 0xEF, 0xC9)
}

// Vzeroupper clears the upper halves of YMM registers before code returns to
// an SSE-only path or crosses a call boundary.
func (e *Emitter) Vzeroupper() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xC5, 0xF8, 0x77)
}

func (e *Emitter) AVX2PackedI32Column(reg byte, offset int32, store bool) {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xc1, 0x7e,
		packedColumnOpcode(store), packedColumnModRM(reg), 0x89)
	e.emitPackedColumnDisplacement(offset)
}

func (e *Emitter) AVX2ExtendI32Column(reg, width byte, offset int32, signed bool) {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xc2, 0x7d,
		extendI32Opcode(width, signed), packedColumnModRM(reg), compactColumnSIB(width))
	e.emitPackedColumnDisplacement(offset)
}

func (e *Emitter) AVX2PackedI32Splat(reg byte) {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc5, 0xf9, 0x6e, packedRegisterModRM(reg, 0))
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xe2, 0x7d, 0x58, packedRegisterModRM(reg, reg))
}

func (e *Emitter) AVX2PackedI32Binary(op PackedI32Op, dst, left, right byte) {
	source := (15-left)<<3 | 5
	if op == PackedI32Mul {
		e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xe2, source,
			byte(op), packedRegisterModRM(dst, right))
		return
	}
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc5, source|0x80,
		byte(op), packedRegisterModRM(dst, right))
}

func (e *Emitter) insertStackI32Chunk256(out, chunk byte) {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xe3, (15-out)<<3|5,
		0x38, packedRegisterModRM(out, 2), chunk) // vinserti128
}

func (e *Emitter) extractStackI32Chunk256(chunk byte) {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc4, 0xe3, 0x7d, 0x39,
		0xc2, chunk) // vextracti128 xmm2, ymm0
}

func (e *Emitter) gatherStackDWords(reg byte, offset int32) {
	e.avxStackXMM(reg, offset, false)
	e.avxStackXMM(3, offset+16, false)
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc5, 0x80|(15-reg)<<3, 0xc6,
		packedRegisterModRM(reg, 3), 0x88) // vshufps
}

func (e *Emitter) zeroStackDWordPadding() {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc5, 0xd9, 0xef, 0xe4) // vpxor xmm4
}

func (e *Emitter) scatterStackDWords(reg byte, offset int32) {
	source := 0x81 | (15-reg)<<3
	// The zero dwords in xmm4 become the upper halves of the result slots.
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc5, source, 0x6a, 0xdc)
	e.avxStackXMM(3, offset+16, true)
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc5, source, 0x62, 0xdc)
	e.avxStackXMM(3, offset, true)
}

func (e *Emitter) avxStackXMM(reg byte, offset int32, store bool) {
	e.emitISA(EmittedISARequirementIntelAVX2, 0xc5, 0xfa, packedColumnOpcode(store),
		packedColumnModRM(reg), 0x24)
	e.emitPackedColumnDisplacement(offset)
}
