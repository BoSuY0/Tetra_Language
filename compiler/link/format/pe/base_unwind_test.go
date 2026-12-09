package pe

import (
	coff "debug/pe"
	"encoding/binary"
	"path/filepath"
	"testing"
)

func TestRelocationBlocksAndExceptionDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.exe")
	img := &PEImage{
		Text: make([]byte, 24), Data: make([]byte, 0x1020),
		Imports: []string{"kernel32.ExitProcess"},
		AbsolutePtrs: []PointerReloc{
			{At: 0x1010, TargetOff: 8}, {At: 0, TargetOff: 12, TargetIsText: true},
		},
		Unwind: []UnwindFunction{
			{Start: 12, End: 24, Prologue: 1, Codes: []uint16{0x5001}},
			{Start: 0, End: 12, Prologue: 7, Codes: []uint16{0x4207}},
		},
	}
	if err := WritePE64WindowsX64(path, img); err != nil {
		t.Fatal(err)
	}
	f, err := coff.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var header = f.OptionalHeader.(*coff.OptionalHeader64)
	reloc := f.Section(".reloc")
	pdata := f.Section(".pdata")
	xdata := f.Section(".xdata")
	data := f.Section(".data")
	code := f.Section(".text")
	if reloc == nil || pdata == nil || xdata == nil || data == nil || code == nil {
		t.Fatal("incomplete PE image")
	}
	for idx, sec := range map[int]*coff.Section{3: pdata, 5: reloc} {
		dir := header.DataDirectory[idx]
		if dir.Size != 24 || dir.VirtualAddress != sec.VirtualAddress {
			t.Fatalf("directory %d = %#v, section %#v", idx, dir, sec.SectionHeader)
		}
	}
	le := binary.LittleEndian
	raw := peSectionBytes(t, reloc)
	for i, offset := range []uint32{0, 0x1010} {
		block := raw[12*i:]
		if le.Uint32(block) != data.VirtualAddress+(offset&^0xfff) ||
			le.Uint32(block[4:]) != 12 || le.Uint16(block[8:]) != 10<<12|uint16(offset&0xfff) ||
			le.Uint16(block[10:]) != 0 {
			t.Fatalf("invalid relocation block %d: % x", i, block[:12])
		}
	}
	effects := peSectionBytes(t, data)
	if le.Uint64(effects) != header.ImageBase+uint64(code.VirtualAddress)+12 ||
		le.Uint64(effects[0x1010:]) != header.ImageBase+uint64(data.VirtualAddress)+8 {
		t.Fatal("absolute PE addresses were not fixed at the preferred image base")
	}
	rows := peSectionBytes(t, pdata)
	info := peSectionBytes(t, xdata)
	for i, opcode := range []uint16{0x4207, 0x5001} {
		row := rows[12*i:]
		entry := code.VirtualAddress + uint32(i)*12
		if le.Uint32(row) != entry || le.Uint32(row[4:]) != entry+12 ||
			le.Uint32(row[8:]) != xdata.VirtualAddress+uint32(i)*8 ||
			info[8*i] != 1 || info[8*i+2] != 1 || le.Uint16(info[8*i+4:]) != opcode {
			t.Fatalf("invalid unwind row or codes at %d", i)
		}
	}
}

func peSectionBytes(t *testing.T, sec *coff.Section) []byte {
	t.Helper()
	b, err := sec.Data()
	if err != nil {
		t.Fatal(err)
	}
	return b
}
