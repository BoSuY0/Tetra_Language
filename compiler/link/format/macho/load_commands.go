package macho

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

type loadCommands struct {
	bytes []byte
	count uint32
}

func (c *loadCommands) add(cmd uint32, fields ...uint32) {
	size := 8 + 4*len(fields)
	c.bytes = le.AppendUint32(c.bytes, cmd)
	c.bytes = le.AppendUint32(c.bytes, uint32(size))
	for _, field := range fields {
		c.bytes = le.AppendUint32(c.bytes, field)
	}
	c.count++
}

func (c *loadCommands) addPath(cmd uint32, path string, pathOffset int) {
	size := alignUp(pathOffset+len(path)+1, 8)
	block := make([]byte, size)
	putWords(block, cmd, uint32(size), uint32(pathOffset))
	if cmd == machOLoadDylib {
		putWords(block[16:], 1<<16, 1<<16) // current and compatibility versions
	}
	copy(block[pathOffset:], path)
	c.bytes = append(c.bytes, block...)
	c.count++
}

type section struct {
	name                  string
	start, size, logAlign int
	flags                 uint32
}

func (c *loadCommands) addSegment(
	name string, vm, vmSize uint64, offset, byteCount int,
	protection, flags uint32, sections ...section,
) {
	const segmentBytes, sectionBytes = 72, 80
	block := make([]byte, segmentBytes+sectionBytes*len(sections))
	putWords(block, MachOCmdSegment64, uint32(len(block)))
	copy(block[8:24], name)
	le.PutUint64(block[24:], vm)
	le.PutUint64(block[32:], vmSize)
	le.PutUint64(block[40:], uint64(offset))
	le.PutUint64(block[48:], uint64(byteCount))
	putWords(block[56:], protection, protection, uint32(len(sections)), flags)
	for i, s := range sections {
		row := block[segmentBytes+i*sectionBytes:]
		copy(row[:16], s.name)
		copy(row[16:32], name)
		le.PutUint64(row[32:], machOBase+uint64(s.start))
		le.PutUint64(row[40:], uint64(s.size))
		putWords(row[48:], uint32(s.start), uint32(s.logAlign), 0, 0, s.flags)
	}
	c.bytes = append(c.bytes, block...)
	c.count++
}

func appendSegments(
	cmds *loadCommands, img *MachOImage, l executableLayout, imports, linkBytes int,
) {
	cmds.addSegment("__PAGEZERO", 0, machOBase, 0, 0, 0, 0)
	cmds.addSegment("__TEXT", machOBase, uint64(l.got), 0, l.got, 5, 0,
		section{"__text", l.text, len(img.Text), 4, 0x80000400},
		section{"__const", l.rdata, len(img.RData), bits.TrailingZeros(uint(l.rdataAlign)), 0})
	cmds.addSegment("__DATA_CONST", machOBase+uint64(l.got), uint64(l.data-l.got),
		l.got, l.data-l.got, 3, 0x10, // SG_READ_ONLY seals this segment after fixups.
		section{"__got", l.got, 8 * imports, 3, 0})
	cmds.addSegment("__DATA", machOBase+uint64(l.data), uint64(l.linkedit-l.data),
		l.data, l.linkedit-l.data, 3, 0, section{"__data", l.data, len(img.Data), 6, 0})
	cmds.addSegment("__LINKEDIT", machOBase+uint64(l.linkedit), uint64(linkBytes),
		l.linkedit, linkBytes, 1, 0)
}

func orderedImports(relocs []ImportReloc) ([]string, error) {
	seen := make(map[string]bool)
	for _, reloc := range relocs {
		if len(reloc.Name) < 2 || reloc.Name[0] != '_' || strings.ContainsRune(reloc.Name, 0) {
			return nil, fmt.Errorf("invalid libSystem symbol %q", reloc.Name)
		}
		seen[reloc.Name] = true
	}
	imports := make([]string, 0, len(seen))
	for name := range seen {
		imports = append(imports, name)
	}
	slices.Sort(imports)
	return imports, nil
}

func makeSymbolTable(
	img *MachOImage, l executableLayout, imports []string,
) (symbols, stringsData []byte, locals uint32, err error) {
	stringsData = []byte{0}
	add := func(name string, kindAndSection, desc uint16, value uint64) {
		symbols = le.AppendUint32(symbols, uint32(len(stringsData)))
		symbols = le.AppendUint16(symbols, kindAndSection)
		symbols = le.AppendUint16(symbols, desc)
		symbols = le.AppendUint64(symbols, value)
		stringsData = append(append(stringsData, name...), 0)
	}
	const textSymbol = 0x010e // N_SECT in the first section (__text).
	add("_tetra_entry", textSymbol, 0, machOBase+uint64(l.text)+uint64(img.EntryTextOff))
	names := make([]string, 0, len(img.TextSymbols))
	for name := range img.TextSymbols {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		offset := img.TextSymbols[name]
		if name == "" || strings.ContainsRune(name, 0) || offset < 0 || offset >= len(img.Text) {
			return nil, nil, 0, fmt.Errorf("invalid text symbol %q", name)
		}
		add("_"+name, textSymbol, 0, machOBase+uint64(l.text+offset))
	}
	locals = uint32(len(symbols) / 16)
	for _, name := range imports {
		add(name, 1, 0x100, 0) // N_UNDF | N_EXT; two-level library ordinal 1.
	}
	stringsData = append(stringsData, make([]byte, alignUp(len(stringsData), 8)-len(stringsData))...)
	return symbols, stringsData, locals, nil
}
