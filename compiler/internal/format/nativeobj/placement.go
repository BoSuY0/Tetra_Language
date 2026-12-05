package nativeobj

import (
	"fmt"
	"slices"

	"tetra_language/compiler/internal/format/tobj"
)

func newObject() *object {
	return &object{
		seen: make(map[string]symbol),
		sections: []section{
			{}, {name: ".text", kind: textSection}, {name: ".rodata", kind: readOnlySection},
			{name: ".data", kind: dataSection}, {name: ".bss", kind: bssSection},
		},
	}
}

func (o *object) sectionIndex(name string, kind uint16, keep bool) (uint16, error) {
	for i, sec := range o.sections {
		if sec.name == name {
			if sec.kind != kind {
				return 0, fmt.Errorf("incompatible uses of ELF section %q", name)
			}
			o.sections[i].keep = sec.keep || keep
			return uint16(i), nil
		}
	}
	if len(o.sections) >= 0xfe00 {
		return 0, fmt.Errorf("too many native sections")
	}
	o.sections = append(o.sections, section{name: name, kind: kind, keep: keep})
	return uint16(len(o.sections) - 1), nil
}

func textSymbolSizes(src *tobj.Object) map[uint32]uint32 {
	var starts []uint32
	for _, s := range src.Symbols {
		if s.Section == tobj.SymbolSectionCodeV1 && uint64(s.Offset) < uint64(len(src.Code)) {
			starts = append(starts, s.Offset)
		}
	}
	slices.Sort(starts)
	starts = append(slices.Compact(starts), uint32(len(src.Code)))
	out := make(map[uint32]uint32, len(starts))
	for i := 0; i+1 < len(starts); i++ {
		out[starts[i]] = starts[i+1] - starts[i]
	}
	return out
}

type fragment struct {
	start, end, dest uint32
	index            uint16
	rule             tobj.NativePlacement
}

func (o *object) applyNativePlacements(
	symbols []tobj.Symbol, layout map[string]tobj.NativePlacement,
) error {
	var marks [sectionCount]map[uint32]fragment
	for _, s := range symbols {
		rule, ok := layout[s.Name]
		if !ok || (rule.Section == "" && rule.Align == 0 && !rule.Retain) {
			continue
		}
		key := PrivateName(s.Name)
		if s.NativeExport {
			key = s.Name
		}
		size := o.seen[key].size
		sec := &o.sections[s.Section]
		if rule.Align > 1<<20 || rule.Align != 0 && rule.Align&(rule.Align-1) != 0 ||
			size == 0 || size > sec.size-s.Offset {
			return fmt.Errorf("invalid native placement for %q", s.Name)
		}
		if rule.Section == "" {
			rule.Section = sec.name
			if rule.Retain {
				rule.Section += ".tetra.keep"
			}
		}
		if marks[s.Section] == nil {
			marks[s.Section] = make(map[uint32]fragment)
		}
		marks[s.Section][s.Offset] = fragment{start: s.Offset, end: s.Offset + size, rule: rule}
	}
	var fragments [sectionCount][]fragment
	for i := textSection; i <= dataSection; i++ {
		if len(marks[i]) == 0 {
			continue
		}
		old := o.sections[i]
		o.sections[i] = section{name: old.name, kind: old.kind, align: old.align}
		starts := make([]uint32, 0, len(marks[i]))
		for off := range marks[i] {
			starts = append(starts, off)
		}
		slices.Sort(starts)
		last := uint32(0)
		add := func(f fragment) error {
			if f.start >= f.end {
				return nil
			}
			name := f.rule.Section
			if name == "" {
				name = old.name
			}
			kind := old.kind
			if f.rule.ReadOnly {
				kind = readOnlySection
			}
			n, err := o.sectionIndex(name, kind, f.rule.Retain)
			if err != nil {
				return err
			}
			dest := &o.sections[n]
			f.dest = paddedOffset(dest.size, max(f.rule.Align, 1))
			f.index = n
			dest.bytes = append(dest.bytes, make([]byte, f.dest-dest.size)...)
			if kind == textSection {
				for p := dest.size; p < f.dest; p++ {
					dest.bytes[p] = 0x90 // nop
				}
			}
			dest.bytes = append(dest.bytes, old.bytes[f.start:f.end]...)
			dest.size, dest.align = uint32(len(dest.bytes)), max(dest.align, f.rule.Align, 1)
			fragments[i] = append(fragments[i], f)
			return nil
		}
		for _, at := range starts {
			f := marks[i][at]
			if at < last {
				return fmt.Errorf("overlapping native section placements")
			}
			if err := add(fragment{start: last, end: at}); err != nil {
				return err
			}
			if err := add(f); err != nil {
				return err
			}
			last = f.end
		}
		if err := add(fragment{start: last, end: old.size}); err != nil {
			return err
		}
	}
	move := func(section uint16, off uint32) (uint16, uint32) {
		if section < sectionCount {
			for _, f := range fragments[section] {
				if off >= f.start && off < f.end {
					return f.index, f.dest + off - f.start
				}
			}
		}
		return section, off
	}
	for i, s := range o.symbols {
		s.section, s.value = move(s.section, s.value)
		o.symbols[i], o.seen[s.name] = s, s
	}
	for i, f := range o.fixups {
		f.section, f.at = move(f.section, f.at)
		o.fixups[i] = f
	}
	return nil
}
