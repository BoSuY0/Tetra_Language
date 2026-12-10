package x64

func (e *Emitter) VpadddZmm0Zmm0FromR8RcxScale4() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xd1, 0x7d, 0x48, 0xfe, 0x04, 0x88)
}

func (e *Emitter) VpsubdZmm0Zmm0FromR8RcxScale4() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xd1, 0x7d, 0x48, 0xfa, 0x04, 0x88)
}

func (e *Emitter) VpmulldZmm0Zmm0FromR8RcxScale4() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xd2, 0x7d, 0x48, 0x40, 0x04, 0x88)
}

// VpxordZmm0Zmm0Zmm0 emits vpxord zmm0,zmm0,zmm0.
func (e *Emitter) VpxordZmm0Zmm0Zmm0() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xF1, 0x7D, 0x48, 0xEF, 0xC0)
}

// VpxordZmm1Zmm1Zmm1 emits vpxord zmm1,zmm1,zmm1.
func (e *Emitter) VpxordZmm1Zmm1Zmm1() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xF1, 0x75, 0x48, 0xEF, 0xC9)
}

// Vmovdqu32Zmm0FromR9Rcx emits vmovdqu32 zmm0,[r9+rcx].
func (e *Emitter) Vmovdqu32Zmm0FromR9Rcx() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xD1, 0x7E, 0x48, 0x6F, 0x04, 0x09)
}

// Vmovdqu32RdiRcxFromZmm0 emits vmovdqu32 [rdi+rcx],zmm0.
func (e *Emitter) Vmovdqu32RdiRcxFromZmm0() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xF1, 0x7E, 0x48, 0x7F, 0x04, 0x0F)
}

// VpbroadcastdZmm1FromXmm1 emits vpbroadcastd zmm1,xmm1.
func (e *Emitter) VpbroadcastdZmm1FromXmm1() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xF2, 0x7D, 0x48, 0x58, 0xC9)
}

// Vmovdqu32Zmm0FromR9RcxScale4 emits vmovdqu32 zmm0,[r9+rcx*4].
func (e *Emitter) Vmovdqu32Zmm0FromR9RcxScale4() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xD1, 0x7E, 0x48, 0x6F, 0x04, 0x89)
}

// VpadddZmm0Zmm0Zmm1 emits vpaddd zmm0,zmm0,zmm1.
func (e *Emitter) VpadddZmm0Zmm0Zmm1() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xF1, 0x7D, 0x48, 0xFE, 0xC1)
}

// VpadddZmm1Zmm1Zmm0 emits vpaddd zmm1,zmm1,zmm0.
func (e *Emitter) VpadddZmm1Zmm1Zmm0() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xF1, 0x75, 0x48, 0xFE, 0xC8)
}

// Vmovdqu32R9RcxScale4FromZmm0 emits vmovdqu32 [r9+rcx*4],zmm0.
func (e *Emitter) Vmovdqu32R9RcxScale4FromZmm0() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xD1, 0x7E, 0x48, 0x7F, 0x04, 0x89)
}

// Vextracti64x4Ymm0Zmm1High emits vextracti64x4 ymm0,zmm1,1.
func (e *Emitter) Vextracti64x4Ymm0Zmm1High() {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xF3, 0xFD, 0x48, 0x3B, 0xC8, 0x01)
}

func (e *Emitter) AVX512FPackedI32Column(reg byte, offset int32, store bool) {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xd1, 0x7e, 0x48,
		packedColumnOpcode(store), packedColumnModRM(reg), 0x89)
	e.emitPackedColumnDisplacement(offset)
}

func (e *Emitter) AVX512FExtendI32Column(reg, width byte, offset int32, signed bool) {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xd2, 0x7d, 0x48,
		extendI32Opcode(width, signed), packedColumnModRM(reg), compactColumnSIB(width))
	e.emitPackedColumnDisplacement(offset)
}

func (e *Emitter) AVX512FPackedI32Splat(reg byte) {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xf2, 0x7d, 0x48, 0x7c,
		packedRegisterModRM(reg, 0))
}

func (e *Emitter) AVX512FPackedI32Binary(op PackedI32Op, dst, left, right byte) {
	opcodeMap := byte(0xf1)
	if op == PackedI32Mul {
		opcodeMap = 0xf2
	}
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, opcodeMap, (15-left)<<3|5, 0x48,
		byte(op), packedRegisterModRM(dst, right))
}

func (e *Emitter) insertStackI32Chunk512(out, chunk byte) {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xf3, (15-out)<<3|5, 0x48,
		0x38, packedRegisterModRM(out, 2), chunk) // vinserti32x4
}

func (e *Emitter) extractStackI32Chunk512(chunk byte) {
	e.emitISA(EmittedISARequirementIntelAVX512F, 0x62, 0xf3, 0x7d, 0x48, 0x39,
		0xc2, chunk) // vextracti32x4 xmm2, zmm0
}
