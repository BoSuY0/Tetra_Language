package actorprogramrt

import (
	"encoding/binary"
	"fmt"
	"math"
)

const (
	regAX = 0
	regCX = 1
	regDX = 2
	regSP = 4
	regBP = 5
	regSI = 6
	regDI = 7
	regR8 = 8
)

type nativePatchV2 struct {
	offset int
	label  string
}

// nativeEmitterV2 owns only private helper bytes. It emits no symbol, import,
// relocation, indirect branch or runtime capability.
type nativeEmitterV2 struct {
	code    []byte
	labels  map[string]int
	patches []nativePatchV2
}

func (e *nativeEmitterV2) emit(raw ...byte) {
	e.code = append(e.code, raw...)
}

func (e *nativeEmitterV2) u32(value uint32) {
	e.code = binary.LittleEndian.AppendUint32(e.code, value)
}

func (e *nativeEmitterV2) rex(wide bool, reg, base int) {
	value := byte(0x40 | ((reg >> 3) << 2) | (base >> 3))
	if wide {
		value |= 8
	}
	if value != 0x40 {
		e.emit(value)
	}
}

func (e *nativeEmitterV2) register(opcode byte, wide bool, dst, src int) {
	e.rex(wide, src, dst)
	e.emit(opcode, byte(0xc0|(src&7)<<3|(dst&7)))
}

func (e *nativeEmitterV2) mov(dst, src int) {
	e.register(0x89, true, dst, src)
}

func (e *nativeEmitterV2) cmp(left, right int) {
	e.register(0x39, true, left, right)
}

func (e *nativeEmitterV2) imm64(dst int, value uint64) {
	e.rex(true, 0, dst)
	e.emit(byte(0xb8 | dst&7))
	e.code = binary.LittleEndian.AppendUint64(e.code, value)
}

func (e *nativeEmitterV2) imm32(dst int, value uint32) {
	e.rex(false, 0, dst)
	e.emit(byte(0xb8 | dst&7))
	e.u32(value)
}

func (e *nativeEmitterV2) memory(opcode byte, wide bool, reg, base, offset int) {
	e.rex(wide, reg, base)
	e.emit(opcode, byte(0x80|(reg&7)<<3|(base&7)))
	if base&7 == regSP {
		e.emit(0x24)
	}
	e.u32(uint32(int32(offset)))
}

func (e *nativeEmitterV2) load(dst, base, offset int) {
	e.memory(0x8b, true, dst, base, offset)
}

func (e *nativeEmitterV2) store(base, offset, src int) {
	e.memory(0x89, true, src, base, offset)
}

func (e *nativeEmitterV2) lea(dst, base, offset int) {
	e.memory(0x8d, true, dst, base, offset)
}

func (e *nativeEmitterV2) arithmetic(group, reg int, value int32) {
	e.rex(true, 0, reg)
	e.emit(0x81, byte(0xc0|group<<3|reg&7))
	e.u32(uint32(value))
}

func (e *nativeEmitterV2) label(name string) {
	if e.labels == nil {
		e.labels = make(map[string]int)
	}
	if _, exists := e.labels[name]; exists {
		panic("duplicate private native label: " + name)
	}
	e.labels[name] = len(e.code)
}

func (e *nativeEmitterV2) branch(label string, opcode ...byte) {
	e.emit(opcode...)
	e.patches = append(e.patches, nativePatchV2{offset: len(e.code), label: label})
	e.u32(0)
}

func (e *nativeEmitterV2) finish() ([]byte, error) {
	for _, patch := range e.patches {
		target, ok := e.labels[patch.label]
		if !ok {
			return nil, fmt.Errorf("P68 helper: missing label %q", patch.label)
		}
		delta := int64(target) - int64(patch.offset+4)
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			return nil, fmt.Errorf("P68 helper: rel32 exceeds signed range")
		}
		binary.LittleEndian.PutUint32(e.code[patch.offset:patch.offset+4], uint32(int32(delta)))
	}
	return append([]byte(nil), e.code...), nil
}
