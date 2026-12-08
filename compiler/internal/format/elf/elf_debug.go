package elf

import (
	standard "debug/elf"
	"encoding/binary"
	"fmt"
)

type debugSections struct {
	base    int
	data    []byte
	headers []elf64SectionHeaderV1
	names   []string
}

func newDebugSections(data []byte, base int) debugSections {
	return debugSections{
		base: base, data: data, headers: []elf64SectionHeaderV1{{}}, names: []string{""},
	}
}

func (s *debugSections) add(
	name string, typ standard.SectionType, flags standard.SectionFlag, off, size, align int,
) uint32 {
	h := elf64SectionHeaderV1{
		Type: uint32(typ), Flags: uint64(flags), Offset: uint64(off),
		Size: uint64(size), Alignment: uint64(align),
	}
	if flags&standard.SHF_ALLOC != 0 {
		h.Address = uint64(s.base + off)
	}
	idx := uint32(len(s.headers))
	s.headers = append(s.headers, h)
	s.names = append(s.names, name)
	return idx
}

func (s *debugSections) append(
	name string, typ standard.SectionType, align int, bytes []byte,
) uint32 {
	s.data = appendELFAlignmentV1(s.data, align)
	idx := s.add(name, typ, 0, len(s.data), len(bytes), align)
	s.data = append(s.data, bytes...)
	return idx
}

func (s *debugSections) finish() ([]byte, error) {
	strings, offsets := elfStringTableV1(append(s.names, ".shstrtab"))
	str := s.append(".shstrtab", standard.SHT_STRTAB, 1, strings)
	s.data = appendELFAlignmentV1(s.data, 8)
	shoff := len(s.data)
	for i, header := range s.headers {
		header.Name = offsets[i]
		var err error
		s.data, err = binary.Append(s.data, binary.LittleEndian, header)
		if err != nil {
			return nil, err
		}
	}
	putU64(s.data, 40, uint64(shoff)) // e_shoff
	binary.LittleEndian.PutUint16(s.data[58:], 64)
	binary.LittleEndian.PutUint16(s.data[60:], uint16(len(s.headers)))
	binary.LittleEndian.PutUint16(s.data[62:], uint16(str))
	return s.data, nil
}

func appendELFDebug(
	image []byte, img *Image, base, code, rdata, data, bss int,
	dynamic *linuxX64DynamicLayout, imports, dynstr int,
) ([]byte, error) {
	d := img.Debug
	if d == nil {
		return image, nil
	}
	if !img.LifecycleV1 &&
		(d.framesAt < 0 || d.framesSize <= 0 || d.framesAt > len(img.RData)-d.framesSize) {
		return nil, fmt.Errorf("ELF debug frame section outside read-only data")
	}
	s := newDebugSections(image, base)
	const alloc, exec, write = standard.SHF_ALLOC, standard.SHF_EXECINSTR, standard.SHF_WRITE
	// The first static instruction follows the header without further padding.
	text := s.add(".text", standard.SHT_PROGBITS, alloc|exec, code, len(img.Code), 1)
	if img.LifecycleV1 {
		s.add(".rodata", standard.SHT_PROGBITS, alloc, rdata, len(img.RData), 8)
	} else {
		if d.framesAt > 0 {
			s.add(".rodata", standard.SHT_PROGBITS, alloc, rdata, d.framesAt, 8)
		}
		s.add(".eh_frame", standard.SHT_PROGBITS, alloc, rdata+d.framesAt, d.framesSize, 8)
	}
	if len(img.Data) > 0 {
		s.add(".data", standard.SHT_PROGBITS, alloc|write, data, len(img.Data), 8)
	}
	if img.BSSSize > 0 {
		s.add(".bss", standard.SHT_NOBITS, alloc|write, bss, img.BSSSize, max(1, img.BSSAlign))
	}
	if dynamic != nil {
		s.addDynamicSections(*dynamic, len(img.Code), imports, dynstr)
	}
	names := make([]string, 1, len(d.Symbols)+1)
	for _, sym := range d.Symbols {
		names = append(names, sym.Name)
	}
	strings, offsets := elfStringTableV1(names)
	symbols := make([]byte, 24*len(names))
	for i, sym := range d.Symbols {
		if sym.Start < 0 || sym.Size < 0 || sym.Start > len(img.Code)-sym.Size {
			return nil, fmt.Errorf("ELF debug symbol %q outside text", sym.Name)
		}
		entry := symbols[(i+1)*24:]
		putU32(entry, 0, offsets[i+1])
		entry[4] = standard.ST_INFO(standard.STB_GLOBAL, standard.STT_FUNC)
		binary.LittleEndian.PutUint16(entry[6:], uint16(text))
		putU64(entry, 8, uint64(base+code+sym.Start))
		putU64(entry, 16, uint64(sym.Size))
	}
	str := s.append(".strtab", standard.SHT_STRTAB, 1, strings)
	sym := s.append(".symtab", standard.SHT_SYMTAB, 8, symbols)
	s.headers[sym].Link, s.headers[sym].Info, s.headers[sym].EntrySize = str, 1, 24
	files := debugFiles(d.Functions)
	if len(files.files) != 0 {
		address := uint64(base + code)
		s.append(".debug_line", standard.SHT_PROGBITS, 1, dwarfLineTable(d.Functions, files, address))
		s.append(".debug_info", standard.SHT_PROGBITS, 1, dwarfInfo(d, files, address, len(img.Code)))
		s.append(".debug_abbrev", standard.SHT_PROGBITS, 1, dwarfAbbreviations())
	}
	return s.finish()
}

func (s *debugSections) addDynamicSections(
	layout linuxX64DynamicLayout, codeSize, imports, dynstr int,
) {
	const alloc, exec, write = standard.SHF_ALLOC, standard.SHF_EXECINSTR, standard.SHF_WRITE
	s.add(".interp", standard.SHT_PROGBITS, alloc,
		linuxX64DynamicHeaderBytes, len(linuxX64Interpreter), 1)
	s.add(".plt", standard.SHT_PROGBITS, alloc|exec,
		layout.codeOffset+codeSize, (imports+1)*linuxX64PLTEntryBytes, 1)
	got := s.add(".got.plt", standard.SHT_PROGBITS, alloc|write,
		layout.dataOffset+layout.gotOffset, (imports+3)*8, 8)
	str := s.add(".dynstr", standard.SHT_STRTAB, alloc,
		layout.dataOffset+layout.dynstrOffset, dynstr, 1)
	sym := s.add(".dynsym", standard.SHT_DYNSYM, alloc,
		layout.dataOffset+layout.dynsymOffset, (imports+1)*24, 8)
	rela := s.add(".rela.plt", standard.SHT_RELA, alloc|standard.SHF_INFO_LINK,
		layout.dataOffset+layout.relaOffset, imports*24, 8)
	hash := s.add(".hash", standard.SHT_HASH, alloc,
		layout.dataOffset+layout.hashOffset, (imports+5)*4, 4)
	dyn := s.add(".dynamic", standard.SHT_DYNAMIC, alloc|write,
		layout.dataOffset+layout.dynamicOffset, layout.dynamicSize, 8)
	s.headers[sym].Link, s.headers[sym].Info, s.headers[sym].EntrySize = str, 1, 24
	s.headers[rela].Link, s.headers[rela].Info, s.headers[rela].EntrySize = sym, got, 24
	s.headers[hash].Link, s.headers[hash].EntrySize = sym, 4
	s.headers[dyn].Link, s.headers[dyn].EntrySize = str, 16
}
