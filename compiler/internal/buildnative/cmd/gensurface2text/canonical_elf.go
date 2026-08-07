package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
)

const (
	elf64HeaderSize        = 64
	elf64SectionHeaderSize = 64
	elf64SymbolSize        = 24
	elf64RelSize           = 16
	elf64RelaSize          = 24
	elfSectionSymtab       = 2
	elfSectionRela         = 4
	elfSectionNoBits       = 8
	elfSectionRel          = 9
	elfRelocX8664PC32      = 2
	elfRelocX8664GOTPCRELX = 41
	elfRelocX8664REXGOTPC  = 42
)

type canonicalELFSection struct {
	nameOffset uint32
	typeID     uint32
	flags      uint64
	address    uint64
	offset     uint64
	size       uint64
	link       uint32
	info       uint32
	alignment  uint64
	entrySize  uint64
	data       []byte
}

func canonicalizeELFRelocatable(raw []byte, publicGlobals map[string]struct{}) ([]byte, error) {
	if len(raw) < elf64HeaderSize || !bytes.Equal(raw[:4], []byte{0x7f, 'E', 'L', 'F'}) ||
		raw[4] != 2 || raw[5] != 1 || binary.LittleEndian.Uint16(raw[16:18]) != 1 ||
		binary.LittleEndian.Uint16(raw[18:20]) != 62 {
		return nil, fmt.Errorf("canonicalize static text object: expected little-endian ELF64 x86-64 ET_REL")
	}
	if binary.LittleEndian.Uint16(raw[56:58]) != 0 || binary.LittleEndian.Uint64(raw[32:40]) != 0 {
		return nil, fmt.Errorf("canonicalize static text object: program headers are forbidden")
	}
	sectionOffset := binary.LittleEndian.Uint64(raw[40:48])
	sectionEntrySize := binary.LittleEndian.Uint16(raw[58:60])
	sectionCount := binary.LittleEndian.Uint16(raw[60:62])
	if sectionEntrySize != elf64SectionHeaderSize || sectionCount == 0 ||
		sectionOffset > uint64(len(raw)) || uint64(sectionCount)*elf64SectionHeaderSize > uint64(len(raw))-sectionOffset {
		return nil, fmt.Errorf("canonicalize static text object: invalid section table")
	}
	sections := make([]canonicalELFSection, sectionCount)
	for index := range sections {
		at := sectionOffset + uint64(index)*elf64SectionHeaderSize
		header := raw[at : at+elf64SectionHeaderSize]
		section := canonicalELFSection{
			nameOffset: binary.LittleEndian.Uint32(header[0:4]),
			typeID:     binary.LittleEndian.Uint32(header[4:8]),
			flags:      binary.LittleEndian.Uint64(header[8:16]),
			address:    binary.LittleEndian.Uint64(header[16:24]),
			offset:     binary.LittleEndian.Uint64(header[24:32]),
			size:       binary.LittleEndian.Uint64(header[32:40]),
			link:       binary.LittleEndian.Uint32(header[40:44]),
			info:       binary.LittleEndian.Uint32(header[44:48]),
			alignment:  binary.LittleEndian.Uint64(header[48:56]),
			entrySize:  binary.LittleEndian.Uint64(header[56:64]),
		}
		if section.typeID != elfSectionNoBits && section.size != 0 {
			if section.offset > uint64(len(raw)) || section.size > uint64(len(raw))-section.offset {
				return nil, fmt.Errorf("canonicalize static text object: section %d is out of bounds", index)
			}
			section.data = append([]byte(nil), raw[section.offset:section.offset+section.size]...)
		}
		sections[index] = section
	}
	if err := canonicalizeELFSymbols(sections, publicGlobals); err != nil {
		return nil, err
	}
	return writeCanonicalELF64(raw[:elf64HeaderSize], sections)
}

