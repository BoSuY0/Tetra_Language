package linker

import (
	"bytes"
	"encoding/binary"
	"slices"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/pe"
)

func windowsUnwind(text []byte, entry int, symbols, exports map[string]int) []pe.UnwindFunction {
	bounds := make([]int, 0, 2+len(symbols)+len(exports))
	bounds = append(bounds, entry, len(text))
	for _, table := range []map[string]int{symbols, exports} {
		for _, start := range table {
			if start >= 0 && start < len(text) {
				bounds = append(bounds, start)
			}
		}
	}
	slices.Sort(bounds)
	bounds = slices.Compact(bounds)
	var info []pe.UnwindFunction
	for i, start := range bounds[:len(bounds)-1] {
		end := bounds[i+1]
		if row, ok := windowsPrologue(text[start:end]); ok {
			row.Start, row.End = uint32(start), uint32(end)
			info = append(info, row)
		}
	}
	return info
}

func windowsPrologue(code []byte) (pe.UnwindFunction, bool) {
	record := pe.UnwindFunction{}
	frame := &x64.Emitter{Win64Frame: true}
	frame.PushDebugFrame()
	if bytes.HasPrefix(code, frame.Buf) {
		offset := 0
		for i, reg := range x64.Win64FramePushes() {
			offset++
			if reg >= 8 {
				offset++
			}
			operation := reg << 4 // UWOP_PUSH_NONVOL
			if i == 7 {
				operation = 2 // UWOP_ALLOC_SMALL, eight-byte alignment slot
			}
			record.Codes = append(record.Codes, uint16(operation)<<8|uint16(offset))
		}
		record.Prologue = byte(len(frame.Buf))
		record.Codes = append(record.Codes, 3<<8|uint16(record.Prologue)) // UWOP_SET_FPREG
		record.FrameReg = 5                                               // RBP
		slices.Reverse(record.Codes)
		return record, true
	}
	// The loader entry and scalar trap runtime have a fixed call frame.
	if len(code) >= 7 && bytes.HasPrefix(code, []byte{0x48, 0x81, 0xec}) {
		size := binary.LittleEndian.Uint32(code[3:])
		if size == 40 || size == 56 {
			record.Prologue = 7
			record.Codes = []uint16{uint16(size/8-1)<<12 | 2<<8 | 7} // UWOP_ALLOC_SMALL
			return record, true
		}
	}
	return record, false
}
