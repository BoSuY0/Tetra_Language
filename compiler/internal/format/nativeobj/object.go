// Package nativeobj converts checked compiler objects to system linker input.
package nativeobj

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
)

const (
	undefined = iota
	textSection
	readOnlySection
	dataSection
	bssSection
	sectionCount
)

type section struct {
	bytes []byte
	size  uint32
	align uint32
	name  string
	kind  uint16
	keep  bool
}

type symbol struct {
	name    string
	section uint16
	value   uint32
	local   bool
	hidden  bool
	weak    bool
	size    uint32
}

type fixupKind uint8

const (
	addressPCRelative fixupKind = iota
	callPCRelative
	loadGOT
	address32
	address64
	callGOT
)

type fixup struct {
	section uint16
	at      uint32
	kind    fixupKind
	target  string
}

type object struct {
	sections []section
	symbols  []symbol
	seen     map[string]symbol
	fixups   []fixup
}

// PrivateName keeps Tetra's internal slot ABI separate from external C
// symbols, even if a Tetra function is declared with the same spelling.
func PrivateName(name string) string { return "__tetra_private." + name }

// Marshal writes an AMD64 ELF, COFF, or Mach-O relocatable object.
func Marshal(src *tobj.Object) ([]byte, error) {
	if src == nil {
		return nil, fmt.Errorf("missing source object")
	}
	return MarshalUnits(src.Target, []*tobj.Object{src})
}

// MarshalUnits places multiple compiler modules in one relocatable object.
// Direct references within each input keep their original displacements.
func MarshalUnits(target string, sources []*tobj.Object) ([]byte, error) {
	if len(sources) == 0 {
		return nil, fmt.Errorf("missing native object inputs")
	}
	var encode func(*object) ([]byte, error)
	switch target {
	case "linux-x64", "x86_64-freestanding":
		encode = writeELF
	case "i386-freestanding":
		encode = writeELF386
	case "windows-x64":
		encode = writeCOFF
	case "macos-x64":
		encode = writeMachO
	default:
		return nil, fmt.Errorf("native relocatable objects are not supported for %s", target)
	}
	obj, err := collectUnits(target, sources)
	if err != nil {
		return nil, err
	}
	return encode(obj)
}

