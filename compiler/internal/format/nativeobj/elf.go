package nativeobj

import (
	"debug/elf"
	"fmt"
)

type elfSection struct {
	name      string
	typ       elf.SectionType
	flags     elf.SectionFlag
	size      uint32
	align     uint32
	link      uint32
	info      uint32
	entrySize uint32
	bytes     []byte
	offset    uint32
}

func writeELF(obj *object) ([]byte, error) {
	return writeELFClass(obj, false)
}

func writeELF386(obj *object) ([]byte, error) {
	return writeELFClass(obj, true)
}

func writeELFClass(obj *object, i386 bool) ([]byte, error) {
	headerSize, sectionSize, symbolSize, wordSize := 64, 64, 24, uint32(8)
	relType, relPrefix, relSize := elf.SHT_RELA, ".rela", uint32(24)
	if i386 {
		headerSize, sectionSize, symbolSize, wordSize = 52, 40, 16, 4
		relType, relPrefix, relSize = elf.SHT_REL, ".rel", 8
	}
	sections := make([]elfSection, len(obj.sections))
	for i, source := range obj.sections[1:] {
		s := &sections[i+1]
		s.name, s.typ, s.flags = source.name, elf.SHT_PROGBITS, elf.SHF_ALLOC
		s.size, s.align, s.bytes = source.size, source.align, source.bytes
		switch source.kind {
		case textSection:
			s.flags |= elf.SHF_EXECINSTR
		case dataSection, bssSection:
			s.flags |= elf.SHF_WRITE
		}
		if source.kind == bssSection {
			s.typ = elf.SHT_NOBITS
		}
		if source.keep {
			s.flags |= 0x200000 // SHF_GNU_RETAIN
		}
	}
	sections = append(sections, elfSection{name: ".note.GNU-stack", typ: elf.SHT_PROGBITS, align: 1})
	relocs := make(map[uint16]int)
	ensureRelocs := func(i uint16) {
		if _, exists := relocs[i]; !exists {
			relocs[i] = len(sections)
			sections = append(sections, elfSection{
				name: relPrefix + sections[i].name, typ: relType,
				info: uint32(i), align: wordSize, entrySize: relSize,
			})
		}
	}
	ensureRelocs(textSection)
	ensureRelocs(dataSection)
	for _, f := range obj.fixups {
		ensureRelocs(f.section)
	}
	symtab, strtab, shstrtab := len(sections), len(sections)+1, len(sections)+2
	for _, index := range relocs {
		sections[index].link = uint32(symtab)
	}
	sections = append(sections,
		elfSection{name: ".symtab", typ: elf.SHT_SYMTAB, align: wordSize,
			link: uint32(strtab), entrySize: uint32(symbolSize)},
		elfSection{name: ".strtab", typ: elf.SHT_STRTAB, align: 1},
		elfSection{name: ".shstrtab", typ: elf.SHT_STRTAB, align: 1},
	)
	names := newStringTable(1)
	syms := make([]byte, symbolSize)
	index := make(map[string]uint32, len(obj.symbols))
	for _, local := range []bool{true, false} {
		if !local {
			sections[symtab].info = uint32(len(syms) / symbolSize)
		}
		for _, s := range obj.symbols {
			if s.local != local {
				continue
			}
			index[s.name] = uint32(len(syms) / symbolSize)
			syms = appendELFSymbol(syms, s, names.add(s.name), obj.sections[s.section].kind, i386)
		}
	}
	sections[symtab].bytes = syms
	sections[strtab].bytes = names.data
	for _, fix := range obj.fixups {
		sec := &sections[relocs[fix.section]]
		if i386 {
			if index[fix.target] > 0xffffff {
				return nil, fmt.Errorf("ELF32 relocation symbol index exceeds 24 bits")
			}
			typ := elf.R_386_PC32
			switch fix.kind {
			case address32:
				typ = elf.R_386_32
			case addressPCRelative, callPCRelative:
				le.PutUint32(sections[fix.section].bytes[fix.at:], ^uint32(3)) // implicit addend -4
			default:
				return nil, fmt.Errorf("unsupported i386 ELF relocation %d", fix.kind)
			}
			sec.bytes = le.AppendUint32(sec.bytes, fix.at)
			sec.bytes = le.AppendUint32(sec.bytes, index[fix.target]<<8|uint32(typ))
		} else {
			sec.bytes = appendELFRela(sec.bytes, fix, index[fix.target])
		}
	}
	sectionNames := newStringTable(1)
	for _, sec := range sections {
		sectionNames.add(sec.name)
	}
	sections[shstrtab].bytes = sectionNames.data

	out := make([]byte, headerSize)
	for i := 1; i < len(sections); i++ {
		sec := &sections[i]
		if sec.typ != elf.SHT_NOBITS {
			sec.size = uint32(len(sec.bytes))
		}
		sec.offset = paddedOffset(uint32(len(out)), sec.align)
		out = append(out, make([]byte, int(sec.offset)-len(out))...)
		out = append(out, sec.bytes...)
	}
	shoff := paddedOffset(uint32(len(out)), wordSize)
	out = append(out, make([]byte, int(shoff)-len(out))...)
	for _, sec := range sections {
		header := make([]byte, sectionSize)
		le.PutUint32(header, sectionNames.add(sec.name))
		le.PutUint32(header[4:], uint32(sec.typ))
		if i386 {
			le.PutUint32(header[8:], uint32(sec.flags))
			le.PutUint32(header[16:], sec.offset)
			le.PutUint32(header[20:], sec.size)
			le.PutUint32(header[24:], sec.link)
			le.PutUint32(header[28:], sec.info)
			le.PutUint32(header[32:], sec.align)
			le.PutUint32(header[36:], sec.entrySize)
			out = append(out, header...)
			continue
		}
		le.PutUint64(header[8:], uint64(sec.flags))
		le.PutUint64(header[24:], uint64(sec.offset))
		le.PutUint64(header[32:], uint64(sec.size))
		le.PutUint32(header[40:], sec.link)
		le.PutUint32(header[44:], sec.info)
		le.PutUint64(header[48:], uint64(sec.align))
		le.PutUint64(header[56:], uint64(sec.entrySize))
		out = append(out, header...)
	}
	copy(out, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0})
	le.PutUint16(out[16:], uint16(elf.ET_REL))
	le.PutUint32(out[20:], 1)
	if i386 {
		out[4] = byte(elf.ELFCLASS32)
		le.PutUint16(out[18:], uint16(elf.EM_386))
		le.PutUint32(out[32:], shoff)
		le.PutUint16(out[40:], uint16(headerSize))
		le.PutUint16(out[46:], uint16(sectionSize))
		le.PutUint16(out[48:], uint16(len(sections)))
		le.PutUint16(out[50:], uint16(shstrtab))
	} else {
		le.PutUint16(out[18:], uint16(elf.EM_X86_64))
		le.PutUint64(out[40:], uint64(shoff))
		le.PutUint16(out[52:], uint16(headerSize))
		le.PutUint16(out[58:], uint16(sectionSize))
		le.PutUint16(out[60:], uint16(len(sections)))
		le.PutUint16(out[62:], uint16(shstrtab))
	}
	return out, nil
}

