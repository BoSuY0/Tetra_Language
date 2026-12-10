package x64

// The compact column address is [r9 + rcx*width + disp32]. Each load
// reads exactly one byte or word per output lane.
func (e *Emitter) SSE2ExtendI32Column(reg, width byte, offset int32, signed bool) {
	sib := compactColumnSIB(width)
	shift := byte(16)
	if width == 1 {
		e.Emit(0x66, 0x41, 0x0f, 0x6e, packedColumnModRM(reg), sib) // movd
		shift = 24
	} else {
		e.Emit(0xf3, 0x41, 0x0f, 0x7e, packedColumnModRM(reg), sib) // movq
	}
	e.emitPackedColumnDisplacement(offset)
	if width == 1 {
		e.Emit(0x66, 0x0f, 0x60, packedRegisterModRM(reg, reg)) // punpcklbw
	}
	// Duplicate the lane into the high bits, then shift it down.
	e.Emit(0x66, 0x0f, 0x61, packedRegisterModRM(reg, reg)) // punpcklwd
	op := byte(2)                                           // psrld
	if signed {
		op = 4 // psrad
	}
	e.Emit(0x66, 0x0f, 0x72, packedRegisterModRM(op, reg), shift)
}

func (e *Emitter) SSE41ExtendI32Column(reg, width byte, offset int32, signed bool) {
	e.requireISA(EmittedISARequirementIntelSSE41)
	e.Emit(0x66, 0x41, 0x0f, 0x38,
		extendI32Opcode(width, signed), packedColumnModRM(reg), compactColumnSIB(width))
	e.emitPackedColumnDisplacement(offset)
}

func compactColumnSIB(width byte) byte {
	switch width {
	case 1:
		return 0x09
	case 2:
		return 0x49
	default:
		panic("invalid compact column width")
	}
}

func extendI32Opcode(width byte, signed bool) byte {
	op := byte(0x21) // pmovsxbd
	if width == 2 {
		op += 2 // pmovsxwd
	}
	if !signed {
		op += 0x10 // pmovzxbd or pmovzxwd
	}
	return op
}
