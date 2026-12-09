package arm64

import (
	"encoding/binary"
	"fmt"
)

type assembler struct {
	text []byte
}

const (
	sp  = 31
	xzr = 31
	t0  = 9
	t1  = 10
	t2  = 11
	t3  = 12
	t4  = 13
)

func (a *assembler) emit(word uint32) int {
	at := len(a.text)
	a.text = binary.LittleEndian.AppendUint32(a.text, word)
	return at
}

func (a *assembler) constant(reg uint32, value uint64) {
	a.emit(0xd2800000 | uint32(value&0xffff)<<5 | reg) // movz
	for half := uint32(1); half < 4; half++ {
		bits := uint32(value>>(16*half)) & 0xffff
		if bits != 0 {
			a.emit(0xf2800000 | half<<21 | bits<<5 | reg) // movk
		}
	}
}

func (a *assembler) move(to, from uint32) {
	if to != from {
		a.emit(0xaa0003e0 | from<<16 | to) // orr to, xzr, from
	}
}

// addImmediate uses the immediate form, which permits SP as a source or result.
func (a *assembler) addImmediate(to, from uint32, delta int) {
	base := uint32(0x91000000)
	if delta < 0 {
		base, delta = 0xd1000000, -delta
	}
	if high := uint32(delta >> 12); high != 0 {
		a.emit(base | 1<<22 | high<<10 | from<<5 | to)
		from = to
	}
	if low := uint32(delta) & 0xfff; low != 0 || from != to {
		a.emit(base | low<<10 | from<<5 | to)
	}
}

// loadStore emits an unsigned scaled offset. The caller bounds frame offsets.
func (a *assembler) loadStore(load bool, bytes int, reg, base uint32, offset int) {
	op := map[int]uint32{1: 0x39000000, 2: 0x79000000, 4: 0xb9000000, 8: 0xf9000000}[bytes]
	if load {
		op |= 0x00400000
	}
	a.emit(op | uint32(offset/bytes)<<10 | base<<5 | reg)
}

func (a *assembler) compare(rn, rm, size uint32) {
	a.emit(size | 0x6b00001f | rm<<16 | rn<<5)
}

func (a *assembler) setIf(reg, cond uint32) {
	a.emit(0x1a9f07e0 | (cond^1)<<12 | reg)
}

func (a *assembler) branch(condition uint32) int {
	return a.emit(0x54000000 | condition)
}

func (a *assembler) jump() int { return a.emit(0x14000000) }
func (a *assembler) call() int { return a.emit(0x94000000) }

func (a *assembler) patchBranch(at, to int) error {
	if at < 0 || at > len(a.text)-4 || at%4 != 0 || to < 0 || to%4 != 0 {
		return fmt.Errorf("invalid ARM64 branch offset")
	}
	word := binary.LittleEndian.Uint32(a.text[at:])
	delta := int64(to-at) / 4
	switch {
	case word&0x7c000000 == 0x14000000:
		if delta < -(1<<25) || delta >= 1<<25 {
			return fmt.Errorf("ARM64 branch target out of range")
		}
		word |= uint32(delta) & 0x03ffffff
	case word&0xff000010 == 0x54000000 || word&0x7e000000 == 0x34000000:
		if delta < -(1<<18) || delta >= 1<<18 {
			return fmt.Errorf("ARM64 conditional branch target out of range")
		}
		word |= (uint32(delta) & 0x7ffff) << 5
	default:
		return fmt.Errorf("invalid ARM64 branch encoding")
	}
	binary.LittleEndian.PutUint32(a.text[at:], word)
	return nil
}

func (a *assembler) fmovToFP(fp, gpr uint32, wide bool) {
	op := uint32(0x1e270000) // fmov sD, wN
	if wide {
		op = 0x9e670000 // fmov dD, xN
	}
	a.emit(op | gpr<<5 | fp)
}

func (a *assembler) fmovFromFP(gpr, fp uint32, wide bool) {
	op := uint32(0x1e260000) // fmov wD, sN
	if wide {
		op = 0x9e660000 // fmov xD, dN
	}
	a.emit(op | fp<<5 | gpr)
}
