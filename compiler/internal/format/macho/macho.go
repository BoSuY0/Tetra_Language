package macho

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

const (
	MachOMagic64          = 0xfeedfacf
	MachOCpuTypeX86_64    = 0x01000007
	MachOCpuTypeARM64     = 0x0100000c
	MachOCpuSubtypeX86_64 = 3
	MachOFiletypeExecute  = 2
	MachOCmdSegment64     = 0x19
	MachOCmdMain          = 0x80000028
	MachOCmdUnixThread    = 5

	machOSymtab          = 2
	machODysymtab        = 0xb
	machOLoadDylib       = 0xc
	machOLoadDylinker    = 0xe
	machOCodeSignature   = 0x1d
	machOBuildVersion    = 0x32
	machODyldExportsTrie = 0x80000033
	machODyldFixups      = 0x80000034

	machOHeaderBytes  = 32
	machOBase         = 0x100000000
	machOMacOSVersion = 12 << 16
	libSystem         = "/usr/lib/libSystem.B.dylib"
)

var le = binary.LittleEndian

// DataReloc patches an address in text. On x86-64 it identifies a RIP-relative
// disp32; on ARM64 it identifies the ADRP at the start of an ADRP+ADD pair.
type DataReloc struct {
	At        int
	TargetOff uint32
}

// ImportReloc uses a loader-bound pointer in __DATA_CONST. ARM64 uses
// ADRP+LDR; x86-64 uses a RIP-relative displacement.
type ImportReloc struct {
	At   int
	Name string
}

type PointerReloc struct {
	At           int
	TargetOff    uint32
	TargetIsText bool
}

type MachOImage struct {
	Text              []byte
	RData             []byte
	Data              []byte
	EntryTextOff      uint32
	DataRelocs        []DataReloc
	MutableDataRelocs []DataReloc
	ImportRelocs      []ImportReloc
	RelativeCodePtrs  []DataReloc
	AbsolutePtrs      []PointerReloc
	TextSymbols       map[string]int
	RDataAlign        int
}

func WriteMachO64MacOSX64(path string, img *MachOImage) error {
	return writeExecutable(path, img, MachOCpuTypeX86_64, MachOCpuSubtypeX86_64, 4096)
}

func WriteMachO64MacOSARM64(path string, img *MachOImage) error {
	return writeExecutable(path, img, MachOCpuTypeARM64, 0, 16384)
}

func writeExecutable(path string, img *MachOImage, cpu, subtype uint32, page int) error {
	out, err := renderExecutable(img, cpu, subtype, page)
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o755)
}

type executableLayout struct {
	text, rdata, got, data, linkedit int
	page, rdataAlign                 int
}

func layoutExecutable(img *MachOImage, page, imports int) (executableLayout, error) {
	align := max(64, img.RDataAlign)
	// The load commands, VM addresses and PC-relative displacements all
	// need to describe the same layout. Bound it before computing offsets.
	if align > page || align&(align-1) != 0 ||
		uint64(len(img.Text))+uint64(len(img.RData))+uint64(len(img.Data))+
			uint64(imports)*8 >= math.MaxInt32-6*uint64(page) {
		return executableLayout{}, fmt.Errorf("Mach-O image exceeds layout limits")
	}
	l := executableLayout{text: page, page: page, rdataAlign: align}
	l.rdata = alignUp(l.text+len(img.Text), align)
	l.got = alignUp(l.rdata+len(img.RData), page)
	l.data = l.got + alignUp(max(1, imports*8), page)
	l.linkedit = alignUp(l.data+max(1, len(img.Data)), page)
	return l, nil
}