func canonicalizeELFSymbols(sections []canonicalELFSection, publicGlobals map[string]struct{}) error {
	symtabIndex := -1
	for index := range sections {
		if sections[index].typeID == elfSectionSymtab {
			if symtabIndex >= 0 {
				return fmt.Errorf("canonicalize static text object: multiple symbol tables")
			}
			symtabIndex = index
		}
	}
	if symtabIndex < 0 {
		return fmt.Errorf("canonicalize static text object: missing symbol table")
	}
	symtab := &sections[symtabIndex]
	if symtab.entrySize != elf64SymbolSize || len(symtab.data)%elf64SymbolSize != 0 || len(symtab.data) < elf64SymbolSize {
		return fmt.Errorf("canonicalize static text object: invalid symbol table")
	}
	if int(symtab.link) >= len(sections) {
		return fmt.Errorf("canonicalize static text object: symbol string table is out of bounds")
	}
	stringTable := sections[symtab.link].data
	symbolName := func(offset uint32) (string, error) {
		if uint64(offset) >= uint64(len(stringTable)) {
			return "", fmt.Errorf("symbol name offset is out of bounds")
		}
		end := bytes.IndexByte(stringTable[offset:], 0)
		if end < 0 {
			return "", fmt.Errorf("symbol name is not terminated")
		}
		return string(stringTable[offset : int(offset)+end]), nil
	}
	type symbolRecord struct {
		oldIndex int
		raw      []byte
		local    bool
	}
	records := make([]symbolRecord, 0, len(symtab.data)/elf64SymbolSize-1)
	removed := make(map[int]struct{})
	localized := make(map[int]bool)
	for index := 1; index < len(symtab.data)/elf64SymbolSize; index++ {
		rawSymbol := append([]byte(nil), symtab.data[index*elf64SymbolSize:(index+1)*elf64SymbolSize]...)
		name := binary.LittleEndian.Uint32(rawSymbol[0:4])
		binding := rawSymbol[4] >> 4
		section := binary.LittleEndian.Uint16(rawSymbol[6:8])
		if name == 0 && binding == 0 && section == 0 {
			removed[index] = struct{}{}
			continue
		}
		if publicGlobals != nil && binding != 0 && section != 0 {
			resolvedName, err := symbolName(name)
			if err != nil {
				return fmt.Errorf("canonicalize static text object: %w", err)
			}
			if _, public := publicGlobals[resolvedName]; !public {
				rawSymbol[4] &= 0x0f
				binding = 0
				localized[index] = true
			}
		}
		records = append(records, symbolRecord{oldIndex: index, raw: rawSymbol, local: binding == 0})
	}
	if err := relaxCanonicalELFGOTReferences(sections, symtabIndex, localized); err != nil {
		return err
	}
	sort.Slice(records, func(left, right int) bool {
		if records[left].local != records[right].local {
			return records[left].local
		}
		return bytes.Compare(records[left].raw, records[right].raw) < 0
	})
	newSymbols := make([]byte, 0, (len(records)+1)*elf64SymbolSize)
	newSymbols = append(newSymbols, symtab.data[:elf64SymbolSize]...)
	remap := make(map[int]uint32, len(records)+1)
	remap[0] = 0
	localCount := 1
	for _, record := range records {
		newIndex := uint32(len(newSymbols) / elf64SymbolSize)
		newSymbols = append(newSymbols, record.raw...)
		remap[record.oldIndex] = newIndex
		if record.local {
			localCount++
		}
	}
	for sectionIndex := range sections {
		section := &sections[sectionIndex]
		if int(section.link) != symtabIndex || (section.typeID != elfSectionRela && section.typeID != elfSectionRel) {
			continue
		}
		entrySize := elf64RelaSize
		if section.typeID == elfSectionRel {
			entrySize = elf64RelSize
		}
		if section.entrySize != uint64(entrySize) || len(section.data)%entrySize != 0 {
			return fmt.Errorf("canonicalize static text object: invalid relocation section %d", sectionIndex)
		}
		for at := 0; at < len(section.data); at += entrySize {
			info := binary.LittleEndian.Uint64(section.data[at+8 : at+16])
			oldSymbol := int(info >> 32)
			if _, wasRemoved := removed[oldSymbol]; wasRemoved {
				return fmt.Errorf("canonicalize static text object: relocation references anonymous undefined symbol %d", oldSymbol)
			}
			newSymbol, ok := remap[oldSymbol]
			if !ok {
				return fmt.Errorf("canonicalize static text object: relocation symbol %d is out of bounds", oldSymbol)
			}
			binary.LittleEndian.PutUint64(section.data[at+8:at+16], uint64(newSymbol)<<32|uint64(uint32(info)))
		}
	}
	symtab.data = newSymbols
	symtab.size = uint64(len(newSymbols))
	symtab.info = uint32(localCount)
	return nil
}