func collectUnits(target string, sources []*tobj.Object) (*object, error) {
	out := newObject()
	for i, src := range sources {
		if src == nil || src.Target != target {
			return nil, fmt.Errorf("input %d does not match native object target %s", i+1, target)
		}
		unit, err := collectObject(src)
		if err != nil {
			return nil, err
		}
		if len(sources) == 1 {
			return unit, nil
		}
		if err := out.addUnit(unit, i); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (o *object) addUnit(unit *object, index int) error {
	bases := make([]uint32, len(unit.sections))
	sections := make([]uint16, len(unit.sections))
	for i := 1; i < len(unit.sections); i++ {
		other := unit.sections[i]
		n, err := o.sectionIndex(other.name, other.kind, other.keep)
		if err != nil {
			return err
		}
		sections[i] = n
		s := &o.sections[n]
		base := paddedOffset(s.size, other.align)
		if other.kind != bssSection {
			s.bytes = append(s.bytes, make([]byte, int(base-s.size))...)
			if other.kind == textSection {
				for p := s.size; p < base; p++ {
					s.bytes[p] = 0x90 // nop
				}
			}
			s.bytes = append(s.bytes, other.bytes...)
		}
		bases[i], s.size, s.align = base, base+other.size, max(s.align, other.align)
	}
	localName := func(s symbol) string { return fmt.Sprintf(".Lunit.%d.%s", index, s.name) }
	for _, s := range unit.symbols {
		if s.local {
			s.name = localName(s)
		}
		s.value += bases[s.section]
		s.section = sections[s.section]
		old, duplicate := o.seen[s.name]
		if !duplicate {
			o.addSymbol(s)
		} else if old.section != undefined && s.section != undefined && !old.weak && !s.weak {
			return fmt.Errorf("duplicate symbol definition %q", s.name)
		} else if s.section != undefined && (old.section == undefined || old.weak && !s.weak) {
			o.seen[s.name] = s
		}
	}
	for _, f := range unit.fixups {
		if target := unit.seen[f.target]; target.local {
			f.target = localName(target)
		}
		f.at += bases[f.section]
		f.section = sections[f.section]
		o.fixups = append(o.fixups, f)
	}
	// Keep insertion order while replacing declarations with definitions.
	for i, s := range o.symbols {
		o.symbols[i] = o.seen[s.name]
	}
	return nil
}

func collectObject(src *tobj.Object) (*object, error) {
	rdataAlign, err := tobj.SectionAlignment(src.RDataAlign)
	if err != nil {
		return nil, err
	}
	bssAlign, err := tobj.SectionAlignment(src.BSSAlign)
	if err != nil {
		return nil, err
	}
	o := newObject()
	put := func(i int, bytes []byte, size uint32, align uint32) {
		s := &o.sections[i]
		s.bytes, s.size, s.align = bytes, size, align
	}
	put(textSection, slices.Clone(src.Code), uint32(len(src.Code)), 16)
	put(readOnlySection, src.RData, uint32(len(src.RData)), uint32(rdataAlign))
	put(dataSection, slices.Clone(src.Data), uint32(len(src.Data)), 16)
	put(bssSection, nil, src.BSSBytes, uint32(bssAlign))
	funcSizes := textSymbolSizes(src)
	layout := make(map[string]tobj.NativePlacement, len(src.NativeLayout))
	for _, rule := range src.NativeLayout {
		layout[rule.Name] = rule
	}
	for _, s := range src.Symbols {
		if s.Name == "" || s.Section < tobj.SymbolSectionCodeV1 ||
			s.Section > tobj.SymbolSectionDataV1 || strings.IndexByte(s.Name, 0) >= 0 {
			return nil, fmt.Errorf("invalid symbol %q in object %q", s.Name, src.Module)
		}
		sym := symbol{
			name: PrivateName(s.Name), section: uint16(s.Section), value: s.Offset, hidden: true,
		}
		rule := layout[s.Name]
		sym.size, sym.weak = rule.Size, rule.Weak
		if s.Section == tobj.SymbolSectionCodeV1 {
			sym.size = funcSizes[s.Offset]
		}
		if s.NativeExport {
			if !tobj.ValidCLinkName(s.Name) {
				return nil, fmt.Errorf("invalid C export %q", s.Name)
			}
			sym.name, sym.hidden = s.Name, false
		}
		if sym.value >= o.sections[sym.section].size {
			return nil, fmt.Errorf("symbol %q outside its section", s.Name)
		}
		if _, exists := o.seen[sym.name]; exists {
			return nil, fmt.Errorf("duplicate native symbol %q", sym.name)
		}
		o.addSymbol(sym)
	}
	for _, r := range src.Relocs {
		if err := o.collectFixup(src.Target, r); err != nil {
			return nil, fmt.Errorf("native object %q: %w", src.Module, err)
		}
	}
	if len(layout) != 0 {
		if err := o.applyNativePlacements(src.Symbols, layout); err != nil {
			return nil, err
		}
	}
	return o, nil
}

func (o *object) addSymbol(s symbol) {
	if _, ok := o.seen[s.name]; !ok {
		o.seen[s.name] = s
		o.symbols = append(o.symbols, s)
	}
}

func (o *object) collectFixup(target string, r tobj.Reloc) error {
	f := fixup{section: textSection, at: r.At, target: PrivateName(r.Name)}
	var base uint16
	switch r.Kind {
	case tobj.RelocCallRel32:
		f.kind = callPCRelative
	case tobj.RelocCCallRel32, tobj.RelocCJumpRel32, tobj.RelocCGOTDisp32,
		tobj.RelocCAddrDisp32, tobj.RelocCAddrAbs64:
		if r.Addend != 0 || !tobj.ValidCLinkName(r.Name) {
			return fmt.Errorf("invalid C relocation for %q", r.Name)
		}
		f.target = r.Name
		f.kind = callPCRelative
		if r.Kind == tobj.RelocCGOTDisp32 {
			f.kind = loadGOT
		} else if r.Kind == tobj.RelocCAddrDisp32 {
			f.kind = addressPCRelative
		} else if r.Kind == tobj.RelocCAddrAbs64 {
			f.kind = address64
		}
	case tobj.RelocFuncAddrDisp32:
	case tobj.RelocFuncAddrAbs32:
		f.kind = address32
	case tobj.RelocFuncAddrAbs64:
		f.kind = address64
	case tobj.RelocRDataDisp32:
		base = readOnlySection
	case tobj.RelocDataDisp32:
		base = dataSection
	case tobj.RelocRDataAbs64:
		base, f.kind = readOnlySection, address64
	case tobj.RelocDataAbs64:
		base, f.kind = dataSection, address64
	case tobj.RelocBSSDisp32:
		base = bssSection
	case tobj.RelocDataAbs32:
		base, f.kind = dataSection, address32
	case tobj.RelocDataFuncDisp32:
		f.section, base = dataSection, textSection
	case tobj.RelocDataFuncAbs64:
		f.section, base, f.kind = dataSection, textSection, address64
	case tobj.RelocDataDataAbs64:
		f.section, base, f.kind = dataSection, dataSection, address64
	case tobj.RelocIATDisp32:
		_, entry, ok := strings.Cut(r.Name, ".")
		if target != "windows-x64" || !ok || !tobj.ValidCLinkName(entry) {
			return fmt.Errorf("unsupported IAT symbol %q", r.Name)
		}
		f.target = "__imp_" + entry
	case tobj.RelocDarwinGOTCallDisp32:
		entry, ok := strings.CutPrefix(r.Name, "_")
		if target != "macos-x64" || !ok || !tobj.ValidCLinkName(entry) || r.Addend != 0 {
			return fmt.Errorf("unsupported Darwin GOT symbol %q", r.Name)
		}
		f.target, f.kind = entry, callGOT
	case tobj.RelocImportCallRel32:
		return fmt.Errorf("authenticated runtime imports cannot enter a user native object")
	default:
		return fmt.Errorf("unsupported native relocation %d", r.Kind)
	}
	if base != 0 && r.Name == "" {
		if r.Addend >= o.sections[base].size {
			return fmt.Errorf("section %d relocation target out of range", base)
		}
		f.target = fmt.Sprintf(".Ltetra.%d.%x", base, r.Addend)
		o.addSymbol(symbol{name: f.target, section: base, value: r.Addend, local: true})
	} else if r.Name == "" || r.Addend != 0 || strings.IndexByte(r.Name, 0) >= 0 {
		return fmt.Errorf("unsupported relocation symbol %q or addend %d", r.Name, r.Addend)
	}
	width := uint64(4)
	if f.kind == address64 {
		width = 8
	}
	s := &o.sections[f.section]
	if uint64(f.at)+width > uint64(len(s.bytes)) {
		return fmt.Errorf("relocation field outside section %d", f.section)
	}
	clear(s.bytes[f.at : uint64(f.at)+width])
	if r.Kind == tobj.RelocCCallRel32 && (f.at < 1 || s.bytes[f.at-1] != 0xe8) {
		return fmt.Errorf("C call relocation for %q does not name a call", r.Name)
	}
	if r.Kind == tobj.RelocCJumpRel32 && (f.at < 1 || s.bytes[f.at-1] != 0xe9) {
		return fmt.Errorf("C jump relocation for %q does not name a jump", r.Name)
	}
	if f.kind == loadGOT && (f.at < 3 ||
		!bytes.Equal(s.bytes[f.at-3:f.at], []byte{0x48, 0x8b, 0x05})) {
		return fmt.Errorf("C address relocation for %q does not name a GOT load", r.Name)
	}
	if f.kind == callGOT && (f.at < 2 ||
		!bytes.Equal(s.bytes[f.at-2:f.at], []byte{0xff, 0x15})) {
		return fmt.Errorf("Darwin GOT relocation for %q does not name a call", r.Name)
	}
	o.addSymbol(symbol{name: f.target, hidden: strings.HasPrefix(f.target, "__tetra_private.")})
	o.fixups = append(o.fixups, f)
	return nil
}

type stringTable struct {
	data    []byte
	offsets map[string]uint32
}

func newStringTable(initial int) stringTable {
	return stringTable{data: make([]byte, initial), offsets: make(map[string]uint32)}
}

func (s *stringTable) add(name string) uint32 {
	if name == "" {
		return 0
	}
	if offset, ok := s.offsets[name]; ok {
		return offset
	}
	offset := uint32(len(s.data))
	s.data = append(append(s.data, name...), 0)
	s.offsets[name] = offset
	return offset
}

var le = binary.LittleEndian

func paddedOffset(offset, align uint32) uint32 {
	return (offset + align - 1) &^ (align - 1)
}
