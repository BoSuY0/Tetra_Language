package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"testing"
)

func TestCanonicalizeELFRelocatableRemovesAnonymousSymbolNondeterminism(t *testing.T) {
	first := syntheticELFObject(t, []syntheticSymbol{
		{name: "beta", section: 1},
		{},
		{name: "alpha", section: 1},
		{name: "export", section: 1, global: true},
	}, []int{3, 1, 4})
	second := syntheticELFObject(t, []syntheticSymbol{
		{},
		{name: "alpha", section: 1},
		{},
		{name: "beta", section: 1},
		{name: "export", section: 1, global: true},
	}, []int{2, 4, 5})
	if bytes.Equal(first, second) {
		t.Fatal("synthetic inputs unexpectedly identical")
	}
	canonicalFirst, err := canonicalizeELFRelocatable(first, nil)
	if err != nil {
		t.Fatalf("canonicalize first: %v", err)
	}
	canonicalSecond, err := canonicalizeELFRelocatable(second, nil)
	if err != nil {
		t.Fatalf("canonicalize second: %v", err)
	}
	if !bytes.Equal(canonicalFirst, canonicalSecond) {
		t.Fatal("semantically identical relocatable objects did not canonicalize byte-identically")
	}
}

func TestCanonicalizeELFRelocatableRejectsReferencedAnonymousSymbol(t *testing.T) {
	input := syntheticELFObject(t, []syntheticSymbol{{}, {name: "export", section: 1, global: true}}, []int{1})
	if _, err := canonicalizeELFRelocatable(input, nil); err == nil {
		t.Fatal("canonicalizer accepted relocation to anonymous undefined symbol")
	}
}

func TestCanonicalizeELFRelocatableRelaxesLocalizedGOTLoad(t *testing.T) {
	input := syntheticELFObject(t, []syntheticSymbol{
		{name: "alpha", section: 1, global: true},
		{name: "export", section: 1, global: true},
	}, []int{1})
	parsed, err := elf.NewFile(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("parse synthetic ELF: %v", err)
	}
	text := parsed.Section(".text")
	relocations := parsed.Section(".rela.text")
	if text == nil || relocations == nil {
		t.Fatal("synthetic ELF lacks text/relocation sections")
	}
	copy(input[text.Offset:text.Offset+3], []byte{0x48, 0x8b, 0x05})
	binary.LittleEndian.PutUint64(input[relocations.Offset:relocations.Offset+8], 3)
	infoAt := relocations.Offset + 8
	info := binary.LittleEndian.Uint64(input[infoAt : infoAt+8])
	binary.LittleEndian.PutUint64(input[infoAt:infoAt+8], info&^0xffffffff|elfRelocX8664REXGOTPC)

	output, err := canonicalizeELFRelocatable(input, map[string]struct{}{"export": {}})
	if err != nil {
		t.Fatalf("canonicalize relaxable GOT load: %v", err)
	}
	canonical, err := elf.NewFile(bytes.NewReader(output))
	if err != nil {
		t.Fatalf("parse canonical ELF: %v", err)
	}
	canonicalText, err := canonical.Section(".text").Data()
	if err != nil {
		t.Fatalf("read canonical text: %v", err)
	}
	if canonicalText[1] != 0x8d {
		t.Fatalf("canonical GOT opcode = 0x%x, want lea 0x8d", canonicalText[1])
	}
	canonicalRelocations, err := canonical.Section(".rela.text").Data()
	if err != nil {
		t.Fatalf("read canonical relocations: %v", err)
	}
	if got := uint32(binary.LittleEndian.Uint64(canonicalRelocations[8:16])); got != elfRelocX8664PC32 {
		t.Fatalf("canonical relocation = %d, want PC32", got)
	}
}

type syntheticSymbol struct {
	name    string
	section uint16
	global  bool
}

func syntheticELFObject(t *testing.T, symbols []syntheticSymbol, relocationSymbols []int) []byte {
	t.Helper()
	stringTable := []byte("\x00alpha\x00beta\x00export\x00")
	nameOffset := func(name string) uint32 {
		at := bytes.Index(stringTable, append([]byte(name), 0))
		if at < 0 {
			t.Fatalf("missing synthetic symbol name %q", name)
		}
		return uint32(at)
	}
	symbolTable := make([]byte, elf64SymbolSize)
	localCount := 1
	for _, symbol := range symbols {
		raw := make([]byte, elf64SymbolSize)
		if symbol.name != "" {
			binary.LittleEndian.PutUint32(raw[0:4], nameOffset(symbol.name))
			raw[4] = 2
			if symbol.global {
				raw[4] |= 1 << 4
			} else {
				localCount++
			}
			binary.LittleEndian.PutUint16(raw[6:8], symbol.section)
			value := map[string]uint64{"alpha": 0, "beta": 4, "export": 8}[symbol.name]
			binary.LittleEndian.PutUint64(raw[8:16], value)
			binary.LittleEndian.PutUint64(raw[16:24], 4)
		} else {
			localCount++
		}
		symbolTable = append(symbolTable, raw...)
	}
	relocations := make([]byte, 0, len(relocationSymbols)*elf64RelaSize)
	for index, symbol := range relocationSymbols {
		raw := make([]byte, elf64RelaSize)
		binary.LittleEndian.PutUint64(raw[0:8], uint64(index*4))
		binary.LittleEndian.PutUint64(raw[8:16], uint64(symbol)<<32|2)
		binary.LittleEndian.PutUint64(raw[16:24], ^uint64(3))
		relocations = append(relocations, raw...)
	}
	sectionNames := []byte("\x00.text\x00.rela.text\x00.symtab\x00.strtab\x00.shstrtab\x00")
	sectionName := func(name string) uint32 {
		return uint32(bytes.Index(sectionNames, append([]byte(name), 0)))
	}
	header := make([]byte, elf64HeaderSize)
	copy(header[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(header[16:18], 1)
	binary.LittleEndian.PutUint16(header[18:20], 62)
	binary.LittleEndian.PutUint32(header[20:24], 1)
	binary.LittleEndian.PutUint16(header[52:54], elf64HeaderSize)
	binary.LittleEndian.PutUint16(header[58:60], elf64SectionHeaderSize)
	binary.LittleEndian.PutUint16(header[62:64], 5)
	sections := []canonicalELFSection{
		{},
		{nameOffset: sectionName(".text"), typeID: 1, flags: 6, alignment: 4, data: make([]byte, 12)},
		{nameOffset: sectionName(".rela.text"), typeID: elfSectionRela, link: 3, info: 1, alignment: 8, entrySize: elf64RelaSize, data: relocations},
		{nameOffset: sectionName(".symtab"), typeID: elfSectionSymtab, link: 4, info: uint32(localCount), alignment: 8, entrySize: elf64SymbolSize, data: symbolTable},
		{nameOffset: sectionName(".strtab"), typeID: 3, alignment: 1, data: stringTable},
		{nameOffset: sectionName(".shstrtab"), typeID: 3, alignment: 1, data: sectionNames},
	}
	output, err := writeCanonicalELF64(header, sections)
	if err != nil {
		t.Fatalf("build synthetic ELF: %v", err)
	}
	return output
}
