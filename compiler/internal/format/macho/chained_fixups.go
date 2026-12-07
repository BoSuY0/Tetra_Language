package macho

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

type chainedPointer struct {
	offset int
	value  uint64
}

func buildChainedFixups(
	out []byte, img *MachOImage, l executableLayout, imports []string,
) ([]byte, error) {
	got := make([]chainedPointer, len(imports))
	for i := range imports {
		got[i] = chainedPointer{offset: i * 8, value: uint64(i) | 1<<63}
	}
	data := make([]chainedPointer, 0, len(img.AbsolutePtrs))
	for _, ptr := range img.AbsolutePtrs {
		base, length := l.data, len(img.Data)
		if ptr.TargetIsText {
			base, length = l.text, len(img.Text)
		}
		if ptr.At < 0 || ptr.At > len(img.Data)-8 || uint64(ptr.TargetOff) >= uint64(length) {
			return nil, fmt.Errorf("Mach-O pointer relocation out of range")
		}
		data = append(data, chainedPointer{ptr.At, uint64(base) + uint64(ptr.TargetOff)})
	}
	for _, ptr := range img.RelativeCodePtrs {
		if uint64(ptr.TargetOff) >= uint64(len(img.Text)) {
			return nil, fmt.Errorf("Mach-O code pointer relocation target out of range")
		}
		if err := patchDisp32(out[l.data:l.data+len(img.Data)], ptr.At, l.data,
			l.text+int(ptr.TargetOff)); err != nil {
			return nil, fmt.Errorf("Mach-O code pointer: %w", err)
		}
	}

	// dyld_chained_fixups_header followed by dyld_chained_starts_in_image.
	const header, segments = 28, 5
	fixups := make([]byte, header+4+4*segments)
	le.PutUint32(fixups[header:], segments)
	for _, item := range []struct {
		index, base int
		pointers    []chainedPointer
	}{{2, l.got, got}, {3, l.data, data}} {
		if len(item.pointers) > 0 {
			at := header + 4 + 4*item.index
			le.PutUint32(fixups[at:], uint32(len(fixups)-header))
			starts, err := encodeChain(out, item.base, l.page, item.pointers)
			if err != nil {
				return nil, err
			}
			fixups = append(fixups, starts...)
		}
	}

	var names []byte
	importsAt := len(fixups)
	for _, name := range imports {
		if len(names) >= 1<<23 {
			return nil, fmt.Errorf("Mach-O import names exceed dyld field width")
		}
		// One strong libSystem import (ordinal 1) and its symbol name offset.
		fixups = le.AppendUint32(fixups, uint32(len(names))<<9|1)
		names = append(append(names, name...), 0)
	}
	putWords(fixups, 0, header, uint32(importsAt), uint32(len(fixups)),
		uint32(len(imports)), 1, 0) // DYLD_CHAINED_IMPORT; uncompressed symbol strings.
	fixups = append(fixups, names...)
	return append(fixups, make([]byte, alignUp(len(fixups), 8)-len(fixups))...), nil
}

func encodeChain(out []byte, base, page int, pointers []chainedPointer) ([]byte, error) {
	slices.SortFunc(pointers, func(a, b chainedPointer) int { return cmp.Compare(a.offset, b.offset) })
	pages := pointers[len(pointers)-1].offset/page + 1
	if pages > math.MaxUint16 {
		return nil, fmt.Errorf("Mach-O chained pointer page count exceeds dyld field width")
	}
	const header = 22
	starts := make([]byte, alignUp(header+2*pages, 4))
	le.PutUint32(starts, uint32(len(starts)))
	le.PutUint16(starts[4:], uint16(page))
	le.PutUint16(starts[6:], 6) // DYLD_CHAINED_PTR_64_OFFSET
	le.PutUint64(starts[8:], uint64(base))
	le.PutUint16(starts[20:], uint16(pages))
	for i := range pages {
		le.PutUint16(starts[header+2*i:], math.MaxUint16) // DYLD_CHAINED_PTR_START_NONE
	}
	for i, ptr := range pointers {
		if ptr.offset%4 != 0 || ptr.offset%page > page-8 {
			return nil, fmt.Errorf("unaligned or split Mach-O chained pointer")
		}
		p := ptr.offset / page
		if i == 0 || pointers[i-1].offset/page != p {
			le.PutUint16(starts[header+2*p:], uint16(ptr.offset%page))
		}
		if i+1 < len(pointers) {
			next := pointers[i+1].offset
			if next-ptr.offset < 8 {
				return nil, fmt.Errorf("overlapping Mach-O chained pointers")
			}
			if next/page == p {
				ptr.value |= uint64((next-ptr.offset)/4) << 51
			}
		}
		le.PutUint64(out[base+ptr.offset:], ptr.value)
	}
	return starts, nil
}