func appendELFSymbol(out []byte, s symbol, name uint32, kind uint16, i386 bool) []byte {
	binding := elf.STB_GLOBAL
	if s.local {
		binding = elf.STB_LOCAL
	} else if s.weak {
		binding = elf.STB_WEAK
	}
	typ := elf.STT_NOTYPE
	switch kind {
	case textSection:
		typ = elf.STT_FUNC
	case readOnlySection, dataSection, bssSection:
		typ = elf.STT_OBJECT
	}
	visibility := elf.STV_DEFAULT
	if s.hidden {
		visibility = elf.STV_HIDDEN
	}
	out = le.AppendUint32(out, name)
	if i386 {
		out = le.AppendUint32(out, s.value)
		out = le.AppendUint32(out, s.size)
		out = append(out, elf.ST_INFO(binding, typ), byte(visibility))
		return le.AppendUint16(out, s.section)
	}
	out = append(out, elf.ST_INFO(binding, typ), byte(visibility))
	out = le.AppendUint16(out, s.section)
	out = le.AppendUint64(out, uint64(s.value))
	return le.AppendUint64(out, uint64(s.size))
}

func appendELFRela(out []byte, fix fixup, symbolIndex uint32) []byte {
	typ := elf.R_X86_64_PC32
	addend := int64(-4)
	switch fix.kind {
	case callPCRelative:
		typ = elf.R_X86_64_PLT32
	case loadGOT:
		typ = elf.R_X86_64_REX_GOTPCRELX
	case address32:
		typ, addend = elf.R_X86_64_32, 0
	case address64:
		typ, addend = elf.R_X86_64_64, 0
	}
	out = le.AppendUint64(out, uint64(fix.at))
	out = le.AppendUint64(out, uint64(symbolIndex)<<32|uint64(typ))
	return le.AppendUint64(out, uint64(addend))
}
