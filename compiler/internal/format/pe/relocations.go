package pe

import (
	"encoding/binary"
	"fmt"
	"slices"
)

func relocateAbsoluteData(img *PEImage, data []byte, textRVA, dataRVA uint32) ([]byte, error) {
	le := binary.LittleEndian
	sites := make([]uint32, 0, len(img.AbsolutePtrs))
	for _, ptr := range img.AbsolutePtrs {
		rva, size := dataRVA, len(data)
		if ptr.TargetIsText {
			rva, size = textRVA, len(img.Text)
		}
		if ptr.At < 0 || ptr.At > len(data)-8 || uint64(ptr.TargetOff) >= uint64(size) {
			return nil, fmt.Errorf("base relocation out of range")
		}
		le.PutUint64(data[ptr.At:], peImageBase+uint64(rva)+uint64(ptr.TargetOff))
		sites = append(sites, dataRVA+uint32(ptr.At))
	}
	for _, ptr := range img.RelativeCodePtrs {
		if uint64(ptr.TargetOff) >= uint64(len(img.Text)) {
			return nil, fmt.Errorf("relative code pointer target out of range")
		}
		if err := patchRipDisp32(data, ptr.At, dataRVA, textRVA+ptr.TargetOff); err != nil {
			return nil, err
		}
	}
	return baseRelocationBlocks(sites)
}

func baseRelocationBlocks(sites []uint32) ([]byte, error) {
	le := binary.LittleEndian
	if len(sites) == 0 {
		// A PIC image has no absolute addresses to fix. Leave one no-op block.
		out := make([]byte, 12)
		le.PutUint32(out[4:], uint32(len(out)))
		return out, nil
	}
	slices.Sort(sites)
	var out []byte
	for start := 0; start < len(sites); {
		page := sites[start] &^ 0xfff
		first := len(out)
		out = le.AppendUint32(out, page)
		out = le.AppendUint32(out, 0)
		end := start
		for ; end < len(sites) && sites[end]&^0xfff == page; end++ {
			if end > 0 && sites[end]-sites[end-1] < 8 {
				return nil, fmt.Errorf("overlapping PE base relocations")
			}
			out = le.AppendUint16(out, 10<<12|uint16(sites[end]-page)) // IMAGE_REL_BASED_DIR64
		}
		if (end-start)%2 != 0 {
			out = le.AppendUint16(out, 0) // IMAGE_REL_BASED_ABSOLUTE padding
		}
		le.PutUint32(out[first+4:], uint32(len(out)-first))
		start = end
	}
	return out, nil
}