func renderExecutable(img *MachOImage, cpu, subtype uint32, page int) ([]byte, error) {
	if img == nil {
		return nil, fmt.Errorf("missing Mach-O image")
	}
	if uint64(img.EntryTextOff) >= uint64(len(img.Text)) ||
		cpu == MachOCpuTypeARM64 && (img.EntryTextOff%4 != 0 || len(img.Text)%4 != 0) {
		return nil, fmt.Errorf("entry offset out of range or unaligned text")
	}
	imports, err := orderedImports(img.ImportRelocs)
	if err != nil {
		return nil, err
	}
	l, err := layoutExecutable(img, page, len(imports))
	if err != nil {
		return nil, err
	}
	out := make([]byte, l.linkedit)
	copy(out[l.text:], img.Text)
	copy(out[l.rdata:], img.RData)
	copy(out[l.data:], img.Data)
	if err := patchText(out[l.text:l.text+len(img.Text)], img, l, cpu, imports); err != nil {
		return nil, err
	}
	fixups, err := buildChainedFixups(out, img, l, imports)
	if err != nil {
		return nil, err
	}
	syms, strs, locals, err := makeSymbolTable(img, l, imports)
	if err != nil {
		return nil, err
	}

	out = append(out, fixups...)
	exports := len(out)
	out = append(out, make([]byte, 8)...) // empty exports trie
	symoff := len(out)
	out = append(out, syms...)
	stroff := len(out)
	out = append(out, strs...)
	sigoff := alignUp(len(out), 16)
	out = append(out, make([]byte, sigoff-len(out))...)
	sigbytes := signatureSize(sigoff)

	cmds := loadCommands{}
	appendSegments(&cmds, img, l, len(imports), sigoff+sigbytes-l.linkedit)
	cmds.add(machODyldFixups, uint32(l.linkedit), uint32(len(fixups)))
	cmds.add(machODyldExportsTrie, uint32(exports), 8)
	cmds.add(machOSymtab, uint32(symoff), uint32(len(syms)/16), uint32(stroff), uint32(len(strs)))
	cmds.add(machODysymtab, 0, locals, locals, 0, locals, uint32(len(imports)),
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	cmds.addPath(machOLoadDylinker, "/usr/lib/dyld", 12)
	cmds.add(machOBuildVersion, 1, machOMacOSVersion, machOMacOSVersion, 0)
	cmds.add(MachOCmdMain, uint32(l.text)+img.EntryTextOff, 0, 0, 0)
	cmds.addPath(machOLoadDylib, libSystem, 24)
	cmds.add(machOCodeSignature, uint32(sigoff), uint32(sigbytes))

	const flags = 0x200085 // MH_PIE | MH_TWOLEVEL | MH_DYLDLINK | MH_NOUNDEFS
	if machOHeaderBytes+len(cmds.bytes) > l.text {
		return nil, fmt.Errorf("Mach-O load commands exceed header page")
	}
	putWords(out, MachOMagic64, cpu, subtype, MachOFiletypeExecute, cmds.count,
		uint32(len(cmds.bytes)), flags, 0)
	copy(out[machOHeaderBytes:], cmds.bytes)
	return append(out, adHocSignature(out, l.got)...), nil
}

func patchText(
	text []byte, img *MachOImage, l executableLayout, cpu uint32, imports []string,
) error {
	for _, group := range []struct {
		relocs []DataReloc
		start  int
		size   int
		name   string
	}{
		{img.DataRelocs, l.rdata, len(img.RData), "rdata"},
		{img.MutableDataRelocs, l.data, len(img.Data), "mutable data"},
	} {
		for _, reloc := range group.relocs {
			if uint64(reloc.TargetOff) >= uint64(group.size) {
				return fmt.Errorf("%s relocation target out of range", group.name)
			}
			err := patchAddress(text, reloc.At, l.text, group.start+int(reloc.TargetOff), cpu, false)
			if err != nil {
				return fmt.Errorf("%s relocation out of range: %w", group.name, err)
			}
		}
	}
	index := make(map[string]int, len(imports))
	for i, name := range imports {
		index[name] = i
	}
	for _, reloc := range img.ImportRelocs {
		if err := patchAddress(text, reloc.At, l.text, l.got+8*index[reloc.Name], cpu, true); err != nil {
			return fmt.Errorf("import %s: %w", reloc.Name, err)
		}
	}
	return nil
}

func patchAddress(code []byte, at, start, target int, cpu uint32, load bool) error {
	if cpu == MachOCpuTypeX86_64 {
		return patchDisp32(code, at, start, target)
	}
	return PatchARM64Address(code, at, start, target, load)
}

// PatchARM64Address applies a page and low-12 pair to an image with a 4 KiB-aligned base.
func PatchARM64Address(code []byte, at, start, target int, load bool) error {
	if at < 0 || at > len(code)-8 || at%4 != 0 {
		return fmt.Errorf("invalid ARM64 address pair offset")
	}
	adrp, access := le.Uint32(code[at:]), le.Uint32(code[at+4:])
	base := adrp & 31
	const imm12Mask = 0x003ffc00
	if adrp&0xffffffe0 != 0x90000000 || base != (access>>5)&31 ||
		load && (access&^0x3ff != 0xf9400000 || target%8 != 0) ||
		!load && access&^0x3ff != 0x91000000 {
		return fmt.Errorf("invalid ARM64 address pair encoding")
	}
	pages := (target >> 12) - ((start + at) >> 12)
	if pages < -(1<<20) || pages >= 1<<20 {
		return fmt.Errorf("ARM64 address page displacement overflow")
	}
	displacement := uint32(pages) & 0x1fffff
	adrp |= (displacement&3)<<29 | (displacement>>2)<<5
	offset := uint32(target) & 0xfff
	if load {
		offset /= 8
	}
	le.PutUint32(code[at:], adrp)
	le.PutUint32(code[at+4:], (access&^imm12Mask)|offset<<10)
	return nil
}

func patchDisp32(section []byte, at, start, target int) error {
	if at < 0 || at > len(section)-4 {
		return fmt.Errorf("invalid displacement offset")
	}
	delta := int64(target) - (int64(start) + int64(at) + 4)
	if delta < math.MinInt32 || delta > math.MaxInt32 {
		return fmt.Errorf("displacement overflow")
	}
	le.PutUint32(section[at:], uint32(int32(delta)))
	return nil
}

func putWords(out []byte, fields ...uint32) {
	for i, field := range fields {
		le.PutUint32(out[i*4:], field)
	}
}

func alignUp(n, a int) int { return (n + a - 1) &^ (a - 1) }
