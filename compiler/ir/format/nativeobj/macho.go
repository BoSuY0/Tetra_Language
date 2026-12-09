package nativeobj

import (
	"cmp"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"math/bits"
	"slices"
)

const (
	machoHeaderBytes  = 32
	machoSegmentBytes = 72
	machoSectionBytes = 80
	machoBuildBytes   = 24
	machoSymbolBytes  = 24
	machoDynamicBytes = 80
	machoCommandsSize = machoSegmentBytes + (sectionCount-1)*machoSectionBytes +
		machoBuildBytes + machoSymbolBytes + machoDynamicBytes
)

type machoRegion struct {
	address, offset, relocOffset, relocCount uint32
}

func writeMachO(obj *object) ([]byte, error) {
	out := make([]byte, machoHeaderBytes+machoCommandsSize)
	alignment := uint32(1)
	for _, s := range obj.sections {
		alignment = max(alignment, s.align)
	}
	base := paddedOffset(uint32(len(out)), alignment)
	var regions [sectionCount]machoRegion
	var virtualSize uint32
	for i := textSection; i <= bssSection; i++ {
		s := obj.sections[i]
		r := &regions[i]
		r.address = paddedOffset(virtualSize, s.align)
		virtualSize = r.address + s.size
		if i == bssSection {
			continue
		}
		r.offset = base + r.address
		out = append(out, make([]byte, int(r.offset)-len(out))...)
		out = append(out, s.bytes...)
	}
	dataEnd := uint32(len(out))
	index, symbolData, stringData, counts := machoSymbols(obj, regions)
	for _, group := range []uint16{textSection, dataSection} {
		fixups := make([]fixup, 0)
		for _, f := range obj.fixups {
			if f.section == group {
				fixups = append(fixups, f)
			}
		}
		slices.SortFunc(fixups, func(a, b fixup) int { return cmp.Compare(b.at, a.at) })
		if len(fixups) == 0 {
			continue
		}
		r := &regions[group]
		r.relocOffset = paddedOffset(uint32(len(out)), 4)
		r.relocCount = uint32(len(fixups))
		out = append(out, make([]byte, int(r.relocOffset)-len(out))...)
		for _, f := range fixups {
			field := out[r.offset+f.at:]
			row, err := machoRelocation(f, obj.seen[f.target], index[f.target], regions, field)
			if err != nil {
				return nil, err
			}
			out = le.AppendUint32(out, f.at)
			out = le.AppendUint32(out, row)
		}
	}
	symoff := paddedOffset(uint32(len(out)), 8)
	out = append(out, make([]byte, int(symoff)-len(out))...)
	out = append(out, symbolData...)
	stroff := uint32(len(out))
	out = append(out, stringData...)
	machoHeaders(out, obj, regions, base, dataEnd, virtualSize, symoff, stroff, counts)
	return out, nil
}

func machoSymbols(obj *object, regions [sectionCount]machoRegion) (
	map[string]uint32, []byte, []byte, [3]uint32,
) {
	strings := newStringTable(1)
	var data []byte
	index := make(map[string]uint32, len(obj.symbols))
	var counts [3]uint32
	for group := range len(counts) {
		for _, s := range obj.symbols {
			switch {
			case s.local && group != 0:
				continue
			case !s.local && s.section != 0 && group != 1:
				continue
			case s.section == 0 && group != 2:
				continue
			}
			name := s.name
			typ := byte(0x0e) // N_SECT.
			if s.section == 0 {
				typ = 0 // N_UNDF.
			}
			if !s.local {
				name = "_" + name
				typ |= 1 // N_EXT.
			}
			if s.hidden && s.section != 0 {
				typ |= 0x10 // N_PEXT.
			}
			index[s.name] = uint32(len(data) / 16)
			data = le.AppendUint32(data, strings.add(name))
			data = append(data, typ, byte(s.section))
			data = le.AppendUint16(data, 0)
			data = le.AppendUint64(data, uint64(regions[s.section].address)+uint64(s.value))
			counts[group]++
		}
	}
	return index, data, strings.data, counts
}

