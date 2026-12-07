package elf

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	armELFAlign         = 65536
	armELFHeader        = 64
	armELFProgramHeader = 56
	armELFPrograms      = 4
	armELFTextStart     = 4096

	LinuxARM64BaseVaddr    = 0x400000
	QEMUVirtARM64BaseVaddr = 0x40080000
)

type ARM64Layout struct {
	Text, RData, Data, StackTop int
}

func LayoutARM64(textBytes, rdataBytes, dataBytes, stackBytes int) (ARM64Layout, error) {
	if min(textBytes, rdataBytes, dataBytes, stackBytes) < 0 ||
		uint64(textBytes)+uint64(rdataBytes)+uint64(dataBytes)+uint64(stackBytes) >=
			math.MaxInt32-4*armELFAlign {
		return ARM64Layout{}, fmt.Errorf("ARM64 ELF image exceeds layout limits")
	}
	l := ARM64Layout{Text: armELFTextStart}
	l.RData = alignUp(l.Text+textBytes, armELFAlign)
	l.Data = alignUp(l.RData+rdataBytes, armELFAlign)
	l.StackTop = l.Data + alignUp(dataBytes, 16) + stackBytes
	return l, nil
}

type ARM64Image struct {
	Text, RData, Data []byte
	Symbols           map[string]int
	Base              uint64
	Entry             uint32
	StackBytes        int
}

func WriteARM64(path string, img *ARM64Image) error {
	if img == nil || len(img.Text)%4 != 0 || img.Entry%4 != 0 ||
		uint64(img.Entry) >= uint64(len(img.Text)) || img.Base%armELFAlign != 0 ||
		img.StackBytes%16 != 0 {
		return fmt.Errorf("invalid ARM64 ELF image, entry or alignment")
	}
	l, err := LayoutARM64(len(img.Text), len(img.RData), len(img.Data), img.StackBytes)
	if err != nil {
		return err
	}
	if img.Base > math.MaxUint64-uint64(l.StackTop) {
		return fmt.Errorf("ARM64 ELF load address overflows")
	}
	header := new(bytes.Buffer)
	header.Write([]byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	entry := img.Base + uint64(l.Text) + uint64(img.Entry)
	values := []any{
		uint16(elf.ET_EXEC), uint16(elf.EM_AARCH64), uint32(1), entry,
		uint64(armELFHeader), uint64(0), uint32(0), uint16(armELFHeader),
		uint16(armELFProgramHeader), uint16(armELFPrograms), uint16(64), uint16(0), uint16(0),
	}
	for _, value := range values {
		if err := writeLE(header, value); err != nil {
			return err
		}
	}
	addLoad := func(offset, fileBytes, memBytes int, flags elf.ProgFlag) error {
		address := img.Base + uint64(offset)
		return writeProgramHeader64(header, uint32(elf.PT_LOAD), uint32(flags),
			uint64(offset), address, address, uint64(fileBytes), uint64(memBytes), armELFAlign)
	}
	for _, region := range []struct {
		offset, fileBytes, memBytes int
		flags                       elf.ProgFlag
	}{
		{0, l.Text + len(img.Text), l.Text + len(img.Text), elf.PF_R | elf.PF_X},
		{l.RData, len(img.RData), len(img.RData), elf.PF_R},
		{l.Data, len(img.Data), l.StackTop - l.Data, elf.PF_R | elf.PF_W},
	} {
		if err := addLoad(region.offset, region.fileBytes, region.memBytes, region.flags); err != nil {
			return err
		}
	}
	if err := writeProgramHeader64(header, uint32(elf.PT_GNU_STACK),
		uint32(elf.PF_R|elf.PF_W), 0, 0, 0, 0, 0, 16); err != nil {
		return err
	}
	out := make([]byte, l.Data+len(img.Data))
	copy(out, header.Bytes())
	copy(out[l.Text:], img.Text)
	copy(out[l.RData:], img.RData)
	copy(out[l.Data:], img.Data)
	out, err = appendARM64Sections(out, img, l)
	if err != nil {
		return err
	}
	return writeExecutableFile(path, out)
}

func appendARM64Sections(out []byte, img *ARM64Image, l ARM64Layout) ([]byte, error) {
	const text, rodata, data, bss, symtab, strtab, shstrtab = 1, 2, 3, 4, 5, 6, 7
	names, sectionNames := elfStringTableV1([]string{
		"", ".text", ".rodata", ".data", ".bss", ".symtab", ".strtab", ".shstrtab",
	})
	syms := make([]string, 1, len(img.Symbols)+2)
	for name, offset := range img.Symbols {
		if name == "" || strings.ContainsRune(name, 0) || offset < 0 || offset >= len(img.Text) {
			return nil, fmt.Errorf("invalid ARM64 ELF symbol %q", name)
		}
		syms = append(syms, name)
	}
	slices.Sort(syms[1:])
	syms = append(syms, "_start")
	stringsData, offsets := elfStringTableV1(syms)
	stringPos := len(out)
	out = append(out, stringsData...)
	namesPos := len(out)
	out = append(out, names...)
	out = appendELFAlignmentV1(out, 8)
	symbolPos := len(out)
	out = append(out, make([]byte, 24*len(syms))...)
	le := binary.LittleEndian
	for i := 1; i < len(syms); i++ {
		offset, flags := img.Symbols[syms[i]], byte(elf.STT_FUNC)
		if i == len(syms)-1 {
			offset, flags = int(img.Entry), byte(elf.ST_INFO(elf.STB_GLOBAL, elf.STT_FUNC))
		}
		row := out[symbolPos+i*24:]
		le.PutUint32(row, offsets[i])
		row[4] = flags
		le.PutUint16(row[6:], text)
		le.PutUint64(row[8:], img.Base+uint64(l.Text+offset))
	}
	var sections [8]elf64SectionHeaderV1
	set := func(i int, kind elf.SectionType, flags elf.SectionFlag, pos, size, alignment int) {
		sections[i] = elf64SectionHeaderV1{
			Name: sectionNames[i], Type: uint32(kind), Flags: uint64(flags),
			Offset: uint64(pos), Size: uint64(size), Alignment: uint64(alignment),
		}
		if flags&elf.SHF_ALLOC != 0 {
			sections[i].Address = img.Base + uint64(pos)
		}
	}
	const a, w, x = elf.SHF_ALLOC, elf.SHF_WRITE, elf.SHF_EXECINSTR
	set(text, elf.SHT_PROGBITS, a|x, l.Text, len(img.Text), 4)
	set(rodata, elf.SHT_PROGBITS, a, l.RData, len(img.RData), 1)
	set(data, elf.SHT_PROGBITS, a|w, l.Data, len(img.Data), 8)
	bssStart := l.Data + alignUp(len(img.Data), 16)
	set(bss, elf.SHT_NOBITS, a|w, bssStart, img.StackBytes, 16)
	set(symtab, elf.SHT_SYMTAB, 0, symbolPos, len(syms)*24, 8)
	sections[symtab].Link, sections[symtab].Info = strtab, uint32(len(syms)-1)
	sections[symtab].EntrySize = 24
	set(strtab, elf.SHT_STRTAB, 0, stringPos, len(stringsData), 1)
	set(shstrtab, elf.SHT_STRTAB, 0, namesPos, len(names), 1)
	sectionPos := len(out)
	out, err := binary.Append(out, le, sections)
	if err != nil {
		return nil, err
	}
	le.PutUint64(out[40:], uint64(sectionPos))
	le.PutUint16(out[60:], uint16(len(sections)))
	le.PutUint16(out[62:], shstrtab)
	return out, nil
}
