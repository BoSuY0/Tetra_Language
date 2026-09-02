package x64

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