func relaxCanonicalELFGOTReferences(sections []canonicalELFSection, symtabIndex int, localized map[int]bool) error {
	for sectionIndex := range sections {
		section := &sections[sectionIndex]
		if int(section.link) != symtabIndex || section.typeID != elfSectionRela {
			continue
		}
		if section.entrySize != elf64RelaSize || len(section.data)%elf64RelaSize != 0 || int(section.info) >= len(sections) {
			return fmt.Errorf("canonicalize static text object: invalid relocation section %d", sectionIndex)
		}
		target := &sections[section.info]
		for at := 0; at < len(section.data); at += elf64RelaSize {
			info := binary.LittleEndian.Uint64(section.data[at+8 : at+16])
			relocation := uint32(info)
			if relocation != elfRelocX8664GOTPCRELX && relocation != elfRelocX8664REXGOTPC {
				continue
			}
			symbol := int(info >> 32)
			if !localized[symbol] {
				continue
			}
			offset := binary.LittleEndian.Uint64(section.data[at : at+8])
			if offset < 2 || offset > uint64(len(target.data)) || target.data[offset-2] != 0x8b {
				return fmt.Errorf("canonicalize static text object: GOT relaxation at section %d offset %d is not a mov load", section.info, offset)
			}
			// R_X86_64_{REX_}GOTPCRELX marks a mov-through-GOT sequence that a
			// final ELF linker may relax for a non-preemptible symbol. All symbols
			// admitted here are defined and made STB_LOCAL above, so rewrite the
			// mov opcode to lea and retain the standard PC-relative -4 addend.
			target.data[offset-2] = 0x8d
			binary.LittleEndian.PutUint64(section.data[at+8:at+16], uint64(symbol)<<32|elfRelocX8664PC32)
		}
	}
	return nil
}

func writeCanonicalELF64(header []byte, sections []canonicalELFSection) ([]byte, error) {
	if len(header) != elf64HeaderSize || len(sections) > 0xffff {
		return nil, fmt.Errorf("canonicalize static text object: invalid output header")
	}
	out := append([]byte(nil), header...)
	for index := 1; index < len(sections); index++ {
		section := &sections[index]
		alignment := section.alignment
		if alignment == 0 {
			alignment = 1
		}
		if alignment&(alignment-1) != 0 || alignment > 1<<20 {
			return nil, fmt.Errorf("canonicalize static text object: invalid section %d alignment", index)
		}
		for uint64(len(out))&(alignment-1) != 0 {
			out = append(out, 0)
		}
		section.offset = uint64(len(out))
		if section.typeID != elfSectionNoBits {
			section.size = uint64(len(section.data))
			out = append(out, section.data...)
		}
	}
	for len(out)%8 != 0 {
		out = append(out, 0)
	}
	sectionOffset := uint64(len(out))
	for _, section := range sections {
		sectionHeader := make([]byte, elf64SectionHeaderSize)
		binary.LittleEndian.PutUint32(sectionHeader[0:4], section.nameOffset)
		binary.LittleEndian.PutUint32(sectionHeader[4:8], section.typeID)
		binary.LittleEndian.PutUint64(sectionHeader[8:16], section.flags)
		binary.LittleEndian.PutUint64(sectionHeader[16:24], section.address)
		binary.LittleEndian.PutUint64(sectionHeader[24:32], section.offset)
		binary.LittleEndian.PutUint64(sectionHeader[32:40], section.size)
		binary.LittleEndian.PutUint32(sectionHeader[40:44], section.link)
		binary.LittleEndian.PutUint32(sectionHeader[44:48], section.info)
		binary.LittleEndian.PutUint64(sectionHeader[48:56], section.alignment)
		binary.LittleEndian.PutUint64(sectionHeader[56:64], section.entrySize)
		out = append(out, sectionHeader...)
	}
	binary.LittleEndian.PutUint64(out[40:48], sectionOffset)
	binary.LittleEndian.PutUint16(out[58:60], elf64SectionHeaderSize)
	binary.LittleEndian.PutUint16(out[60:62], uint16(len(sections)))
	return out, nil
}