func machoRelocation(
	f fixup, referent symbol, index uint32, regions [sectionCount]machoRegion, field []byte,
) (uint32, error) {
	typ, length, pcrel := uint32(macho.X86_64_RELOC_SIGNED), uint32(2), uint32(1)
	switch f.kind {
	case callPCRelative:
		typ = uint32(macho.X86_64_RELOC_BRANCH)
	case loadGOT:
		typ = uint32(macho.X86_64_RELOC_GOT_LOAD)
	case callGOT:
		typ = uint32(macho.X86_64_RELOC_GOT)
	case address32, address64:
		typ, pcrel = uint32(macho.X86_64_RELOC_UNSIGNED), 0
		if f.kind == address64 {
			length = 3
		}
	}
	external := uint32(1)
	if referent.local {
		external = 0
		index = uint32(referent.section)
		value := int64(regions[index].address) + int64(referent.value)
		if pcrel != 0 {
			value -= int64(regions[f.section].address) + int64(f.at) + 4
		}
		if length == 3 {
			le.PutUint64(field, uint64(value))
		} else {
			le.PutUint32(field, uint32(value))
		}
	}
	if index >= 1<<24 {
		return 0, fmt.Errorf("Mach-O relocation symbol exceeds the table limit")
	}
	return index | pcrel<<24 | length<<25 | external<<27 | typ<<28, nil
}

func machoHeaders(
	out []byte, obj *object, regions [sectionCount]machoRegion,
	base, dataEnd, virtualSize, symoff, stroff uint32, counts [3]uint32,
) {
	writeWords(out, uint32(macho.Magic64), uint32(macho.CpuAmd64), 3,
		uint32(macho.TypeObj), 4, machoCommandsSize, 0, 0)
	segsize := machoSegmentBytes + (sectionCount-1)*machoSectionBytes
	segment := out[machoHeaderBytes:]
	writeWords(segment, uint32(macho.LoadCmdSegment64), uint32(segsize))
	le.PutUint64(segment[32:], uint64(virtualSize))
	le.PutUint64(segment[40:], uint64(base))
	le.PutUint64(segment[48:], uint64(dataEnd-base))
	writeWords(segment[56:], 7, 7, sectionCount-1, 0)
	names := [sectionCount]string{"", "__text", "__const", "__data", "__bss"}
	for i := textSection; i <= bssSection; i++ {
		header := segment[machoSegmentBytes+(i-1)*machoSectionBytes:]
		copy(header, names[i])
		segmentName := "__TEXT"
		if i >= dataSection {
			segmentName = "__DATA"
		}
		copy(header[16:], segmentName)
		r, s := regions[i], obj.sections[i]
		le.PutUint64(header[32:], uint64(r.address))
		le.PutUint64(header[40:], uint64(s.size))
		flags := uint32(0)
		if i == textSection {
			flags = 0x80000400 // Pure instructions.
		}
		if i == bssSection {
			flags = 1 // S_ZEROFILL.
		}
		writeWords(header[48:], r.offset, uint32(bits.TrailingZeros32(s.align)),
			r.relocOffset, r.relocCount, flags, 0, 0, 0)
	}
	// LC_BUILD_VERSION: macOS 10.15, no tool entries.
	build := segment[segsize:]
	writeWords(build, 0x32, machoBuildBytes, 1, 0xa0f00, 0xa0f00, 0)
	count := counts[0] + counts[1] + counts[2]
	symbols := build[machoBuildBytes:]
	writeWords(symbols, uint32(macho.LoadCmdSymtab), machoSymbolBytes,
		symoff, count, stroff, uint32(len(out))-stroff)
	dynamic := symbols[machoSymbolBytes:]
	writeWords(dynamic, uint32(macho.LoadCmdDysymtab), machoDynamicBytes, 0, counts[0],
		counts[0], counts[1], counts[0]+counts[1], counts[2])
}

func writeWords(dst []byte, words ...uint32) {
	for i, word := range words {
		binary.LittleEndian.PutUint32(dst[i*4:], word)
	}
}
