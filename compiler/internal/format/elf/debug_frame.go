package elf

import (
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/debuginfo"
)

type DebugSymbol struct {
	Name        string
	Start, Size int
}

type DebugInfo struct {
	Functions            []debuginfo.Function
	Symbols              []DebugSymbol
	Main                 string
	framesAt, framesSize int
	fixes                []debugFrameFix
}

type debugFrameFix struct {
	field, target int
}

// ReserveFrames appends CFI to the mapped read-only segment before the
// linker computes the data and BSS addresses. Use field-relative pointers so
// the bytes work for both a fixed image and a relocated PIE.
func (d *DebugInfo) ReserveFrames(rdata []byte) ([]byte, error) {
	d.framesAt = alignUp(len(rdata), 8)
	d.fixes = nil
	out := append(rdata, make([]byte, d.framesAt-len(rdata))...)
	cie := len(out)
	out = binary.LittleEndian.AppendUint32(out, 0) // record length
	out = binary.LittleEndian.AppendUint32(out, 0) // CIE ID
	out = append(out,
		1, 'z', 'R', 0, // CIE version and FDE pointer encoding augmentation
		1, 0x78, 16, // code align 1, data align -8, return address RIP
		1, 0x1b, // 1 augmentation byte: PC-relative signed 32-bit pointer
		0x0c, 7, 8, // CFA is RSP + 8 on entry
		0x90, 1, // RIP saved at CFA - 8
	)
	out = finishFrameRecord(out, cie)
	for _, fn := range d.Functions {
		if fn.PushFrameEnd == 0 {
			continue
		}
		if fn.SetFrameEnd <= fn.PushFrameEnd || fn.SetFrameEnd > fn.Size || fn.Size > math.MaxInt32 {
			return nil, fmt.Errorf("ELF debug frame outside function %q", fn.Name)
		}
		fde := len(out)
		out = binary.LittleEndian.AppendUint32(out, 0)
		out = binary.LittleEndian.AppendUint32(out, uint32(fde+4-cie))
		d.fixes = append(d.fixes, debugFrameFix{len(out), fn.Start})
		out = binary.LittleEndian.AppendUint32(out, 0)
		out = binary.LittleEndian.AppendUint32(out, uint32(fn.Size))
		out = append(out, 0) // empty FDE augmentation block
		out = advanceFramePC(out, fn.PushFrameEnd)
		out = append(out, 0x0e, 16, 0x86, 2) // CFA offset 16, RBP saved at CFA - 16
		out = advanceFramePC(out, fn.SetFrameEnd-fn.PushFrameEnd)
		out = append(out, 0x0d, 6) // CFA register RBP
		pc := fn.SetFrameEnd
		for _, save := range fn.Saves {
			if save.PC < pc || save.PC > fn.Size || save.Register >= 64 ||
				save.Offset >= 0 || save.Offset%8 != 0 {
				return nil, fmt.Errorf("ELF debug save outside function %q or frame", fn.Name)
			}
			out = advanceFramePC(out, save.PC-pc)
			out = append(out, 0x80|save.Register)
			out = appendULEB(out, uint64(-save.Offset/8))
			pc = save.PC
		}
		for _, end := range fn.Epilogues {
			if end.LeaveEnd < pc || end.ReturnEnd <= end.LeaveEnd || end.ReturnEnd > fn.Size {
				return nil, fmt.Errorf("ELF debug epilogue outside function %q", fn.Name)
			}
			out = advanceFramePC(out, end.LeaveEnd-pc)
			out = append(out, 0x0a, 0x0c, 7, 8, 0xc6) // remember rules, set CFA to RSP + 8, restore RBP
			for _, save := range fn.Saves {
				out = append(out, 0xc0|save.Register)
			}
			out = advanceFramePC(out, end.ReturnEnd-end.LeaveEnd)
			out = append(out, 0x0b) // restore rules for the next basic block
			pc = end.ReturnEnd
		}
		out = finishFrameRecord(out, fde)
	}
	out = binary.LittleEndian.AppendUint32(out, 0) // terminator
	d.framesSize = len(out) - d.framesAt
	return out, nil
}

func (d *DebugInfo) RelocateFrames(rdata []byte, rdataStartRel int) error {
	for _, fix := range d.fixes {
		delta := int64(fix.target) - int64(rdataStartRel) - int64(fix.field)
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			return fmt.Errorf("ELF debug frame displacement exceeds 32 bits")
		}
		putU32(rdata, fix.field, uint32(int32(delta)))
	}
	d.fixes = nil
	return nil
}

func finishFrameRecord(out []byte, start int) []byte {
	out = append(out, make([]byte, alignUp(len(out), 8)-len(out))...)
	putU32(out, start, uint32(len(out)-start-4))
	return out
}

func advanceFramePC(out []byte, bytes int) []byte {
	switch {
	case bytes == 0:
		return out
	case bytes <= 63:
		return append(out, 0x40|byte(bytes))
	case bytes <= 255:
		return append(out, 0x02, byte(bytes))
	case bytes <= 65535:
		return binary.LittleEndian.AppendUint16(append(out, 0x03), uint16(bytes))
	default:
		return binary.LittleEndian.AppendUint32(append(out, 0x04), uint32(bytes))
	}
}
