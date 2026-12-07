package pe

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"
)

// UnwindFunction carries Microsoft x64 UNWIND_INFO v1 codes after instruction
// selection. Offsets are relative to the first byte of .text.
type UnwindFunction struct {
	Start, End uint32
	Prologue   byte
	FrameReg   byte
	Codes      []uint16
}

func buildUnwind(img *PEImage, textRVA, xdataRVA uint32) ([]byte, []byte, error) {
	le := binary.LittleEndian
	entries := slices.Clone(img.Unwind)
	slices.SortFunc(entries, func(a, b UnwindFunction) int { return cmp.Compare(a.Start, b.Start) })
	var pdata, xdata []byte
	var end uint32
	for _, fn := range entries {
		if fn.Start < end || fn.Start >= fn.End || uint64(fn.End) > uint64(len(img.Text)) ||
			uint32(fn.Prologue) > fn.End-fn.Start || len(fn.Codes) > 255 {
			return nil, nil, fmt.Errorf("invalid or overlapping Win64 unwind extent")
		}
		end = fn.End
		pdata = le.AppendUint32(pdata, textRVA+fn.Start)
		pdata = le.AppendUint32(pdata, textRVA+fn.End)
		pdata = le.AppendUint32(pdata, xdataRVA+uint32(len(xdata)))
		xdata = append(xdata, 1, fn.Prologue, byte(len(fn.Codes)), fn.FrameReg)
		for _, code := range fn.Codes {
			xdata = le.AppendUint16(xdata, code)
		}
		if len(fn.Codes)%2 != 0 {
			xdata = le.AppendUint16(xdata, 0)
		}
	}
	return pdata, xdata, nil
}
