package x64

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
