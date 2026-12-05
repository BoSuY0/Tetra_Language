package nativeobj

import "debug/elf"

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
	const (
		noteStack = sectionCount
		relaText  = noteStack + 1
		relaData  = relaText + 1
		symtab    = relaData + 1
		strtab    = symtab + 1
		shstrtab  = strtab + 1
	)
	sections := []elfSection{
		{},
		{name: ".text", typ: elf.SHT_PROGBITS, flags: elf.SHF_ALLOC | elf.SHF_EXECINSTR},
		{name: ".rodata", typ: elf.SHT_PROGBITS, flags: elf.SHF_ALLOC},
		{name: ".data", typ: elf.SHT_PROGBITS, flags: elf.SHF_ALLOC | elf.SHF_WRITE},
		{name: ".bss", typ: elf.SHT_NOBITS, flags: elf.SHF_ALLOC | elf.SHF_WRITE},
		{name: ".note.GNU-stack", typ: elf.SHT_PROGBITS, align: 1},
		{name: ".rela.text", typ: elf.SHT_RELA, link: symtab, info: textSection, entrySize: 24},
		{name: ".rela.data", typ: elf.SHT_RELA, link: symtab, info: dataSection, entrySize: 24},
		{name: ".symtab", typ: elf.SHT_SYMTAB, align: 8, link: strtab, entrySize: 24},
		{name: ".strtab", typ: elf.SHT_STRTAB, align: 1},
		{name: ".shstrtab", typ: elf.SHT_STRTAB, align: 1},
	}
	for i := textSection; i <= bssSection; i++ {
		sec := obj.sections[i]
		sections[i].size, sections[i].align, sections[i].bytes = sec.size, sec.align, sec.bytes
	}
	names := newStringTable(1)
	syms := make([]byte, 24)
	index := make(map[string]uint32, len(obj.symbols))
	for _, local := range []bool{true, false} {
		if !local {
			sections[symtab].info = uint32(len(syms) / 24)
		}
		for _, s := range obj.symbols {
			if s.local != local {
				continue
			}
			index[s.name] = uint32(len(syms) / 24)
			syms = appendELFSymbol(syms, s, names.add(s.name))
		}
	}
	sections[symtab].bytes = syms
	sections[strtab].bytes = names.data
	for _, fix := range obj.fixups {
		to := relaText
		if fix.section == dataSection {
			to = relaData
		}
		sec := &sections[to]
		sec.align = 8
		sec.bytes = appendELFRela(sec.bytes, fix, index[fix.target])
	}
	sections[relaText].align, sections[relaData].align = 8, 8
	sectionNames := newStringTable(1)
	for _, sec := range sections {
		sectionNames.add(sec.name)
	}
	sections[shstrtab].bytes = sectionNames.data

	out := make([]byte, 64)
	for i := 1; i < len(sections); i++ {
		sec := &sections[i]
		if sec.typ != elf.SHT_NOBITS {
			sec.size = uint32(len(sec.bytes))
		}
		sec.offset = paddedOffset(uint32(len(out)), sec.align)
		out = append(out, make([]byte, int(sec.offset)-len(out))...)
		out = append(out, sec.bytes...)
	}
	shoff := paddedOffset(uint32(len(out)), 8)
	out = append(out, make([]byte, int(shoff)-len(out))...)
	for _, sec := range sections {
		header := make([]byte, 64)
		le.PutUint32(header, sectionNames.add(sec.name))
		le.PutUint32(header[4:], uint32(sec.typ))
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
	le.PutUint16(out[18:], uint16(elf.EM_X86_64))
	le.PutUint32(out[20:], 1)
	le.PutUint64(out[40:], uint64(shoff))
	le.PutUint16(out[52:], 64)
	le.PutUint16(out[58:], 64)
	le.PutUint16(out[60:], uint16(len(sections)))
	le.PutUint16(out[62:], shstrtab)
	return out, nil
}

func appendELFSymbol(out []byte, s symbol, name uint32) []byte {
	binding := elf.STB_GLOBAL
	if s.local {
		binding = elf.STB_LOCAL
	}
	typ := elf.STT_NOTYPE
	switch s.section {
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
	out = append(out, elf.ST_INFO(binding, typ), byte(visibility))
	out = le.AppendUint16(out, s.section)
	out = le.AppendUint64(out, uint64(s.value))
	return le.AppendUint64(out, 0)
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
