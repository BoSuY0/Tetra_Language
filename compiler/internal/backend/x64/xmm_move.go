package x64

// MovqXMMFromRax copies 64 raw bits from RAX to one of XMM0 through XMM7.
func (e *Emitter) MovqXMMFromRax(reg byte) {
	e.Emit(0x66, 0x48, 0x0f, 0x6e, 0xc0|reg<<3)
}

// MovqRaxFromXMM copies the low 64 bits of XMM0 through XMM7 to RAX.
func (e *Emitter) MovqRaxFromXMM(reg byte) {
	e.Emit(0x66, 0x48, 0x0f, 0x7e, 0xc0|reg<<3)
}
